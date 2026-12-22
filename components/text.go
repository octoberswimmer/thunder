package components

import (
	"github.com/octoberswimmer/masc"
	"github.com/octoberswimmer/masc/elem"
)

// TextSize defines text size variants
type TextSize string

const (
	TextSmall   TextSize = "slds-text-body_small"
	TextRegular TextSize = "slds-text-body_regular"
	TextLarge   TextSize = "slds-text-body_large"
)

// HeadingSize defines heading size variants
type HeadingSize string

const (
	HeadingSmall  HeadingSize = "slds-text-heading_small"
	HeadingMedium HeadingSize = "slds-text-heading_medium"
	HeadingLarge  HeadingSize = "slds-text-heading_large"
)

// TextColor defines text colour variants.
type TextColor string

const (
	// TextColorDefault leaves the text in the inherited colour.
	TextColorDefault TextColor = ""
	// TextColorWeak is grey, for secondary information.
	TextColorWeak TextColor = "slds-text-color_weak"
	// TextColorError is red.
	TextColorError TextColor = "slds-text-color_error"
	// TextColorSuccess is green.
	TextColorSuccess TextColor = "slds-text-color_success"
)

func textClasses(color TextColor, size []TextSize) []string {
	s := TextRegular
	if len(size) > 0 {
		s = size[0]
	}
	classes := []string{string(s)}
	if color != TextColorDefault {
		classes = append(classes, string(color))
	}
	return classes
}

// Text renders styled text content.
func Text(content string, size ...TextSize) masc.ComponentOrHTML {
	s := TextRegular
	if len(size) > 0 {
		s = size[0]
	}
	return elem.Span(
		masc.Markup(masc.Class(string(s))),
		masc.Text(content),
	)
}

// Paragraph renders a paragraph with optional text size.
func Paragraph(content string, size ...TextSize) masc.ComponentOrHTML {
	s := TextRegular
	if len(size) > 0 {
		s = size[0]
	}
	return elem.Paragraph(
		masc.Markup(masc.Class(string(s))),
		masc.Text(content),
	)
}

// ColoredText renders inline text in the given colour and optional size.
func ColoredText(content string, color TextColor, size ...TextSize) masc.ComponentOrHTML {
	return elem.Span(
		masc.Markup(masc.Class(textClasses(color, size)...)),
		masc.Text(content),
	)
}

// ColoredParagraph renders a paragraph in the given colour and optional size.
func ColoredParagraph(content string, color TextColor, size ...TextSize) masc.ComponentOrHTML {
	return elem.Paragraph(
		masc.Markup(masc.Class(textClasses(color, size)...)),
		masc.Text(content),
	)
}

// Heading renders a heading with specified size.
func Heading(content string, size HeadingSize) masc.ComponentOrHTML {
	switch size {
	case HeadingLarge:
		return elem.Heading1(
			masc.Markup(masc.Class(string(size))),
			masc.Text(content),
		)
	case HeadingMedium:
		return elem.Heading2(
			masc.Markup(masc.Class(string(size))),
			masc.Text(content),
		)
	default: // HeadingSmall
		return elem.Heading3(
			masc.Markup(masc.Class(string(size))),
			masc.Text(content),
		)
	}
}

// ErrorMessage creates a consistent error message display.
func ErrorMessage(message string) masc.ComponentOrHTML {
	return elem.Div(
		masc.Markup(masc.Class("slds-text-color_error", "slds-text-heading_medium")),
		masc.Text(message),
	)
}

// StaticField creates a read-only field that displays like a disabled input
func StaticField(label, value string) masc.ComponentOrHTML {
	return elem.Div(
		masc.Markup(masc.Class("slds-form-element")),
		elem.Label(
			masc.Markup(masc.Class("slds-form-element__label")),
			masc.Text(label),
		),
		elem.Div(
			masc.Markup(masc.Class("slds-form-element__control")),
			elem.Div(
				masc.Markup(
					masc.Class("slds-input"),
					masc.Class("slds-is-disabled"),
					masc.Style("background-color", "#f3f2f2"),
					masc.Style("color", "#3e3e3c"),
					masc.Style("border", "1px solid #d8dde6"),
				),
				masc.Text(value),
			),
		),
	)
}
