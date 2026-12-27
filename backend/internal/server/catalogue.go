package server

import (
	"encoding/json"
	"net/http"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// catalogueSubject returns the subject for the catalogue endpoints: 404 while the feature is off.
func (s *Server) catalogueSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.catalogue {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

func productCategory(c catalogue.Category) api.ProductCategory {
	return api.ProductCategory{Id: c.ID.Bytes, Name: c.Name, Hidden: c.Hidden, Products: int(c.Products)}
}

func product(p catalogue.Product) api.Product {
	out := api.Product{Id: p.ID.Bytes, Name: p.Name, CategoryId: p.CategoryID.Bytes, CategoryName: p.CategoryName,
		BaseUnit: api.ProductBaseUnit(p.BaseUnit), Ingredient: p.Ingredient, Product: p.Sold, Hidden: p.Hidden,
		PointsSold: int(p.PointsSold)}
	if p.RecipeYield != "" {
		y := p.RecipeYield
		out.RecipeYield = &y
	}
	return out
}

func catalogueID(id openapi_types.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

// ListProductCategories lists the organisation's product categories, hidden ones last.
func (s *Server) ListProductCategories(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	list, err := catalogue.Categories(r.Context(), s.orgs.Pool, subject)
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.ProductCategory, 0, len(list))
	for _, c := range list {
		out = append(out, productCategory(c))
	}
	writeJSON(w, http.StatusOK, out)
}

// CreateProductCategory creates a product category.
func (s *Server) CreateProductCategory(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewProductCategory
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	created, err := catalogue.CreateCategory(r.Context(), s.orgs.Pool, subject, body.Name, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, productCategory(created))
}

// UpdateProductCategory renames a product category, hides it or shows it again.
func (s *Server) UpdateProductCategory(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	categoryID api.ProductCategoryId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	// api.ProductCategoryChange with hidden as a pointer: a change that leaves it out is refused
	// rather than read as shown.
	var body struct {
		Name   string `json:"name"`
		Hidden *bool  `json:"hidden"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.Hidden == nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	updated, err := catalogue.UpdateCategory(r.Context(), s.orgs.Pool, subject, catalogueID(categoryID), body.Name,
		*body.Hidden, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, productCategory(updated))
}

// DeleteProductCategory deletes a product category no card has.
func (s *Server) DeleteProductCategory(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	categoryID api.ProductCategoryId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := catalogue.DeleteCategory(r.Context(), s.orgs.Pool, subject, catalogueID(categoryID)); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListProducts lists the organisation's cards, filtered.
func (s *Server) ListProducts(w http.ResponseWriter, r *http.Request, orgID api.OrgId, params api.ListProductsParams) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	f := catalogue.Filter{Kind: catalogue.KindAll}
	if params.Search != nil {
		if utf8.RuneCountInString(*params.Search) > 100 {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		f.Search = *params.Search
	}
	if params.Category != nil {
		f.CategoryID = catalogueID(*params.Category)
	}
	if params.Kind != nil {
		if !params.Kind.Valid() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		f.Kind = catalogue.Kind(*params.Kind)
	}
	if params.Hidden != nil {
		f.WithHidden = *params.Hidden
	}
	list, err := catalogue.Products(r.Context(), s.orgs.Pool, subject, f, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.Product, 0, len(list))
	for _, p := range list {
		out = append(out, product(p))
	}
	writeJSON(w, http.StatusOK, out)
}

// productBody is a card as sent, the marks and hidden as pointers: a body that leaves one out is
// refused rather than read as false.
type productBody struct {
	Name       string             `json:"name"`
	CategoryID openapi_types.UUID `json:"category_id"`
	BaseUnit   string             `json:"base_unit"`
	Ingredient *bool              `json:"ingredient"`
	Product    *bool              `json:"product"`
	Hidden     *bool              `json:"hidden"`
}

func readProduct(w http.ResponseWriter, r *http.Request, withHidden bool) (catalogue.Draft, bool) {
	var body productBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.Ingredient == nil || body.Product == nil || (withHidden && body.Hidden == nil) {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return catalogue.Draft{}, false
	}
	d := catalogue.Draft{Name: body.Name, CategoryID: catalogueID(body.CategoryID), BaseUnit: body.BaseUnit,
		Ingredient: *body.Ingredient, Sold: *body.Product}
	if withHidden {
		d.Hidden = *body.Hidden
	}
	return d, true
}

// CreateProduct creates a card.
func (s *Server) CreateProduct(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, ok := readProduct(w, r, false)
	if !ok {
		return
	}
	created, err := catalogue.CreateProduct(r.Context(), s.orgs.Pool, subject, d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, product(created))
}

// UpdateProduct changes a card, hides it or shows it again.
func (s *Server) UpdateProduct(w http.ResponseWriter, r *http.Request, orgID api.OrgId, productID api.ProductId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, ok := readProduct(w, r, true)
	if !ok {
		return
	}
	updated, err := catalogue.UpdateProduct(r.Context(), s.orgs.Pool, subject, catalogueID(productID), d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, product(updated))
}

// DeleteProduct deletes a card used nowhere.
func (s *Server) DeleteProduct(w http.ResponseWriter, r *http.Request, orgID api.OrgId, productID api.ProductId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := catalogue.DeleteProduct(r.Context(), s.orgs.Pool, subject, catalogueID(productID)); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func recipe(r catalogue.Recipe) api.Recipe {
	out := api.Recipe{ProductId: r.ProductID.Bytes, BaseUnit: api.RecipeBaseUnit(r.BaseUnit),
		Lines: make([]api.RecipeLine, 0, len(r.Lines))}
	if r.Yield != "" {
		y := r.Yield
		out.Yield = &y
	}
	if r.Minutes != "" {
		m := r.Minutes
		out.Minutes = &m
	}
	for _, l := range r.Lines {
		out.Lines = append(out.Lines, api.RecipeLine{InputProductId: l.InputID.Bytes, InputName: l.InputName,
			BaseUnit: api.RecipeLineBaseUnit(l.BaseUnit), Quantity: l.Quantity, PerOne: l.PerOne})
	}
	return out
}

// GetRecipe answers a card's recipe.
func (s *Server) GetRecipe(w http.ResponseWriter, r *http.Request, orgID api.OrgId, productID api.ProductId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := catalogue.ReadRecipe(r.Context(), s.orgs.Pool, subject, catalogueID(productID))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, recipe(got))
}

// SaveRecipe saves a card's recipe whole.
func (s *Server) SaveRecipe(w http.ResponseWriter, r *http.Request, orgID api.OrgId, productID api.ProductId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.RecipeDraft
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil || body.Lines == nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := catalogue.RecipeDraft{Lines: make([]catalogue.LineDraft, 0, len(body.Lines))}
	if body.Yield != nil {
		d.Yield = *body.Yield
	}
	if body.Minutes != nil {
		d.Minutes = *body.Minutes
	}
	for _, l := range body.Lines {
		d.Lines = append(d.Lines, catalogue.LineDraft{InputID: catalogueID(l.InputProductId), Quantity: l.Quantity,
			Unit: string(l.Unit)})
	}
	saved, err := catalogue.SaveRecipe(r.Context(), s.orgs.Pool, subject, catalogueID(productID), d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, recipe(saved))
}

func priceRow(r catalogue.PriceRow) api.PriceRow {
	out := api.PriceRow{Kind: api.PriceRowKind(r.Kind), StartsOn: openapi_types.Date{Time: r.StartsOn}}
	if r.Price != "" {
		p := r.Price
		out.Price = &p
	}
	return out
}

func pointPrices(p catalogue.PointPrices) api.PointPrices {
	out := api.PointPrices{ProductId: p.ProductID.Bytes, PointId: p.PointID.Bytes,
		Today: openapi_types.Date{Time: p.Today}, History: make([]api.PriceRow, 0, len(p.History))}
	if p.External != nil {
		r := priceRow(*p.External)
		out.External = &r
	}
	if p.Internal != nil {
		r := priceRow(*p.Internal)
		out.Internal = &r
	}
	for _, r := range p.History {
		out.History = append(out.History, priceRow(r))
	}
	return out
}

// GetProductPrices answers a card's prices at a point, with their history.
func (s *Server) GetProductPrices(w http.ResponseWriter, r *http.Request, orgID api.OrgId, productID api.ProductId,
	pointID api.PointId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := catalogue.Prices(r.Context(), s.orgs.Pool, subject, catalogueID(productID), catalogueID(pointID),
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, pointPrices(got))
}

// SetProductPrice sets a card's external or internal price at a point from today.
func (s *Server) SetProductPrice(w http.ResponseWriter, r *http.Request, orgID api.OrgId, productID api.ProductId,
	pointID api.PointId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.PriceChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil || !body.Kind.Valid() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	price := ""
	if body.Price != nil {
		price = *body.Price
		if price == "" {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodePriceAmount)
			return
		}
	}
	got, err := catalogue.SetPrice(r.Context(), s.orgs.Pool, subject, catalogueID(productID), catalogueID(pointID),
		string(body.Kind), price, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, pointPrices(got))
}
