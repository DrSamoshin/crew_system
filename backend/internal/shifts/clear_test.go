package shifts

import (
	"testing"
	"time"
)

func TestClearingMarksAStartedAssignmentMissedAndDeletesALaterOne(t *testing.T) {
	start := time.Date(2026, 6, 20, 8, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name string
		now  time.Time
		want Cleared
	}{
		{"before its start", start.Add(-time.Minute), ClearedDeleted},
		{"at its start", start, ClearedMissed},
		{"in progress", start.Add(2 * time.Hour), ClearedMissed},
		{"a day later", start.AddDate(0, 0, 1), ClearedMissed},
	} {
		if got := ClearFor(start, c.now); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
