package shifts

import (
	"errors"
	"testing"
)

func TestAnOverlapNamesWhatItMeetsAsParams(t *testing.T) {
	with := map[string]string{"point": "P1", "date": "2026-12-14", "from": "08:00", "to": "12:00"}
	o := &Overlap{err: ErrOverlap, With: with, What: "P1 on 2026-12-14, 08:00–12:00"}
	if !errors.Is(o, ErrOverlap) || o.Error() != ErrOverlap.Error()+": P1 on 2026-12-14, 08:00–12:00" {
		t.Errorf("overlap %v", o)
	}
	if p := o.Params(); len(p) != 1 || p["shift"].(map[string]string)["point"] != "P1" {
		t.Errorf("params %v, want the other shift", p)
	}
	salary := map[string]string{"role": "Barista", "date": "2026-12-14", "from": "09:00", "to": "17:00"}
	o = &Overlap{err: ErrSalaryHours, With: salary}
	if p := o.Params(); len(p) != 1 || p["salary_hours"].(map[string]string)["role"] != "Barista" {
		t.Errorf("params %v, want the salary hours", p)
	}
}
