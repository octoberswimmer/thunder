package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	forcecli "github.com/ForceCLI/force/lib"
	"github.com/ForceCLI/force/lib/bayeux"
)

// eventSubscriber is the part of the Bayeux client the events handler uses.
type eventSubscriber interface {
	SubscribeReplay(channel string, replayId int64, out chan<- *bayeux.Message) error
	Close() error
}

// newEventSubscriber creates a Streaming API client that uses the CLI's
// Salesforce session. Tests replace it.
var newEventSubscriber = func(onError func(error)) eventSubscriber {
	return bayeux.NewClient(session,
		bayeux.WithApiVersion(forcecli.ApiVersionNumber()),
		bayeux.WithErrorHandler(onError),
	)
}

// eventsHandler relays a streaming channel to the app as a text/event-stream
// response, so api.Subscribe works under `thunder serve`. The browser cannot
// subscribe itself because it has no Salesforce session; the dev server
// subscribes with the CLI's session. Each "message" event is one streaming
// message as JSON, in the form lightning/empApi delivers in an org. An
// "error" event is a problem the connection reported; the connection keeps
// retrying after it.
//
// The response starts only after Salesforce accepts the subscription. A
// refused subscription is a 502 response with Salesforce's error as the body.
func eventsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	channel := r.URL.Query().Get("channel")
	if channel == "" {
		http.Error(w, "channel is required", http.StatusBadRequest)
		return
	}
	replayId := bayeux.ReplayNewEvents
	if replay := r.URL.Query().Get("replay"); replay != "" {
		parsed, err := strconv.ParseInt(replay, 10, 64)
		if err != nil {
			http.Error(w, "replay must be an integer", http.StatusBadRequest)
			return
		}
		replayId = parsed
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is not supported by this connection", http.StatusInternalServerError)
		return
	}

	// One Streaming API client per request, so closing this request's
	// subscription cannot end another tab's subscription to the same channel.
	errs := make(chan error, 16)
	client := newEventSubscriber(func(err error) {
		select {
		case errs <- err:
		default:
		}
	})
	messages := make(chan *bayeux.Message, 100)
	if err := client.SubscribeReplay(channel, replayId, messages); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer client.Close()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, ": subscribed\n\n")
	flusher.Flush()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-messages:
			data, err := json.Marshal(struct {
				Channel string          `json:"channel"`
				Data    json.RawMessage `json:"data"`
			}{msg.Channel, msg.Data})
			if err != nil {
				fmt.Fprintf(w, "event: error\ndata: %s\n\n", singleLine(err.Error()))
			} else {
				fmt.Fprintf(w, "data: %s\n\n", data)
			}
			flusher.Flush()
		case err := <-errs:
			fmt.Fprintf(w, "event: error\ndata: %s\n\n", singleLine(err.Error()))
			flusher.Flush()
		}
	}
}

// singleLine replaces line breaks, which end a field in an event stream.
func singleLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
