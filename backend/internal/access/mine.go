package access

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Organisation is one organisation a user may enter, for choosing an organisation.
type Organisation struct {
	ID     pgtype.UUID
	Name   string
	Active bool
	// Employee is true when the user is an employee there; Roles are their roles valid today.
	Employee bool
	Roles    []string
}

// Organisations is what a user may enter. Platform is true when they see every organisation of
// the platform through a platform role.
type Organisations struct {
	Platform bool
	List     []Organisation
}

// EscapeLike makes a search match its characters literally in ILIKE.
func EscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// MyOrganisations lists the organisations the subject may enter: the active ones where they are
// an employee, each with their roles there; and, for a user whose platform role sees the
// platform's organisations (platform.orgs.view), every organisation of the platform matching the
// search, their own first. See docs/web/sign-in.md#choosing-an-organisation.
func MyOrganisations(ctx context.Context, conn db.DBTX, s *Subject, search string,
	day time.Time) (Organisations, error) {
	q := db.New(conn)
	rows, err := q.MyEmployeeOrganisations(ctx, db.MyEmployeeOrganisationsParams{
		Day: pgtype.Date{Time: day, Valid: true}, UserID: s.UserID,
	})
	if err != nil {
		return Organisations{}, fmt.Errorf("access: my organisations: %w", err)
	}
	search = strings.TrimSpace(search)
	var own []Organisation
	index := map[pgtype.UUID]int{}
	for _, r := range rows {
		if search != "" && !strings.Contains(strings.ToLower(r.Name), strings.ToLower(search)) {
			continue
		}
		i, ok := index[r.ID]
		if !ok {
			i = len(own)
			index[r.ID] = i
			own = append(own, Organisation{ID: r.ID, Name: r.Name, Active: true, Employee: true,
				Roles: []string{}})
		}
		if r.RoleName.Valid {
			own[i].Roles = append(own[i].Roles, r.RoleName.String)
		}
	}

	out := Organisations{List: own}
	if _, err := s.Can(PlatformOrgsView, PlatformResource{}); err != nil {
		return out, nil
	}
	out.Platform = true
	all, err := q.SearchOrganisations(ctx, EscapeLike(search))
	if err != nil {
		return Organisations{}, fmt.Errorf("access: search organisations: %w", err)
	}
	for _, o := range all {
		if _, mine := index[o.ID]; mine {
			continue
		}
		out.List = append(out.List, Organisation{ID: o.ID, Name: o.Name, Active: o.IsActive,
			Roles: []string{}})
	}
	return out, nil
}

// EffectiveRight is one right the subject holds in the organisation of the path.
type EffectiveRight struct {
	Right Right
	// ViaPlatformRole is true when only a platform role grants it.
	ViaPlatformRole bool
}

// Effective is what the subject may do in the organisation of the path, for the client to hide
// what they cannot: the rights that reach the whole organisation, and the rights of point roles
// at each of their points. edit includes view, so a held edit lists its view too. The check at
// the start of every operation still decides.
type Effective struct {
	Org    []EffectiveRight
	Points map[pgtype.UUID][]Right
}

// expand returns the rights of a set with every view an edit includes, sorted.
func expand(s rightSet) []Right {
	var out []Right
	for r := range catalogue {
		if s.has(r) {
			out = append(out, r)
		}
	}
	slices.Sort(out)
	return out
}

// Effective returns the subject's rights in the organisation of the path. Platform rights reach
// it too, marked as coming from a platform role unless an organisation role grants them as well.
func (s *Subject) Effective() Effective {
	out := Effective{Points: map[pgtype.UUID][]Right{}}
	held := rightSet{}
	for _, r := range expand(s.org) {
		held[r] = true
		out.Org = append(out.Org, EffectiveRight{Right: r})
	}
	if s.OrgID.Valid {
		for _, r := range expand(s.platform) {
			if level, _ := LevelOf(r); level == Platform || held[r] {
				continue
			}
			out.Org = append(out.Org, EffectiveRight{Right: r, ViaPlatformRole: true})
		}
	}
	for point, rights := range s.points {
		out.Points[point] = expand(rights)
	}
	return out
}

// HoldsOwner says whether the subject holds the organisation's Owner role on day, for landing an
// owner in Points. A user who entered only through a platform role is no owner.
// See docs/web/sign-in.md#sign-in.
func HoldsOwner(ctx context.Context, conn db.DBTX, s *Subject, day time.Time) (bool, error) {
	if !s.EmployeeID.Valid {
		return false, nil
	}
	owner, err := db.New(conn).HoldsOwnerOn(ctx, db.HoldsOwnerOnParams{EmployeeID: s.EmployeeID,
		Day: pgtype.Date{Time: day, Valid: true}})
	if err != nil {
		return false, fmt.Errorf("access: owner: %w", err)
	}
	return owner, nil
}
