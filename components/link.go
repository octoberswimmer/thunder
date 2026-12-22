package components

import (
	"github.com/octoberswimmer/masc"
	"github.com/octoberswimmer/masc/elem"
	"github.com/octoberswimmer/masc/event"
)

// ExternalLink renders a link that opens href in a new browser tab. Use it
// for links to Salesforce records from an app running in a Visualforce page
// or Lightning tab, where a plain link would load the record inside the app's
// frame.
func ExternalLink(label, href string) masc.ComponentOrHTML {
	return elem.Anchor(
		masc.Markup(
			masc.Property("href", href),
			masc.Property("target", "_blank"),
			masc.Property("rel", "noopener"),
		),
		masc.Text(label),
	)
}

// LinkButton renders an SLDS base button: a button that looks like a link.
// Use it for actions such as showing or hiding details that do not navigate.
func LinkButton(label string, onClick func(*masc.Event)) masc.ComponentOrHTML {
	return elem.Button(
		masc.Markup(
			masc.Class("slds-button"),
			event.Click(onClick),
		),
		masc.Text(label),
	)
}
