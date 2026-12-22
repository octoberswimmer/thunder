//go:build js && !dev
// +build js,!dev

package api

import (
	"errors"
	"syscall/js"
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
	subscribe := js.Global().Get("thunderSubscribe")
	if subscribe.Type() != js.TypeFunction {
		return nil, errors.New("event subscriptions are not available: the page hosting this app does not provide thunderSubscribe")
	}

	sub := newSubscription(channel)
	// These callbacks run on the browser's event loop, so they must not block.
	onMessage := js.FuncOf(func(_ js.Value, args []js.Value) interface{} {
		if len(args) > 0 {
			sub.deliverMessage([]byte(args[0].String()))
		}
		return nil
	})
	onError := js.FuncOf(func(_ js.Value, args []js.Value) interface{} {
		sub.report(errors.New(jsErrorString(args)))
		return nil
	})
	release := func() {
		onMessage.Release()
		onError.Release()
	}

	handleCh := make(chan js.Value, 1)
	errCh := make(chan error, 1)
	var then, catch js.Func
	then = js.FuncOf(func(_ js.Value, args []js.Value) interface{} {
		handle := js.Undefined()
		if len(args) > 0 {
			handle = args[0]
		}
		handleCh <- handle
		return nil
	})
	catch = js.FuncOf(func(_ js.Value, args []js.Value) interface{} {
		errCh <- errors.New(jsErrorString(args))
		return nil
	})
	defer then.Release()
	defer catch.Release()
	subscribe.Invoke(channel, float64(replayID), onMessage, onError).Call("then", then, catch)

	select {
	case handle := <-handleCh:
		sub.stop = func() {
			if unsubscribe := js.Global().Get("thunderUnsubscribe"); unsubscribe.Type() == js.TypeFunction {
				unsubscribe.Invoke(handle)
			}
			release()
		}
		return sub, nil
	case err := <-errCh:
		release()
		return nil, err
	}
}

// jsErrorString describes the value a JavaScript promise or callback failed
// with: the string itself, an Error's message, or the value as JSON.
func jsErrorString(args []js.Value) string {
	if len(args) == 0 {
		return "unknown error"
	}
	value := args[0]
	switch value.Type() {
	case js.TypeString:
		return value.String()
	case js.TypeObject:
		if message := value.Get("message"); message.Type() == js.TypeString && message.String() != "" {
			return message.String()
		}
		if encoded := js.Global().Get("JSON").Call("stringify", value); encoded.Type() == js.TypeString {
			return encoded.String()
		}
	}
	return value.String()
}
