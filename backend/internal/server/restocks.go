package server

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// Restock requests (#1023), behind the restocking feature (WithRestocking). See
// docs/operations/supply/restocking.md.

// restockSubject returns the subject for the restocking endpoints: 404 while the feature is off.
func (s *Server) restockSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.restocking {
		notFound(w, r)
		return nil
	}
	return s.limitsSubject(w, r, orgID)
}

func restockLineToAPI(l stock.RestockLine) api.RestockLine {
	return api.RestockLine{Id: l.ID.Bytes, RestockId: l.RestockID.Bytes, ProductId: l.ProductID.Bytes,
		Quantity: l.Quantity, Status: api.RestockLineStatus(l.Status)}
}

// AskToRestock writes what a point needs.
func (s *Server) AskToRestock(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewRestock
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines, ok := requestDraft(body.Lines)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := stock.RestockDraft{Lines: lines}
	if body.Comment != nil {
		d.Comment = *body.Comment
	}
	got, err := stock.AskToRestock(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, d,
		s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	out := make([]api.RestockLine, 0, len(got))
	for _, l := range got {
		out = append(out, restockLineToAPI(l))
	}
	writeJSON(w, http.StatusOK, out)
}
