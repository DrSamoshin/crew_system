// Package feature holds the feature flags: one constant per feature.
//
// A flag is the boundary of a feature, not configuration: it changes only with a deploy. A feature
// built in parts starts with its flag false and is released by the change that sets it true. Flags
// are never deleted; the list below is the history of features.
//
// Code does not read the constants directly. It receives a Flags value: production passes
// Production(), and tests build Flags with the features they need turned on, so a feature still
// hidden in production is tested all along.
package feature

// SignIn is the sign_in flag: signing in with Google and Apple, sessions, the audit record of
// every write and the command granting the first platform Administrator. Story #71.
// Declared false 2026-12-13; released 2026-12-14 (#80).
const SignIn = true

// Orgs is the orgs flag: registering an organisation by invitation, the access check, choosing
// an organisation, and the platform's list of organisations with deactivating and reactivating
// them. Story #81. Declared false 2026-12-13; released 2026-12-14 (#92).
const Orgs = true

// PlatformAdmin is the platform_admin flag: administrators appointing and removing other
// administrators, and reading the audit log of every organisation. Story #93. Declared false
// 2026-12-13; released 2026-12-14 (#99).
const PlatformAdmin = true

// Points is the points flag: points with a timezone, an opening date and opening hours that have a
// history, and closing them. Story #100. Declared false 2026-12-13; released 2026-12-14 (#106).
const Points = true

// Settings is the settings flag: the organisation's name and its vacation norm, changed from a date
// with a history. Story #107. Declared false 2026-12-13; released 2026-12-14 (#111).
const Settings = true

// Roles is the roles flag: an organisation's roles assembled from rights with default pay; Owner
// fixed; roles with a history archived. Story #112. Declared false 2026-12-13; released
// 2026-12-14 (#117).
const Roles = true

// Staff is the staff flag: an organisation's employees, the roles given to them with pay, points
// and a salary schedule, changing and ending them, and linking a user by invitation. Story #118.
// Declared false 2026-12-13; released 2026-12-15 (#128).
const Staff = true

// Shifts is the shifts flag: managers arranging employees on a point's days, with defaults from the
// point's hours, and recording what actually happened. Story #129. Declared false 2026-12-13;
// released 2026-12-15 (#139).
const Shifts = true

// Payroll is the payroll flag: each employee's monthly payroll in three parts charged to points,
// the organisation's payroll and each point's labour with shared costs distributed by working days,
// and the CSV export. Story #140. Declared false 2026-12-13; released 2026-12-15 (#148).
const Payroll = true

// Absences is the absences flag: paid and unpaid vacation and sick leave, dates by absences.edit
// and money by payroll.edit, the vacation balance and the suggested amount. Story #149. Declared
// false 2026-12-13; released 2026-12-15 (#158).
const Absences = true

// Calendar is the calendar flag: an employee's calendar and My calendar (salary days, shifts,
// absences and events) and the events managers create in it. Story #159. Declared false 2026-12-13;
// released 2026-12-15 (#166).
const Calendar = true

// PayrollParts is the payroll_parts flag: a point-level reader sees only their points' part of an
// employee's calculation and opens only employees with pay charged to their points, and the shared
// costs of a month in which no point has a working day show in the organisation's payroll as a line
// of their own. Story #283. Declared false 2026-12-15 (#284); released 2026-12-15 (#289).
const PayrollParts = true

// PayOneWay is the pay_one_way flag: a role's default pay and an employee's role carry a salary or
// an hourly rate, never both; the API refuses both. Story #322. Declared false 2026-12-19 (#323);
// released 2026-12-19 (#326).
const PayOneWay = true

// AbsenceClearsShifts is the absence_clears_shifts flag: saving an absence over days with scheduled
// assignments clears them in the same action (one already started becomes missed, a later one is
// deleted) instead of being refused. Story #327. Declared false 2026-12-19 (#328); released
// 2026-12-19 (#332).
const AbsenceClearsShifts = true

// MyVacationBalance is the my_vacation_balance flag: an employee sees their own vacation balance
// (accrued, used, left) in Mine, with no right. Story #333. Declared false 2026-12-19 (#334);
// released 2026-12-19 (#337).
const MyVacationBalance = true

// Landing is the landing flag: a platform administrator lands in Platform administration; entering
// an organisation, an owner lands in Points and anybody else in the first section they may see, or
// Mine when that is all they have. Story #338. Declared false 2026-12-19 (#339);
// released 2026-12-19 (#342).
const Landing = true

