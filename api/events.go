package api

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

const (
	// ReplayNewEvents starts a subscription at events published after it
	// starts.
	ReplayNewEvents int64 = -1
	// ReplayAllEvents starts a subscription at the oldest event Salesforce
	// still retains for the channel, then continues with new events.
	ReplayAllEvents int64 = -2
)

// ErrSubscriptionClosed is returned by Subscription.Next after Close.
var ErrSubscriptionClosed = errors.New("subscription closed")

// Event is one message received from a streaming channel, such as a platform
// event or a change data capture event.
type Event struct {
	// Channel is the channel the event was published on, such as
	// "/event/Order_Shipped__e".
	Channel string
	// ReplayID is the event's position in the channel. Pass it to Subscribe to
	// receive the events published after this one.
	ReplayID int64
	// Payload holds the event's fields: the "payload" object of a platform
	// event or change event. It is empty for messages without one.
	Payload json.RawMessage
	// Data is the message's whole "data" object, which also holds the schema
	// ID and the event metadata.
	Data json.RawMessage
}

// Decode unmarshals the event's fields into v.
func (e Event) Decode(v interface{}) error {
	if len(e.Payload) == 0 {
		return errors.New("event has no payload")
	}
	return json.Unmarshal(e.Payload, v)
}

// ParseEvent converts a streaming message, in the JSON form that CometD and
// lightning/empApi deliver, to an Event.
func ParseEvent(message []byte) (Event, error) {
	var parsed struct {
		Channel string          `json:"channel"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(message, &parsed); err != nil {
		return Event{}, fmt.Errorf("invalid event message: %w", err)
	}
	if parsed.Channel == "" {
		return Event{}, errors.New("event message has no channel")
	}
	event := Event{Channel: parsed.Channel, Data: parsed.Data}
	if len(parsed.Data) == 0 {
		return event, nil
	}
	var data struct {
		Payload json.RawMessage `json:"payload"`
		Event   struct {
			ReplayID int64 `json:"replayId"`
		} `json:"event"`
	}
	if err := json.Unmarshal(parsed.Data, &data); err != nil {
		return Event{}, fmt.Errorf("invalid event data: %w", err)
	}
	event.Payload = data.Payload
	event.ReplayID = data.Event.ReplayID
	return event, nil
}

// Subscription receives the events of one channel. Create one with Subscribe.
type Subscription struct {
	channel string

	mu    sync.Mutex
	queue []subscriptionItem
	// end is set when no more events will arrive: ErrSubscriptionClosed after
	// Close, or the reason the connection ended.
	end    error
	notify chan struct{}
	stop   func()
}

type subscriptionItem struct {
	event Event
	err   error
}

func newSubscription(channel string) *Subscription {
	return &Subscription{channel: channel, notify: make(chan struct{}, 1)}
}

// Channel returns the channel the subscription listens to.
func (s *Subscription) Channel() string {
	return s.channel
}

// Next blocks until the next event arrives and returns it. It returns an
// error when the connection reports a problem; the subscription stays open
// unless the error says otherwise, so Next can be called again. After Close it
// returns ErrSubscriptionClosed.
//
// Call Next from a masc Cmd and issue the Cmd again after each message:
//
//	func waitForEvent(sub *api.Subscription) masc.Cmd {
//		return func() masc.Msg {
//			event, err := sub.Next()
//			return eventMsg{Event: event, Err: err}
//		}
//	}
func (s *Subscription) Next() (Event, error) {
	for {
		s.mu.Lock()
		if len(s.queue) > 0 {
			item := s.queue[0]
			s.queue = s.queue[1:]
			more := len(s.queue) > 0 || s.end != nil
			s.mu.Unlock()
			if more {
				s.wake()
			}
			return item.event, item.err
		}
		if s.end != nil {
			end := s.end
			s.mu.Unlock()
			s.wake()
			return Event{}, end
		}
		s.mu.Unlock()
		<-s.notify
	}
}

// Close ends the subscription. Events that were received but not yet returned
// by Next are discarded.
func (s *Subscription) Close() error {
	s.mu.Lock()
	if errors.Is(s.end, ErrSubscriptionClosed) {
		s.mu.Unlock()
		return nil
	}
	s.end = ErrSubscriptionClosed
	s.queue = nil
	stop := s.stop
	s.stop = nil
	s.mu.Unlock()
	s.wake()
	if stop != nil {
		stop()
	}
	return nil
}

// wake lets one blocked Next call check the queue again. It never blocks, so
// it is safe to call from a JavaScript callback.
func (s *Subscription) wake() {
	select {
	case s.notify <- struct{}{}:
	default:
	}
}

func (s *Subscription) push(item subscriptionItem) {
	s.mu.Lock()
	if s.end == nil {
		s.queue = append(s.queue, item)
	}
	s.mu.Unlock()
	s.wake()
}

// deliver queues an event for Next.
func (s *Subscription) deliver(event Event) {
	s.push(subscriptionItem{event: event})
}

// report queues an error for Next. The subscription stays open.
func (s *Subscription) report(err error) {
	s.push(subscriptionItem{err: err})
}

// deliverMessage parses a streaming message and queues the event, or the
// parse error.
func (s *Subscription) deliverMessage(message []byte) {
	event, err := ParseEvent(message)
	if err != nil {
		s.report(err)
		return
	}
	s.deliver(event)
}

// finish records that the connection ended for the given reason. Next returns
// the queued events and then the reason.
func (s *Subscription) finish(reason error) {
	s.mu.Lock()
	if s.end == nil {
		s.end = reason
	}
	s.mu.Unlock()
	s.wake()
}

// readEventStream reads a text/event-stream body from `thunder serve` into
// sub until the stream ends. A "message" event carries a streaming message as
// JSON; an "error" event carries a problem the server's connection reported.
func readEventStream(body io.Reader, sub *Subscription) {
	reader := bufio.NewReader(body)
	eventType := "message"
	var data []string
	for {
		line, err := reader.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(line, "event:"):
			eventType = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		case line == "" && len(data) > 0:
			payload := strings.Join(data, "\n")
			if eventType == "error" {
				sub.report(errors.New(payload))
			} else {
				sub.deliverMessage([]byte(payload))
			}
			eventType = "message"
			data = nil
		case line == "":
			eventType = "message"
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = errors.New("the server closed the connection")
			}
			sub.finish(fmt.Errorf("event stream ended: %w", err))
			return
		}
	}
}
