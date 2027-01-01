import type { components } from "../api/schema";

export type MyAccess = components["schemas"]["MyAccess"];

/** A section of the side menu and the page it opens. */
export interface Section {
  key: "mine" | "schedule" | "staff" | "payroll" | "organisation" | "platform";
  label: string;
  to: string;
}

// A right is `<level>.<feature>.<view|edit>`; `edit` lists its `view` too, so a section needs only
// the feature. See docs/operations/access/rights-and-roles.md#rights.
function feature(right: string): string {
  return right.split(".")[1] ?? "";
}

/** Every right the user holds in the organisation, whatever its scope. */
function allRights(access: MyAccess): string[] {
  return [
    ...access.rights.map((r) => r.right),
    ...access.points.flatMap((p) => p.rights),
  ];
}

/**
 * The sections of the side menu, in the order of docs/web/_index.md#the-frame, each only when the
 * user holds a right for it. The server checks every action regardless.
 */
export function sections(
  orgId: string,
  access: MyAccess,
  platform: boolean,
): Section[] {
  const org = `/orgs/${orgId}`;
  const held = new Set(allRights(access).map(feature));
  const result: Section[] = [];

  if (access.employee_id !== undefined) {
    result.push({ key: "mine", label: "Mine", to: `${org}/me/calendar` });
  }
  if (held.has("shifts")) {
    // A point is chosen inside the screen, which goes straight to the only point when there is one,
    // so the menu needs no list of points. See docs/web/_index.md#addresses.
    const to = `${org}/schedule`;
    result.push({ key: "schedule", label: "Schedule", to });
  }
  if (held.has("staff")) {
    result.push({ key: "staff", label: "Employees", to: `${org}/staff` });
  }
  if (held.has("payroll")) {
    result.push({ key: "payroll", label: "Payroll", to: `${org}/payroll` });
  }
  const organisation = (["points", "roles", "settings"] as const).find((f) =>
    held.has(f),
  );
  if (organisation !== undefined) {
    result.push({
      key: "organisation",
      label: "Organisation",
      to: `${org}/${organisation}`,
    });
  }
  // `platform` comes with platform.orgs.view; a right only a platform role grants shows one too.
  const platformRole =
    platform ||
    access.rights.some(
      (r) => r.via_platform_role || r.right.startsWith("platform."),
    );
  if (platformRole) {
    result.push({ key: "platform", label: "Platform", to: "/platform" });
  }
  return result;
}

/**
 * Where entering an organisation lands: Mine when that is all the user has, otherwise the first
 * section they may see. See docs/web/sign-in.md#sign-in.
 */
export function landing(list: Section[]): Section | undefined {
  return list.find((s) => s.key !== "mine") ?? list[0];
}

/** A tab of a section: one page of it, shown only with its own right. */
export interface Tab {
  label: string;
  to: string;
  // Active on its own address only, not on the addresses under it.
  end?: boolean;
}

/** A section of the menu built from the mock-ups (the design flag). */
export interface MenuSection {
  key:
    | "mine"
    | "schedule"
    | "sales"
    | "employees"
    | "stock"
    | "catalogue"
    | "economics"
    | "points"
    | "settings"
    | "platform";
  label: string;
  to: string;
  // Settings and Platform stand apart at the bottom of the menu.
  bottom: boolean;
  // Employees, Catalogue and Economics show their views as tabs under the title.
  tabs: Tab[];
}

/**
 * The sections of the menu built from the mock-ups, in the order of docs/web/_index.md#the-frame:
 * Mine, Schedule, Employees, Economics, Points, then Settings and Platform apart at the bottom, each
 * only with its right. There is no Organisation section. A section only groups pages: their
 * addresses stay as the API's. With costs (the costs feature) Economics shows with payroll or
 * costs, each tab with its own right: Profit (the month_economics feature), Payroll, Costs and
 * Equipment (the equipment feature). It opens on Profit for whoever holds costs, and on Payroll
 * otherwise — on Costs without payroll while there is no Profit (docs/web/costs.md). With
 * catalogue (the catalogue feature) Catalogue shows with catalog, its tabs Cards and Categories (docs/web/catalogue.md). With stock
 * (the stock feature) Stock shows after Employees with stock or inventory at any point; its tabs are
 * the chosen point's, so the page draws them (docs/web/stock.md). With purchasing (the restocking feature)
 * Stock shows with purchasing at any point too (#1036). With sales (the sales feature) Sales shows after
 * Schedule with sales at any point; its tabs are the chosen point's (docs/web/sales.md, #1128).
 */
