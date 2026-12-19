package server

import (
	"bytes"
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// WithMe turns on GET /v1/me (the me feature); without it the endpoint answers 404. It needs the
// organisation endpoints (WithOrgs), which authenticate the request.
func (s *Server) WithMe() *Server {
	s.me = true
	return s
}

// WithMeEmail turns on the user's email in GET /v1/me (the me_email feature); without it the
// answer is the id and the display name only.
func (s *Server) WithMeEmail() *Server {
	s.meEmail = true
	return s
}

// GetMe answers who is signed in: the user's id and display name, and with the me_email feature
// their email (absent when the provider gave none), nothing about any organisation. The email is
// only answered, never used to find a user. See docs/operations/access/users.md#users.
func (s *Server) GetMe(w http.ResponseWriter, r *http.Request) {
	if !s.me {
		notFound(w, r)
		return
	}
	subject := s.subject(w, r, pgtype.UUID{})
	if subject == nil {
		return
	}
	user, err := db.New(s.orgs.Pool).UserNameAndEmail(r.Context(), subject.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		apierror.Write(w, r, http.StatusUnauthorized, api.ErrorCodeSignInAgain, "sign in again")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	me := api.Me{Id: subject.UserID.Bytes, DisplayName: user.DisplayName}
	if s.meEmail && user.Email.Valid && user.Email.String != "" {
		me.Email = &user.Email.String
	}
	writeJSON(w, http.StatusOK, me)
}

// WithCurrency turns on the currency feature: the user's organisations answer the deployment's
// currency, an ISO 4217 code from the configuration. It is given only while the currency flag is on.
// See docs/operations/organisation/organisations.md#currency-is-an-environment-setting.
func (s *Server) WithCurrency(code string) *Server {
	s.currency = code
	return s
}

// ListMyOrganisations lists the organisations the user may enter.
func (s *Server) ListMyOrganisations(w http.ResponseWriter, r *http.Request,
	params api.ListMyOrganisationsParams) {
	subject := s.subject(w, r, pgtype.UUID{})
	if subject == nil {
		return
	}
	search := ""
	if params.Search != nil {
		search = *params.Search
	}
	mine, err := access.MyOrganisations(r.Context(), s.orgs.Pool, subject, search, s.orgs.Now().UTC())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.MyOrganisations{Platform: mine.Platform, Organisations: []api.MyOrganisation{}}
	if s.currency != "" {
		currency := s.currency
		out.Currency = &currency
	}
	for _, o := range mine.List {
		out.Organisations = append(out.Organisations, api.MyOrganisation{
			Id: o.ID.Bytes, Name: o.Name, Active: o.Active, Employee: o.Employee, Roles: o.Roles,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// WithLanding turns on the landing feature in the user's access: it says whether the user holds
// the organisation's Owner role today, so the client lands an owner in Points. It is given only
// while the landing flag is on. See docs/web/sign-in.md#sign-in.
func (s *Server) WithLanding() *Server {
	s.landing = true
	return s
}

// GetMyAccess answers the user's effective rights in the organisation of the path.
func (s *Server) GetMyAccess(w http.ResponseWriter, r *http.Request, orgID openapi_types.UUID) {
	subject := s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
	if subject == nil {
		return
	}
	eff := subject.Effective()
	if !subject.EmployeeID.Valid && len(eff.Org) == 0 {
		// Neither an employee nor a platform role that reaches it: not disclosed.
		notFound(w, r)
		return
	}
	out := api.MyAccess{Rights: []api.EffectiveRight{}, Points: []api.PointRights{}}
	if subject.EmployeeID.Valid {
		id := openapi_types.UUID(subject.EmployeeID.Bytes)
		out.EmployeeId = &id
	}
	for _, e := range eff.Org {
		out.Rights = append(out.Rights, api.EffectiveRight{Right: string(e.Right),
			ViaPlatformRole: e.ViaPlatformRole})
	}
	for point, rights := range eff.Points {
		pr := api.PointRights{PointId: point.Bytes, Rights: []string{}}
		for _, r := range rights {
			pr.Rights = append(pr.Rights, string(r))
		}
		out.Points = append(out.Points, pr)
	}
	slices.SortFunc(out.Points, func(a, b api.PointRights) int {
		return bytes.Compare(a.PointId[:], b.PointId[:])
	})
	if s.landing {
		owner, err := access.HoldsOwner(r.Context(), s.orgs.Pool, subject, s.orgs.Now().UTC())
		if err != nil {
			fail(w, r, err)
			return
		}
		out.Owner = &owner
	}
	writeJSON(w, http.StatusOK, out)
}
