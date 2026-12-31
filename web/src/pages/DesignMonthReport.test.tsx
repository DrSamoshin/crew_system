import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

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

// The mock-up's November: two points and shared costs of payroll 2,880.00, costs 650.00 and
// equipment 100.00.
const november = {
  month: "2026-11",
  with_labour: true,
  points: [
    {
      point_id: "pA",
      point_name: "Gedimino 12",
      labour: "5122.00",
      costs: "2070.00",
      write_off: "250.00",
      before: "7442.00",
      working_days: 30,
      share: "1396.15",
      after: "8838.15",
    },
    {
      point_id: "pB",
      point_name: "Pilies 4",
      labour: "4080.50",
      costs: "1190.00",
      write_off: "170.00",
      before: "5440.50",
      working_days: 26,
      share: "2233.85",
      after: "7674.35",
    },
  ],
  categories: [
    {
      category_id: "k1",
      category_name: "Rent",
      equipment: false,
      points: ["1200.00", "950.00"],
      shared: "0.00",
      total: "2150.00",
    },
    {
      category_id: "k2",
      category_name: "Marketing",
      equipment: false,
      points: ["0.00", "0.00"],
      shared: "650.00",
      total: "650.00",
    },
    {
      equipment: true,
      points: ["250.00", "170.00"],
      shared: "100.00",
      total: "520.00",
    },
  ],
  totals: {
    total: "16512.50",
    own: "12882.50",
    shared: "3630.00",
    undistributed: "0.00",
  },
};

function stub(report: unknown) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [
        { right: "org.costs.view", via_platform_role: false },
        { right: "org.payroll.view", via_platform_role: false },
      ],
      points: [],
    },
    "/v1/orgs/{org_id}/month-report": report,
  });
}

test("the month report: totals, the table by point with its rule, and the table by category", async () => {
  stub(november);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
  });

  await screen.findAllByText("The month cost");
  screen.getAllByText("16512.50");
  screen.getByText("2 points, before distribution");
  const [byPoint, byCategory] = screen.getAllByRole("table");
  const row = within(byPoint as HTMLElement)
    .getByRole("rowheader", { name: "Gedimino 12" })
    .closest("tr") as HTMLElement;
  for (const figure of [
    "5122.00",
    "2070.00",
    "250.00",
    "7442.00",
    "30",
    "1396.15",
    "8838.15",
  ]) {
    within(row).getByText(figure);
  }
  // A figure opens what it is made of.
  expect(
    within(row).getByRole("link", { name: "5122.00" }).getAttribute("href"),
  ).toBe("/orgs/o1/payroll?month=2026-11");
  expect(
    within(row).getByRole("link", { name: "2070.00" }).getAttribute("href"),
  ).toBe("/orgs/o1/costs?month=2026-11&point=pA");
  expect(
    within(row).getByRole("link", { name: "250.00" }).getAttribute("href"),
  ).toBe("/orgs/o1/equipment");
  screen.getByText(
    "Shared costs: payroll 2880.00, costs 650.00, equipment 100.00 — distributed by working days",
  );

  const rent = within(byCategory as HTMLElement)
    .getByRole("rowheader", { name: "Rent" })
    .closest("tr") as HTMLElement;
  expect(
    within(rent).getByRole("link", { name: "950.00" }).getAttribute("href"),
  ).toBe("/orgs/o1/costs?month=2026-11&point=pB&category=k1");
  const marketing = within(byCategory as HTMLElement)
    .getByRole("rowheader", { name: "Marketing" })
    .closest("tr") as HTMLElement;
  expect(
    within(marketing)
      .getByRole("link", { name: "650.00" })
      .getAttribute("href"),
  ).toBe("/orgs/o1/costs?month=2026-11&point=shared&category=k2");
  within(byCategory as HTMLElement).getByRole("rowheader", {
    name: "Equipment write-off",
  });
  within(byCategory as HTMLElement).getByRole("columnheader", {
    name: "Shared",
  });
  screen.getByText("Without labour");
});

test("a phone shows the points or the categories", async () => {
  stub(november);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
  });

  const points = await screen.findByRole("listitem", { name: "Gedimino 12" });
  within(points).getByText("Shared costs · 30 working days");
  fireEvent.click(screen.getByRole("radio", { name: "By category" }));
  // Its total and its shared part.
  expect(
    within(screen.getByRole("listitem", { name: "Marketing" })).getAllByText(
      "650.00",
    ),
  ).toHaveLength(2);
});

