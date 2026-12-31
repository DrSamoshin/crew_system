package server

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/paytaxes"
	"github.com/DrSamoshin/crew_system/backend/internal/settings"
)

// WithSettings turns the organisation settings endpoints on; without it they answer 404. It is
// given only while the settings flag is on, and needs the organisation endpoints (WithOrgs),
// which authenticate the request.
func (s *Server) WithSettings() *Server {
	s.settings = true
	return s
}

// WithPayTaxes turns on the pay_taxes feature: the lists of taxes on pay, read with the settings,
// saved and deleted (those also need WithSettings), and the taxes in an employee's calculation (with
// WithPayroll). Without it the settings and the payroll answer as before and saving or deleting a
// list answers 404.
func (s *Server) WithPayTaxes() *Server {
	s.payTaxes = true
	return s
}

// settingsSubject returns the subject for the settings endpoints: 404 while the feature is off.
func (s *Server) settingsSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.settings {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

func vacationNorm(n settings.Norm) api.VacationNorm {
	return api.VacationNorm{Id: n.ID.Bytes, DaysPerYear: n.DaysPerYear,
		StartsOn: openapi_types.Date{Time: n.StartsOn}}
}

// GetOrganisationSettings reads the organisation's name and vacation norm, with its history.
func (s *Server) GetOrganisationSettings(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.settingsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := settings.Get(r.Context(), s.orgs.Pool, subject, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	out := api.OrganisationSettings{Name: got.Name, VacationNorms: make([]api.VacationNorm, 0, len(got.Norms))}
	for _, n := range got.Norms {
		out.VacationNorms = append(out.VacationNorms, vacationNorm(n))
	}
	if got.Current != nil {
		current := vacationNorm(*got.Current)
		out.VacationNorm = &current
	}
	if s.payTaxes {
		lists, err := paytaxes.Get(r.Context(), s.orgs.Pool, subject, s.orgs.Now())
		if err != nil {
			failed(w, r, err)
			return
		}
		all := make([]api.PayTaxList, 0, len(lists.All))
		for _, l := range lists.All {
			all = append(all, payTaxList(l))
		}
		out.PayTaxLists = &all
		if lists.Current != nil {
			current := payTaxList(*lists.Current)
			out.PayTaxList = &current
		}
	}
	if s.monthEconomics {
		e, err := economics.Get(r.Context(), s.orgs.Pool, subject, s.orgs.Now())
		if err != nil {
			failed(w, r, err)
			return
		}
		taxes := make([]api.Tax, 0, len(e.Taxes))
		for _, t := range e.Taxes {
			taxes = append(taxes, taxOf(t))
		}
		fees := make([]api.CardFee, 0, len(e.CardFees))
		for _, f := range e.CardFees {
			fees = append(fees, cardFeeOf(f))
		}
		out.Taxes, out.CardFees = &taxes, &fees
		if e.Tax != nil {
			current := taxOf(*e.Tax)
			out.Tax = &current
		}
		if e.CardFee != nil {
			current := cardFeeOf(*e.CardFee)
			out.CardFee = &current
		}
	}
	if s.vat {
		all, current, err := economics.VATSettings(r.Context(), s.orgs.Pool, subject, s.orgs.Now())
		if err != nil {
			failed(w, r, err)
			return
		}
		changes := vatsOf(all)
		out.VatChanges = &changes
		if current != nil {
			v := vatOf(*current)
			out.Vat = &v
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func taxOf(t economics.Tax) api.Tax {
	return api.Tax{Id: t.ID.Bytes, Month: t.Month.Format("2006-01"), Base: api.TaxBase(t.Base),
		Rate: t.Rate.StringFixed(2)}
}

func cardFeeOf(f economics.CardFee) api.CardFee {
	return api.CardFee{Id: f.ID.Bytes, Month: f.Month.Format("2006-01"), Rate: f.Rate.StringFixed(2)}
}

// economicsSubject returns the subject for changing the tax and the card fee, with the month: 404 while
// month_economics is off.
func (s *Server) economicsSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	month string) (*access.Subject, time.Time) {
	if !s.monthEconomics {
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

// SaveTax puts the tax in force from a month, replacing one from that month (#1315).
func (s *Server) SaveTax(w http.ResponseWriter, r *http.Request, orgID api.OrgId, month api.FromMonth) {
	subject, m := s.economicsSubject(w, r, orgID, month)
	if subject == nil {
		return
	}
	var body api.NewTax
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	t, err := economics.SaveTax(r.Context(), s.orgs.Pool, subject, m, string(body.Base), body.Rate, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, taxOf(t))
}

// DeleteTax deletes the tax from a month: the one before it then goes on.
func (s *Server) DeleteTax(w http.ResponseWriter, r *http.Request, orgID api.OrgId, month api.FromMonth) {
	subject, m := s.economicsSubject(w, r, orgID, month)
	if subject == nil {
		return
	}
	if err := economics.DeleteTax(r.Context(), s.orgs.Pool, subject, m); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SaveCardFee puts the card fee in force from a month, replacing one from that month (#1315).
func (s *Server) SaveCardFee(w http.ResponseWriter, r *http.Request, orgID api.OrgId, month api.FromMonth) {
	subject, m := s.economicsSubject(w, r, orgID, month)
	if subject == nil {
		return
	}
	var body api.NewCardFee
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	f, err := economics.SaveCardFee(r.Context(), s.orgs.Pool, subject, m, body.Rate, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, cardFeeOf(f))
}

// DeleteCardFee deletes the card fee from a month: the one before it then goes on.
func (s *Server) DeleteCardFee(w http.ResponseWriter, r *http.Request, orgID api.OrgId, month api.FromMonth) {
	subject, m := s.economicsSubject(w, r, orgID, month)
	if subject == nil {
		return
	}
	if err := economics.DeleteCardFee(r.Context(), s.orgs.Pool, subject, m); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func payTaxList(l paytaxes.List) api.PayTaxList {
	rates := make([]api.PayTaxRate, 0, len(l.Rates))
	for _, r := range l.Rates {
		rates = append(rates, api.PayTaxRate{Name: r.Name, Kind: api.PayTaxRateKind(r.Kind), Percent: r.Percent})
	}
	return api.PayTaxList{Id: l.ID.Bytes, Month: l.Month.Format("2006-01"), Rates: rates}
}

// payTaxesSubject returns the subject for saving and deleting a list of taxes, with the month: 404
// while the feature is off.
func (s *Server) payTaxesSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	month api.PayTaxMonth) (*access.Subject, time.Time) {
	if !s.payTaxes {
		notFound(w, r)
		return nil, time.Time{}
	}
	subject := s.settingsSubject(w, r, orgID)
	if subject == nil {
		return nil, time.Time{}
	}
	m, err := paytaxes.ParseMonth(month)
	if err != nil {
		failed(w, r, err)
		return nil, time.Time{}
	}
	return subject, m
}

// SavePayTaxList saves the list of taxes on pay in force from a month, replacing one from that
// month.
func (s *Server) SavePayTaxList(w http.ResponseWriter, r *http.Request, orgID api.OrgId, month api.PayTaxMonth) {
	subject, m := s.payTaxesSubject(w, r, orgID, month)
	if subject == nil {
		return
	}
	var body api.NewPayTaxList
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	rates := make([]paytaxes.Rate, 0, len(body.Rates))
	for _, rate := range body.Rates {
		rates = append(rates, paytaxes.Rate{Name: rate.Name, Kind: string(rate.Kind), Percent: rate.Percent})
	}
	l, err := paytaxes.Save(r.Context(), s.orgs.Pool, subject, m, rates, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, payTaxList(l))
}

// DeletePayTaxList deletes the list of taxes on pay from a month: the list before it then goes on.
func (s *Server) DeletePayTaxList(w http.ResponseWriter, r *http.Request, orgID api.OrgId, month api.PayTaxMonth) {
	subject, m := s.payTaxesSubject(w, r, orgID, month)
	if subject == nil {
		return
	}
	if err := paytaxes.Delete(r.Context(), s.orgs.Pool, subject, m); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RenameOrganisation changes the organisation's name.
func (s *Server) RenameOrganisation(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.settingsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewOrganisation
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	err := settings.Rename(r.Context(), s.orgs.Pool, subject, body.Name, s.orgs.Now())
	switch {
	case err != nil:
		failed(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// CreateVacationNorm changes the vacation norm from a day: today or later. A norm already from a
// later day is replaced.
func (s *Server) CreateVacationNorm(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.settingsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewVacationNorm
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	n, err := settings.ChangeNorm(r.Context(), s.orgs.Pool, subject, body.DaysPerYear,
		body.StartsOn.Time, s.orgs.Now())
	switch {
	case err != nil:
		failed(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, vacationNorm(n))
	}
}
