import { expect, test } from "vitest";

import { menu, type MyAccess, sectionOf } from "./sections";

function access(rights: string[], employee = true): MyAccess {
  return {
    employee_id: employee ? "e1" : undefined,
    rights: rights.map((right) => ({ right, via_platform_role: false })),
    points: [],
  } as MyAccess;
}

const all = [
  "point.shifts.edit",
  "org.staff.view",
  "org.roles.edit",
  "org.payroll.view",
  "org.points.edit",
  "org.settings.edit",
];

test("the menu shows the sections in order, Settings and Platform apart at the bottom", () => {
  const list = menu("o1", access(all), true);
  expect(list.map((s) => s.label)).toEqual([
    "Mine",
    "Schedule",
    "Employees",
    "Economics",
    "Points",
    "Settings",
    "Platform",
  ]);
  expect(list.filter((s) => s.bottom).map((s) => s.key)).toEqual([
    "settings",
    "platform",
  ]);
  expect(list.some((s) => s.label === "Organisation")).toBe(false);
});

test("each section shows only with its right", () => {
  expect(menu("o1", access([]), false).map((s) => s.key)).toEqual(["mine"]);
  expect(
    menu("o1", access(["org.settings.view"], false), false).map((s) => s.key),
  ).toEqual(["settings"]);
});

test("Employees has the Employees and Roles tabs, each with its own right", () => {
  const both = menu("o1", access(all), false).find(
    (s) => s.key === "employees",
  );
  expect(both?.tabs).toEqual([
    { label: "Employees", to: "/orgs/o1/staff" },
    { label: "Roles", to: "/orgs/o1/roles" },
  ]);
  const roles = menu("o1", access(["org.roles.view"]), false).find(
    (s) => s.key === "employees",
  );
  expect(roles?.to).toBe("/orgs/o1/roles");
  expect(roles?.tabs.map((t) => t.label)).toEqual(["Roles"]);
});

test("Economics has the Payroll tab at the API's address", () => {
  const economics = menu("o1", access(all), false).find(
    (s) => s.key === "economics",
  );
  expect(economics?.to).toBe("/orgs/o1/payroll");
  expect(economics?.tabs).toEqual([
    { label: "Payroll", to: "/orgs/o1/payroll" },
  ]);
});

test("with costs, Economics shows with payroll or costs, each tab with its own right", () => {
  const economics = (rights: string[], costs = true) =>
    menu("o1", access(rights), false, costs).find((s) => s.key === "economics");
  const both = economics(["org.payroll.view", "point.costs.view"]);
  expect(both?.to).toBe("/orgs/o1/payroll");
  expect(both?.tabs).toEqual([
    { label: "Payroll", to: "/orgs/o1/payroll" },
    { label: "Costs", to: "/orgs/o1/costs" },
  ]);
  const costsOnly = economics(["org.costs.edit"]);
  expect(costsOnly?.to).toBe("/orgs/o1/costs");
  expect(costsOnly?.tabs.map((t) => t.label)).toEqual(["Costs"]);
  // Without the feature costs give no section and no tab.
  expect(economics(["org.costs.view"], false)).toBeUndefined();
  expect(
    economics(["org.payroll.view", "org.costs.view"], false)?.tabs.map(
      (t) => t.label,
    ),
  ).toEqual(["Payroll"]);
  expect(sectionOf("o1", "/orgs/o1/costs")).toBe("economics");
});

test("with the month report, Economics opens on it with costs and on Payroll otherwise", () => {
  const economics = (rights: string[], equipment = false) =>
    menu("o1", access(rights), false, true, true, equipment).find(
      (s) => s.key === "economics",
    );
  const all = economics(["org.payroll.view", "org.costs.view"], true);
  expect(all?.to).toBe("/orgs/o1/costs/report");
  expect(all?.tabs.map((t) => t.label)).toEqual([
    "Month report",
    "Payroll",
    "Costs",
    "Equipment",
  ]);
  // Without the equipment feature, no Equipment tab.
  expect(
    economics(["org.payroll.view", "point.costs.view"])?.tabs.map(
      (t) => t.label,
    ),
  ).toEqual(["Month report", "Payroll", "Costs"]);
  // Without costs: Payroll only, where it opens.
  const payroll = economics(["org.payroll.view"], true);
  expect(payroll?.to).toBe("/orgs/o1/payroll");
  expect(payroll?.tabs.map((t) => t.label)).toEqual(["Payroll"]);
  expect(sectionOf("o1", "/orgs/o1/costs/report")).toBe("economics");
  expect(sectionOf("o1", "/orgs/o1/equipment")).toBe("economics");
});

test("with month_economics the month report's tab is Profit, first in Economics", () => {
  const economics = menu(
    "o1",
    access(["org.payroll.view", "org.costs.view"]),
    false,
    true,
    true,
    true,
    false,
    false,
    false,
    false,
    true,
  ).find((s) => s.key === "economics");
  expect(economics?.to).toBe("/orgs/o1/costs/report");
  expect(economics?.tabs.map((t) => t.label)).toEqual([
    "Profit",
    "Payroll",
    "Costs",
    "Equipment",
  ]);
});

