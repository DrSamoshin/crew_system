package server

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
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
		MonthWriteOff: l.Monthly.StringFixed(2), Left: l.Left.StringFixed(2)}
	if l.PointID.Valid {
		id := openapi_types.UUID(l.PointID.Bytes)
		name := l.PointName
		out.PointId, out.PointName = &id, &name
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
	list, err := equipment.List(r.Context(), s.orgs.Pool, subject,
		params.OutOfUse != nil && *params.OutOfUse, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.EquipmentItem, 0, len(list))
	for _, l := range list {
		out = append(out, equipmentToAPI(l))
	}
	writeJSON(w, http.StatusOK, out)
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
		UsefulLifeMonths: body.UsefulLifeMonths}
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
	card, err := equipment.Get(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: equipmentID, Valid: true},
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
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
	writeJSON(w, http.StatusOK, out)
}
