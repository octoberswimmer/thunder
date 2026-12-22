//go:build js && dev
// +build js,dev

package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Subscribe starts receiving the events published on channel, such as
// "/event/Order_Shipped__e" for a platform event or "/data/AccountChangeEvent"
// for change data capture. replayID is ReplayNewEvents, ReplayAllEvents, or
// the ReplayID of the last event already handled.
//
// The same call works wherever the app runs. In Lightning it uses
// lightning/empApi through the thunder component; under `thunder serve` the
// dev server subscribes with the CLI's session and relays the events.
func Subscribe(channel string, replayID int64) (*Subscription, error) {
	ctx, cancel := context.WithCancel(context.Background())
	target := "/thunder/events?channel=" + url.QueryEscape(channel) + "&replay=" + strconv.FormatInt(replayID, 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		cancel()
		return nil, fmt.Errorf("could not subscribe to %s: %s", channel, strings.TrimSpace(string(body)))
	}

	sub := newSubscription(channel)
	sub.stop = cancel
	go func() {
		defer resp.Body.Close()
		readEventStream(resp.Body, sub)
	}()
	return sub, nil
}