export function menu(
  orgId: string,
  access: MyAccess,
  platform: boolean,
  costs = false,
  report = false,
  equipment = false,
  catalogue = false,
  stock = false,
  purchasing = false,
  sales = false,
): MenuSection[] {
  const org = `/orgs/${orgId}`;
  const held = new Set(allRights(access).map(feature));
  const result: MenuSection[] = [];
  const add = (
    section: Omit<MenuSection, "bottom" | "tabs"> & Partial<MenuSection>,
  ) => result.push({ bottom: false, tabs: [], ...section });

  if (access.employee_id !== undefined) {
    add({ key: "mine", label: "Mine", to: `${org}/me/calendar` });
  }
  if (held.has("shifts")) {
    add({ key: "schedule", label: "Schedule", to: `${org}/schedule` });
  }
  if (sales && held.has("sales")) {
    add({ key: "sales", label: "Sales", to: `${org}/sales` });
  }
  const employees: Tab[] = [];
  if (held.has("staff")) {
    employees.push({ label: "Employees", to: `${org}/staff` });
  }
  if (held.has("roles")) {
    employees.push({ label: "Roles", to: `${org}/roles` });
  }
  const firstEmployees = employees[0];
  if (firstEmployees !== undefined) {
    add({
      key: "employees",
      label: "Employees",
      to: firstEmployees.to,
      tabs: employees,
    });
  }
  if (
    stock &&
    (held.has("stock") ||
      held.has("inventory") ||
      (purchasing && held.has("purchasing")))
  ) {
    add({ key: "stock", label: "Stock", to: `${org}/stock` });
  }
  if (catalogue && held.has("catalog")) {
    const to = `${org}/catalogue`;
    add({
      key: "catalogue",
      label: "Catalogue",
      to,
      tabs: [
        // Not active on Categories, whose address is under it.
        { label: "Cards", to, end: true },
        { label: "Categories", to: `${to}/categories` },
      ],
    });
  }
  const economics: Tab[] = [];
  const costsHeld = costs && held.has("costs");
  if (costsHeld && report) {
    economics.push({ label: "Profit", to: `${org}/costs/report` });
  }
  if (held.has("payroll")) {
    economics.push({ label: "Payroll", to: `${org}/payroll` });
  }
  if (costsHeld) {
    // Not active on Profit, whose address is under it.
    economics.push({
      label: "Costs",
      to: `${org}/costs`,
      ...(report && { end: true }),
    });
    if (equipment) {
      economics.push({ label: "Equipment", to: `${org}/equipment` });
    }
  }
  const firstEconomics = economics[0];
  if (firstEconomics !== undefined) {
    add({
      key: "economics",
      label: "Economics",
      to: firstEconomics.to,
      tabs: economics,
    });
  }
  if (held.has("points")) {
    add({ key: "points", label: "Points", to: `${org}/points` });
  }
  if (held.has("settings")) {
    add({
      key: "settings",
      label: "Settings",
      to: `${org}/settings`,
      bottom: true,
    });
  }
  // `platform` comes with platform.orgs.view; a right only a platform role grants shows one too.
  if (
    platform ||
    access.rights.some(
      (r) => r.via_platform_role || r.right.startsWith("platform."),
    )
  ) {
    add({ key: "platform", label: "Platform", to: "/platform", bottom: true });
  }
  return result;
}

/** The pages of a point that belong to Stock, as its tabs name them (docs/web/stock.md). */
const STOCK_PAGES: readonly string[] = [
  "stock",
  "requests",
  "orders",
  "shipments",
  "counts",
  "limits",
];

/** Which section a page of the organisation belongs to, by its address. */
export function sectionOf(
  orgId: string,
  pathname: string,
): MenuSection["key"] | undefined {
  const org = `/orgs/${orgId}/`;
  if (!pathname.startsWith(org)) {
    return undefined;
  }
  const path = pathname.slice(org.length).split("/");
  switch (path[0]) {
    case "me":
      return "mine";
    case "schedule":
      return "schedule";
    case "staff":
    case "roles":
      return "employees";
    case "catalogue":
      return "catalogue";
    case "sales":
      return "sales";
    case "stock":
    case "purchasing":
      return "stock";
    case "payroll":
    case "costs":
    case "equipment":
      return "economics";
    case "points":
      return path[2] === "schedule"
        ? "schedule"
        : path[2] === "sales"
          ? "sales"
          : STOCK_PAGES.includes(path[2] ?? "")
            ? "stock"
            : "points";
    case "settings":
      return "settings";
    default:
      return undefined;
  }
}

/**
 * Where entering an organisation lands (the landing feature): an owner in Points, anybody else in
 * the first section of the organisation they may see, and in Mine when that is all they have.
 * See docs/web/sign-in.md#sign-in.
 */
export function landingIn(
  orgId: string,
  access: MyAccess,
  platform: boolean,
  costs = false,
  report = false,
): string | undefined {
  if (access.owner === true) {
    return `/orgs/${orgId}/points`;
  }
  // Platform administration is not a section of the organisation.
  const list = menu(orgId, access, platform, costs, report).filter(
    (s) => s.key !== "platform",
  );
  return (list.find((s) => s.key !== "mine") ?? list[0])?.to;
}