// Languages is the languages flag: the web client in English and Russian, chosen in the browser,
// with dates, numbers and money following the language; every answer of the server that is not a
// success is a code with parameters. Story #350. Declared false 2026-12-19 (#351); released
// 2026-12-20 (#361).
const Languages = true

// Currency is the currency flag: the web formats every amount with the deployment's currency, which
// /v1/me/organisations answers from the backend's configuration. Story #376. Declared false
// 2026-12-19 (#377); released 2026-12-19 (#380).
const Currency = true

// Me is the me flag: GET /v1/me answers the signed-in user's id and display name, and the web shows
// the name and its initials in the user menu. Story #381. Declared false 2026-12-19 (#382);
// released 2026-12-19 (#385).
const Me = true

// MeEmail is the me_email flag: GET /v1/me also answers the signed-in user's email, absent when the
// provider gave none, and the page for a user with access to no organisation names the account:
// "Signed in as <email>". Story #402. Declared false 2026-12-19 (#403); released 2026-12-19 (#406).
const MeEmail = true

// PointCloseNamesEmployee is the point_close_names_employee flag: a refused closing of a point names
// each shift in the way by its day, time and the employee's name. Story #415. Declared false
// 2026-12-19 (#416); released 2026-12-19 (#419).
const PointCloseNamesEmployee = true

// ScheduleDetails is the schedule_details flag: a future shift's times change in one operation; the
// point's week carries each employee's events, absence kinds for a reader with absences.view and
// hourly rates for a reader with payroll.view; the schedule's point cards show today's people on
// shift or the opening date; an empty week's "+ Assign" opens the assigning dialog. Story #433.
// Declared false 2026-12-20 (#434); released 2026-12-20 (#441).
const ScheduleDetails = true

// AuditFilters is the audit_filters flag: the platform audit log's filters apply with no Apply
// button — a list or the period on choosing, the target on Enter or on leaving it; the target is a
// row id matched exactly; who acted is a searchable list of the users with records in the log within
// the chosen organisation, read by an API read of its own, and the actions are a list read the same
// way (#477); a record's target or who acted sets that filter. Story #460. Declared false 2026-12-20 (#461); released 2026-12-20 (#464).
const AuditFilters = true

// DeleteEmployee is the delete_employee flag: an employee who has never held a role (one created by
// mistake) is deleted from the employee card instead of dismissed; their invitations go with them, a
// linked user loses only this organisation, and the deletion is recorded in the audit log.
// Story #492. Declared false 2026-12-20 (#493); released 2026-12-20 (#496).
const DeleteEmployee = true

// ShiftsEveryPay is the shifts_every_pay flag: every working day is a shift assignment under any
// role, paid or not — a salary, an hourly rate, a rate per shift, or no pay; a role carries one form
// of pay at most. A rate per shift pays the full rate for each assignment that is not missed,
// charged to the shift's point; a salary is reduced only by absences, by calendar days, and charged
// to the points of its shifts. The weekly schedule of a salary and the rule that a shift may not
// overlap salary hours go. Story #504. Declared false 2026-12-20 (#505); released 2026-12-21 (#518).
const ShiftsEveryPay = true

// ScheduleAllPoints is the schedule_all_points flag: the menu's Schedule opens the week of every
// point where the person holds shifts in one list of employees, replacing the screen with a card for
// each point; each shift names its point and stays on its point's clock, and assigning chooses the
// point first. Story #557. Declared false 2026-12-25 (#558); released 2026-12-25 (#563).
const ScheduleAllPoints = true

// ScheduleOneRole is the schedule_one_role flag: a choice of role beside the choice of point, "All
// roles" first, in the schedule of all points and of one; with a role chosen only the employees
// holding it stay, with all their shifts, and assigning fills in the chosen role. Story #615.
// Declared false 2026-12-25 (#617); released 2026-12-25 (#620).
const ScheduleOneRole = true

// Costs is the costs flag: an organisation's one-off and recurring costs, of a point or shared,
// with their categories. Story #573. Declared false 2026-12-25 (#574); released 2026-12-25 (#585).
const Costs = true

// Equipment is the equipment flag: the equipment an organisation bought, where each item stands (a
// point or shared) and since when, and what it costs a month as its price is written off. Story
// #586. Declared false 2026-12-25 (#587); released 2026-12-26 (#599).
const Equipment = true

