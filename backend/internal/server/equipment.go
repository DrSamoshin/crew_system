package server

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/equipment"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// WithEquipment turns on the equipment feature: the equipment endpoints, which answer 404 without
// it. It is given only while the equipment flag is on, and needs the organisation endpoints
// (WithOrgs), which authenticate the request. See docs/operations/economics/equipment.md.
func (s *Server) WithEquipment() *Server {
	s.equipment = true
	return s
}

// equipmentSubject returns the subject for the equipment endpoints: 404 while the feature is off.
func (s *Server) equipmentSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.equipment {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

func equipmentToAPI(l equipment.Listed) api.EquipmentItem {
	out := api.EquipmentItem{Id: l.ID.Bytes, Name: l.Name, BoughtOn: openapi_types.Date{Time: l.BoughtOn},
		Price: l.Price.StringFixed(2), UsefulLifeMonths: l.UsefulLifeMonths,
		MonthWriteOff: l.Monthly.StringFixed(2), Left: l.Left.StringFixed(2),
		VatRate: economics.RateText(l.VATRate), SaleVatRate: economics.RateText(l.SaleVATRate)}
	if l.PointID.Valid {
		id := openapi_types.UUID(l.PointID.Bytes)
		name := l.PointName
		out.PointId, out.PointName = &id, &name
	}
	if l.OutOfUseOn != nil {
		out.OutOfUseOn = &openapi_types.Date{Time: *l.OutOfUseOn}
	}
	if l.SalePrice != nil {
		sale := l.SalePrice.StringFixed(2)
		out.SalePrice = &sale
	}
	return out
}

// ListEquipment lists the organisation's equipment within the reader's reach.
func (s *Server) ListEquipment(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.ListEquipmentParams) {
	subject := s.equipmentSubject(w, r, orgID)
	if subject == nil {
		return
	}
	out, err := s.readEquipment(r.Context(), subject, params.OutOfUse != nil && *params.OutOfUse)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// readEquipment is what listEquipment answers; Claude's list_equipment answers the same.
func (s *Server) readEquipment(ctx context.Context, subject *access.Subject, outOfUse bool) ([]api.EquipmentItem,
	error) {
	list, err := equipment.List(ctx, s.orgs.Pool, subject, outOfUse, s.orgs.Now())
	if err != nil {
		return nil, err
	}
	out := make([]api.EquipmentItem, 0, len(list))
	for _, l := range list {
		out = append(out, equipmentToAPI(l))
	}
	return out, nil
}

// CreateEquipment adds an item and its first place.
func (s *Server) CreateEquipment(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.equipmentSubject(w, r, orgID)
	if subject == nil {
		return
	}
	// No validator enforces the contract's required fields: a missing date is refused here.
	var body api.NewEquipment
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.BoughtOn.IsZero() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := equipment.Draft{Name: body.Name, BoughtOn: body.BoughtOn.Time, Price: body.Price,
		VAT: s.vatEntry(body.VatRate), UsefulLifeMonths: body.UsefulLifeMonths}
	if body.PointId != nil {
		d.PointID = pgtype.UUID{Bytes: *body.PointId, Valid: true}
	}
	created, err := equipment.Create(r.Context(), s.orgs.Pool, subject, d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, equipmentToAPI(created))
}

// GetEquipment answers an item's card: its write-off, the costs that name it and its places.
func (s *Server) GetEquipment(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	equipmentID api.EquipmentId) {
	subject := s.equipmentSubject(w, r, orgID)
	if subject == nil {
		return
	}
	out, err := s.readEquipmentCard(r.Context(), subject, pgtype.UUID{Bytes: equipmentID, Valid: true})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// readEquipmentCard is what getEquipment answers; Claude's get_equipment answers the same.
func (s *Server) readEquipmentCard(ctx context.Context, subject *access.Subject,
	equipmentID pgtype.UUID) (api.EquipmentCard, error) {
	card, err := equipment.Get(ctx, s.orgs.Pool, subject, equipmentID, s.orgs.Now())
	if err != nil {
		return api.EquipmentCard{}, err
	}
	out := api.EquipmentCard{Item: equipmentToAPI(card.Listed), WrittenOff: card.WrittenOff.StringFixed(2),
		Until: openapi_types.Date{Time: card.Until}, Costs: make([]api.Cost, 0, len(card.Costs)),
		Places: make([]api.EquipmentPlace, 0, len(card.Places))}
	for _, c := range card.Costs {
		out.Costs = append(out.Costs, costToAPI(c))
	}
	for _, p := range card.Places {
		place := api.EquipmentPlace{StartsOn: openapi_types.Date{Time: p.StartsOn}}
		if p.PointID.Valid {
			id := openapi_types.UUID(p.PointID.Bytes)
			name := p.PointName
			place.PointId, place.PointName = &id, &name
		}
		if p.EndsOn != nil {
			place.EndsOn = &openapi_types.Date{Time: *p.EndsOn}
		}
		out.Places = append(out.Places, place)
	}
	return out, nil
}

// DeleteEquipment deletes an item entered by mistake while no cost names it.
func (s *Server) DeleteEquipment(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	equipmentID api.EquipmentId) {
	subject := s.equipmentSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := equipment.Delete(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: equipmentID, Valid: true},
		s.orgs.Now()); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// MoveEquipment moves an item to another point or to shared from a date.
func (s *Server) MoveEquipment(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	equipmentID api.EquipmentId) {
	subject := s.equipmentSubject(w, r, orgID)
	if subject == nil {
		return
	}
	// No validator enforces the contract's required fields: a missing date is refused here.
	var body api.EquipmentMove
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.From.IsZero() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	var to pgtype.UUID
	if body.PointId != nil {
		to = pgtype.UUID{Bytes: *body.PointId, Valid: true}
	}
	moved, err := equipment.Move(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: equipmentID, Valid: true}, to,
		body.From.Time, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, equipmentToAPI(moved))
}

// outOfUseBody reads how an item is taken out of use; a missing date is refused with false.
func (s *Server) outOfUseBody(w http.ResponseWriter, r *http.Request) (equipment.OutOfUse, bool) {
	var body api.EquipmentOutOfUse
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.On.IsZero() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return equipment.OutOfUse{}, false
	}
	o := equipment.OutOfUse{On: body.On.Time, SaleVAT: s.vatEntry(body.SaleVatRate)}
	if body.SalePrice != nil {
		o.SalePrice = *body.SalePrice
	}
	if body.EndCosts != nil {
		for _, id := range *body.EndCosts {
			o.EndCosts = append(o.EndCosts, pgtype.UUID{Bytes: id, Valid: true})
		}
	}
	return o, true
}

// PreviewEquipmentOutOfUse answers what taking an item out of use writes off in that month.
func (s *Server) PreviewEquipmentOutOfUse(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	equipmentID api.EquipmentId) {
	subject := s.equipmentSubject(w, r, orgID)
	if subject == nil {
		return
	}
	o, ok := s.outOfUseBody(w, r)
	if !ok {
		return
	}
	p, err := equipment.PreviewOutOfUse(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: equipmentID, Valid: true},
		o, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.EquipmentOutOfUsePreview{Month: p.Month.Format("2006-01"),
		WriteOff: p.WriteOff.StringFixed(2)})
}

