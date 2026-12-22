package components

import (
	"github.com/octoberswimmer/masc"
	"github.com/octoberswimmer/masc/elem"
)

// Box renders an SLDS box: content inside a rounded border with padding.
func Box(children ...masc.MarkupOrChild) masc.ComponentOrHTML {
	args := []masc.MarkupOrChild{masc.Markup(masc.Class("slds-box"))}
	args = append(args, children...)
	return elem.Div(args...)
}

// Toolbar lays out items in one row, centered vertically, with small space
// between items and medium space below the row. Use it for buttons followed
// by status text such as the time data was loaded. Nil items are skipped.
func Toolbar(items ...masc.ComponentOrHTML) masc.ComponentOrHTML {
	args := []masc.MarkupOrChild{
		masc.Markup(masc.Class("slds-grid", "slds-grid_vertical-align-center", "slds-m-bottom_medium")),
	}
	first := true
	for _, item := range items {
		if item == nil {
			continue
		}
		if first {
			args = append(args, elem.Div(item))
			first = false
			continue
		}
		args = append(args, elem.Div(masc.Markup(masc.Class("slds-m-left_small")), item))
	}
	return elem.Div(args...)
}

// StatTile renders a number or short value in large text above a label,
// centered in a box. color sets the colour of the value.
func StatTile(value, label string, color TextColor) masc.ComponentOrHTML {
	valueClasses := []string{"slds-text-heading_large"}
	if color != TextColorDefault {
		valueClasses = append(valueClasses, string(color))
	}
	return elem.Div(
		masc.Markup(masc.Class("slds-box", "slds-text-align_center")),
		elem.Div(masc.Markup(masc.Class(valueClasses...)), masc.Text(value)),
		elem.Div(masc.Markup(masc.Class("slds-text-color_weak")), masc.Text(label)),
	)
}

// DescriptionItem is one label and value in a DescriptionList.
type DescriptionItem struct {
	Label string
	Value masc.ComponentOrHTML
}

// DescriptionList renders labels beside their values, one pair per line,
// using the SLDS horizontal description list. Labels take 30% of the width.
func DescriptionList(items ...DescriptionItem) masc.ComponentOrHTML {
	var args []masc.MarkupOrChild
	args = append(args, masc.Markup(masc.Class("slds-dl_horizontal")))
	for _, item := range items {
		args = append(args,
			elem.DefinitionTerm(
				masc.Markup(masc.Class("slds-dl_horizontal__label", "slds-text-color_weak")),
				masc.Text(item.Label),
			),
			elem.Description(
				masc.Markup(masc.Class("slds-dl_horizontal__detail")),
				item.Value,
			),
		)
	}
	return elem.DescriptionList(args...)
}

// PreformattedText renders text with its line breaks and spacing kept, in
// small type on a shaded background. Long lines wrap. Use it for error
// messages and response bodies.
func PreformattedText(text string) masc.ComponentOrHTML {
	return elem.Preformatted(
		masc.Markup(
			masc.Class("slds-text-body_small", "slds-box", "slds-box_x-small", "slds-theme_shade"),
			masc.Style("white-space", "pre-wrap"),
			masc.Style("word-break", "break-word"),
		),
		masc.Text(text),
	)
}