// MonthReport is the month_report flag: the month report — for any month, each point's labour,
// costs and equipment write-off, its share of the shared costs and what it cost, and the
// organisation's totals, also by category. Story #600. Declared false 2026-12-25 (#601); released
// 2026-12-26 (#606). Since #1317 the profit of the month (month_economics) stands in its place.
const MonthReport = true

// CostPointsOffered is the cost_points_offered flag: whoever enters costs is offered every point
// they may enter them for, with its closing date, with or without points.view. Story #656.
// Declared false 2026-12-25 (#657); released 2026-12-26 (#660).
const CostPointsOffered = true

// Claude is the claude flag: a user holding the claude right connects Claude (the Claude
// application or Claude Code), which reads their organisation under their rights through the MCP
// server at /mcp, authorised with OAuth; connections are seen and disconnected in My Claude and on
// an employee's card. While it is off /mcp, /oauth/* and /.well-known/oauth-* are not served.
// Story #689. Declared false 2026-12-26 (#690); released 2026-12-26 (#703).
const Claude = true

// PayTaxes is the pay_taxes flag: pay is entered as take-home, and the organisation's own list of
// average tax rates on pay, in force from a month and kept in Settings, adds the taxes withheld from
// pay and paid on top to the month's payroll and its CSV, an employee's calculation and My pay, and
// the month report's labour. A month with no list in force looks as without this feature. Story
// #737. Declared false 2026-12-26 (#738); released 2026-12-27 (#748).
const PayTaxes = true

// Catalogue is the catalogue flag: the organisation's catalogue — categories and one card for
// everything it handles, with the Ingredient and Product marks and a base unit, a card's recipe, and
// its external and internal prices at each point with their history, the material cost and the
// production price; the rights org.catalog and point.prices and the Catalogue screens. Story #763.
// Declared false 2026-12-27 (#764); released 2026-12-27 (#774).
const Catalogue = true

// Stock is the stock flag: every point's stock kept in batches by price — balances, supplies that
// come in at what was paid and may be cancelled, deduction oldest first, correcting a batch's
// price and counts that write their differences; the rights point.stock and point.inventory and
// the Stock screens. Story #775. Declared false 2026-12-27 (#776); released 2026-12-27 (#789).
const Stock = true

// OrdersToStock is the orders_to_stock flag: a point's three order types — on site, takeaway, to
// stock — set on its card and when it is created; a point with "to stock" opens orders with products
// and planned quantities and completes them with what was made, ingredients leaving by recipe and
// the products entering at their material cost with the internal price of the moment; a completed
// one may be cancelled under conditions. Story #791. Declared false 2026-12-27 (#792); released
// 2026-12-27 (#802).
const OrdersToStock = true

// Shipments is the shipments flag: requests, orders to ship, shipments between points and deliveries
// to a guest — a point asks another for goods and the asked point accepts, which opens an order to
// ship, or declines; a guest's request is written down by staff and nothing is paid on it; open
// orders reserve what they take and To make reads them; completing an order makes its shipment, and
// a guest's order is paid when it is completed; the receiver accepts what came at the order's sum;
// an order is shipped again or refunded. Story #803. Declared false 2026-12-27 (#804); released
// 2026-12-28 (#818).
const Shipments = true

// IngredientsReport is the ingredients_report flag: ingredients and a workshop's profit in the
// month report — Ingredients, goods that left a point's stock for good at cost (count differences
// and deliveries to guests), between labour and costs, with the date of the last count and the
// products taken at no price; under the costs, what the points earned so far and the profit of a
// point that works to stock and does not sell to guests, before and after distribution; Claude's
// month report answers the same. Story #819. Declared false 2026-12-27 (#820); released 2026-12-28
// (#825). Replaced by the profit of the month (month_economics) in #1317; nothing reads the flag since.
const IngredientsReport = true

// PackContents is the pack_contents flag: a card in pieces may say what is inside one piece —
// 1000 g, 330 ml, 20 pieces — or leave it empty; it is set when the card is added and changed on the card at
// any time, also when its unit is locked, and only fills in how much comes out of a conversion.
// Story #985. Declared false 2026-12-29 (#987); released 2026-12-29 (#991).
const PackContents = true

