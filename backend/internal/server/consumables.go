package server

import (
	"encoding/json"
	"net/http"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// What goes with a product, the consumables feature (#1106): read with org.catalog.view, saved whole with
// org.catalog.edit; 404 while the feature or the catalogue is off. See
// docs/operations/catalog/consumables.md#what-goes-with-a-product-is-said-on-its-card.

func (s *Server) consumablesSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.consumables {
		notFound(w, r)
		return nil
	}
	return s.catalogueSubject(w, r, orgID)
}

func productConsumables(id api.ProductId, lines []catalogue.ConsumableLine) api.ProductConsumables {
	out := api.ProductConsumables{ProductId: id, Lines: make([]api.ProductConsumableLine, 0, len(lines))}
	for _, l := range lines {
		out.Lines = append(out.Lines, api.ProductConsumableLine{OrderType: api.OrderTypeForConsumable(l.OrderType),
			ConsumableId: l.ConsumableID.Bytes, ConsumableName: l.ConsumableName,
			BaseUnit: api.ProductConsumableLineBaseUnit(l.BaseUnit), Quantity: l.Quantity})
	}
	return out
}

// GetProductConsumables answers what goes with a card.
func (s *Server) GetProductConsumables(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	productID api.ProductId) {
	subject := s.consumablesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := catalogue.ReadConsumables(r.Context(), s.orgs.Pool, subject, catalogueID(productID))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, productConsumables(productID, got))
}

// SaveProductConsumables saves what goes with a product whole.
func (s *Server) SaveProductConsumables(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	productID api.ProductId) {
	subject := s.consumablesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.ProductConsumablesDraft
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil || body.Lines == nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines := make([]catalogue.ConsumableLineDraft, 0, len(body.Lines))
	for _, l := range body.Lines {
		lines = append(lines, catalogue.ConsumableLineDraft{OrderType: string(l.OrderType),
			ConsumableID: catalogueID(l.ConsumableId), Quantity: l.Quantity})
	}
	saved, err := catalogue.SaveConsumables(r.Context(), s.orgs.Pool, subject, catalogueID(productID), lines,
		s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, productConsumables(productID, saved))
}
