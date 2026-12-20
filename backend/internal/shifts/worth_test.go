package shifts

import (
	"testing"
	"time"
)

// With shifts_every_pay an assignment is worth hours times the hourly rate, the rate per shift
// unless missed, and nothing for a salary or no pay.
// See docs/operations/staff/shifts.md#labour-cost-of-a-point.
func TestWorthByEveryFormOfPay(t *testing.T) {
	for _, c := range []struct {
		name   string
		worked time.Duration
		missed bool
		pay    RolePay
		amount string // empty for none
		form   string
	}{
		{"hourly", 90 * time.Minute, false, RolePay{HourlyRate: "10.00"}, "15.00", PayHourlyRate},
		{"hourly missed", 0, true, RolePay{HourlyRate: "10.00"}, "0.00", PayHourlyRate},
		{"per shift", 4 * time.Hour, false, RolePay{ShiftRate: "50.00"}, "50.00", PayShiftRate},
		{"per shift missed", 0, true, RolePay{ShiftRate: "50.00"}, "0.00", PayShiftRate},
		{"salary", 8 * time.Hour, false, RolePay{Salary: "3000.00"}, "", PaySalary},
		{"no pay", 8 * time.Hour, false, RolePay{}, "", PayNone},
	} {
		t.Run(c.name, func(t *testing.T) {
			amount, form, err := Worth(c.worked, c.missed, c.pay)
			if err != nil {
				t.Fatalf("Worth: %v", err)
			}
			if form != c.form {
				t.Errorf("form = %q, want %q", form, c.form)
			}
			switch {
			case c.amount == "" && amount != nil:
				t.Errorf("amount = %s, want none", amount)
			case c.amount != "" && (amount == nil || amount.StringFixed(2) != c.amount):
				t.Errorf("amount = %v, want %s", amount, c.amount)
			}
		})
	}
}