// Conversion is the conversion flag: one ingredient at a point becomes another — a pack opened,
// beans poured into the grinder; one balance goes down by the batches walked and the other comes in
// at that sum as an arrival, never above what is available, today or earlier, cancelled and never
// edited; Convert on the stock of a point and on a product at a point, and conversions in what came
// and went. Story #986. Declared false 2026-12-29 (#992); released 2026-12-29 (#1001).
const Conversion = true

// StockLimits is the stock_limits flag: each point has, for an ingredient, a minimum and an upper
// figure set by whoever holds purchasing.edit there; a product whose available quantity is below
// its minimum is low, and Balances marks it, shows its limits and narrows to it with All / Low; the
// point feature purchasing. Story #1011. Declared false 2026-12-29 (#1013); released 2026-12-29 (#1020).
const StockLimits = true

// Restocking is the restocking flag: a point asks for what is low in a restock request, saying what
// it needs and not from whom; whoever holds purchasing.edit sees the waiting lines of all their
// points in Purchasing and decides each: from a point, ordered (then received as a supply with
// Receive) or declined; what is coming is shown beside what is low, and limits are kept for a whole
// point on the Limits screen. Story #1012. Declared false 2026-12-29 (#1021); released 2026-12-30
// (#1040).
const Restocking = true

// Consumables is the consumables flag: a card may carry the third mark, Consumable — a cup, a lid,
// a napkin that an order uses up without being part of the product; it lives in stock as an
// ingredient does, a product's card says which consumables go with it for each type of order, they
// leave stock when the order is completed and are in the price of nothing. Story #1097. Declared
// false 2026-12-30 (#1098); released 2026-12-30 (#1138).
const Consumables = true

// DiscountsAndTags is the discounts_and_tags flag: the organisation keeps two lists in its
// settings, with settings.edit: discounts (a name and a percentage or a sum) and tags for orders,
// the lists the till chooses from. Story #1099. Declared false 2026-12-30 (#1100); released 2026-12-30
// (#1139).
const DiscountsAndTags = true

// Sales is the sales flag: guests' orders on site, to go and by delivery, written when the guest
// pays, in progress and then completed; a discount on a line or on the whole order, tags and a
// comment; refunds with an optional reason; a guest's request that may be paid at once; the new
// point feature sales, apart from stock; deliveries to guests move from Stock to Sales; a product
// without a recipe is sold; sales to guests in the month report. Story #1101. Declared false
// 2026-12-30 (#1102); released 2026-12-31 (#1140).
const Sales = true

// LimitsTabAndCard is the limits_tab_and_card flag: the limits of a point's stock are set in the
// Stock tab Limits, which replaces the page opened from Purchasing, and those of one product at
// every point on its catalogue card. Story #1229. Declared false 2026-12-31 (#1230);
// released 2026-12-31 (#1236).
const LimitsTabAndCard = true

// CatalogueCardClear is the catalogue_card_clear flag: each thing is said once on a catalogue card
// — the recipe has quantities only and no choice of a point, the details have the time to make and
// a list of what the card goes into, and the internal price is shown only where there can be one.
// Story #1244. Declared false 2026-12-31 (#1245); released 2026-12-31 (#1250).
const CatalogueCardClear = true

// SelectOwnList is the select_own_list flag: every drop-down list of the application opens a list
// of its own in place of the browser's, with search for what the organisation has and for the long
// lists of the system. Web only: nothing in the backend reads it. Story #1252. Declared false
// 2026-12-31 (#1253); released 2026-12-31 (#1257).
const SelectOwnList = true

// CatalogueListScrolls is the catalogue_list_scrolls flag: the catalogue's list scrolls inside its
// block on a desktop, under the title, the search with the filters and the head of the table; on a
// phone the search and the filters stay at the top and the cards scroll under them. Web only. Story
// #1265, of a single task: declared true and released 2026-12-31 (#1266).
const CatalogueListScrolls = true

// MonthEconomics is the month_economics flag: for any month the net profit of the organisation and of
// each point, line by line in one table, with what discounts took off by name, common costs divided by
// opening hours, the tax and the card fee, in place of the month report's tables "By point" and "What
// the points earned", removed with the release. Story #1311. Declared false 2026-12-31 (#1312); released
// 2026-12-31 (#1317).
const MonthEconomics = true

