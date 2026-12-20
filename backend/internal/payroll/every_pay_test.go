package payroll

import (
	"math/big"
	"testing"
	"time"
)

// Payroll with the shifts_every_pay feature (#510): salaries by calendar days with no schedule,
// shifts at a rate per shift, and no line for a shift under a salary or no pay.

func nov(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC) }

// The example of pay.md: a 30-day month, November 2026.
func exampleEveryPay() ([]Row, []Shift, []Absence) {
	since := nov(1).AddDate(-1, 0, 0)
	rows := []Row{
		{ID: "manager", RoleID: "manager", StartsOn: since, Salary: pay("1500"), Points: []string{"A", "B"},
			EveryPay: true},
		{ID: "barista", RoleID: "barista", StartsOn: since, HourlyRate: pay("8.00"), Points: []string{"A", "B"},
			EveryPay: true},
		{ID: "runner", RoleID: "runner", StartsOn: since, ShiftRate: pay("20.00"), Points: []string{"B"},
			EveryPay: true},
	}
	var shifts []Shift
	// Manager shifts: 12 at A and 6 at B, and one more at B missed — a salary takes nothing from that.
	for d := 1; d <= 12; d++ {
		shifts = append(shifts, Shift{Date: nov(d + 12), PointID: "A", RoleID: "manager", Seconds: hours(8)})
	}
	for d := 1; d <= 6; d++ {
		shifts = append(shifts, Shift{Date: nov(d + 24), PointID: "B", RoleID: "manager", Seconds: hours(8)})
	}
	shifts = append(shifts, Shift{Date: nov(12), PointID: "B", RoleID: "manager", Missed: true})
	shifts = append(shifts,
		Shift{Date: nov(13), PointID: "A", RoleID: "barista", Seconds: hours(6)},
		Shift{Date: nov(14), PointID: "A", RoleID: "barista", Seconds: hours(4)},
		Shift{Date: nov(25), PointID: "B", RoleID: "barista", Seconds: hours(6)},
		Shift{Date: nov(26), PointID: "B", RoleID: "runner", Seconds: hours(5)},
		Shift{Date: nov(27), PointID: "B", RoleID: "runner", Seconds: hours(2)},
		Shift{Date: nov(28), PointID: "B", RoleID: "runner", Missed: true},
	)
	// Six days of sick leave, 120.
	absences := []Absence{{ID: "sick", StartsOn: nov(1), EndsOn: nov(6), Amount: pay("120")}}
	return rows, shifts, absences
}

func TestTheExampleOfPayMDWithShiftsEveryPay(t *testing.T) {
	rows, shifts, absences := exampleEveryPay()
	m := Calculate(2026, time.November, rows, shifts, absences)
	if len(m.Salaries) != 1 || m.Salaries[0].Days != 24 || m.Salaries[0].Of != 30 ||
		!m.Salaries[0].Amount.Equal(money("1200")) {
		t.Errorf("salaries = %+v, want the manager's 1500 × 24/30 = 1200", m.Salaries)
	}
	// A: barista 10 h × 8.00; B: barista 6 h × 8.00 and runner 2 shifts × 20.00. The manager's
	// shifts add no line.
	if len(m.Shifts) != 2 || m.Shifts[0].PointID != "A" || !m.Shifts[0].Amount.Equal(money("80")) ||
		m.Shifts[0].Shifts != 0 || m.Shifts[1].PointID != "B" || !m.Shifts[1].Amount.Equal(money("88")) ||
		m.Shifts[1].Shifts != 2 || m.Shifts[1].Seconds != hours(6) {
		t.Errorf("shifts = %+v, want A 80.00 and B 48.00 + 40.00 with 2 shifts", m.Shifts)
	}
	if len(m.Unpaid) != 0 {
		t.Errorf("unpaid = %+v, want none: a salary's shifts are paid by the salary", m.Unpaid)
	}
	// Anna's payroll is 1488.
	if !m.Total.Equal(money("1488")) {
		t.Errorf("Anna's total = %s, want 1488", m.Total)
	}
	// The accountant: 1200 in an organisation role with no shifts; the organisation's is 2688.
	accountant := Calculate(2026, time.November, []Row{{ID: "acc", RoleID: "acc", StartsOn: nov(1).AddDate(-1, 0, 0),
		Salary: pay("1200"), EveryPay: true}}, nil, nil)
	if org := m.Total.Add(accountant.Total); !org.Equal(money("2688")) {
		t.Errorf("the organisation's = %s, want 2688", org)
	}
	// What the month earned, for absences and the vacation amount: salaries and shifts, no absence.
	if got := earned(2026, time.November, rows, shifts, absences); got.Cmp(big.NewRat(1368, 1)) != 0 {
		t.Errorf("earned = %s, want 1368", got.FloatString(2))
	}
}

