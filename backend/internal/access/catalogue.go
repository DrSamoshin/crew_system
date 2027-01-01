// Package access answers every access question with one function: does this subject hold right X
// on resource Y. Roles are loaded once per request, right after authentication, and the check
// runs in memory at the start of every service operation. A resource outside the subject's
// access is not found, so the existence of another business's data is not disclosed.
//
// Rights come only from role_rights rows: Owner holds every org.* and point.* right because the
// rows are written with the role when an organisation is registered.
//
// See docs/operations/access/rights-and-roles.md.
package access

import (
	"slices"
	"strings"
)

// Level is where a right acts and where a role is bound: the platform, an organisation or a
// point.
type Level int

// The three levels.
const (
	Platform Level = iota + 1
	Org
	Point
)

// Right is a constant of the catalogue: `<level>.<feature>.<view|edit>`.
type Right string

// The catalogue: every right there is — the first feature's, then catalog, prices, stock,
// inventory and purchasing of the stock block, then sales. Each feature has view and edit, except audit and claude, which have view only. A new right appears only with the documentation of the
// feature that needs it.
const (
	PlatformOrgsView   Right = "platform.orgs.view"
	PlatformOrgsEdit   Right = "platform.orgs.edit"
	PlatformAdminsView Right = "platform.admins.view"
	PlatformAdminsEdit Right = "platform.admins.edit"
	PlatformAuditView  Right = "platform.audit.view"

	OrgPointsView       Right = "org.points.view"
	OrgPointsEdit       Right = "org.points.edit"
	OrgSettingsView     Right = "org.settings.view"
	OrgSettingsEdit     Right = "org.settings.edit"
	OrgRolesView        Right = "org.roles.view"
	OrgRolesEdit        Right = "org.roles.edit"
	OrgStaffView        Right = "org.staff.view"
	OrgStaffEdit        Right = "org.staff.edit"
	OrgAbsencesView     Right = "org.absences.view"
	OrgAbsencesEdit     Right = "org.absences.edit"
	OrgEventsView       Right = "org.events.view"
	OrgEventsEdit       Right = "org.events.edit"
	OrgPayrollView      Right = "org.payroll.view"
	OrgPayrollEdit      Right = "org.payroll.edit"
	OrgCostsView        Right = "org.costs.view"
	OrgCostsEdit        Right = "org.costs.edit"
	OrgClaudeView       Right = "org.claude.view"
	OrgCatalogView      Right = "org.catalog.view"
	OrgCatalogEdit      Right = "org.catalog.edit"
	PointStaffView      Right = "point.staff.view"
	PointStaffEdit      Right = "point.staff.edit"
	PointShiftsView     Right = "point.shifts.view"
	PointShiftsEdit     Right = "point.shifts.edit"
	PointPayrollView    Right = "point.payroll.view"
	PointPayrollEdit    Right = "point.payroll.edit"
	PointCostsView      Right = "point.costs.view"
	PointCostsEdit      Right = "point.costs.edit"
	PointClaudeView     Right = "point.claude.view"
	PointPricesView     Right = "point.prices.view"
	PointPricesEdit     Right = "point.prices.edit"
	PointStockView      Right = "point.stock.view"
	PointStockEdit      Right = "point.stock.edit"
	PointInventoryView  Right = "point.inventory.view"
	PointInventoryEdit  Right = "point.inventory.edit"
	PointPurchasingView Right = "point.purchasing.view"
	PointPurchasingEdit Right = "point.purchasing.edit"
	PointSalesView      Right = "point.sales.view"
	PointSalesEdit      Right = "point.sales.edit"
)

// FeatureCosts is the costs feature of the catalogue: costs, equipment and what a month cost, in
// the scope. Its rights are offered only while the costs flag is on.
// See docs/operations/access/rights-and-roles.md#features-of-the-first-release.
const FeatureCosts = "costs"

// FeatureClaude is the claude feature of the catalogue: connecting Claude, which then reads the
// organisation under the user's other rights. It has view only, like audit. Its rights are offered
// only while the claude flag is on.
// See docs/operations/access/rights-and-roles.md#features-of-the-first-release.
const FeatureClaude = "claude"

// FeatureCatalog is the catalog feature of the catalogue: products, categories and recipes, at the
// organisation. Its rights are offered only while the catalogue flag is on.
// See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
const FeatureCatalog = "catalog"

// FeaturePrices is the prices feature of the catalogue: costs, batch prices, internal prices and
// sums between points, at a point; edit sets external and internal prices and corrects a batch's
// price. Its rights are offered only while the catalogue flag is on.
// See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
const FeaturePrices = "prices"

// FeatureStock is the stock feature of the catalogue, at a point: balances and reserves, supplies,
// orders to stock, requests, shipments and deliveries — quantities. Its rights are offered only while
// the stock flag is on. See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
const FeatureStock = "stock"

// FeatureInventory is the inventory feature of the catalogue, at a point: counts and their
// differences; edit counts and applies. Its rights are offered only while the stock flag is on.
// See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
const FeatureInventory = "inventory"