// VAT is the vat flag: an organisation pays VAT or not from a month to come, costs, equipment, supplies and products are
// entered with a rate, and VAT is a line of its own in the profit of a month; one that does not pay it sees nothing but
// the setting. Story #1318. Declared false 2026-12-31 (#1319); released 2026-12-31 (#1323).
const VAT = true

// CategoryFields is the category_fields flag: a category gives its products optional fields — one value,
// several values or a number — kept on a card of its own; they are filled in on a card, found by the
// search and the filters in the catalogue and in the balances of a point, and a new card is made from a
// similar one. Story #1331. Declared false 2026-12-31 (#1332); released 2026-12-31 (#1335).
const CategoryFields = true

// Flags is the set of features a component runs with.
type Flags struct {
	SignIn                  bool
	Orgs                    bool
	PlatformAdmin           bool
	Points                  bool
	Settings                bool
	Roles                   bool
	Staff                   bool
	Shifts                  bool
	Payroll                 bool
	Absences                bool
	Calendar                bool
	PayrollParts            bool
	PayOneWay               bool
	AbsenceClearsShifts     bool
	MyVacationBalance       bool
	Landing                 bool
	Languages               bool
	Currency                bool
	Me                      bool
	MeEmail                 bool
	PointCloseNamesEmployee bool
	ScheduleDetails         bool
	AuditFilters            bool
	DeleteEmployee          bool
	ShiftsEveryPay          bool
	ScheduleAllPoints       bool
	ScheduleOneRole         bool
	Costs                   bool
	Equipment               bool
	MonthReport             bool
	CostPointsOffered       bool
	Claude                  bool
	PayTaxes                bool
	Catalogue               bool
	Stock                   bool
	OrdersToStock           bool
	Shipments               bool
	IngredientsReport       bool
	PackContents            bool
	Conversion              bool
	StockLimits             bool
	Restocking              bool
	Consumables             bool
	DiscountsAndTags        bool
	Sales                   bool
	LimitsTabAndCard        bool
	CatalogueCardClear      bool
	SelectOwnList           bool
	CatalogueListScrolls    bool
	MonthEconomics          bool
	VAT                     bool
	CategoryFields          bool
}

// Production returns the flags as declared in the constants above.
func Production() Flags {
	return Flags{
		SignIn:                  SignIn,
		Orgs:                    Orgs,
		PlatformAdmin:           PlatformAdmin,
		Points:                  Points,
		Settings:                Settings,
		Roles:                   Roles,
		Staff:                   Staff,
		Shifts:                  Shifts,
		Payroll:                 Payroll,
		Absences:                Absences,
		Calendar:                Calendar,
		PayrollParts:            PayrollParts,
		PayOneWay:               PayOneWay,
		AbsenceClearsShifts:     AbsenceClearsShifts,
		MyVacationBalance:       MyVacationBalance,
		Landing:                 Landing,
		Languages:               Languages,
		Currency:                Currency,
		Me:                      Me,
		MeEmail:                 MeEmail,
		PointCloseNamesEmployee: PointCloseNamesEmployee,
		ScheduleDetails:         ScheduleDetails,
		AuditFilters:            AuditFilters,
		DeleteEmployee:          DeleteEmployee,
		ShiftsEveryPay:          ShiftsEveryPay,
		ScheduleAllPoints:       ScheduleAllPoints,
		ScheduleOneRole:         ScheduleOneRole,
		Costs:                   Costs,
		Equipment:               Equipment,
		MonthReport:             MonthReport,
		CostPointsOffered:       CostPointsOffered,
		Claude:                  Claude,
		PayTaxes:                PayTaxes,
		Catalogue:               Catalogue,
		Stock:                   Stock,
		OrdersToStock:           OrdersToStock,
		Shipments:               Shipments,
		IngredientsReport:       IngredientsReport,
		PackContents:            PackContents,
		Conversion:              Conversion,
		StockLimits:             StockLimits,
		Restocking:              Restocking,
		Consumables:             Consumables,
		DiscountsAndTags:        DiscountsAndTags,
		Sales:                   Sales,
		LimitsTabAndCard:        LimitsTabAndCard,
		CatalogueCardClear:      CatalogueCardClear,
		SelectOwnList:           SelectOwnList,
		CatalogueListScrolls:    CatalogueListScrolls,
		MonthEconomics:          MonthEconomics,
		VAT:                     VAT,
		CategoryFields:          CategoryFields,
	}
}
