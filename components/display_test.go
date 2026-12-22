package components

import (
	"sort"
	"strings"
	"testing"

	"github.com/gost-dom/browser/html"
	"github.com/octoberswimmer/masc"
)

// queryElement renders comp and returns the first element matching selector.
func queryElement(t *testing.T, comp masc.ComponentOrHTML, selector string) html.HTMLElement {
	t.Helper()
	win := renderComponent(t, comp)
	node, err := win.Document().QuerySelector(selector)
	if err != nil {
		t.Fatal(err)
	}
	if node == nil {
		t.Fatalf("no element matches %q", selector)
	}
	return node.(html.HTMLElement)
}

// classesOf returns the element's class names, sorted, failing the test if
// the class attribute holds an empty name. Browsers reject an empty name
// passed to classList.add, which panics the WASM app.
func classesOf(t *testing.T, el html.HTMLElement) []string {
	t.Helper()
	attr, _ := el.GetAttribute("class")
	if attr != strings.Join(strings.Fields(attr), " ") {
		t.Fatalf("class attribute %q contains an empty class name", attr)
	}
	classes := strings.Fields(attr)
	sort.Strings(classes)
	return classes
}

func assertClasses(t *testing.T, el html.HTMLElement, want ...string) {
	t.Helper()
	got := classesOf(t, el)
	sort.Strings(want)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("classes: got %v, want %v", got, want)
	}
}

func TestBoxWrapsChildren(t *testing.T) {
	el := queryElement(t, Box(masc.Text("inside")), ".slds-box")
	if got := el.TextContent(); got != "inside" {
		t.Errorf("text: got %q, want %q", got, "inside")
	}
}

func TestToolbarSpacesItemsAfterTheFirst(t *testing.T) {
	comp := Toolbar(
		Button("Reload", VariantNeutral, func(*masc.Event) {}),
		nil,
		Text("Loaded at noon", TextSmall),
	)
	row := queryElement(t, comp, ".slds-grid")
	assertClasses(t, row, "slds-grid", "slds-grid_vertical-align-center", "slds-m-bottom_medium")
	win := renderComponent(t, comp)
	items, err := win.Document().QuerySelectorAll(".slds-grid > div")
	if err != nil {
		t.Fatal(err)
	}
	if items.Length() != 2 {
		t.Fatalf("items: got %d, want 2 (nil items are skipped)", items.Length())
	}
	first := items.Item(0).(html.HTMLElement)
	if attr, ok := first.GetAttribute("class"); ok && attr != "" {
		t.Errorf("first item should have no margin, got class %q", attr)
	}
	assertClasses(t, items.Item(1).(html.HTMLElement), "slds-m-left_small")
}

func TestStatTileWithDefaultColorHasNoEmptyClass(t *testing.T) {
	el := queryElement(t, StatTile("0", "Failed", TextColorDefault), ".slds-text-heading_large")
	assertClasses(t, el, "slds-text-heading_large")
	if got := el.TextContent(); got != "0" {
		t.Errorf("value: got %q, want %q", got, "0")
	}
}

func TestStatTileAppliesColorToValue(t *testing.T) {
	el := queryElement(t, StatTile("3", "Failed", TextColorError), ".slds-text-heading_large")
	assertClasses(t, el, "slds-text-heading_large", "slds-text-color_error")
}

func TestDescriptionListPairsLabelsWithValues(t *testing.T) {
	comp := DescriptionList(
		DescriptionItem{Label: "Status", Value: Badge("Active")},
		DescriptionItem{Label: "Project", Value: masc.Text("123")},
	)
	win := renderComponent(t, comp)
	terms, err := win.Document().QuerySelectorAll("dl.slds-dl_horizontal > dt")
	if err != nil {
		t.Fatal(err)
	}
	details, err := win.Document().QuerySelectorAll("dl.slds-dl_horizontal > dd")
	if err != nil {
		t.Fatal(err)
	}
	if terms.Length() != 2 || details.Length() != 2 {
		t.Fatalf("got %d labels and %d values, want 2 and 2", terms.Length(), details.Length())
	}
	if got := terms.Item(1).TextContent(); got != "Project" {
		t.Errorf("second label: got %q", got)
	}
	if got := details.Item(1).TextContent(); got != "123" {
		t.Errorf("second value: got %q", got)
	}
}

func TestPreformattedTextKeepsLineBreaks(t *testing.T) {
	el := queryElement(t, PreformattedText("line one\nline two"), "pre")
	if got := el.TextContent(); got != "line one\nline two" {
		t.Errorf("text: got %q", got)
	}
}
