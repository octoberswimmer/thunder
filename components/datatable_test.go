package components

import (
	"testing"

	"github.com/octoberswimmer/masc"
)

// TestDataTableEmptyHeaders verifies that DataTable returns nil when no headers are provided.
func TestDataTableEmptyHeaders(t *testing.T) {
	if comp := DataTable([]string{}, []map[string]string{}); comp != nil {
		t.Errorf("DataTable expected nil for empty headers, got %v", comp)
	}
}

// TestDataTableBasic verifies that DataTable returns a component for valid headers and rows.
func TestDataTableBasic(t *testing.T) {
	headers := []string{"Col"}
	rows := []map[string]string{{"Col": "Value"}}
	if comp := DataTable(headers, rows); comp == nil {
		t.Error("DataTable returned nil for valid headers and rows")
	}
}

func TestTableWithComponentsTruncatesCellsByDefault(t *testing.T) {
	comp := TableWithComponents([]string{"Name", "Error"}, []ComponentTableRow{{
		Cells: []ComponentTableCell{{Content: masc.Text("a")}, {Content: masc.Text("long error")}},
	}})
	assertClasses(t, queryElement(t, comp, "tbody td > div"), "slds-truncate")
}

func TestTableWithComponentsWrapsCellsThatAskForIt(t *testing.T) {
	comp := TableWithComponents([]string{"Name", "Error"}, []ComponentTableRow{{
		Cells: []ComponentTableCell{{Content: masc.Text("a")}, {Content: masc.Text("long error"), Wrap: true}},
	}})
	assertClasses(t, queryElement(t, comp, "tbody td"), "slds-cell-wrap")
	assertClasses(t, queryElement(t, comp, "tbody td > div"), "slds-hyphenate")
}
