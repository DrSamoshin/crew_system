package server

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// WithCategoryFields turns on the category_fields feature: the card of a category, the fields it gives its
// products and their values (#1332). It needs the catalogue (WithCatalogue).
// See docs/operations/catalog/product-fields.md.
func (s *Server) WithCategoryFields() *Server {
	s.categoryFields = true
	return s
}

// fieldsSubject returns the subject for the endpoints of the category_fields feature: 404 while it is off.
func (s *Server) fieldsSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.categoryFields {
		notFound(w, r)
		return nil
	}
	return s.catalogueSubject(w, r, orgID)
}

func categoryRefs(list []catalogue.Named) []api.CategoryRef {
	out := make([]api.CategoryRef, 0, len(list))
	for _, c := range list {
		out = append(out, api.CategoryRef{Id: c.ID.Bytes, Name: c.Name})
	}
	return out
}

// texts is a list as JSON answers it: empty, not null.
func texts(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func productField(f catalogue.Field) api.ProductField {
	return api.ProductField{Id: f.ID.Bytes, Name: f.Name, Kind: api.ProductFieldKind(f.Kind), Unit: opt(f.Unit),
		Categories: categoryRefs(f.Categories), Products: int(f.Products)}
}

func productFieldDetail(f catalogue.FieldDetail) api.ProductFieldDetail {
	out := api.ProductFieldDetail{Field: productField(f.Field), Least: opt(f.Least), Greatest: opt(f.Greatest),
		Options: make([]api.ProductFieldOption, 0, len(f.Options))}
	for _, o := range f.Options {
		out.Options = append(out.Options, api.ProductFieldOption{Id: o.ID.Bytes, Name: o.Name, Products: int(o.Products)})
	}
	return out
}

// GetProductCategory answers the card of a category.
func (s *Server) GetProductCategory(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	categoryID api.ProductCategoryId) {
	subject := s.fieldsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	c, err := catalogue.ReadCategory(r.Context(), s.orgs.Pool, subject, catalogueID(categoryID))
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.ProductCategoryCard{Category: productCategory(c.Category),
		Fields:   make([]api.CategoryField, 0, len(c.Fields)),
		Products: make([]api.CategoryProduct, 0, len(c.Products))}
	for _, f := range c.Fields {
		out.Fields = append(out.Fields, api.CategoryField{Id: f.ID.Bytes, Name: f.Name, Kind: api.ProductFieldKind(f.Kind),
			Unit: opt(f.Unit), Options: texts(f.Options), Least: opt(f.Least), Greatest: opt(f.Greatest),
			Filled: int(f.Filled), AlsoIn: categoryRefs(f.AlsoIn)})
	}
	for _, p := range c.Products {
		row := api.CategoryProduct{Id: p.ID.Bytes, Name: p.Name, BaseUnit: api.CategoryProductBaseUnit(p.BaseUnit),
			OnHand: opt(p.OnHand), Fields: make([]api.FilledField, 0, len(p.Fields))}
		if s.packContents && p.ContentQuantity != "" {
			u := api.CategoryProductContentUnit(p.ContentUnit)
			row.ContentQuantity, row.ContentUnit = opt(p.ContentQuantity), &u
		}
		for _, f := range p.Fields {
			row.Fields = append(row.Fields, api.FilledField{FieldId: f.FieldID.Bytes, Values: texts(f.Values),
				Number: opt(f.Number), Unit: opt(f.Unit)})
		}
		out.Products = append(out.Products, row)
	}
	writeJSON(w, http.StatusOK, out)
}

func fieldValues(list []catalogue.Named) []api.FieldValue {
	out := make([]api.FieldValue, 0, len(list))
	for _, v := range list {
		out = append(out, api.FieldValue{Id: v.ID.Bytes, Name: v.Name})
	}
	return out
}

// cardFields are the fields of a card with what it has in them (#1333).
func cardFields(list []catalogue.CardField) []api.CardField {
	out := make([]api.CardField, 0, len(list))
	for _, f := range list {
		out = append(out, api.CardField{Id: f.ID.Bytes, Name: f.Name, Kind: api.ProductFieldKind(f.Kind), Unit: opt(f.Unit),
			InCategory: f.InCategory, Values: fieldValues(f.Values), Number: opt(f.Number)})
	}
	return out
}

// fieldEntries are the fields of a card as sent.
func fieldEntries(list []api.FieldEntry) []catalogue.FieldEntry {
	out := make([]catalogue.FieldEntry, 0, len(list))
	for _, e := range list {
		entry := catalogue.FieldEntry{FieldID: catalogueID(e.FieldId), Number: deref(e.Number)}
		if e.OptionIds != nil {
			for _, id := range *e.OptionIds {
				entry.OptionIDs = append(entry.OptionIDs, catalogueID(id))
			}
		}
		if e.NewValues != nil {
			entry.NewValues = *e.NewValues
		}
		out = append(out, entry)
	}
	return out
}

// ListCategoryFields lists the fields of a category with their values to choose from.
func (s *Server) ListCategoryFields(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	categoryID api.ProductCategoryId) {
	subject := s.fieldsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	list, err := catalogue.FieldsToFill(r.Context(), s.orgs.Pool, subject, catalogueID(categoryID))
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.FieldToFill, 0, len(list))
	for _, f := range list {
		out = append(out, api.FieldToFill{Id: f.ID.Bytes, Name: f.Name, Kind: api.ProductFieldKind(f.Kind),
			Unit: opt(f.Unit), Options: fieldValues(f.Options)})
	}
	writeJSON(w, http.StatusOK, out)
}