test("a page belongs to its section by its address", () => {
  expect(sectionOf("o1", "/orgs/o1/me/payroll")).toBe("mine");
  expect(sectionOf("o1", "/orgs/o1/points/p1/schedule")).toBe("schedule");
  expect(sectionOf("o1", "/orgs/o1/points/p1")).toBe("points");
  for (const page of [
    "stock",
    "requests",
    "orders",
    "shipments",
    "counts",
    "limits",
  ]) {
    expect(sectionOf("o1", `/orgs/o1/points/p1/${page}`)).toBe("stock");
  }
  expect(sectionOf("o1", "/orgs/o1/roles")).toBe("employees");
  expect(sectionOf("o1", "/orgs/o1/staff/e1/calendar")).toBe("employees");
  expect(sectionOf("o1", "/orgs/o1/payroll")).toBe("economics");
  expect(sectionOf("o1", "/orgs/o1/settings")).toBe("settings");
});

test("with the catalogue, Catalogue shows with catalog after Employees, at its own address", () => {
  const rights = [...all, "org.catalog.view"];
  expect(
    menu("o1", access(rights), false, true, false, false, true).map(
      (s) => s.label,
    ),
  ).toEqual([
    "Mine",
    "Schedule",
    "Employees",
    "Catalogue",
    "Economics",
    "Points",
    "Settings",
  ]);
  const catalogue = menu(
    "o1",
    access(["org.catalog.edit"]),
    false,
    false,
    false,
    false,
    true,
  ).find((s) => s.key === "catalogue");
  expect(catalogue).toMatchObject({ to: "/orgs/o1/catalogue", tabs: [] });
  // Without the right, or while the feature is off, there is none.
  expect(
    menu("o1", access(all), false, true, false, false, true).some(
      (s) => s.key === "catalogue",
    ),
  ).toBe(false);
  expect(
    menu("o1", access(rights), false).some((s) => s.key === "catalogue"),
  ).toBe(false);
  expect(sectionOf("o1", "/orgs/o1/catalogue")).toBe("catalogue");
  expect(sectionOf("o1", "/orgs/o1/catalogue/p1")).toBe("catalogue");
});

test("with stock, Stock shows with stock or inventory after Employees; its pages belong to it", () => {
  const rights = [...all, "org.catalog.view", "point.inventory.view"];
  expect(
    menu("o1", access(rights), false, true, false, false, true, true).map(
      (s) => s.label,
    ),
  ).toEqual([
    "Mine",
    "Schedule",
    "Employees",
    "Stock",
    "Catalogue",
    "Economics",
    "Points",
    "Settings",
  ]);
  expect(
    menu(
      "o1",
      access(["point.stock.view"]),
      false,
      false,
      false,
      false,
      false,
      true,
    ).find((s) => s.key === "stock"),
  ).toMatchObject({ to: "/orgs/o1/stock", tabs: [] });
  // Without the right, or while the feature is off, there is none.
  expect(
    menu("o1", access(all), false, false, false, false, false, true).some(
      (s) => s.key === "stock",
    ),
  ).toBe(false);
  expect(
    menu("o1", access(["point.stock.view"]), false).some(
      (s) => s.key === "stock",
    ),
  ).toBe(false);
  expect(sectionOf("o1", "/orgs/o1/stock")).toBe("stock");
  expect(sectionOf("o1", "/orgs/o1/points/p1/stock")).toBe("stock");
  expect(sectionOf("o1", "/orgs/o1/points/p1")).toBe("points");
});

test("with sales, Sales shows after Schedule with sales at any point; its pages belong to it (#1128)", () => {
  const withSales = menu(
    "o1",
    access(["point.shifts.view", "point.sales.view", "org.staff.view"]),
    false,
    false,
    false,
    false,
    false,
    false,
    false,
    true,
  );
  expect(withSales.map((s) => s.key)).toEqual([
    "mine",
    "schedule",
    "sales",
    "employees",
  ]);
  expect(withSales.find((s) => s.key === "sales")).toMatchObject({
    to: "/orgs/o1/sales",
    tabs: [],
  });
  // Not without the flag, nor without the right.
  expect(
    menu("o1", access(["point.sales.view"]), false).some(
      (s) => s.key === "sales",
    ),
  ).toBe(false);
  expect(
    menu(
      "o1",
      access(["point.stock.view"]),
      false,
      false,
      false,
      false,
      false,
      false,
      false,
      true,
    ).some((s) => s.key === "sales"),
  ).toBe(false);
  expect(sectionOf("o1", "/orgs/o1/sales")).toBe("sales");
  expect(sectionOf("o1", "/orgs/o1/points/p1/sales")).toBe("sales");
  expect(sectionOf("o1", "/orgs/o1/points/p1/sales/completed")).toBe("sales");
});
