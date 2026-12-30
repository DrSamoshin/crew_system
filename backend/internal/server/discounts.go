package server

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/discounts"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// WithDiscountsAndTags turns on the discounts_and_tags feature: the organisation's lists of discounts
// (#1111) and of tags (#1112), read with org.settings.view and kept with org.settings.edit. See
// docs/operations/discounts/directory.md and docs/operations/selling/tags.md.
func (s *Server) WithDiscountsAndTags() *Server {
	s.discountsAndTags = true
	return s
}

// discountsAndTagsSubject returns the subject for the discounts and tags endpoints: 404 while the feature is
// off.
func (s *Server) discountsAndTagsSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.discountsAndTags {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

func discount(d discounts.Discount) api.Discount {
	return api.Discount{Id: d.ID.Bytes, Name: d.Name, Kind: api.DiscountKind(d.Kind), Value: d.Value,
		Hidden: d.Hidden, Used: d.Used}
}

// ListDiscounts lists the organisation's discounts, hidden ones last.
func (s *Server) ListDiscounts(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.discountsAndTagsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	list, err := discounts.List(r.Context(), s.orgs.Pool, subject)
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.Discount, 0, len(list))
	for _, d := range list {
		out = append(out, discount(d))
	}
	writeJSON(w, http.StatusOK, out)
}

// discountBody is a discount as sent, hidden as a pointer: a change that leaves it out is refused
// rather than read as shown.
type discountBody struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Hidden *bool  `json:"hidden"`
}

func readDiscount(w http.ResponseWriter, r *http.Request, withHidden bool) (discounts.Draft, bool) {
	var body discountBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		(withHidden && body.Hidden == nil) {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return discounts.Draft{}, false
	}
	d := discounts.Draft{Name: body.Name, Kind: body.Kind, Value: body.Value}
	if withHidden {
		d.Hidden = *body.Hidden
	}
	return d, true
}

// CreateDiscount adds a discount.
func (s *Server) CreateDiscount(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.discountsAndTagsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, ok := readDiscount(w, r, false)
	if !ok {
		return
	}
	created, err := discounts.Create(r.Context(), s.orgs.Pool, subject, d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, discount(created))
}

// UpdateDiscount changes a discount, hides it or shows it again.
func (s *Server) UpdateDiscount(w http.ResponseWriter, r *http.Request, orgID api.OrgId, discountID api.DiscountId) {
	subject := s.discountsAndTagsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, ok := readDiscount(w, r, true)
	if !ok {
		return
	}
	updated, err := discounts.Update(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: discountID, Valid: true},
		d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, discount(updated))
}

// DeleteDiscount deletes a discount no order took.
func (s *Server) DeleteDiscount(w http.ResponseWriter, r *http.Request, orgID api.OrgId, discountID api.DiscountId) {
	subject := s.discountsAndTagsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := discounts.Delete(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: discountID, Valid: true}); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