// OrderCategoryFields puts the fields of a category in an order.
func (s *Server) OrderCategoryFields(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	categoryID api.ProductCategoryId) {
	subject := s.fieldsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.CategoryFieldsOrder
	if !readBody(w, r, &body) {
		return
	}
	order := make([]pgtype.UUID, 0, len(body.FieldIds))
	for _, id := range body.FieldIds {
		order = append(order, catalogueID(id))
	}
	done(w, r, catalogue.OrderCategoryFields(r.Context(), s.orgs.Pool, subject, catalogueID(categoryID), order,
		s.orgs.Now()))
}

// done answers a write that has nothing to say: 204, or why it failed.
func done(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// AddCategoryField switches a field on for a category.
func (s *Server) AddCategoryField(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	categoryID api.ProductCategoryId, fieldID api.ProductFieldId) {
	subject := s.fieldsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	done(w, r, catalogue.AddCategoryField(r.Context(), s.orgs.Pool, subject, catalogueID(categoryID),
		catalogueID(fieldID), s.orgs.Now()))
}

// RemoveCategoryField takes a field off a category.
func (s *Server) RemoveCategoryField(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	categoryID api.ProductCategoryId, fieldID api.ProductFieldId) {
	subject := s.fieldsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	done(w, r, catalogue.RemoveCategoryField(r.Context(), s.orgs.Pool, subject, catalogueID(categoryID),
		catalogueID(fieldID)))
}

// ListProductFields lists the fields of the organisation.
func (s *Server) ListProductFields(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.fieldsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	list, err := catalogue.Fields(r.Context(), s.orgs.Pool, subject)
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.ProductField, 0, len(list))
	for _, f := range list {
		out = append(out, productField(f))
	}
	writeJSON(w, http.StatusOK, out)
}

// CreateProductField creates a field and switches it on for a category.
func (s *Server) CreateProductField(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.fieldsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewProductField
	if !readBody(w, r, &body) {
		return
	}
	n := catalogue.NewField{Name: body.Name, Kind: string(body.Kind), CategoryID: catalogueID(body.CategoryId)}
	if body.Unit != nil {
		n.Unit = *body.Unit
	}
	created, err := catalogue.CreateField(r.Context(), s.orgs.Pool, subject, n, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, productField(created))
}

// answerField answers a field as it is after a write, or why it failed.
func answerField(w http.ResponseWriter, r *http.Request, status int, f catalogue.FieldDetail, err error) {
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, status, productFieldDetail(f))
}

// GetProductField answers a field with its values.
func (s *Server) GetProductField(w http.ResponseWriter, r *http.Request, orgID api.OrgId, fieldID api.ProductFieldId) {
	subject := s.fieldsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	f, err := catalogue.ReadField(r.Context(), s.orgs.Pool, subject, catalogueID(fieldID))
	answerField(w, r, http.StatusOK, f, err)
}

// UpdateProductField renames a field.
func (s *Server) UpdateProductField(w http.ResponseWriter, r *http.Request, orgID api.OrgId, fieldID api.ProductFieldId) {
	subject := s.fieldsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.ProductFieldName
	if !readBody(w, r, &body) {
		return
	}
	f, err := catalogue.RenameField(r.Context(), s.orgs.Pool, subject, catalogueID(fieldID), body.Name, s.orgs.Now())
	answerField(w, r, http.StatusOK, f, err)
}

// DeleteProductField deletes a field no card has a value of.
func (s *Server) DeleteProductField(w http.ResponseWriter, r *http.Request, orgID api.OrgId, fieldID api.ProductFieldId) {
	subject := s.fieldsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	done(w, r, catalogue.DeleteField(r.Context(), s.orgs.Pool, subject, catalogueID(fieldID)))
}

// CreateProductFieldOption enters a value to choose from.
func (s *Server) CreateProductFieldOption(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	fieldID api.ProductFieldId) {
	subject := s.fieldsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.ProductFieldName
	if !readBody(w, r, &body) {
		return
	}
	f, err := catalogue.CreateFieldOption(r.Context(), s.orgs.Pool, subject, catalogueID(fieldID), body.Name, s.orgs.Now())
	answerField(w, r, http.StatusCreated, f, err)
}

// UpdateProductFieldOption renames a value, or with merge makes it another one that exists.
func (s *Server) UpdateProductFieldOption(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	fieldID api.ProductFieldId, optionID api.ProductFieldOptionId) {
	subject := s.fieldsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.ProductFieldOptionChange
	if !readBody(w, r, &body) {
		return
	}
	f, err := catalogue.RenameFieldOption(r.Context(), s.orgs.Pool, subject, catalogueID(fieldID), catalogueID(optionID),
		body.Name, body.Merge != nil && *body.Merge, s.orgs.Now())
	answerField(w, r, http.StatusOK, f, err)
}

// DeleteProductFieldOption deletes a value no card has.
func (s *Server) DeleteProductFieldOption(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	fieldID api.ProductFieldId, optionID api.ProductFieldOptionId) {
	subject := s.fieldsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	f, err := catalogue.DeleteFieldOption(r.Context(), s.orgs.Pool, subject, catalogueID(fieldID), catalogueID(optionID))
	answerField(w, r, http.StatusOK, f, err)
}
