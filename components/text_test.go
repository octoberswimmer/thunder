package components

import (
	"testing"
)

// TestStaticField verifies that StaticField returns non-nil for valid parameters.
func TestStaticField(t *testing.T) {
	comp := StaticField("Test Label", "Test Value")
	if comp == nil {
		t.Error("StaticField returned nil for valid parameters")
	}
}

// TestStaticFieldEmpty verifies that StaticField returns non-nil for empty parameters.
func TestStaticFieldEmpty(t *testing.T) {
	comp := StaticField("", "")
	if comp == nil {
		t.Error("StaticField returned nil for empty parameters")
	}
}

func TestColoredTextWithDefaultColorHasNoEmptyClass(t *testing.T) {
	assertClasses(t, queryElement(t, ColoredText("note", TextColorDefault), "span"), "slds-text-body_regular")
}

func TestColoredTextAppliesColorAndSize(t *testing.T) {
	assertClasses(t, queryElement(t, ColoredText("note", TextColorWeak, TextSmall), "span"), "slds-text-body_small", "slds-text-color_weak")
}

func TestColoredParagraphRendersParagraph(t *testing.T) {
	el := queryElement(t, ColoredParagraph("failed", TextColorError), "p")
	assertClasses(t, el, "slds-text-body_regular", "slds-text-color_error")
}