test("a reader of one point without payroll.view: that point, no labour, no shared costs", async () => {
  stub({
    month: "2026-11",
    with_labour: false,
    points: [
      {
        point_id: "pB",
        point_name: "Pilies 4",
        costs: "1190.00",
        write_off: "170.00",
        before: "1360.00",
      },
    ],
    categories: [
      {
        category_id: "k1",
        category_name: "Rent",
        equipment: false,
        points: ["950.00"],
        total: "950.00",
      },
      { equipment: true, points: ["170.00"], total: "170.00" },
    ],
    totals: { total: "1360.00", own: "1360.00" },
  });
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
  });

  await screen.findAllByText("The month cost without labour");
  const [byPoint, byCategory] = screen.getAllByRole("table");
  expect(
    within(byPoint as HTMLElement)
      .getAllByRole("columnheader")
      .map((h) => h.textContent),
  ).toEqual(["Point", "Costs", "Equipment", "Point's total"]);
  expect(
    within(byCategory as HTMLElement)
      .getAllByRole("columnheader")
      .map((h) => h.textContent),
  ).toEqual(["Category", "Pilies 4", "Total"]);
  expect(screen.queryByText("Shared costs")).toBeNull();
});

test("without the month_report flag there is no report", async () => {
  const get = stub(november);
  renderAt("/orgs/o1/costs/report?month=2026-11", { costs: true });
  await screen.findAllByText("Economics");
  expect(get.mock.calls.map((call) => String(call[0]))).not.toContain(
    "/v1/orgs/{org_id}/month-report",
  );
});

// The mock-up with ingredients: Gedimino 12 a coffee shop delivering to guests, a kitchen that only makes goods.
const withIngredients = {
  ...november,
  points: [
    {
      ...november.points[0],
      ingredients: "1329.20",
      last_count: "2026-11-30",
      no_price: [{ id: "n1", name: "Oat milk" }],
      shipped: "0.00",
      shipped_cost: "0.00",
      shipment_profit: "0.00",
      deliveries: "156.00",
      earned: "156.00",
    },
    {
      ...november.points[1],
      point_name: "Kitchen",
      ingredients: "214.60",
      shipped: "1168.00",
      shipped_cost: "555.60",
      shipment_profit: "612.40",
      deliveries: "0.00",
      earned: "612.40",
      profit_before: "-4997.49",
      profit_after: "-6480.38",
    },
  ],
  totals: {
    ...november.totals,
    ingredients: "1543.80",
    shipment_profit: "612.40",
  },
};

test("with ingredients: the column, the last counts, what was taken at no price, and what the points earned (#824)", async () => {
  stub(withIngredients);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
  });

  await screen.findAllByText("The month cost");
  screen.getByText("The profit on shipments, 612.40, is taken off");
  const [byPoint, earned] = screen.getAllByRole("table") as [
    HTMLElement,
    HTMLElement,
  ];
  within(byPoint).getByRole("columnheader", { name: "Ingredients" });
  const gedimino = within(byPoint)
    .getByRole("rowheader", { name: "Gedimino 12" })
    .closest("tr") as HTMLElement;
  within(gedimino).getByText("1329.20");
  // In every total.
  const total = within(byPoint)
    .getByRole("rowheader", { name: "Total" })
    .closest("tr") as HTMLElement;
  within(total).getByText("1543.80");
  // The figures of Ingredients open nothing.
  expect(within(gedimino).queryByRole("link", { name: "1329.20" })).toBeNull();
  screen.getByText(
    "Ingredients: what counts found used, and what was delivered to guests. Last counts: Gedimino 12 on 30 Nov, Kitchen not counted yet",
  );
  screen.getByText("Taken at no price at Gedimino 12: Oat milk");

  screen.getByRole("heading", { name: "What the points earned so far" });
  screen.getByText("Without sales at the counter");
  const kitchen = within(earned)
    .getByRole("rowheader", { name: "Kitchen" })
    .closest("tr") as HTMLElement;
  for (const figure of [
    "1168.00",
    "555.60",
    "612.40",
    "-4997.49",
    "-6480.38",
  ]) {
    expect(within(kitchen).getAllByText(figure).length).toBeGreaterThan(0);
  }
  const coffee12 = within(earned)
    .getByRole("rowheader", { name: "Gedimino 12" })
    .closest("tr") as HTMLElement;
  expect(within(coffee12).getAllByText("156.00").length).toBe(2);
  expect(within(earned).queryByRole("link")).toBeNull();

  // A phone card names the count and what the point earned.
  const card = screen.getByRole("listitem", { name: "Kitchen" });
  within(card).getByText("Ingredients · not counted yet");
  within(card).getByText("Earned: shipments 612.40");
  within(card).getByText("Profit after distribution");
  within(screen.getByRole("listitem", { name: "Gedimino 12" })).getByText(
    "Taken at no price: Oat milk",
  );
});

