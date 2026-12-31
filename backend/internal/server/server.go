// Package server implements the HTTP API generated from api/openapi.yaml, the health probes,
// and serves the web.
package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/claude"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// Pinger reports whether the database answers.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Server implements api.ServerInterface.
type Server struct {
	db      Pinger
	version string
	signIn  SignIn
	orgs    *Orgs
	// platformAdmin turns on the administrators endpoints (the platform_admin feature).
	platformAdmin bool
	// settings turns on the organisation settings endpoints (the settings feature).
	settings bool
	// payTaxes turns on the pay_taxes feature: the lists of taxes on pay in the settings and the
	// taxes in the payroll.
	payTaxes bool
	// monthEconomics turns on the month_economics feature: what is common is divided by the points'
	// opening hours in the payroll, the month report and the hour of a point (#1312).
	monthEconomics bool
	// vat turns on the vat feature: the VAT of the organisation in the settings, and the rate of a cost, of
	// equipment and of a supply.
	vat bool
	// roles turns on the roles endpoints (the roles feature).
	roles bool
	// staff turns on the employees endpoints (the staff feature).
	staff bool
	// absences turns on the absences endpoints (the absences feature).
	absences bool
	// calendar turns on the events endpoints (the calendar feature).
	calendar bool
	// points turns on the points endpoints (the points feature).
	points bool
	// shifts turns on the shifts endpoints (the shifts feature).
	shifts bool
	// payroll turns on the payroll endpoints (the payroll feature).
	payroll bool
	// payrollParts turns on the payroll_parts feature in the payroll endpoints.
	payrollParts bool
	// payOneWay turns on the pay_one_way feature in the roles and employees endpoints.
	payOneWay bool
	// costs turns on the costs feature: the cost categories endpoints, and in the roles endpoints
	// its rights are offered and given.
	costs bool
	// claude turns on the claude feature: in the roles endpoints its rights are offered and given;
	// the authorisation server's documents and /mcp are served.
	claude bool
	// catalogue turns on the catalogue feature: the product categories and products endpoints, and in
	// the roles endpoints the catalog and prices rights are offered and given.
	catalogue bool
	// stock turns on the stock feature: in the roles endpoints the stock and inventory rights are
	// offered and given, and whoever holds one at a point reads the stock directory and the points
	// they may open in Stock.
	stock bool
	// stockLimits turns on the stock_limits feature: in the roles endpoints the purchasing rights are
	// offered and given (#1015); the limits of a product at a point are set and removed (#1016).
	stockLimits bool
	// limitsTabAndCard turns on the limits_tab_and_card feature: the points of Stock say where the user
	// holds purchasing (#1231); the limits of a product at every point for its catalogue card (#1232).
	limitsTabAndCard bool
	// catalogueCardClear turns on the catalogue_card_clear feature: the category and Hidden of each card a
	// card goes into or with (#1246).
	catalogueCardClear bool
	// categoryFields turns on the category_fields feature: the card of a category, its fields and their
	// values (#1332).
	categoryFields bool
	// restocking turns on the restocking feature: the limits of a point for the Limits screen (#1031).
	restocking bool
	// packContents turns on the pack_contents feature: what is inside one piece of a card in pieces,
	// taken and answered by the catalogue and answered by a product at a point (#989).
	packContents bool
	// sales turns on the sales feature: in the roles endpoints the sales rights are offered and given
	// (#1116).
	sales bool
	// discountsAndTags turns on the discounts_and_tags feature: the organisation's lists of discounts
	// (#1111) and of tags (#1112), kept in its settings.
	discountsAndTags bool
	// consumables turns on the consumables feature: the Consumable mark on a card, taken and answered by
	// the catalogue, with the products a consumable goes with on its card (#1104); a consumable kept in
	// stock as an ingredient is (#1105).
	consumables bool
	// conversion turns on the conversion feature: converting one ingredient into another at a point
	// (#994).
	conversion bool
	// ordersToStock: a point's order types, and which points of Stock work with "to stock".
	ordersToStock bool
	// shipments: requests, shipments between points and deliveries to a guest (story #803).
	shipments bool
	// claudeClients checks the application asking to connect Claude and its return address.
	claudeClients claude.Checker
	// equipment turns on the equipment feature: the equipment endpoints.
	equipment bool
	// costPointsOffered turns on the cost_points_offered feature: the points the reader may enter
	// costs for.
	costPointsOffered bool
	// monthReport turns on the month_report feature: the month report.
	monthReport bool
	// ingredientsReport turns on the ingredients_report feature: ingredients in the month report (#821).
	ingredientsReport bool
	// landing turns on the landing feature in the user's access: whether they are an owner.
	landing bool
	// myVacationBalance turns on the user's own vacation balance (the my_vacation_balance feature).
	myVacationBalance bool
	// absenceClearsShifts turns on clearing the assignments in an absence's way (the
	// absence_clears_shifts feature).
	absenceClearsShifts bool
	// currency is the deployment's currency answered with the user's organisations (the currency
	// feature); empty while it is off.
	currency string
	// me turns on GET /v1/me (the me feature).
	me bool
	// meEmail turns on the user's email in GET /v1/me (the me_email feature).
	meEmail bool
	// pointCloseNamesEmployee turns on naming the employee of each shift in the way of closing a
	// point (the point_close_names_employee feature).
	pointCloseNamesEmployee bool
	// scheduleDetails turns on the schedule's details (the schedule_details feature): changing a
	// future shift's times, and the week's events, absence kinds and hourly rates.
	scheduleDetails bool
	// scheduleAllPoints turns on the week of all points (the schedule_all_points feature).
	scheduleAllPoints bool
	// scheduleOneRole turns on the days each role of a week is held (the schedule_one_role feature).
	scheduleOneRole bool
	// auditFilters turns on the audit log's filters (the audit_filters feature): the lists of who
	// acted and of the actions.
	auditFilters bool
	// deleteEmployee turns on deleting an employee who has never held a role (the delete_employee
	// feature).
	deleteEmployee bool
}