// TakeEquipmentOutOfUse takes an item out of use on a date and ends the recurring costs it names.
func (s *Server) TakeEquipmentOutOfUse(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	equipmentID api.EquipmentId) {
	subject := s.equipmentSubject(w, r, orgID)
	if subject == nil {
		return
	}
	o, ok := s.outOfUseBody(w, r)
	if !ok {
		return
	}
	taken, err := equipment.TakeOutOfUse(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: equipmentID, Valid: true},
		o, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, equipmentToAPI(taken))
}

// correctionBody reads what an item is corrected to; a missing date, no places, or a sale price
// without a date out of use is refused with false.
func (s *Server) correctionBody(w http.ResponseWriter, r *http.Request) (equipment.Correction, bool) {
	var body api.EquipmentCorrection
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.BoughtOn.IsZero() || len(body.Places) == 0 || (body.SalePrice != nil && body.OutOfUseOn == nil) {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return equipment.Correction{}, false
	}
	c := equipment.Correction{Name: body.Name, BoughtOn: body.BoughtOn.Time, Price: body.Price,
		VAT: s.vatEntry(body.VatRate), SaleVAT: s.vatEntry(body.SaleVatRate),
		UsefulLifeMonths: body.UsefulLifeMonths, Places: make([]equipment.PlaceDraft, 0, len(body.Places))}
	if body.OutOfUseOn != nil {
		if body.OutOfUseOn.IsZero() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return equipment.Correction{}, false
		}
		out := body.OutOfUseOn.Time
		c.OutOfUseOn = &out
	}
	if body.SalePrice != nil {
		c.SalePrice = *body.SalePrice
	}
	for _, p := range body.Places {
		if p.StartsOn.IsZero() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return equipment.Correction{}, false
		}
		place := equipment.PlaceDraft{StartsOn: p.StartsOn.Time}
		if p.PointId != nil {
			place.PointID = pgtype.UUID{Bytes: *p.PointId, Valid: true}
		}
		c.Places = append(c.Places, place)
	}
	return c, true
}

// CorrectEquipment corrects a mistake in an item.
func (s *Server) CorrectEquipment(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	equipmentID api.EquipmentId) {
	subject := s.equipmentSubject(w, r, orgID)
	if subject == nil {
		return
	}
	c, ok := s.correctionBody(w, r)
	if !ok {
		return
	}
	corrected, err := equipment.Correct(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: equipmentID, Valid: true},
		c, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, equipmentToAPI(corrected))
}

// PreviewEquipmentCorrection answers which months correcting an item recalculates.
func (s *Server) PreviewEquipmentCorrection(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	equipmentID api.EquipmentId) {
	subject := s.equipmentSubject(w, r, orgID)
	if subject == nil {
		return
	}
	c, ok := s.correctionBody(w, r)
	if !ok {
		return
	}
	months, err := equipment.CorrectMonths(r.Context(), s.orgs.Pool, subject,
		pgtype.UUID{Bytes: equipmentID, Valid: true}, c, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, monthRuns(months))
}