test("without the ingredients_report flag the report stays as it was (#824)", async () => {
  stub(withIngredients);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
  });
  await screen.findAllByText("The month cost");
  expect(
    screen.queryByRole("columnheader", { name: "Ingredients" }),
  ).toBeNull();
  expect(
    screen.queryByRole("heading", { name: "What the points earned so far" }),
  ).toBeNull();
});

test("with taxes and without payroll.view: the month cost names ingredients and the profit on shipments taken off, and no profit (#824)", async () => {
  stub({
    ...withIngredients,
    with_labour: false,
    points: withIngredients.points.map((p) => ({
      ...p,
      labour: undefined,
      profit_before: undefined,
      profit_after: undefined,
    })),
  });
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
  });
  await screen.findAllByText(
    "Ingredients, costs and equipment of the organisation",
  );
  screen.getByText("The profit on shipments, 612.40, is taken off");
  expect(screen.queryByRole("columnheader", { name: "Profit" })).toBeNull();
  expect(screen.queryByText("Profit after distribution")).toBeNull();
  cleanup();

  stub({
    ...withIngredients,
    points: withIngredients.points.map((p) => ({
      ...p,
      labour_take_home: "1.00",
      labour_taxes: "1.00",
    })),
    totals: {
      ...withIngredients.totals,
      labour_take_home: "1.00",
      labour_taxes: "1.00",
    },
  });
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
    payTaxes: true,
  });
  await screen.findByText(
    "Labour with taxes, ingredients, costs and equipment",
  );
  screen.getByText("The profit on shipments, 612.40, is taken off");
});

// With consumables (#1146): the mock-up "month report with sales" — Gedimino 12 96.40, the kitchen nothing.
const withConsumables = {
  ...withIngredients,
  points: [
    { ...withIngredients.points[0], consumables: "96.40" },
    { ...withIngredients.points[1], consumables: "0.00" },
  ],
  totals: { ...withIngredients.totals, consumables: "96.40" },
};

test("with consumables: a column after Ingredients, before Costs, with the total, and a line on a phone card (#1146)", async () => {
  stub(withConsumables);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
    consumables: true,
  });

  await screen.findAllByText("The month cost");
  const [byPoint] = screen.getAllByRole("table") as [HTMLElement];
  const heads = within(byPoint)
    .getAllByRole("columnheader")
    .map((h) => h.textContent);
  const at = heads.indexOf("Consumables");
  expect(heads[at - 1]).toBe("Ingredients");
  expect(heads[at + 1]).toBe("Costs");
  const gedimino = within(byPoint)
    .getByRole("rowheader", { name: "Gedimino 12" })
    .closest("tr") as HTMLElement;
  within(gedimino).getByText("96.40");
  expect(within(gedimino).queryByRole("link", { name: "96.40" })).toBeNull();
  const kitchen = within(byPoint)
    .getByRole("rowheader", { name: "Kitchen" })
    .closest("tr") as HTMLElement;
  // A dash under Consumables for a point with nothing in it.
  expect(within(kitchen).getAllByRole("cell")[at - 1]?.textContent).toBe("—");
  const total = within(byPoint)
    .getByRole("rowheader", { name: "Total" })
    .closest("tr") as HTMLElement;
  within(total).getByText("96.40");

  // On a phone: the line on a point that has any, none on the kitchen.
  within(screen.getByRole("listitem", { name: "Gedimino 12" })).getByText(
    "Consumables",
  );
  expect(
    within(screen.getByRole("listitem", { name: "Kitchen" })).queryByText(
      "Consumables",
    ),
  ).toBeNull();
});