// FeaturePurchasing is the purchasing feature of the catalogue, at a point: the restock requests of the
// point and what was decided; edit decides them and sets limits. Its rights are offered only while the
// stock_limits flag is on. See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue and
// docs/operations/supply/restocking.md#rights.
const FeaturePurchasing = "purchasing"

// FeatureSales is the sales feature of the catalogue, at a point: the orders of guests and for other
// points and what they brought, and what others ask of the point; edit takes orders and payment, chooses discounts and
// tags, completes, refunds, and accepts and declines requests. It is apart from stock: it grants no balances and no costs. Its rights
// are offered only while the sales flag is on.
// See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
const FeatureSales = "sales"

// catalogue is every right and the level it acts on.
var catalogue = map[Right]Level{
	PlatformOrgsView:    Platform,
	PlatformOrgsEdit:    Platform,
	PlatformAdminsView:  Platform,
	PlatformAdminsEdit:  Platform,
	PlatformAuditView:   Platform,
	OrgPointsView:       Org,
	OrgPointsEdit:       Org,
	OrgSettingsView:     Org,
	OrgSettingsEdit:     Org,
	OrgRolesView:        Org,
	OrgRolesEdit:        Org,
	OrgStaffView:        Org,
	OrgStaffEdit:        Org,
	OrgAbsencesView:     Org,
	OrgAbsencesEdit:     Org,
	OrgEventsView:       Org,
	OrgEventsEdit:       Org,
	OrgPayrollView:      Org,
	OrgPayrollEdit:      Org,
	OrgCostsView:        Org,
	OrgCostsEdit:        Org,
	OrgClaudeView:       Org,
	OrgCatalogView:      Org,
	OrgCatalogEdit:      Org,
	PointStaffView:      Point,
	PointStaffEdit:      Point,
	PointShiftsView:     Point,
	PointShiftsEdit:     Point,
	PointPayrollView:    Point,
	PointPayrollEdit:    Point,
	PointCostsView:      Point,
	PointCostsEdit:      Point,
	PointClaudeView:     Point,
	PointPricesView:     Point,
	PointPricesEdit:     Point,
	PointStockView:      Point,
	PointStockEdit:      Point,
	PointInventoryView:  Point,
	PointInventoryEdit:  Point,
	PointPurchasingView: Point,
	PointPurchasingEdit: Point,
	PointSalesView:      Point,
	PointSalesEdit:      Point,
}

// Catalogue returns every right of the catalogue.
func Catalogue() []Right {
	out := make([]Right, 0, len(catalogue))
	for r := range catalogue {
		out = append(out, r)
	}
	return out
}

// LevelOf returns the level a right acts on, and false for a string that is not a right.
func LevelOf(r Right) (Level, bool) {
	l, ok := catalogue[r]
	return l, ok
}

// FeatureOf returns the feature a right belongs to: the middle part of
// `<level>.<feature>.<view|edit>`.
func FeatureOf(r Right) string {
	parts := strings.Split(string(r), ".")
	if len(parts) != 3 {
		return ""
	}
	return parts[1]
}

// implied returns the rights that also grant r: `edit` includes `view`, the only dependency
// between rights.
func implied(r Right) []Right {
	out := []Right{r}
	if feature, ok := strings.CutSuffix(string(r), ".view"); ok {
		if edit := Right(feature + ".edit"); catalogue[edit] != 0 {
			out = append(out, edit)
		}
	}
	return out
}

// rightSet is a set of rights held in one scope.
type rightSet map[Right]bool

// has reports whether the set grants r, edit including view.
func (s rightSet) has(r Right) bool {
	for _, g := range implied(r) {
		if s[g] {
			return true
		}
	}
	return false
}

// OwnerRights are the rights of an organisation's fixed Owner role: every org.* and point.*
// right of the catalogue, sorted.
func OwnerRights() []Right {
	var out []Right
	for r, level := range catalogue {
		if level == Org || level == Point {
			out = append(out, r)
		}
	}
	slices.Sort(out)
	return out
}

// Feature is one feature of the catalogue at one level, with its rights: view, then edit when it
// has one.
type Feature struct {
	Name   string
	Level  Level
	Rights []Right
}

// Features returns the catalogue grouped by feature, the levels in order — platform, organisation,
// point — and the features of a level by name; callers keep the levels they offer. It is the list
// a role editor offers; the code is
// its only source. See docs/operations/access/memberships.md#a-right-is-a-constant-not-a-table.
func Features() []Feature {
	type key struct {
		level Level
		name  string
	}
	groups := map[key][]Right{}
	for r, level := range catalogue {
		k := key{level, FeatureOf(r)}
		groups[k] = append(groups[k], r)
	}
	out := make([]Feature, 0, len(groups))
	for k, rights := range groups {
		// view sorts after edit by name; view comes first.
		slices.SortFunc(rights, func(a, b Right) int {
			return strings.Compare(string(b), string(a))
		})
		out = append(out, Feature{Name: k.name, Level: k.level, Rights: rights})
	}
	slices.SortFunc(out, func(a, b Feature) int {
		if a.Level != b.Level {
			return int(a.Level) - int(b.Level)
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}
