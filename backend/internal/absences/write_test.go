package absences

import (
	"errors"
	"testing"
	"time"
)

func d(m time.Month, dd int) time.Time { return time.Date(2026, m, dd, 0, 0, 0, 0, time.UTC) }

func TestEveryDayOfAnAbsenceIsCoveredByAValidRole(t *testing.T) {
	periods := []period{
		{from: d(1, 1), to: d(3, 31)},
		{from: d(3, 15), to: d(4, 10)},
		{from: d(5, 1)},
	}
	cases := []struct {
		name        string
		first, last time.Time
		want        bool
	}{
		{"inside one role", d(2, 1), d(2, 5), true},
		{"across two overlapping roles", d(3, 30), d(4, 5), true},
		{"a gap between roles", d(4, 9), d(5, 2), false},
		{"into a role that runs on", d(5, 1), d(12, 31), true},
		{"before the first role", d(1, 1).AddDate(0, 0, -1), d(1, 2), false},
		{"the last day of a role", d(4, 10), d(4, 10), true},
		{"the day after a role ends", d(4, 11), d(4, 11), false},
	}
	for _, c := range cases {
		if got := coveredBy(periods, c.first, c.last); got != c.want {
			t.Errorf("%s: covered = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestADraftHasAKindAndOrderedDays(t *testing.T) {
	for _, c := range []struct {
		d    Draft
		want error
	}{
		{Draft{Kind: PaidVacation, StartsOn: d(7, 6), EndsOn: d(7, 6)}, nil},
		{Draft{Kind: "holiday", StartsOn: d(7, 6), EndsOn: d(7, 6)}, ErrKind},
		{Draft{Kind: SickLeave, StartsOn: d(7, 6), EndsOn: d(7, 5)}, ErrDates},
		{Draft{Kind: SickLeave, StartsOn: d(7, 6)}, ErrDates},
	} {
		if err := c.d.check(); !errors.Is(err, c.want) {
			t.Errorf("check(%+v) = %v, want %v", c.d, err, c.want)
		}
	}
}
