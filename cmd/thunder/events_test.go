package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ForceCLI/force/lib/bayeux"
)

// fakeSubscriber stands in for the Streaming API client.
type fakeSubscriber struct {
	subscribeErr error
	channel      string
	replayId     int64
	out          chan<- *bayeux.Message
	onError      func(error)
	subscribed   chan struct{}
	closed       chan struct{}
}

func (f *fakeSubscriber) SubscribeReplay(channel string, replayId int64, out chan<- *bayeux.Message) error {
	if f.subscribeErr != nil {
		return f.subscribeErr
	}
	f.channel, f.replayId, f.out = channel, replayId, out
	close(f.subscribed)
	return nil
}

func (f *fakeSubscriber) Close() error {
	close(f.closed)
	return nil
}

func useFakeSubscriber(t *testing.T, subscribeErr error) *fakeSubscriber {
	t.Helper()
	fake := &fakeSubscriber{subscribeErr: subscribeErr, subscribed: make(chan struct{}), closed: make(chan struct{})}
	original := newEventSubscriber
	newEventSubscriber = func(onError func(error)) eventSubscriber {
		fake.onError = onError
		return fake
	}
	t.Cleanup(func() { newEventSubscriber = original })
	return fake
}

// readStreamEvent reads one event from a text/event-stream body and returns
// its type and data, skipping comments.
func readStreamEvent(t *testing.T, reader *bufio.Reader) (eventType, data string) {
	t.Helper()
	eventType = "message"
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("stream ended: %v", err)
		}
		line = strings.TrimRight(line, "\n")
		switch {
		case strings.HasPrefix(line, "event: "):
			eventType = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data = strings.TrimPrefix(line, "data: ")
		case line == "" && data != "":
			return eventType, data
		}
	}
}

func Test_eventsHandler_relays_messages_and_errors_and_closes_the_client(t *testing.T) {
	fake := useFakeSubscriber(t, nil)
	server := httptest.NewServer(http.HandlerFunc(eventsHandler))
	defer server.Close()

	resp, err := http.Get(server.URL + "/thunder/events?channel=%2Fevent%2FOrder__e&replay=42")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q", got)
	}
	<-fake.subscribed
	if fake.channel != "/event/Order__e" || fake.replayId != 42 {
		t.Errorf("subscribed to %q from %d", fake.channel, fake.replayId)
	}

	reader := bufio.NewReader(resp.Body)
	fake.out <- &bayeux.Message{
		Channel: "/event/Order__e",
		Data:    json.RawMessage("{\n  \"payload\": {\"Name__c\": \"first\"},\n  \"event\": {\"replayId\": 43}\n}"),
	}
	eventType, data := readStreamEvent(t, reader)
	if eventType != "message" {
		t.Errorf("event type = %q", eventType)
	}
	var message struct {
		Channel string `json:"channel"`
		Data    struct {
			Payload map[string]string `json:"payload"`
			Event   struct {
				ReplayId int64 `json:"replayId"`
			} `json:"event"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(data), &message); err != nil {
		t.Fatalf("message %q is not JSON on one line: %v", data, err)
	}
	if message.Channel != "/event/Order__e" || message.Data.Event.ReplayId != 43 || message.Data.Payload["Name__c"] != "first" {
		t.Errorf("message = %+v", message)
	}

	fake.onError(errors.New("connect failed:\nconnection reset"))
	eventType, data = readStreamEvent(t, reader)
	if eventType != "error" || data != "connect failed: connection reset" {
		t.Errorf("error event = %q %q", eventType, data)
	}

	resp.Body.Close()
	select {
	case <-fake.closed:
	case <-time.After(2 * time.Second):
		t.Fatal("the Streaming API client was not closed after the browser disconnected")
	}
}

func Test_eventsHandler_defaults_to_new_events(t *testing.T) {
	fake := useFakeSubscriber(t, nil)
	server := httptest.NewServer(http.HandlerFunc(eventsHandler))
	defer server.Close()

	resp, err := http.Get(server.URL + "/thunder/events?channel=%2Fevent%2FOrder__e")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	<-fake.subscribed
	if fake.replayId != bayeux.ReplayNewEvents {
		t.Errorf("replay = %d, want %d", fake.replayId, bayeux.ReplayNewEvents)
	}
}

func Test_eventsHandler_reports_a_refused_subscription(t *testing.T) {
	useFakeSubscriber(t, errors.New("403:denied_by_security_policy:create_denied"))
	w := httptest.NewRecorder()
	eventsHandler(w, httptest.NewRequest("GET", "/thunder/events?channel=%2Fevent%2FMissing__e", nil))

	if w.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadGateway)
	}
	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "create_denied") {
		t.Errorf("body = %q", body)
	}
}

func Test_eventsHandler_rejects_bad_requests(t *testing.T) {
	useFakeSubscriber(t, nil)
	for _, tc := range []struct {
		method, target string
		status         int
	}{
		{"GET", "/thunder/events", http.StatusBadRequest},
		{"GET", "/thunder/events?channel=%2Fevent%2FA__e&replay=latest", http.StatusBadRequest},
		{"POST", "/thunder/events?channel=%2Fevent%2FA__e", http.StatusMethodNotAllowed},
	} {
		w := httptest.NewRecorder()
		eventsHandler(w, httptest.NewRequest(tc.method, tc.target, nil))
		if w.Code != tc.status {
			t.Errorf("%s %s: status = %d, want %d", tc.method, tc.target, w.Code, tc.status)
		}
	}
}

// Test_eventsHandler_subscribes_in_an_org subscribes through the real
// Streaming API with the CLI's active session. Set THUNDER_TEST_EVENT_CHANNEL
// to a channel in that org, such as /event/My_Event__e, to run it. It
// publishes nothing.
func Test_eventsHandler_subscribes_in_an_org(t *testing.T) {
	channel := os.Getenv("THUNDER_TEST_EVENT_CHANNEL")
	if channel == "" {
		t.Skip("THUNDER_TEST_EVENT_CHANNEL is not set")
	}
	var err error
	session, err = fetchAuthInfo()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("org: %s", session.Credentials.InstanceUrl)
	server := httptest.NewServer(http.HandlerFunc(eventsHandler))
	defer server.Close()

	resp, err := http.Get(server.URL + "/thunder/events?channel=" + url.QueryEscape(channel))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d: %s", resp.StatusCode, body)
	}
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil || line != ": subscribed\n" {
		t.Errorf("first line = %q, %v", line, err)
	}

	missing, err := http.Get(server.URL + "/thunder/events?channel=" + url.QueryEscape("/event/Thunder_No_Such_Event__e"))
	if err != nil {
		t.Fatal(err)
	}
	defer missing.Body.Close()
	body, _ := io.ReadAll(missing.Body)
	if missing.StatusCode != http.StatusBadGateway {
		t.Errorf("missing event: status = %d, want %d", missing.StatusCode, http.StatusBadGateway)
	}
	t.Logf("missing event: %s", strings.TrimSpace(string(body)))
}