test("consumables: not shown when no point has any (#1146)", async () => {
  stub({
    ...withConsumables,
    points: withConsumables.points.map((p) => ({ ...p, consumables: "0.00" })),
  });
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
    consumables: true,
  });
  await screen.findAllByText("The month cost");
  expect(
    screen.queryByRole("columnheader", { name: "Consumables" }),
  ).toBeNull();
});

test("consumables: not shown without the flag (#1146)", async () => {
  stub(withConsumables);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
  });
  await screen.findAllByText("The month cost");
  expect(
    screen.queryByRole("columnheader", { name: "Consumables" }),
  ).toBeNull();
  expect(screen.queryByText("Consumables")).toBeNull();
});

test("consumables in Russian (#1146)", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub(withConsumables);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
    consumables: true,
  });
  await screen.findAllByText("Расходы месяца");
  screen.getByRole("columnheader", { name: "Расходники" });
});

// With sales (#1152): the mock-up "month report with sales" — Gedimino 12 sold 14,820.40, 312.00 of it without a
// recipe; the kitchen sold nothing and sent goods to others.
const withSales = {
  ...withIngredients,
  points: [
    {
      ...withIngredients.points[0],
      deliveries: undefined,
      earned: "14820.40",
      sales: "14820.40",
      without_recipe: "312.00",
    },
    {
      ...withIngredients.points[1],
      deliveries: undefined,
      sales: "0.00",
      without_recipe: "0.00",
    },
  ],
  totals: {
    ...withIngredients.totals,
    sales: "14820.40",
    without_recipe: "312.00",
  },
};

test("with sales: the first card, and the points' sales and without a recipe in what they earned (#1152)", async () => {
  stub(withSales);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
    sales: true,
  });

  await screen.findAllByText("The month cost");
  // The card stands first among the totals, with Without a recipe under it.
  const labels = screen
    .getAllByText(/^(Sales to guests|The month cost)$/)
    .map((e) => e.textContent);
  expect(labels[0]).toBe("Sales to guests");
  screen.getByText("Without a recipe 312.00");
  const [, earned] = screen.getAllByRole("table") as [HTMLElement, HTMLElement];
  screen.getByRole("heading", { name: "What the points earned" });
  const heads = within(earned)
    .getAllByRole("columnheader")
    .map((h) => h.textContent);
  expect(heads.slice(1, 3)).toEqual(["Sales to guests", "Without a recipe"]);
  expect(heads).not.toContain("Deliveries to guests");
  expect(heads).not.toContain("Earned");
  const gedimino = within(earned)
    .getByRole("rowheader", { name: "Gedimino 12" })
    .closest("tr") as HTMLElement;
  within(gedimino).getByText("14820.40");
  within(gedimino).getByText("312.00");
  const total = within(earned)
    .getByRole("rowheader", { name: "Total" })
    .closest("tr") as HTMLElement;
  within(total).getByText("14820.40");
  within(total).getByText("312.00");

  // On a phone: the lines on a point that sold, none on the kitchen.
  const card = within(screen.getByRole("listitem", { name: "Gedimino 12" }));
  card.getByText("Sales to guests");
  card.getByText("Without a recipe");
  const kitchen = within(screen.getByRole("listitem", { name: "Kitchen" }));
  expect(kitchen.queryByText("Sales to guests")).toBeNull();
  expect(kitchen.queryByText("Without a recipe")).toBeNull();
});

test("with sales: no Without a recipe when there is none (#1152)", async () => {
  stub({
    ...withSales,
    points: withSales.points.map((p) => ({ ...p, without_recipe: "0.00" })),
    totals: { ...withSales.totals, without_recipe: "0.00" },
  });
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
    sales: true,
  });
  await screen.findAllByText("The month cost");
  expect(screen.queryByText(/^Without a recipe/)).toBeNull();
  expect(
    screen.queryByRole("columnheader", { name: "Without a recipe" }),
  ).toBeNull();
  screen.getByRole("columnheader", { name: "Sales to guests" });
});

test("sales: not shown without the flag (#1152)", async () => {
  stub(withSales);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
  });
  await screen.findAllByText("The month cost");
  expect(screen.queryByText("Sales to guests")).toBeNull();
});

test("sales in Russian (#1152)", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub(withSales);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
    sales: true,
  });
  await screen.findAllByText("Расходы месяца");
  screen.getAllByText("Продажи гостям");
  screen.getAllByText(/^Без рецепта/);
});