func TestPartOfAMonthByCalendarDays(t *testing.T) {
	for name, c := range map[string]struct {
		rows     []Row
		absences []Absence
		want     string
	}{
		"hired on the 16th": {[]Row{{ID: "r", RoleID: "m", StartsOn: nov(16), Salary: pay("1500"), EveryPay: true}},
			nil, "750"},
		"raised from the 16th": {[]Row{
			{ID: "r1", RoleID: "m", StartsOn: nov(1).AddDate(0, -2, 0), EndsOn: ptrTime(nov(15)), Salary: pay("1500"),
				EveryPay: true},
			{ID: "r2", RoleID: "m", StartsOn: nov(16), Salary: pay("1800"), EveryPay: true},
		}, nil, "1650"},
		"hired on the 16th, 3 days of sick leave": {
			[]Row{{ID: "r", RoleID: "m", StartsOn: nov(16), Salary: pay("1500"), EveryPay: true}},
			[]Absence{{ID: "s", StartsOn: nov(20), EndsOn: nov(22), Amount: pay("0")}}, "600"},
	} {
		m := Calculate(2026, time.November, c.rows, nil, c.absences)
		sum := money("0")
		for _, l := range m.Salaries {
			sum = sum.Add(l.Amount)
		}
		if !sum.Equal(money(c.want)) {
			t.Errorf("%s: salary %s, want %s (%+v)", name, sum, c.want, m.Salaries)
		}
	}
}

func TestAShiftUnderNoPayAddsNoLineAndOneWithNoRowIsNamed(t *testing.T) {
	rows := []Row{{ID: "r", RoleID: "access", StartsOn: nov(1), EveryPay: true}}
	shifts := []Shift{
		{Date: nov(2), PointID: "A", RoleID: "access", Seconds: hours(8)},
		{Date: nov(3), PointID: "A", RoleID: "gone", Seconds: hours(8)},
	}
	m := Calculate(2026, time.November, rows, shifts, nil)
	if len(m.Shifts) != 0 || !m.Total.IsZero() {
		t.Errorf("shifts = %+v, total %s; want no line", m.Shifts, m.Total)
	}
	if len(m.Unpaid) != 1 || m.Unpaid[0].RoleID != "gone" {
		t.Errorf("unpaid = %+v, want the shift with no row", m.Unpaid)
	}
}

func TestWithoutShiftsEveryPayASalaryFollowsItsSchedule(t *testing.T) {
	// A Monday-only schedule in November 2026: 5 Mondays, hired on the 16th — 3 of them.
	rows := []Row{{ID: "r", RoleID: "m", StartsOn: nov(16), Salary: pay("1500"), Weekdays: []time.Weekday{time.Monday}}}
	m := Calculate(2026, time.November, rows, nil, nil)
	if len(m.Salaries) != 1 || m.Salaries[0].Days != 3 || m.Salaries[0].Of != 5 || !m.Salaries[0].Amount.Equal(money("900")) {
		t.Errorf("salaries = %+v, want 1500 × 3/5 = 900", m.Salaries)
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

func TestShiftsAtARatePerShiftArePartsByPointAndRole(t *testing.T) {
	// Runner by the hour at 20.00 until the 15th, then 20.00 a shift.
	rows := []Row{
		{ID: "r1", RoleID: "runner", StartsOn: nov(1), EndsOn: ptrTime(nov(15)), HourlyRate: pay("20.00"),
			Points: []string{"A", "B"}, EveryPay: true},
		{ID: "r2", RoleID: "runner", StartsOn: nov(16), ShiftRate: pay("20.00"), Points: []string{"A", "B"},
			EveryPay: true},
	}
	shifts := []Shift{
		{Date: nov(10), PointID: "A", RoleID: "runner", Seconds: hours(2)},
		{Date: nov(20), PointID: "A", RoleID: "runner", Seconds: hours(5)},
		{Date: nov(21), PointID: "B", RoleID: "runner", Seconds: hours(5)},
		{Date: nov(22), PointID: "B", RoleID: "runner", Missed: true},
		{Date: nov(23), PointID: "B", RoleID: "runner", Seconds: hours(1)},
	}
	got := shiftsParts(2026, time.November, rows, shifts)
	want := []ShiftsPart{
		{PointID: "A", RoleID: "runner", Rate: money("20"), Seconds: hours(2)},
		{PointID: "A", RoleID: "runner", Rate: money("20"), Shifts: 1, PerShift: true},
		{PointID: "B", RoleID: "runner", Rate: money("20"), Shifts: 2, PerShift: true},
	}
	if len(got) != len(want) {
		t.Fatalf("parts = %+v, want %+v", got, want)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.PointID != w.PointID || g.RoleID != w.RoleID || !g.Rate.Equal(w.Rate) || g.Seconds != w.Seconds ||
			g.Shifts != w.Shifts || g.PerShift != w.PerShift {
			t.Errorf("part %d = %+v, want %+v", i, g, w)
		}
	}
	m := Calculate(2026, time.November, rows, shifts, nil)
	if len(m.Shifts) != 2 || !m.Shifts[0].Amount.Equal(money("60")) || m.Shifts[0].Shifts != 1 ||
		!m.Shifts[1].Amount.Equal(money("40")) || m.Shifts[1].Shifts != 2 {
		t.Errorf("lines = %+v, want A 40.00 + 20.00 and B 2 × 20.00", m.Shifts)
	}
}
