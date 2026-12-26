package costs

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

func TestThePointsACostMayBeEnteredFor(t *testing.T) {
	pool, _, _ := costsFixture(t)
	ctx := context.Background()
	names := func(user string) (string, error) {
		t.Helper()
		list, err := Points(ctx, pool, subject(t, pool, user))
		got := []string{}
		for _, p := range list {
			s := p.Name
			if p.ClosesOn != nil {
				s += "@" + p.ClosesOn.Format("2006-01-02")
			}
			got = append(got, s)
		}
		return strings.Join(got, " "), err
	}
	// The owner holds org.costs.edit; the picker point.costs.edit in an organisation role; neither
	// needs points.view. Closed points come with their closing date; the other organisation's never.
	for _, user := range []string{owner, picker} {
		if got, err := names(user); err != nil || got != "A B C@2026-12-01" {
			t.Errorf("%s: %q %v", user, got, err)
		}
	}
	// point.costs.edit in a point role: the points of that role.
	if got, err := names(barista); err != nil || got != "A" {
		t.Errorf("barista: %q %v", got, err)
	}
	for _, user := range []string{viewer, nobody} {
		if _, err := names(user); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s: %v, want not found", user, err)
		}
	}
}
