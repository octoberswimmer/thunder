// Package components provides SLDS-styled Go components for building Salesforce Lightning applications.
//
// These components wrap the Masc virtual DOM framework to provide type-safe, functional
// UI components following Salesforce Lightning Design System patterns. All components
// are designed for use in WebAssembly Lightning Web Components via the Thunder framework.
//
// The package includes:
//   - Form components (TextInput, Textarea, Select, Checkbox, etc.)
//   - Layout components (Grid, Card, Page, Modal, Container, Spacer)
//   - Data components (DataTable, Lookup)
//   - UI components (Button, Badge, Icon, Toast, Spinner, etc.)
//   - Text components (Text, Paragraph, Heading)
//   - Validation support for real-time form validation
//
// All components abstract away direct SLDS CSS classes and provide semantic,
// type-safe APIs for consistent styling and behavior.
package components

import (
	"github.com/octoberswimmer/masc"
	"github.com/octoberswimmer/masc/elem"
	"github.com/octoberswimmer/masc/event"
)

// Badge renders an SLDS badge with the given label.
func Badge(label string) masc.ComponentOrHTML {
	return elem.Span(
		masc.Markup(masc.Class("slds-badge")),
		masc.Text(label),
	)
}

// Pill renders an SLDS pill container with the given label.
// If onRemove is non-nil, a remove button is rendered to the right.
func Pill(label string, onRemove func(*masc.Event)) masc.ComponentOrHTML {
	var args []masc.MarkupOrChild
	args = append(args, masc.Markup(masc.Class("slds-pill")))
	args = append(args, elem.Span(
		masc.Markup(masc.Class("slds-pill__label")),
		masc.Text(label),
	))
	if onRemove != nil {
		// Inline SVG for close icon plus assistive text (embedded path to avoid external sprite)
		svgHTML := `<svg class="slds-button__icon slds-button__icon-small" aria-hidden="true" viewBox="0 0 24 24" fill="currentColor">` +
			`<path d="M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z"/>` +
			`</svg><span class="slds-assistive-text">Remove</span>`
		args = append(args,
			elem.Button(
				masc.Markup(
					masc.Class("slds-button", "slds-button_icon", "slds-button_icon-small", "slds-pill__remove"),
					event.Click(onRemove),
					masc.Property("title", "Remove"),
				),
				masc.Markup(masc.UnsafeHTML(svgHTML)),
			),
		)
	}
	return elem.Span(args...)
}

// BadgeVariant selects the colour of a badge.
type BadgeVariant string

const (
	// BadgeDefault is the standard grey badge.
	BadgeDefault BadgeVariant = ""
	// BadgeSuccess is a green badge.
	BadgeSuccess BadgeVariant = "slds-theme_success"
	// BadgeWarning is a yellow badge.
	BadgeWarning BadgeVariant = "slds-theme_warning"
	// BadgeError is a red badge.
	BadgeError BadgeVariant = "slds-theme_error"
	// BadgeInverse is a dark badge.
	BadgeInverse BadgeVariant = "slds-badge_inverse"
)

// BadgeWithVariant renders an SLDS badge in the colour given by variant.
func BadgeWithVariant(label string, variant BadgeVariant) masc.ComponentOrHTML {
	classes := []string{"slds-badge"}
	if variant != BadgeDefault {
		classes = append(classes, string(variant))
	}
	return elem.Span(
		masc.Markup(masc.Class(classes...)),
		masc.Text(label),
	)
}
