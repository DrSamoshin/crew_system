package server

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/report"
)

// The three figures of VAT are answered each in its own field (#1321), and none in a month without it. The screen and
// Claude's month report read the same lines.
func TestTheVATOfTheLines(t *testing.T) {
	l := profitLines(report.Lines{VAT: &report.VATLine{Sales: decimal.RequireFromString("40"),
		Suppliers: decimal.RequireFromString("237.78")}})
	if l.Vat == nil || *l.Vat != "-197.78" || *l.VatOfSales != "40.00" || *l.VatFromSuppliers != "237.78" {
		t.Errorf("lines = %+v", l)
	}
	if l := profitLines(report.Lines{}); l.Vat != nil || l.VatOfSales != nil || l.VatFromSuppliers != nil {
		t.Errorf("without VAT = %+v", l)
	}
}
