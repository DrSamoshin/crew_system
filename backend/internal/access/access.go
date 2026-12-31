package access

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// ErrNotFound is the answer to a resource outside the subject's access: 404, not 403.
var ErrNotFound = errors.New("access: not found")

// Resource is what a right is checked on: the platform, an organisation, or a point of one.
type Resource interface{ resource() }

// PlatformResource is the platform itself.
type PlatformResource struct{}

// OrgResource is one organisation.
type OrgResource struct{ ID pgtype.UUID }

// PointResource is one point and the organisation it belongs to, as stored with the point.
type PointResource struct{ ID, OrgID pgtype.UUID }

func (PlatformResource) resource() {}
func (OrgResource) resource()      {}
func (PointResource) resource()    {}

// Subject is a signed-in user's rights for one request: their platform roles, plus the valid
// roles of their employee in the organisation of the path, each bound to the organisation or to
// its listed points.
type Subject struct {
	UserID pgtype.UUID
	// OrgID is the organisation of the path; not valid for a platform request.
	OrgID pgtype.UUID
	// EmployeeID is the user's employee in that organisation; not valid when they are none.
	EmployeeID pgtype.UUID

	platform rightSet
	org      rightSet
	points   map[pgtype.UUID]rightSet
}

// Load reads a user's roles once per request. orgID is the organisation of the path, or an
// invalid UUID for a request outside any organisation; day is the day of the request as the
// caller resolves it, the day roles must be valid on. An organisation that does not exist is not
// found. A deactivated organisation disappears for its employees, Mine included: it is not found
// unless the user holds a platform role, who then enters it as the platform, not as an employee.
func Load(ctx context.Context, conn db.DBTX, userID, orgID pgtype.UUID, day time.Time) (*Subject, error) {
	q := db.New(conn)
	s := &Subject{UserID: userID, OrgID: orgID, platform: rightSet{}, org: rightSet{},
		points: map[pgtype.UUID]rightSet{}}

	rights, err := q.PlatformRightsOfUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("access: platform rights: %w", err)
	}
	for _, r := range rights {
		s.platform[Right(r)] = true
	}
	if !orgID.Valid {
		return s, nil
	}

	active, err := q.OrganisationActive(ctx, orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("access: organisation: %w", err)
	}
	if !active {
		if len(s.platform) == 0 {
			return nil, ErrNotFound
		}
		return s, nil
	}
	employeeID, err := q.EmployeeOfUser(ctx, db.EmployeeOfUserParams{OrgID: orgID, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("access: employee: %w", err)
	}
	s.EmployeeID = employeeID

	rows, err := q.ValidEmployeeRights(ctx, db.ValidEmployeeRightsParams{
		EmployeeID: employeeID,
		OrgID:      orgID,
		Day:        pgtype.Date{Time: day, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("access: employee rights: %w", err)
	}
	for _, row := range rows {
		r := Right(row.Right)
		switch row.Level {
		case "org":
			// An organisation role reaches the organisation and every point of it.
			s.org[r] = true
		case "point":
			if !row.PointID.Valid {
				continue
			}
			if s.points[row.PointID] == nil {
				s.points[row.PointID] = rightSet{}
			}
			s.points[row.PointID][r] = true
		}
	}
	return s, nil
}

// OrgOnly is the subject with its platform roles left out: only the user's roles in the
// organisation count. Claude reads an organisation so: a platform role's rights never reach it.
// See docs/operations/access/claude.md#who-may-connect.
func (s *Subject) OrgOnly() *Subject {
	c := *s
	c.platform = rightSet{}
	return &c
}

// Grant says where a right came from. ViaPlatformRole is true when only a platform role grants
// it: the action crosses the tenant boundary and is recorded so.
type Grant struct {
	ViaPlatformRole bool
}

// Can answers whether the subject holds right on target, walking from the target up: a point,
// its organisation, the platform. Point rights are checked on points, organisation rights on the
// organisation of the path, platform rights on the platform. A resource outside the subject's access, or a point that does
// not belong to the organisation of the path, is not found.
func (s *Subject) Can(right Right, target Resource) (Grant, error) {
	if _, ok := LevelOf(right); !ok {
		return Grant{}, fmt.Errorf("access: %q is not a right of the catalogue", right)
	}
	switch t := target.(type) {
	case PointResource:
		if !s.OrgID.Valid || t.OrgID != s.OrgID {
			return Grant{}, ErrNotFound
		}
		if s.points[t.ID].has(right) || s.org.has(right) {
			return Grant{}, nil
		}
	case OrgResource:
		if !s.OrgID.Valid || t.ID != s.OrgID {
			return Grant{}, ErrNotFound
		}
		if s.org.has(right) {
			return Grant{}, nil
		}
	case PlatformResource:
	default:
		return Grant{}, ErrNotFound
	}
	if s.platform.has(right) {
		return Grant{ViaPlatformRole: true}, nil
	}
	return Grant{}, ErrNotFound
}

// Actor is who acted, for the audit record of an operation the grant allowed.
func (s *Subject) Actor(g Grant) audit.Actor {
	return audit.Actor{Kind: audit.ActorUser, EmployeeID: s.EmployeeID, ViaPlatformRole: g.ViaPlatformRole}
}

// PointsWith says where the subject holds a point right: at every point of the organisation of
// the path — through an organisation role, which reaches every point, or a platform role — or only
// at the points listed, those of their point roles holding it. The grant says whether only a
// platform role gives it.
func (s *Subject) PointsWith(right Right) (all bool, points []pgtype.UUID, g Grant) {
	if !s.OrgID.Valid {
		return false, nil, Grant{}
	}
	if s.org.has(right) {
		return true, nil, Grant{}
	}
	for p, rights := range s.points {
		if rights.has(right) {
			points = append(points, p)
		}
	}
	if len(points) == 0 && s.platform.has(right) {
		return true, nil, Grant{ViaPlatformRole: true}
	}
	return false, points, Grant{}
}

// Calculation is a subject holding only the given organisation rights in the organisation, and no
// user, employee, point or platform role. It reads the sources of a figure the system calculates and
// shows to a reader who may not read those sources: the hour of a point in a production price is
// taken from what the point cost after distribution, which a reader with prices.view sees without
// costs.view or payroll.view. Nothing is written with it. See
// docs/operations/catalog/pricing.md#the-production-price-goes-by-the-time-of-making.
func Calculation(orgID pgtype.UUID, rights ...Right) *Subject {
	s := &Subject{OrgID: orgID, platform: rightSet{}, org: rightSet{}, points: map[pgtype.UUID]rightSet{}}
	for _, r := range rights {
		s.org[r] = true
	}
	return s
}
