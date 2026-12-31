package server

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// WithVAT turns on the vat feature: the VAT of the organisation, set in the settings (with WithSettings), and the rate a
// cost, equipment, a supply and the sales of a product are entered with, kept by each line of a guest's order and counted in
// the profit of a month (#1321). It is given only while the flag is on. See
// docs/operations/economics/point-economics.md#vat.
func (s *Server) WithVAT() *Server {
	s.vat = true
	return s
}

// vatEntry is the rate given with a sum; while the feature is off none is read.
func (s *Server) vatEntry(rate *api.VatRate) economics.Entry {
	if !s.vat {
		return economics.Entry{}
	}
	return economics.Entry{On: true, Rate: rate}
}

func vatOf(v economics.VAT) api.Vat {
	return api.Vat{Id: v.ID.Bytes, Month: v.Month.Format("2006-01"), Pays: v.Pays, Rate: v.Rate.StringFixed(2)}
}

func vatsOf(all []economics.VAT) []api.Vat {
	out := make([]api.Vat, 0, len(all))
	for _, v := range all {
		out = append(out, vatOf(v))
	}
	return out
}

// ListVat lists the changes of the organisation's VAT for whoever sees costs or enters sums.
func (s *Server) ListVat(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	if !s.vat {
		notFound(w, r)
		return
	}
	subject := s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
	if subject == nil {
		return
	}
	all, err := economics.VATForEntry(r.Context(), s.orgs.Pool, subject)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, vatsOf(all))
}

// vatSubject returns the subject for changing VAT, with the month: 404 while the feature is off.
func (s *Server) vatSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	month string) (*access.Subject, time.Time) {
	if !s.vat {
		notFound(w, r)
		return nil, time.Time{}
	}
	subject := s.settingsSubject(w, r, orgID)
	if subject == nil {
		return nil, time.Time{}
	}
	m, err := economics.ParseMonth(month)
	if err != nil {
		failed(w, r, err)
		return nil, time.Time{}
	}
	return subject, m
}

// SaveVat sets from a month to come whether the organisation pays VAT, and the rate offered (#1319).
func (s *Server) SaveVat(w http.ResponseWriter, r *http.Request, orgID api.OrgId, month api.FromMonth) {
	subject, m := s.vatSubject(w, r, orgID, month)
	if subject == nil {
		return
	}
	// api.NewVat with pays as a pointer: a change that leaves it out is refused rather than read as not paid.
	var body struct {
		Pays *bool  `json:"pays"`
		Rate string `json:"rate"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil || body.Pays == nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	v, err := economics.SaveVAT(r.Context(), s.orgs.Pool, subject, m, *body.Pays, body.Rate, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, vatOf(v))
}

// DeleteVat deletes a change of VAT whose month has not begun: the one before it then goes on.
func (s *Server) DeleteVat(w http.ResponseWriter, r *http.Request, orgID api.OrgId, month api.FromMonth) {
	subject, m := s.vatSubject(w, r, orgID, month)
	if subject == nil {
		return
	}
	if err := economics.DeleteVAT(r.Context(), s.orgs.Pool, subject, m, s.orgs.Now()); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
