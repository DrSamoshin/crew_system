package server

import "testing"

func TestACSVCellIsNeverAFormula(t *testing.T) {
	for in, want := range map[string]string{"Anna": "Anna", "=SUM(A1)": "'=SUM(A1)", "+1": "'+1", "-2": "'-2",
		"@x": "'@x", "\tx": "'\tx", "\rx": "'\rx", "": ""} {
		if got := csvCell(in); got != want {
			t.Errorf("csvCell(%q) = %q, want %q", in, got, want)
		}
	}
}
