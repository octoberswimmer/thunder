package components

import (
	"testing"

	"github.com/octoberswimmer/masc"
)

func TestExternalLinkOpensInNewTab(t *testing.T) {
	el := queryElement(t, ExternalLink("Record", "/001000000000001"), "a")
	for attr, want := range map[string]string{
		"href":   "/001000000000001",
		"target": "_blank",
		"rel":    "noopener",
	} {
		if got, _ := el.GetAttribute(attr); got != want {
			t.Errorf("%s: got %q, want %q", attr, got, want)
		}
	}
	if got := el.TextContent(); got != "Record" {
		t.Errorf("text: got %q", got)
	}
}

func TestLinkButtonIsABaseButton(t *testing.T) {
	el := queryElement(t, LinkButton("Show details", func(*masc.Event) {}), "button")
	assertClasses(t, el, "slds-button")
}
