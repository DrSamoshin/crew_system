import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { STORAGE_KEY } from "../lib/language";
import { token } from "../lib/session";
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

const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};

// The mock-up's November without the tax and the card fee: a coffee shop and a kitchen.
const shop = {
  full_price: "25620.40",
  discounts: "560.00",
  refunds: "240.00",
  revenue: "24820.40",
  internal_income: "0.00",
  ingredients: "4905.20",
  goods_from_own_points: "2140.00",
  consumables: "0.00",
  costs: "1921.80",
  write_off: "250.00",
};
const kitchen = {
  full_price: "0.00",
  discounts: "0.00",
  refunds: "0.00",
  revenue: "0.00",
  internal_income: "3620.00",
  ingredients: "1754.60",
  goods_from_own_points: "0.00",
  consumables: "0.00",
  costs: "950.00",
  write_off: "160.00",
};
const all = {
  full_price: "25620.40",
  discounts: "560.00",
  refunds: "240.00",
  revenue: "24820.40",
  ingredients: "5400.00",
  consumables: "0.00",
  costs: "2871.80",
  write_off: "410.00",
};
const categories = [
  {
    category_id: "k1",
    category_name: "Rent",
    equipment: false,
    points: ["1921.80", "950.00"],
    shared: "750.00",
    total: "3621.80",
  },
  {
    equipment: true,
    points: ["250.00", "160.00"],
    shared: "0.00",
    total: "410.00",
  },
];
const november = {
  month: "2026-11",
  with_labour: true,
  organisation: {
    ...all,
    labour: "15000.00",
    before_common: "1138.60",
    common: "750.00",
    net: "388.60",
    expenses: "24431.80",
  },
  points: [
    {
      point_id: "pA",
      point_name: "Gedimino 12",
      lines: {
        ...shop,
        labour: "8016.53",
        before_common: "7586.87",
        common: "2306.45",
        net: "5280.42",
      },
    },
    {
      point_id: "pB",
      point_name: "Kitchen",
      lines: {
        ...kitchen,
        labour: "4285.29",
        before_common: "-3529.89",
        common: "1105.92",
        net: "-4635.81",
      },
    },
  ],
  categories,
};
// Without payroll.view: no labour and no figure it is in.
const withoutPay = {
  month: "2026-11",
  with_labour: false,
  organisation: all,
  points: [
    { point_id: "pA", point_name: "Gedimino 12", lines: shop },
    { point_id: "pB", point_name: "Kitchen", lines: kitchen },
  ],
  categories,
};

function show(profit: unknown, search = "") {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [
        { right: "org.costs.view", via_platform_role: false },
        { right: "org.payroll.view", via_platform_role: false },
      ],
      points: [],
    },
    "/v1/orgs/{org_id}/month-profit": profit,
  });
  return renderAt(`/orgs/o1/costs/report?month=2026-11${search}`, {
    costs: true,
    equipment: true,
    monthReport: true,
    monthEconomics: true,
  });
}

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
  show(november);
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
  show(november);
  await screen.findByRole("table");
  screen.getByText("Discounts took off 560.00");
  screen.getByText("24431.80");
  screen.getByText("Common costs 750.00 among them");
  screen.getByText("1.6% of the revenue");
});

test("labour opens the payroll, costs and equipment their tabs by the point, and nothing else opens", async () => {
  show(november);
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
  expect(within(table).getAllByRole("link")).toHaveLength(9);
});

test("costs by category is the second view", async () => {
  const router = show(november);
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
  show(november);
  const organisation = await screen.findByLabelText("Organisation", {
    selector: "dl",
  });
  expect(within(organisation).queryByText("Internal income")).toBeNull();
  within(organisation).getByText("388.60");
  cleanup();

  show(november, "&point=pB");
  const list = await screen.findByLabelText("Kitchen", { selector: "dl" });
  within(list).getByText("Internal income");
  within(list).getByText("−4,635.81");
  expect(within(list).queryByText("Revenue")).toBeNull();
});

test("without payroll.view there is only the revenue at the top, and the table ends at Equipment", async () => {
  show(withoutPay);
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
  show({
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
  show(november);
  const table = await screen.findByRole("table");
  within(table).getByRole("rowheader", { name: "Чистая прибыль" });
  within(screen.getByRole("navigation", { name: "Экономика" })).getByRole(
    "link",
    { name: "Прибыль" },
  );
});

test("without the flag the month report is as before", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [{ right: "org.costs.view", via_platform_role: false }],
      points: [],
    },
  });
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
  });
  await screen.findByText("The month report could not be loaded");
  screen.getByRole("link", { name: "Month report" });
  expect(get).not.toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/month-profit",
    expect.anything(),
  );
});
