import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { STORAGE_KEY } from "../lib/language";
import { token } from "../lib/session";
import {
  coffee,
  november,
  shop,
  showProfit,
  withoutPay,
  withTax,
} from "../test/monthProfit";
import { renderAt, stubGet } from "../test/render";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  vi.restoreAllMocks();
});

const heads = (table: HTMLElement) =>
  within(table)
    .getAllByRole("columnheader")
    .map((h) => h.textContent);
const labels = (table: HTMLElement) =>
  within(table)
    .getAllByRole("rowheader")
    .map((h) => h.textContent);
const cells = (table: HTMLElement, name: string) =>
  within(
    within(table).getByRole("rowheader", { name }).closest("tr") as HTMLElement,
  ).getAllByRole("cell");

test("one table with the same lines for the organisation, first, and for each point", async () => {
  showProfit(november);
  const table = await screen.findByRole("table");
  expect(heads(table)).toEqual(["Organisation", "Gedimino 12", "Kitchen"]);
  // Consumables, with nothing in any column, are not there.
  expect(labels(table)).toEqual([
    "Sales at full price",
    "Discounts",
    "Refunds",
    "Revenue",
    "Internal income",
    "Ingredients",
    "Goods from own points",
    "Labour with taxes",
    "Costs",
    "Equipment",
    "Profit before common costs",
    "Common costs",
    "Net profit",
  ]);
  const texts = (name: string) => cells(table, name).map((c) => c.textContent);
  expect(texts("Discounts")).toEqual(["−560.00", "−560.00", "—"]);
  expect(texts("Internal income")).toEqual(["—", "—", "3,620.00"]);
  expect(texts("Net profit")).toEqual(["388.60", "5,280.42", "−4,635.81"]);
  // A loss is red.
  expect(
    within(table).getByText("−4,635.81").className.includes("missed"),
  ).toBe(true);
  // The tab is Profit, first in Economics.
  const tabs = within(
    screen.getByRole("navigation", { name: "Economics" }),
  ).getAllByRole("link");
  expect(tabs.map((tab) => tab.textContent)).toEqual([
    "Profit",
    "Payroll",
    "Costs",
    "Equipment",
  ]);
});

test("the figures of the organisation stand at the top", async () => {
  showProfit(november);
  await screen.findByRole("table");
  screen.getByText("Discounts took off 560.00");
  screen.getByText("24431.80");
  screen.getByText("Common costs 750.00 among them");
  screen.getByText("1.6% of the revenue");
});

test("labour opens the payroll, costs and equipment their tabs by the point, discounts their list, a name its column", async () => {
  showProfit(november);
  const table = await screen.findByRole("table");
  const links = (name: string) =>
    cells(table, name).map(
      (c) => within(c).queryByRole("link")?.getAttribute("href") ?? null,
    );
  expect(links("Labour with taxes")).toEqual(
    Array(3).fill("/orgs/o1/payroll?month=2026-11"),
  );
  expect(links("Costs")).toEqual([
    "/orgs/o1/costs?month=2026-11",
    "/orgs/o1/costs?month=2026-11&point=pA",
    "/orgs/o1/costs?month=2026-11&point=pB",
  ]);
  expect(links("Equipment")).toEqual([
    "/orgs/o1/equipment",
    "/orgs/o1/equipment?point=pA",
    "/orgs/o1/equipment?point=pB",
  ]);
  // Nothing was taken off at the kitchen.
  expect(links("Discounts")).toEqual([
    "/orgs/o1/costs/report?month=2026-11&discounts=org",
    "/orgs/o1/costs/report?month=2026-11&discounts=pA",
    null,
  ]);
  expect(
    within(table)
      .getAllByRole("columnheader")
      .map((h) => within(h).getByRole("link").getAttribute("href")),
  ).toEqual([
    "/orgs/o1/costs/report?month=2026-11&of=org",
    "/orgs/o1/costs/report?month=2026-11&of=pA",
    "/orgs/o1/costs/report?month=2026-11&of=pB",
  ]);
  // The others open nothing.
  expect(within(table).getAllByRole("link")).toHaveLength(14);
});

test("the card fee and the tax with its rate are lines, and the tax is a figure at the top", async () => {
  showProfit(withTax);
  const table = await screen.findByRole("table");
  const names = labels(table);
  expect(names.slice(names.indexOf("Costs"))).toEqual([
    "Costs",
    "Card fee",
    "Equipment",
    "Profit before common costs",
    "Common costs",
    "Tax, 5% of the revenue",
    "Net profit",
  ]);
  const texts = (name: string) => cells(table, name).map((c) => c.textContent);
  expect(texts("Card fee")).toEqual(["248.20", "248.20", "—"]);
  expect(texts("Tax, 5% of the revenue")).toEqual([
    "1,241.02",
    "1,241.02",
    "—",
  ]);
  // Neither opens anything.
  expect(within(table).getAllByRole("link")).toHaveLength(14);
  screen.getByText("1241.02");
  screen.getByText("5% of the revenue");
  // On a phone they are lines of the column too.
  const list = screen.getByLabelText("Organisation", { selector: "dl" });
  within(list).getByText("Card fee");
  within(list).getByText("Tax, 5% of the revenue");
});

