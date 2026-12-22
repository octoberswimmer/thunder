//go:build !js
// +build !js

package api

import "errors"

// Subscribe is a stub implementation for non-WASM builds. It returns an
// error, because events are delivered through the page hosting the app.
func Subscribe(channel string, replayID int64) (*Subscription, error) {
	return nil, errors.New("api.Subscribe is not supported outside the WASM environment")
}