var _ api.ServerInterface = (*Server)(nil)

// New returns the API implementation. version is the commit sha of the build.
func New(db Pinger, version string) *Server {
	return &Server{db: db, version: version}
}

// healthTimeout bounds how long the readiness probe waits for the database.
const healthTimeout = 2 * time.Second

// health is the body of both probes. The probes are infrastructure, not part of the contract.
type health struct {
	Status string `json:"status"`
}

// Ready answers 200 when the database answers and 503 otherwise: a pod takes traffic only
// when it is ready.
func (s *Server) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
		slog.WarnContext(ctx, "readiness: database unreachable", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, health{Status: "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, health{Status: "ok"})
}

// Live answers 200 while the process serves requests; it does not touch the database.
func (s *Server) Live(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, health{Status: "ok"})
}

// GetVersion answers the commit sha the binary was built from.
func (s *Server) GetVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, api.Version{Sha: s.version})
}

// Handler routes /v1 to the API, /health to the probes and everything else to web. Every answer
// forbids being shown inside another site (noFraming).
func Handler(s *Server, web http.Handler) http.Handler {
	mux := http.NewServeMux()
	api.HandlerWithOptions(s, api.StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: apierror.InvalidParams,
	})
	mux.HandleFunc("GET /health/ready", s.Ready)
	mux.HandleFunc("GET /health/live", s.Live)
	mux.HandleFunc("/health/", notFound)
	mux.HandleFunc("/v1/", notFound)
	s.claudeRoutes(mux)
	mux.Handle("/", web)
	var h http.Handler = mux
	if s.shipments {
		h = orderReserve(h)
	}
	if s.consumables {
		h = consumablesInStock(h)
	}
	if s.sales {
		h = goodsFromPoints(h)
	}
	if s.monthEconomics {
		h = bothPrices(h)
	}
	if s.vat {
		h = vatInStock(h)
	}
	return noFraming(h)
}

// goodsFromPoints marks every request while the sales feature is on: batches and movements remember goods from
// own points (#1149). See stock.WithSales.
func goodsFromPoints(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(stock.WithSales(r.Context())))
	})
}

// bothPrices marks every request while the month_economics feature is on: goods from own points keep what they
// really cost beside their internal price (#1313). See stock.WithEconomics.
func bothPrices(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(stock.WithEconomics(r.Context())))
	})
}

// vatInStock marks every request while the vat feature is on: a batch answers the rate its price is corrected with
// (#1320). See stock.WithVAT.
func vatInStock(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(stock.WithVAT(r.Context())))
	})
}

// consumablesInStock marks every request while the consumables feature is on: a consumable is kept in
// stock as an ingredient is (#1105). See stock.WithConsumables.
func consumablesInStock(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(stock.WithConsumables(r.Context())))
	})
}

// orderReserve marks every request while the shipments feature is on: the reserve of stock is read from
// open orders (#923). See stock.WithOrderReserve.
func orderReserve(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(stock.WithOrderReserve(r.Context())))
	})
}

// noFraming sets the headers that keep every page of the site out of another site's frame:
// Content-Security-Policy with frame-ancestors only, so nothing else is restricted, and
// X-Frame-Options for older browsers. They are set before next runs, so every path and status,
// errors included, carries them.
func noFraming(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// notFound keeps unknown /v1 and /health paths from reaching the web, which would answer 200.
func notFound(w http.ResponseWriter, r *http.Request) {
	apierror.Write(w, http.StatusNotFound, api.ErrorCodeNotFound)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("write response", "error", err)
	}
}