test("a tax of the profit says so, and with none the figure says it is counted without one", async () => {
  showProfit({ ...withTax, tax: { base: "profit", rate: "20.00" } });
  const table = await screen.findByRole("table");
  expect(labels(table)).toContain("Tax, 20% of the profit");
  cleanup();

  showProfit({
    ...november,
    organisation: { ...november.organisation, tax: "0.00" },
  });
  const without = await screen.findByRole("table");
  expect(labels(without).some((l) => l?.startsWith("Tax"))).toBe(false);
  screen.getByText("Counted without a tax");
});

test("costs by category has a row for the card fee beside the equipment, which opens nothing", async () => {
  showProfit(withTax, "&view=categories");
  const table = await screen.findByRole("table");
  expect(labels(table)).toEqual([
    "Rent",
    "Card fee",
    "Equipment write-off",
    "Total",
  ]);
  const row = cells(table, "Card fee");
  expect(row.map((c) => c.textContent)).toEqual(["248.20", "—", "—", "248.20"]);
  expect(row.every((c) => within(c).queryByRole("link") === null)).toBe(true);
});

test("costs by category is the second view", async () => {
  const { router } = showProfit(november);
  await screen.findByRole("table");
  fireEvent.click(screen.getByRole("radio", { name: "Costs by category" }));
  const table = screen.getByRole("table");
  expect(heads(table)).toEqual([
    "Category",
    "Gedimino 12",
    "Kitchen",
    "Shared",
    "Total",
  ]);
  expect(labels(table)).toEqual(["Rent", "Equipment write-off", "Total"]);
  expect(router.state.location.search).toContain("view=categories");
});

test("a phone lists the organisation, or the point chosen, without its empty lines", async () => {
  showProfit(november);
  const organisation = await screen.findByLabelText("Organisation", {
    selector: "dl",
  });
  expect(within(organisation).queryByText("Internal income")).toBeNull();
  within(organisation).getByText("388.60");
  cleanup();

  showProfit(november, "&point=pB");
  const list = await screen.findByLabelText("Kitchen", { selector: "dl" });
  within(list).getByText("Internal income");
  within(list).getByText("−4,635.81");
  expect(within(list).queryByText("Revenue")).toBeNull();
});

test("without payroll.view there is only the revenue at the top, and the table ends at Equipment", async () => {
  showProfit(withoutPay);
  const table = await screen.findByRole("table");
  expect(labels(table).slice(-3)).toEqual([
    "Goods from own points",
    "Costs",
    "Equipment",
  ]);
  screen.getByText("Discounts took off 560.00");
  expect(screen.queryByText("Expenses")).toBeNull();
  expect(screen.queryByText("Net profit")).toBeNull();
});

test("a reader of points has their columns down to the profit before common costs, and no organisation", async () => {
  showProfit({
    month: "2026-11",
    with_labour: true,
    points: [
      {
        point_id: "pA",
        point_name: "Gedimino 12",
        lines: { ...shop, labour: "8016.53", before_common: "7586.87" },
      },
    ],
    categories: [],
  });
  const table = await screen.findByRole("table");
  expect(heads(table)).toEqual(["Gedimino 12"]);
  expect(labels(table).at(-1)).toBe("Profit before common costs");
  expect(screen.queryByText("Discounts took off 560.00")).toBeNull();
  expect(screen.queryByText("Net profit")).toBeNull();
});

test("the tab and its lines are in Russian too", async () => {
  window.localStorage.setItem(STORAGE_KEY, "ru");
  showProfit(november);
  const table = await screen.findByRole("table");
  within(table).getByRole("rowheader", { name: "Чистая прибыль" });
  within(screen.getByRole("navigation", { name: "Экономика" })).getByRole(
    "link",
    { name: "Прибыль" },
  );
});

test("without the flag there is no Profit", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [{ right: "org.costs.view", via_platform_role: false }],
      points: [],
    },
  });
  renderAt("/orgs/o1/costs?month=2026-11", {
    costs: true,
    monthReport: true,
  });
  const tabs = await screen.findByRole("navigation", { name: "Economics" });
  within(tabs).getByRole("link", { name: "Costs" });
  expect(screen.queryByRole("link", { name: "Profit" })).toBeNull();
  expect(get).not.toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/month-profit",
    expect.anything(),
  );
});
