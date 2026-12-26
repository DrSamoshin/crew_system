package costs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// OfferedPoint is a point a cost may be entered for: its name and closing date, nil while it is not
// closed, and nothing else about it.
type OfferedPoint struct {
	ID       pgtype.UUID
	Name     string
	ClosesOn *time.Time
}

// Points answers the points the subject may enter costs for, closed ones included, by name: with
// org.costs.edit, or point.costs.edit in an organisation role, every point of the organisation; with
// point.costs.edit in point roles, the points of those roles. The right to costs brings the names and
// closing dates of the points in its reach, with or without points.view. Whoever holds costs.edit
// nowhere is not found. See docs/operations/economics/costs.md#rights.
func Points(ctx context.Context, conn db.DBTX, s *access.Subject) ([]OfferedPoint, error) {
	all := false
	if _, err := s.Can(access.OrgCostsEdit, access.OrgResource{ID: s.OrgID}); err == nil {
		all = true
	} else if !errors.Is(err, access.ErrNotFound) {
		return nil, err
	}
	reach := map[pgtype.UUID]bool{}
	if !all {
		every, points, _ := s.PointsWith(access.PointCostsEdit)
		if !every && len(points) == 0 {
			return nil, access.ErrNotFound
		}
		all = every
		for _, p := range points {
			reach[p] = true
		}
	}
	rows, err := db.New(conn).CostPoints(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("costs: read the points: %w", err)
	}
	out := []OfferedPoint{}
	for _, r := range rows {
		if all || reach[r.ID] {
			out = append(out, OfferedPoint{ID: r.ID, Name: r.Name, ClosesOn: date(r.ClosesOn)})
		}
	}
	return out, nil
}
