package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/report"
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

// WithPackContents turns on the pack_contents feature: a card in pieces says what is inside one, taken
// when a card is added or changed and answered with the card and with a product at a point (#989). It
// needs the catalogue (WithCatalogue). See docs/operations/catalog/units.md#what-is-inside-a-pack.
func (s *Server) WithPackContents() *Server {
	s.packContents = true
	return s
}

// WithConsumables turns on the consumables feature: a card may carry the Consumable mark, alone, taken
// when a card is added or changed and answered with it; the list filters by it, and a consumable's
// card says which products it goes with (#1104); in stock it is kept as an ingredient is (#1105). It
// needs the catalogue (WithCatalogue).
// See docs/operations/catalog/consumables.md.
func (s *Server) WithConsumables() *Server {
	s.consumables = true
	return s
}

// WithCatalogueCardClear turns on the catalogue_card_clear feature: a card's answer says the category and
// whether it is hidden of each card it goes into or with (#1246). See docs/web/catalogue.md#a-card.
func (s *Server) WithCatalogueCardClear() *Server {
	s.catalogueCardClear = true
	return s
}

func (s *Server) product(p catalogue.Product) api.Product {
	out := api.Product{Id: p.ID.Bytes, Name: p.Name, CategoryId: p.CategoryID.Bytes, CategoryName: p.CategoryName,
		BaseUnit: api.ProductBaseUnit(p.BaseUnit), Ingredient: p.Ingredient, Product: p.Sold, Hidden: p.Hidden,
		PointsSold: int(p.PointsSold)}
	if p.RecipeYield != "" {
		y := p.RecipeYield
		out.RecipeYield = &y
	}
	if s.packContents && p.ContentQuantity != "" {
		q, u := p.ContentQuantity, api.ProductContentUnit(p.ContentUnit)
		out.ContentQuantity, out.ContentUnit = &q, &u
	}
	if s.consumables {
		c := p.Consumable
		out.Consumable = &c
	}
	if s.vat {
		out.VatRate = economics.RateText(p.VATRate)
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
	if err := s.listCategoryFields(r.Context(), out); err != nil {
		fail(w, r, err)
		return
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
	if err := catalogue.DeleteCategory(r.Context(), s.orgs.Pool, subject, catalogueID(categoryID), s.orgs.Now()); err != nil {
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
		// Consumables is a filter of the consumables feature only.
		if !params.Kind.Valid() || (*params.Kind == api.Consumables && !s.consumables) {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		f.Kind = catalogue.Kind(*params.Kind)
	}
	if params.Hidden != nil {
		f.OnlyHidden = *params.Hidden
	}
	list, err := catalogue.Products(r.Context(), s.orgs.Pool, subject, f, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.Product, 0, len(list))
	for _, p := range list {
		out = append(out, s.product(p))
	}
	if err := s.listFields(r.Context(), out); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// productBody is a card as sent, the marks and hidden as pointers: a body that leaves one out is
// refused rather than read as false. What is inside one piece may be left out: none; so may the
// Consumable mark: false.
type productBody struct {
	Name            string             `json:"name"`
	CategoryID      openapi_types.UUID `json:"category_id"`
	BaseUnit        string             `json:"base_unit"`
	Ingredient      *bool              `json:"ingredient"`
	Product         *bool              `json:"product"`
	Consumable      bool               `json:"consumable"`
	Hidden          *bool              `json:"hidden"`
	ContentQuantity string             `json:"content_quantity"`
	ContentUnit     string             `json:"content_unit"`
	VatRate         *string            `json:"vat_rate"`
	Fields          []api.FieldEntry   `json:"fields"`
}

// readProduct reads a card as sent; what is inside one piece only with the pack_contents feature,
// ignored without it, and so are the fields without category_fields and the
// rate of its sales without vat. The Consumable mark is read always and refused without the consumables feature.
func (s *Server) readProduct(w http.ResponseWriter, r *http.Request, withHidden bool) (catalogue.Draft, bool) {
	var body productBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.Ingredient == nil || body.Product == nil || (withHidden && body.Hidden == nil) {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return catalogue.Draft{}, false
	}
	d := catalogue.Draft{Name: body.Name, CategoryID: catalogueID(body.CategoryID), BaseUnit: body.BaseUnit,
		Ingredient: *body.Ingredient, Sold: *body.Product, Consumables: s.consumables, Consumable: body.Consumable,
		VAT: s.vatEntry(body.VatRate)}
	if withHidden {
		d.Hidden = *body.Hidden
	}
	if s.packContents {
		d.Contents, d.ContentQuantity, d.ContentUnit = true, body.ContentQuantity, body.ContentUnit
	}
	if s.categoryFields {
		d.Fields = fieldEntries(body.Fields)
	}
	return d, true
}

// CreateProduct creates a card.
func (s *Server) CreateProduct(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, ok := s.readProduct(w, r, false)
	if !ok {
		return
	}
	created, err := catalogue.CreateProduct(r.Context(), s.orgs.Pool, subject, d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.product(created))
}

// UpdateProduct changes a card, hides it or shows it again.
func (s *Server) UpdateProduct(w http.ResponseWriter, r *http.Request, orgID api.OrgId, productID api.ProductId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, ok := s.readProduct(w, r, true)
	if !ok {
		return
	}
	updated, err := catalogue.UpdateProduct(r.Context(), s.orgs.Pool, subject, catalogueID(productID), d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.product(updated))
}

// ListCategoryOpenCounts answers the counts of a category that are not applied: they stop deleting it.
func (s *Server) ListCategoryOpenCounts(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	categoryID api.ProductCategoryId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := catalogue.OpenCounts(r.Context(), s.orgs.Pool, subject, catalogueID(categoryID))
	if err != nil {
		fail(w, r, err)
		return
	}
	// The same shape as in the refusal of deleting the category: CategoryOpenCount of the contract.
	writeJSON(w, http.StatusOK, got)
}

// ListProductUses answers where a card is in use now: every place stops deleting it.
func (s *Server) ListProductUses(w http.ResponseWriter, r *http.Request, orgID api.OrgId, productID api.ProductId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := catalogue.Places(r.Context(), s.orgs.Pool, subject, catalogueID(productID))
	if err != nil {
		fail(w, r, err)
		return
	}
	// The same shape as in the refusal of deleting the card: ProductUse of the contract.
	writeJSON(w, http.StatusOK, got)
}

// DeleteProduct deletes a card for good, unless it is in use now.
func (s *Server) DeleteProduct(w http.ResponseWriter, r *http.Request, orgID api.OrgId, productID api.ProductId) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := catalogue.DeleteProduct(r.Context(), s.orgs.Pool, subject, catalogueID(productID), s.orgs.Now()); err != nil {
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

// opt is an optional figure: nil when it is empty.
func opt(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// deref is the text of an optional string, empty when absent.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func namedCards(list []catalogue.Named) []api.NamedCard {
	out := make([]api.NamedCard, 0, len(list))
	for _, n := range list {
		out = append(out, api.NamedCard{Id: n.ID.Bytes, Name: n.Name})
	}
	return out
}

// cardUses are the cards another goes into or with: with the catalogue_card_clear feature each says its
// category's name and whether it is hidden, without it the id and the name only (#1246).
func (s *Server) cardUses(list []catalogue.Use) []api.CardUse {
	out := make([]api.CardUse, 0, len(list))
	for _, u := range list {
		use := api.CardUse{Id: u.ID.Bytes, Name: u.Name}
		if s.catalogueCardClear {
			use.CategoryName, use.Hidden = &u.CategoryName, &u.Hidden
		}
		out = append(out, use)
	}
	return out
}

func (s *Server) productCard(c catalogue.Card) api.ProductCard {
	out := api.ProductCard{Product: s.product(c.Product), RecipeMinutes: opt(c.RecipeMinutes), OnHand: c.OnHand,
		OnHandPoints: int(c.OnHandPoints), GoesInto: s.cardUses(c.GoesInto), Sale: api.ProductCardSale(c.Sale),
		Points: make([]api.PointFigures, 0, len(c.Points))}
	if c.GoesWith != nil {
		with := s.cardUses(c.GoesWith)
		out.GoesWith = &with
	}
	if s.categoryFields {
		fields := cardFields(c.Fields)
		out.Fields = &fields
	}
	if r := c.Recipe; r != nil {
		pr := api.PricedRecipe{Lines: make([]api.PricedRecipeLine, 0, len(r.Lines)), MaterialCost: opt(r.MaterialCost),
			MissingPrices: namedCards(r.MissingPrices), WithoutMinutes: namedCards(r.WithoutMinutes)}
		if r.PointID.Valid {
			id := openapi_types.UUID(r.PointID.Bytes)
			pr.PointId = &id
		}
		for _, l := range r.Lines {
			line := api.PricedRecipeLine{InputProductId: l.InputID.Bytes, InputName: l.InputName,
				BaseUnit: api.PricedRecipeLineBaseUnit(l.BaseUnit), Quantity: l.Quantity, PerOne: l.PerOne,
				Price: opt(l.Price), Cost: opt(l.Cost)}
			if l.PricedBy != "" {
				by := api.PricedRecipeLinePricedBy(l.PricedBy)
				line.PricedBy = &by
			}
			pr.Lines = append(pr.Lines, line)
		}
		out.Recipe = &pr
	}
	for _, f := range c.Points {
		p := api.PointFigures{PointId: f.PointID.Bytes, PointName: f.PointName, CostsPoint: opt(f.CostsPoint),
			MaterialCost: opt(f.MaterialCost), MissingPrices: namedCards(f.MissingPrices),
			ProductionPrice: opt(f.ProductionPrice), WithoutMinutes: namedCards(f.WithoutMinutes),
			ProductionMissing: make([]api.PointFiguresProductionMissing, 0, len(f.ProductionMissing)),
			Minutes:           opt(f.Minutes), Hour: opt(f.Hour), InternalPrice: opt(f.Internal),
			InternalMarkup: opt(f.InternalMarkup), ExternalPrice: opt(f.External), ExternalMarkup: opt(f.ExternalMarkup)}
		for _, m := range f.ProductionMissing {
			p.ProductionMissing = append(p.ProductionMissing, api.PointFiguresProductionMissing(m))
		}
		out.Points = append(out.Points, p)
	}
	return out
}

// GetProductCard opens a card with its recipe priced at a point and its figures at the points.
func (s *Server) GetProductCard(w http.ResponseWriter, r *http.Request, orgID api.OrgId, productID api.ProductId,
	params api.GetProductCardParams) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var point pgtype.UUID
	if params.Point != nil {
		point = catalogueID(*params.Point)
	}
	hourOf := func(ctx context.Context, pointID pgtype.UUID, year int, month time.Month) (decimal.Decimal, bool, error) {
		return report.Hour(ctx, s.orgs.Pool, subject.OrgID, pointID, year, month, s.payTaxes)
	}
	var options []catalogue.CardOption
	if s.ordersToStock {
		options = append(options, catalogue.WithOrdersToStock())
	}
	if s.consumables {
		options = append(options, catalogue.WithConsumables())
	}
	if s.sales {
		options = append(options, catalogue.WithSales())
	}
	if s.categoryFields {
		options = append(options, catalogue.WithFields())
	}
	got, err := catalogue.ReadCard(r.Context(), s.orgs.Pool, subject, catalogueID(productID), point, s.orgs.Now(),
		hourOf, options...)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.productCard(got))
}

// ListEndingPrices answers which of a card's prices would end with the marks and recipe given.
func (s *Server) ListEndingPrices(w http.ResponseWriter, r *http.Request, orgID api.OrgId, productID api.ProductId,
	params api.ListEndingPricesParams) {
	subject := s.catalogueSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := catalogue.EndingPrices(r.Context(), s.orgs.Pool, subject, catalogueID(productID), params.Ingredient,
		params.Product, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.EndingPrice, 0, len(got))
	for _, e := range got {
		out = append(out, api.EndingPrice{PointId: e.PointID.Bytes, PointName: e.PointName,
			Kind: api.EndingPriceKind(e.Kind), Price: opt(e.Price)})
	}
	writeJSON(w, http.StatusOK, out)
}
