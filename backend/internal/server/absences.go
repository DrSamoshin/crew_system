package server

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/absences"
	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// WithAbsences turns the absences endpoints on; without it they answer 404. It is given only while
// the absences flag is on, and needs the organisation endpoints (WithOrgs), which authenticate the
// request.
func (s *Server) WithAbsences() *Server {
	s.absences = true
	return s
}

// absencesSubject returns the subject for the absences endpoints: 404 while the feature is off.
func (s *Server) absencesSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.absences {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

// GetVacationBalance reads an employee's vacation balance on a day, today by default.
func (s *Server) GetVacationBalance(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId, params api.GetVacationBalanceParams) {
	subject := s.absencesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	on := s.orgs.Now()
	if params.On != nil {
		on = params.On.Time
	}
	days := 0
	if params.Days != nil {
		if *params.Days < 1 {
			writeJSON(w, http.StatusBadRequest, api.Error{Error: absences.ErrDays.Error()})
			return
		}
		days = *params.Days
	}
	b, err := absences.GetBalance(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		on, days)
	switch {
	case errors.Is(err, absences.ErrDays):
		writeJSON(w, http.StatusBadRequest, api.Error{Error: err.Error()})
	case err != nil:
		fail(w, r, err)
	default:
		writeJSON(w, http.StatusOK, api.VacationBalance{On: openapi_types.Date{Time: b.On}, Accrued: b.Accrued,
			Used: int(b.Used), Balance: b.Balance, LeftAfter: b.LeftAfter})
	}
}
