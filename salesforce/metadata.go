package salesforce

import (
	"embed"
)

// SalesforceMetadataFS embeds Apex class definitions and static resource metadata
//
//go:embed classes/*.cls classes/*.cls-meta.xml
//go:embed lwc/go/*
//go:embed lwc/thunder/*
//go:embed objects/*
var SalesforceMetadataFS embed.FS

// VisualforceEventsJS is the Streaming API (CometD) client that Visualforce
// pages load to provide api.Subscribe. `thunder deploy` packs it into the
// app's static resource as thunder_events.js.
//
//go:embed visualforce/thunder_events.js
var VisualforceEventsJS []byte