// With sales (#1153): Gedimino 12 used 640.00 of goods from own points; the kitchen sent goods to others.
const withOwnPoints = {
  ...withSales,
  points: [
    { ...withSales.points[0], goods_from_own_points: "640.00" },
    { ...withSales.points[1], goods_from_own_points: "0.00" },
  ],
};

test("with sales: From own points after Ingredients, and Internal income in what the points earned (#1153)", async () => {
  stub(withOwnPoints);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
    sales: true,
  });
  await screen.findAllByText("The month cost");
  const [byPoint, earned] = screen.getAllByRole("table") as [
    HTMLElement,
    HTMLElement,
  ];
  const heads = within(byPoint)
    .getAllByRole("columnheader")
    .map((h) => h.textContent);
  expect(heads[heads.indexOf("From own points") - 1]).toBe("Ingredients");
  const gedimino = within(byPoint)
    .getByRole("rowheader", { name: "Gedimino 12" })
    .closest("tr") as HTMLElement;
  within(gedimino).getByText("640.00");
  const total = within(byPoint)
    .getByRole("rowheader", { name: "Total" })
    .closest("tr") as HTMLElement;
  within(total).getByText("640.00");
  const kitchen = within(byPoint)
    .getByRole("rowheader", { name: "Kitchen" })
    .closest("tr") as HTMLElement;
  expect(
    within(kitchen).getAllByRole("cell")[heads.indexOf("From own points") - 1]
      ?.textContent,
  ).toBe("—");
  const earnedHeads = within(earned)
    .getAllByRole("columnheader")
    .map((h) => h.textContent);
  expect(earnedHeads).toContain("Internal income");
  expect(earnedHeads).not.toContain("Shipped to points");
  const kitchenEarned = within(earned)
    .getByRole("rowheader", { name: "Kitchen" })
    .closest("tr") as HTMLElement;
  within(kitchenEarned).getByText("1168.00");
  within(kitchenEarned).getByText("555.60");
  within(kitchenEarned).getByText("612.40");
  const earnedTotal = within(earned)
    .getByRole("rowheader", { name: "Total" })
    .closest("tr") as HTMLElement;
  within(earnedTotal).getByText("1168.00");
  within(earnedTotal).getByText("555.60");
  // The organisation shows neither: only the table and the kitchen's card name Internal income, only the table
  // and Gedimino's card From own points; the profit on shipments taken off is not named.
  expect(screen.getAllByText("Internal income")).toHaveLength(2);
  expect(screen.getAllByText("From own points")).toHaveLength(2);
  expect(screen.queryByText(/is taken off/)).toBeNull();

  // On a phone: From own points on Gedimino 12, Internal income and the profit on shipments on the kitchen.
  const card = within(screen.getByRole("listitem", { name: "Gedimino 12" }));
  card.getByText("From own points");
  expect(card.queryByText("Internal income")).toBeNull();
  const kitchenCard = within(screen.getByRole("listitem", { name: "Kitchen" }));
  kitchenCard.getByText("Internal income");
  kitchenCard.getByText("Profit on shipments");
  expect(kitchenCard.queryByText("From own points")).toBeNull();
});

test("own points: not shown when no point has any, nor without the flag (#1153)", async () => {
  stub({
    ...withOwnPoints,
    points: withOwnPoints.points.map((p) => ({
      ...p,
      goods_from_own_points: "0.00",
      shipped: "0.00",
      shipped_cost: "0.00",
      shipment_profit: "0.00",
    })),
  });
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
    sales: true,
  });
  await screen.findAllByText("The month cost");
  expect(screen.queryByText("From own points")).toBeNull();
  expect(screen.queryByText("Internal income")).toBeNull();
  expect(screen.queryByRole("columnheader", { name: "Cost of it" })).toBeNull();
  expect(
    screen.queryByRole("columnheader", { name: "Profit on shipments" }),
  ).toBeNull();
  cleanup();
  stub(withOwnPoints);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
  });
  await screen.findAllByText("The month cost");
  expect(screen.queryByText("From own points")).toBeNull();
  expect(screen.queryByText("Internal income")).toBeNull();
});

test("own points in Russian (#1153)", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub(withOwnPoints);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
    ingredientsReport: true,
    sales: true,
  });
  await screen.findAllByText("Расходы месяца");
  screen.getByRole("columnheader", { name: "Товары от своих точек" });
  screen.getByRole("columnheader", { name: "Внутренний доход" });
});
