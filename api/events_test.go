package api

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const lowInkMessage = `{
	"data": {
		"schema": "dffQ2QLzDNHqwB8_sHMxdA",
		"payload": {
			"CreatedDate": "2017-04-09T18:31:40.517Z",
			"CreatedById": "005D0000001cSZs",
			"Printer_Model__c": "XZO-5",
			"Ink_Percentage__c": 0.2
		},
		"event": {"EventUuid": "2ec0e371-1395-457f-9275-be1b527a72f7", "replayId": 2}
	},
	"channel": "/event/Low_Ink__e"
}`

func TestParseEventReadsChannelReplayIDAndPayload(t *testing.T) {
	event, err := ParseEvent([]byte(lowInkMessage))
	if err != nil {
		t.Fatal(err)
	}
	if event.Channel != "/event/Low_Ink__e" {
		t.Errorf("Channel = %q", event.Channel)
	}
	if event.ReplayID != 2 {
		t.Errorf("ReplayID = %d, want 2", event.ReplayID)
	}
	var fields struct {
		Model string  `json:"Printer_Model__c"`
		Ink   float64 `json:"Ink_Percentage__c"`
	}
	if err := event.Decode(&fields); err != nil {
		t.Fatal(err)
	}
	if fields.Model != "XZO-5" || fields.Ink != 0.2 {
		t.Errorf("decoded fields = %+v", fields)
	}
	if !strings.Contains(string(event.Data), "dffQ2QLzDNHqwB8_sHMxdA") {
		t.Errorf("Data should hold the whole data object, got %s", event.Data)
	}
}

func TestParseEventAcceptsMessagesWithoutAPayload(t *testing.T) {
	event, err := ParseEvent([]byte(`{"channel":"/topic/Invoices","data":{"sobject":{"Id":"a00"},"event":{"replayId":7,"type":"created"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if event.ReplayID != 7 || len(event.Payload) != 0 {
		t.Errorf("event = %+v", event)
	}
	if err := event.Decode(&struct{}{}); err == nil {
		t.Error("Decode should fail when the event has no payload")
	}
}

func TestParseEventRejectsInvalidMessages(t *testing.T) {
	for _, message := range []string{`not json`, `{"data":{}}`, `{"channel":"/event/A__e","data":"text"}`} {
		if _, err := ParseEvent([]byte(message)); err == nil {
			t.Errorf("ParseEvent(%s) should fail", message)
		}
	}
}

// next calls sub.Next and fails the test if it does not return promptly.
func next(t *testing.T, sub *Subscription) (Event, error) {
	t.Helper()
	type result struct {
		event Event
		err   error
	}
	done := make(chan result, 1)
	go func() {
		event, err := sub.Next()
		done <- result{event, err}
	}()
	select {
	case r := <-done:
		return r.event, r.err
	case <-time.After(2 * time.Second):
		t.Fatal("Next did not return")
		return Event{}, nil
	}
}

func TestNextReturnsEventsAndErrorsInTheOrderTheyArrived(t *testing.T) {
	sub := newSubscription("/event/A__e")
	sub.deliver(Event{ReplayID: 1})
	sub.report(errors.New("connect failed"))
	sub.deliver(Event{ReplayID: 2})

	if event, err := next(t, sub); err != nil || event.ReplayID != 1 {
		t.Errorf("first: %+v, %v", event, err)
	}
	if _, err := next(t, sub); err == nil || err.Error() != "connect failed" {
		t.Errorf("second: err = %v", err)
	}
	if event, err := next(t, sub); err != nil || event.ReplayID != 2 {
		t.Errorf("third: %+v, %v", event, err)
	}
}

func TestNextBlocksUntilAnEventArrives(t *testing.T) {
	sub := newSubscription("/event/A__e")
	got := make(chan Event, 1)
	go func() {
		event, _ := sub.Next()
		got <- event
	}()
	select {
	case <-got:
		t.Fatal("Next returned before an event arrived")
	case <-time.After(20 * time.Millisecond):
	}
	sub.deliver(Event{ReplayID: 5})
	select {
	case event := <-got:
		if event.ReplayID != 5 {
			t.Errorf("ReplayID = %d", event.ReplayID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Next did not return after an event arrived")
	}
}

func TestCloseStopsTheTransportDiscardsQueuedEventsAndUnblocksNext(t *testing.T) {
	sub := newSubscription("/event/A__e")
	stopped := 0
	sub.stop = func() { stopped++ }

	waiting := make(chan error, 1)
	go func() {
		_, err := sub.Next()
		waiting <- err
	}()
	time.Sleep(20 * time.Millisecond)

	if err := sub.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-waiting:
		if !errors.Is(err, ErrSubscriptionClosed) {
			t.Errorf("blocked Next returned %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not unblock Next")
	}

	sub.deliver(Event{ReplayID: 9})
	if _, err := next(t, sub); !errors.Is(err, ErrSubscriptionClosed) {
		t.Errorf("Next after Close returned %v", err)
	}
	sub.Close()
	if stopped != 1 {
		t.Errorf("transport stopped %d times, want 1", stopped)
	}
}

func TestEventStreamDeliversMessagesAndErrorsThenTheReasonItEnded(t *testing.T) {
	stream := ": subscribed\n\n" +
		`data: {"channel":"/event/A__e","data":{"payload":{"Name__c":"first"},"event":{"replayId":10}}}` + "\n\n" +
		"event: error\ndata: connect failed: timeout\n\n" +
		`data: {"channel":"/event/A__e","data":{"payload":{"Name__c":"second"},"event":{"replayId":11}}}` + "\r\n\r\n" +
		"data: not json\n\n"
	sub := newSubscription("/event/A__e")
	readEventStream(strings.NewReader(stream), sub)

	if event, err := next(t, sub); err != nil || event.ReplayID != 10 {
		t.Errorf("first: %+v, %v", event, err)
	}
	if _, err := next(t, sub); err == nil || err.Error() != "connect failed: timeout" {
		t.Errorf("second: err = %v", err)
	}
	if event, err := next(t, sub); err != nil || event.ReplayID != 11 {
		t.Errorf("third: %+v, %v", event, err)
	}
	if _, err := next(t, sub); err == nil || !strings.Contains(err.Error(), "invalid event message") {
		t.Errorf("fourth: err = %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := next(t, sub); err == nil || err.Error() != "event stream ended: the server closed the connection" {
			t.Errorf("after the stream ended: err = %v", err)
		}
	}
}

func TestEventStreamHandlesMessagesLargerThanABufferedLine(t *testing.T) {
	large := strings.Repeat("x", 200000)
	stream := `data: {"channel":"/event/A__e","data":{"payload":{"Body__c":"` + large + `"},"event":{"replayId":1}}}` + "\n\n"
	sub := newSubscription("/event/A__e")
	readEventStream(strings.NewReader(stream), sub)

	event, err := next(t, sub)
	if err != nil {
		t.Fatal(err)
	}
	var fields struct {
		Body string `json:"Body__c"`
	}
	if err := event.Decode(&fields); err != nil || len(fields.Body) != len(large) {
		t.Errorf("decoded %d bytes, err %v", len(fields.Body), err)
	}
}

func TestSubscribeOutsideWASMReturnsAnError(t *testing.T) {
	if sub, err := Subscribe("/event/A__e", ReplayNewEvents); err == nil || sub != nil {
		t.Errorf("Subscribe = %v, %v; want an error", sub, err)
	}
}
