import {
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import {
  catalogueEn,
  catalogueRu,
} from "../lib/dictionaries/sections/catalogue";
import { token } from "../lib/session";
import { scrollsInBlock } from "../test/block";
import { renderAt, stubGet } from "../test/render";
import {
  choices,
  chooseWithSearch,
  offered,
  offers,
  shown,
} from "../test/select";
import { entryUnits, parse } from "./CatalogueRecipe";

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

const croissant = {
  product: {
    id: "p3",
    name: "Croissant",
    category_id: "k3",
    category_name: "Bakery",
    base_unit: "pcs",
    ingredient: true,
    product: true,
    recipe_yield: "40.0000",
    hidden: false,
    points_sold: 2,
  },
  recipe_minutes: "60.00",
  on_hand: "58.0000",
  on_hand_points: 3,
  goes_into: [],
  sale: "itself",
  recipe: {
    point_id: "pA",
    lines: [
      {
        input_product_id: "i1",
        input_name: "Flour, type 550",
        base_unit: "g",
        quantity: "2400.0000",
        per_one: "60.0000",
        price: "0.90",
        priced_by: "stock",
        cost: "2.16",
      },
      {
        input_product_id: "i2",
        input_name: "Eggs",
        base_unit: "pcs",
        quantity: "6.0000",
        per_one: "0.1500",
        price: "0.22",
        priced_by: "stock",
        cost: "1.32",
      },
    ],
    material_cost: "0.09",
    missing_prices: [],
    without_minutes: [],
  },
  points: [
    {
      point_id: "pA",
      point_name: "Kitchen Žirmūnai",
      costs_point: "0.09",
      material_cost: "0.09",
      missing_prices: [],
      production_price: "0.54",
      production_missing: [],
      without_minutes: [],
      minutes: "1.50",
      hour: "18.00",
      internal_price: "1.10",
      internal_markup: "104",
    },
    {
      point_id: "pB",
      point_name: "Gedimino 12",
      costs_point: "1.10",
      missing_prices: [{ id: "i1", name: "Flour, type 550" }],
      production_missing: ["prices", "month"],
      without_minutes: [],
      minutes: "1.50",
      external_price: "2.60",
      external_markup: "136",
    },
  ],
};

const ingredients = [
  {
    id: "i1",
    name: "Flour, type 550",
    category_id: "k1",
    category_name: "Groceries",
    base_unit: "g",
    ingredient: true,
    product: false,
    hidden: false,
    points_sold: 0,
  },
  {
    id: "i2",
    name: "Eggs",
    category_id: "k1",
    category_name: "Groceries",
    base_unit: "pcs",
    ingredient: true,
    product: false,
    hidden: false,
    points_sold: 0,
  },
  {
    id: "i3",
    name: "Milk 3.5%",
    category_id: "k2",
    category_name: "Dairy",
    base_unit: "ml",
    ingredient: true,
    product: false,
    hidden: false,
    points_sold: 0,
  },
];

function stub(
  card: unknown = croissant,
  rights = ["org.catalog.edit", "org.catalog.view"],
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/products/{product_id}": card,
    "/v1/orgs/{org_id}/products": ingredients,
  });
}

test("the card: its marks, its details and what the recipe is for", async () => {
  stub();
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });

  await screen.findByRole("heading", { name: "Croissant" });
  for (const v of ["Ingredient", "Product", "Bakery", "Pieces"]) {
    screen.getAllByText(v);
  }
  screen.getAllByText("58 pcs at 3 points");
  screen.getByText("For 40 pcs · 60 min");
});

test("without prices the recipe is the same, and no Hide without catalog.edit", async () => {
  stub(
    {
      ...croissant,
      recipe: {
        lines: croissant.recipe.lines.map((l) => ({
          input_product_id: l.input_product_id,
          input_name: l.input_name,
          base_unit: l.base_unit,
          quantity: l.quantity,
          per_one: l.per_one,
        })),
        missing_prices: [],
        without_minutes: [],
      },
      points: [],
    },
    ["org.catalog.view"],
  );
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  const table = await within(
    await screen.findByRole("region", { name: "Recipe" }),
  ).findByRole("table");
  expect(
    within(table)
      .getAllByRole("columnheader")
      .map((h) => h.textContent),
  ).toEqual(["Ingredient", "For 40 pcs"]);
  expect(screen.queryByRole("button", { name: "Hide" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Edit recipe" })).toBeNull();
});

test("the recipe has one quantity for each ingredient, no prices and no choice of a point", async () => {
  const get = stub();
  renderAt("/orgs/o1/catalogue/p3?point=pB", { catalogue: true });
  const recipe = await screen.findByRole("region", { name: "Recipe" });
  within(recipe).getByText("For 40 pcs · 60 min");
  within(recipe).getByRole("heading", { name: "Recipe for 40 pcs · 60 min" });
  const rows = within(within(recipe).getByRole("table")).getAllByRole("row");
  expect(
    rows.map((r) => Array.from(r.children).map((c) => c.textContent)),
  ).toEqual([
    ["Ingredient", "For 40 pcs"],
    ["Flour, type 550", "2.4 kg"],
    ["Eggs", "6 pcs"],
  ]);
  // The phone's list has the same.
  expect(
    within(within(recipe).getByRole("list"))
      .getAllByRole("listitem")
      .map((l) => Array.from(l.children).map((c) => c.textContent)),
  ).toEqual([
    ["Flour, type 550", "2.4 kg"],
    ["Eggs", "6 pcs"],
  ]);
  expect(within(recipe).queryByRole("combobox")).toBeNull();
  expect(recipe.textContent).not.toMatch(
    /material cost|production price|costs at|no price/i,
  );
  // A point left in the address is not read.
  expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/products/{product_id}", {
    params: { path: { org_id: "o1", product_id: "p3" } },
  });
});

test("a recipe for one says For 1 pc", async () => {
  stub({
    ...croissant,
    product: { ...croissant.product, recipe_yield: "1.0000" },
    recipe_minutes: undefined,
  });
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  const recipe = await screen.findByRole("region", { name: "Recipe" });
  expect(
    within(recipe)
      .getAllByRole("columnheader")
      .map((h) => h.textContent),
  ).toEqual(["Ingredient", "For 1 pc"]);
  within(recipe).getByRole("heading", { name: "Recipe for 1 pc" });
});

test("Prices says what is missing: the ingredients by name, the minutes", async () => {
  stub({
    ...croissant,
    recipe_minutes: undefined,
    points: croissant.points.map((f) =>
      f.point_id === "pB"
        ? {
            ...f,
            minutes: undefined,
            production_missing: ["prices", "minutes"],
          }
        : f,
    ),
  });
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  const prices = await screen.findByRole("region", { name: "Prices" });
  // The table of a desktop and the card of a phone.
  expect(
    within(prices).getAllByText(
      "No price: Flour, type 550 · No minutes in the recipe",
    ),
  ).toHaveLength(2);
});

test("Hide sends the card hidden", async () => {
  stub();
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: croissant.product,
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  const [hide] = await screen.findAllByRole("button", { name: "Hide" });
  fireEvent.click(hide as HTMLElement);
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}",
      {
        params: { path: { org_id: "o1", product_id: "p3" } },
        body: {
          name: "Croissant",
          category_id: "k3",
          base_unit: "pcs",
          ingredient: true,
          product: true,
          hidden: true,
        },
      },
    ),
  );
});

test("Hide keeps the mark of a consumable", async () => {
  stub({
    ...croissant,
    product: {
      ...croissant.product,
      ingredient: false,
      product: false,
      consumable: true,
      recipe_yield: undefined,
    },
    recipe: undefined,
    recipe_minutes: undefined,
    goes_with: [],
    points: [],
  });
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: croissant.product,
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true, consumables: true });
  const [hide] = await screen.findAllByRole("button", { name: "Hide" });
  fireEvent.click(hide as HTMLElement);
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}",
      expect.objectContaining({
        body: expect.objectContaining({ consumable: true, hidden: true }),
      }),
    ),
  );
});

test("a hidden card is shown again", async () => {
  stub({ ...croissant, product: { ...croissant.product, hidden: true } });
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: croissant.product,
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  await screen.findByText(
    "Hidden: it is not offered in recipes, stock or sales",
  );
  const [show] = screen.getAllByRole("button", { name: "Show again" });
  fireEvent.click(show as HTMLElement);
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}",
      expect.objectContaining({
        body: expect.objectContaining({ hidden: false }),
      }),
    ),
  );
});

const usesPath = "/v1/orgs/{org_id}/products/{product_id}/uses";

/** The card with what the server says of its uses, read by someone with these rights. */
function stubUses(
  uses: unknown[],
  rights: string[] = [],
  points: { point_id: string; rights: string[] }[] = [],
  card: unknown = croissant,
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: ["org.catalog.edit", "org.catalog.view", ...rights].map(
        (right) => ({ right, via_platform_role: false }),
      ),
      points,
    },
    "/v1/orgs/{org_id}/products/{product_id}": card,
    [usesPath]: uses,
    "/v1/orgs/{org_id}/products": ingredients,
  });
}

/** Presses Delete of the card. */
async function pressDelete() {
  const [remove] = await screen.findAllByRole("button", { name: "Delete" });
  fireEvent.click(remove as HTMLElement);
}

test("Delete and Hide stand on every card, and Show again beside Delete on a hidden one", async () => {
  stub();
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  // On a desktop and on a phone.
  expect(await screen.findAllByRole("button", { name: "Delete" })).toHaveLength(
    2,
  );
  expect(screen.getAllByRole("button", { name: "Hide" })).toHaveLength(2);
  cleanup();
  stub({ ...croissant, product: { ...croissant.product, hidden: true } });
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  expect(
    await screen.findAllByRole("button", { name: "Show again" }),
  ).toHaveLength(2);
  expect(screen.getAllByRole("button", { name: "Delete" })).toHaveLength(2);
  expect(screen.queryByRole("button", { name: "Hide" })).toBeNull();
  cleanup();
  stub(croissant, ["org.catalog.view"]);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  await screen.findByRole("heading", { name: "Croissant" });
  expect(screen.queryByRole("button", { name: "Delete" })).toBeNull();
});

test("a used card that is in use nowhere is deleted after asking, and the catalogue opens", async () => {
  stubUses([]);
  const del = vi.spyOn(client, "DELETE").mockImplementation((async () => ({
    data: undefined,
    error: undefined,
    response: new Response(null, { status: 204 }),
  })) as never);
  const router = renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  await pressDelete();
  const confirm = screen.getByRole("dialog", { name: "Delete Croissant?" });
  await within(confirm).findByText(
    "Croissant is deleted for good. Old orders and the history stay as they are.",
  );
  expect(del).not.toHaveBeenCalled();
  fireEvent.click(within(confirm).getByRole("button", { name: "Delete" }));
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}",
      {
        params: { path: { org_id: "o1", product_id: "p3" } },
      },
    ),
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/catalogue"),
  );
});

const everyUse = [
  { kind: "stock", point_id: "m1", point_name: "Gedimino 12" },
  { kind: "recipe", id: "p7", name: "Cappuccino" },
  {
    kind: "order",
    point_id: "m1",
    point_name: "Gedimino 12",
    id: "o17",
    number: 17,
    day: "2027-01-02",
    order_type: "takeaway",
    customer: "guest",
  },
  { kind: "restock", point_id: "m2", point_name: "Pilies 4" },
  {
    kind: "count",
    point_id: "m2",
    point_name: "Pilies 4",
    id: "c1",
    day: "2027-01-01",
  },
  {
    kind: "request",
    point_id: "m1",
    point_name: "Gedimino 12",
    id: "r1",
    day: "2027-01-03",
    customer: "point",
    other_point_id: "m2",
    other_point_name: "Pilies 4",
  },
  {
    kind: "unsettled",
    point_id: "m1",
    point_name: "Gedimino 12",
    id: "o9",
    number: 9,
    day: "2026-12-30",
    order_type: "shipment",
    customer: "point",
    other_point_id: "m2",
    other_point_name: "Pilies 4",
  },
];

test("a card in use is not offered to be deleted: every place is listed, a link only where the reader may open it", async () => {
  stubUses(
    everyUse,
    [],
    [{ point_id: "m1", rights: ["point.stock.view", "point.sales.view"] }],
  );
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  await pressDelete();
  const dialog = await screen.findByRole("dialog", {
    name: "Croissant is in use",
  });
  expect(within(dialog).queryByRole("button", { name: "Delete" })).toBeNull();
  const list = within(dialog).getByRole("list");
  await waitFor(() =>
    expect(
      within(list)
        .getAllByRole("link")
        .map((a) => [a.textContent, a.getAttribute("href")]),
    ).toEqual([
      ["The stock of Gedimino 12", "/orgs/o1/points/m1/stock/p3"],
      ["The recipe of Cappuccino", "/orgs/o1/catalogue/p7"],
      ["Order 17", "/orgs/o1/points/m1/sales?order=o17"],
      ["The request of Pilies 4", "/orgs/o1/points/m1/sales/requests"],
      [
        "Order 9: did not arrive and is not refunded whole",
        "/orgs/o1/points/m1/sales/orders/o9",
      ],
    ]),
  );
  // Of Pilies 4 the reader opens nothing: plain text.
  within(list).getByText("The restocking of Pilies 4");
  within(list).getByText("The count of Pilies 4");
  within(list).getByText("Gedimino 12 · 2 Jan 2027");
});

test("a card that came into use while the question stood open shows the same list", async () => {
  stubUses([]);
  vi.spyOn(client, "DELETE").mockImplementation((async () => ({
    data: undefined,
    error: {
      code: "product_in_use",
      params: { uses: [{ kind: "recipe", id: "p7", name: "Cappuccino" }] },
    },
    response: new Response(null, { status: 409 }),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  await pressDelete();
  const confirm = screen.getByRole("dialog", { name: "Delete Croissant?" });
  fireEvent.click(
    await within(confirm).findByRole("button", { name: "Delete" }),
  );
  const dialog = await screen.findByRole("dialog", {
    name: "Croissant is in use",
  });
  within(dialog).getByRole("link", { name: "The recipe of Cappuccino" });
  expect(within(dialog).queryByRole("button", { name: "Delete" })).toBeNull();
});

test("no recipe: an empty state with Add a recipe, which opens the dialog", async () => {
  stub({
    ...croissant,
    product: { ...croissant.product, recipe_yield: undefined },
    recipe_minutes: undefined,
    recipe: undefined,
  });
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  fireEvent.click(await screen.findByRole("button", { name: "Add a recipe" }));
  screen.getByRole("dialog", { name: "Recipe of Croissant" });
});

test("the recipe dialog shows no cost, takes quantities in a unit of entry, and saves the recipe", async () => {
  stub();
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: {},
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  const [edit] = await screen.findAllByRole("button", { name: "Edit recipe" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Recipe of Croissant" });
  expect(
    (within(dialog).getByLabelText("The recipe is for") as HTMLInputElement)
      .value,
  ).toBe("40");
  expect(
    (
      within(dialog).getByLabelText(
        "From start to end it takes",
      ) as HTMLInputElement
    ).value,
  ).toBe("60");
  expect(
    (
      within(dialog).getByLabelText(
        "Quantity of Flour, type 550",
      ) as HTMLInputElement
    ).value,
  ).toBe("2.4");
  expect(shown(within(dialog).getByLabelText("Unit of Flour, type 550"))).toBe(
    "kg",
  );
  // No note about the oven (#1006).
  expect(within(dialog).queryByText(/oven/i)).toBeNull();
  // The dialog shows no prices and no cost: they are on the card once the recipe is saved.
  within(dialog).getByText(
    "Applies from now. What was already made keeps what it took",
  );
  expect(
    within(dialog).queryByText(/material cost|production price|0\.90/i),
  ).toBeNull();
  fireEvent.change(within(dialog).getByLabelText("The recipe is for"), {
    target: { value: "20" },
  });
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Add an ingredient" }),
  );
  const selects = within(dialog).getAllByRole("combobox", {
    name: "Ingredient",
  });
  // With search, the category as the second line; the unit is a short list, without search.
  const third = selects[2] as HTMLElement;
  await offered(third, "Milk 3.5%");
  fireEvent.change(third, { target: { value: "milk" } });
  const [milk, ...others] = within(dialog).getAllByRole("option");
  expect(others).toHaveLength(0);
  expect(milk?.querySelector(".text-caption")?.textContent).toBe("Dairy");
  fireEvent.keyDown(third, { key: "Escape" });
  await chooseWithSearch(third, "Milk 3.5%");
  expect(within(dialog).getByLabelText("Unit of Milk 3.5%")).toBeInstanceOf(
    HTMLButtonElement,
  );
  expect(choices(within(dialog).getByLabelText("Unit of Milk 3.5%"))).toEqual([
    "l",
    "ml",
  ]);
  fireEvent.change(within(dialog).getByLabelText("Quantity of Milk 3.5%"), {
    target: { value: "1,2" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Remove Eggs" }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}/recipe",
      {
        params: { path: { org_id: "o1", product_id: "p3" } },
        body: {
          yield: "20",
          minutes: "60",
          lines: [
            { input_product_id: "i1", quantity: "2.4", unit: "kg" },
            { input_product_id: "i3", quantity: "1.2", unit: "l" },
          ],
        },
      },
    ),
  );
  // Saved, the dialog closes onto the card, whose Prices say what one costs to make.
  await waitFor(() =>
    expect(
      screen.queryByRole("dialog", { name: "Recipe of Croissant" }),
    ).toBeNull(),
  );
  const prices = within(
    within(screen.getByRole("region", { name: "Prices" })).getByRole("table"),
  );
  prices.getByText("0.54");
  prices.getByText("1.5 min at 18.00 an hour");
});

test("a recipe needs a quantity to be saved; without ingredients it is removed", async () => {
  stub();
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  const [edit] = await screen.findAllByRole("button", { name: "Edit recipe" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Recipe of Croissant" });
  const save = within(dialog).getByRole("button", {
    name: "Save",
  }) as HTMLButtonElement;
  expect(save.disabled).toBe(false);
  fireEvent.change(within(dialog).getByLabelText("The recipe is for"), {
    target: { value: "0" },
  });
  expect(save.disabled).toBe(true);
  fireEvent.change(within(dialog).getByLabelText("The recipe is for"), {
    target: { value: "40" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Remove Eggs" }));
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Remove Flour, type 550" }),
  );
  // Without ingredients the recipe is removed, which may be saved.
  within(dialog).getByText("Without ingredients the recipe is removed");
  expect(save.disabled).toBe(false);
});

test("the recipe dialog's labels: the minutes say the cooking time in Russian, and no oven", () => {
  expect(catalogueRu.card.takes).toBe("Время приготовления");
  expect("ovenIncluded" in catalogueEn.card).toBe(false);
  expect("ovenIncluded" in catalogueRu.card).toBe(false);
});

test("units of entry and numbers as typed", () => {
  expect(entryUnits("g")).toEqual(["kg", "g"]);
  expect(entryUnits("ml")).toEqual(["l", "ml"]);
  expect(entryUnits("pcs")).toEqual(["pcs"]);
  expect(parse("1,5")).toBe(1.5);
  expect(Number.isNaN(parse("1e2"))).toBe(true);
});

const kitchenPrices = {
  product_id: "p3",
  point_id: "pA",
  today: "2026-12-28",
  internal: { kind: "internal", price: "1.10", starts_on: "2026-11-03" },
  history: [
    { kind: "internal", price: "1.10", starts_on: "2026-11-03" },
    { kind: "internal", price: "1.00", starts_on: "2026-09-01" },
  ],
};

function stubPrices(
  rights = ["org.catalog.edit", "org.catalog.view", "point.prices.edit"],
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/products/{product_id}": croissant,
    "/v1/orgs/{org_id}/products": ingredients,
    "/v1/orgs/{org_id}/products/{product_id}/prices/{point_id}": kitchenPrices,
  });
}

test("Prices: a row for each point with the production price, its minutes and hour or why there is none, and the prices with markups", async () => {
  stubPrices();
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  const section = await screen.findByRole("region", { name: "Prices" });
  const table = within(section).getByRole("table");
  const row = (name: string) =>
    within(table).getByText(name).closest("tr") as HTMLElement;
  expect(
    within(table)
      .getAllByRole("columnheader")
      .map((h) => h.textContent),
  ).toEqual([
    "Point",
    "Costs the point",
    "Production price",
    "Internal price",
    "Markup",
    "External price",
    "Markup",
    "",
  ]);
  const kitchen = row("Kitchen Žirmūnai");
  for (const v of [
    "0.09",
    "0.54",
    "1.5 min at 18.00 an hour",
    "1.10",
    "+104%",
    "Not sold here",
  ]) {
    within(kitchen).getAllByText(v);
  }
  // Every reason a figure is missing, the missing prices named.
  const gedimino = row("Gedimino 12");
  for (const v of ["1.10", "Ships at cost", "2.60", "+136%"]) {
    within(gedimino).getByText(v);
  }
  within(gedimino).getByText("No price: Flour, type 550 · No ended month yet");
  // A phone card names the production price, or why there is none.
  screen.getByText("0.54 · 1.5 min at 18.00 an hour");
  within(kitchen).getByRole("button", {
    name: "Change the prices at Kitchen Žirmūnai",
  });
});

test("without point.prices.edit there is no Change; without prices at any point no Prices", async () => {
  stubPrices(["org.catalog.view"]);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  const section = await screen.findByRole("region", { name: "Prices" });
  expect(
    within(section).queryAllByRole("button", { name: /Change the prices/ }),
  ).toHaveLength(0);
  cleanup();
  stub({ ...croissant, points: [] }, ["org.catalog.view"]);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  await screen.findByRole("heading", { name: "Croissant" });
  expect(screen.queryByRole("region", { name: "Prices" })).toBeNull();
});

test("Change opens the prices of the point: the markup as typed, from today, the earlier ones, and sends the changed kind", async () => {
  stubPrices();
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: kitchenPrices,
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  const section = await screen.findByRole("region", { name: "Prices" });
  const [change] = within(section).getAllByRole("button", {
    name: "Change the prices at Kitchen Žirmūnai",
  });
  fireEvent.click(change as HTMLElement);
  const dialog = screen.getByRole("dialog", {
    name: "Prices at Kitchen Žirmūnai",
  });
  const internal = (await within(dialog).findByLabelText(
    "Internal price",
  )) as HTMLInputElement;
  expect(internal.value).toBe("1.10");
  within(dialog).getByText("+104% over the production price");
  within(dialog).getByText("Empty: guests are not offered it");
  within(dialog).getByText("In force from today, 28 Dec 2026");
  within(dialog).getByText("Internal price before");
  // The earlier prices: the day they started and the price, nobody named.
  expect(
    within(within(dialog).getByRole("table"))
      .getAllByRole("columnheader")
      .map((h) => h.textContent),
  ).toEqual(["From", "Price"]);
  within(dialog).getByText("3 Nov 2026");
  within(dialog).getByText(/^1 Sept? 2026$/);
  const save = within(dialog).getByRole("button", {
    name: "Save",
  }) as HTMLButtonElement;
  expect(save.disabled).toBe(true);
  fireEvent.change(internal, { target: { value: "1.005" } });
  within(dialog).getByText("A price is zero or more, with up to two decimals.");
  expect(save.disabled).toBe(true);
  fireEvent.change(internal, { target: { value: "1,15" } });
  within(dialog).getByText("+113% over the production price");
  fireEvent.click(save);
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}/prices/{point_id}",
      {
        params: { path: { org_id: "o1", product_id: "p3", point_id: "pA" } },
        body: { kind: "internal", price: "1.15" },
      },
    ),
  );
  expect(put).toHaveBeenCalledTimes(1);
  await waitFor(() =>
    expect(
      screen.queryByRole("dialog", { name: "Prices at Kitchen Žirmūnai" }),
    ).toBeNull(),
  );
});

test("an emptied price is sent with no price: not sold here, or ships at cost", async () => {
  stubPrices();
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: kitchenPrices,
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  const section = await screen.findByRole("region", { name: "Prices" });
  const [change] = within(section).getAllByRole("button", {
    name: "Change the prices at Kitchen Žirmūnai",
  });
  fireEvent.click(change as HTMLElement);
  const dialog = screen.getByRole("dialog", {
    name: "Prices at Kitchen Žirmūnai",
  });
  const internal = await within(dialog).findByLabelText("Internal price");
  fireEvent.change(internal, { target: { value: "" } });
  within(dialog).getByText("Empty: it ships at cost");
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}/prices/{point_id}",
      expect.objectContaining({ body: { kind: "internal" } }),
    ),
  );
});

/** Croissant with these marks and no recipe; `left` keeps the internal price at the kitchen. */
function withoutRecipe(product: boolean, left: boolean) {
  return {
    ...croissant,
    recipe: undefined,
    recipe_minutes: undefined,
    product: { ...croissant.product, product, recipe_yield: undefined },
    points: croissant.points.map((f) => ({
      ...f,
      internal_price: left ? f.internal_price : undefined,
      internal_markup: left ? f.internal_markup : undefined,
      external_price: product ? f.external_price : undefined,
      external_markup: product ? f.external_markup : undefined,
    })),
  };
}

function stubCard(card: unknown) {
  const get = stubPrices();
  const base = get.getMockImplementation();
  get.mockImplementation((async (path: string, init: unknown) =>
    path === "/v1/orgs/{org_id}/products/{product_id}"
      ? { data: card, error: undefined, response: new Response() }
      : (base as unknown as (p: string, i: unknown) => unknown)(
          path,
          init,
        )) as never);
}

async function priceHeaders() {
  const section = await screen.findByRole("region", { name: "Prices" });
  return within(within(section).getByRole("table"))
    .getAllByRole("columnheader")
    .map((h) => h.textContent);
}

test("an ingredient with a recipe has the internal price with its markup", async () => {
  stubPrices();
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  expect(await priceHeaders()).toEqual([
    "Point",
    "Costs the point",
    "Production price",
    "Internal price",
    "Markup",
    "External price",
    "Markup",
    "",
  ]);
  screen.getAllByText("+104%");
  // Change offers a new one: the field is typed in, not only ended.
  const section = screen.getByRole("region", { name: "Prices" });
  const [change] = within(section).getAllByRole("button", {
    name: "Change the prices at Kitchen Žirmūnai",
  });
  fireEvent.click(change as HTMLElement);
  const dialog = screen.getByRole("dialog", {
    name: "Prices at Kitchen Žirmūnai",
  });
  const internal = (await within(dialog).findByLabelText(
    "Internal price",
  )) as HTMLInputElement;
  expect(internal.readOnly).toBe(false);
  expect(
    within(dialog).queryByRole("button", { name: "End the internal price" }),
  ).toBeNull();
  fireEvent.change(internal, { target: { value: "1.15" } });
  expect(
    (within(dialog).getByRole("button", { name: "Save" }) as HTMLButtonElement)
      .disabled,
  ).toBe(false);
});

test("any other card has no internal price, on a phone either", async () => {
  // A drink made for the guest: a recipe without the Ingredient mark.
  stubCard({
    ...withoutRecipe(true, false),
    product: { ...croissant.product, ingredient: false },
    recipe: croissant.recipe,
  });
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  const headers = [
    "Point",
    "Costs the point",
    "Production price",
    "External price",
    "Markup",
    "",
  ];
  expect(await priceHeaders()).toEqual(headers);
  const drink = screen.getByRole("region", { name: "Prices" });
  expect(within(drink).queryByText(/Internal/)).toBeNull();
  expect(
    within(drink).getAllByRole("button", { name: /Change the prices/ }),
  ).toHaveLength(4);
  cleanup();

  // A bought ingredient can have no price: nothing to change, nothing said of shipping.
  stubCard(withoutRecipe(false, false));
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  expect(await priceHeaders()).toEqual(headers);
  const bought = screen.getByRole("region", { name: "Prices" });
  expect(within(bought).queryByText(/Internal/)).toBeNull();
  expect(within(bought).queryByText("Ships at cost")).toBeNull();
  expect(within(bought).queryAllByRole("button")).toHaveLength(0);
});

test("an internal price that outlived its recipe is shown and Change only ends it, also on a card with no other price", async () => {
  stubCard(withoutRecipe(false, true));
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: kitchenPrices,
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  expect(await priceHeaders()).toContain("Internal price");
  const section = screen.getByRole("region", { name: "Prices" });
  within(section).getAllByText("1.10");
  // Only the point with the price left has something to change.
  expect(
    within(section).queryAllByRole("button", { name: /Gedimino 12/ }),
  ).toHaveLength(0);
  const [change] = within(section).getAllByRole("button", {
    name: "Change the prices at Kitchen Žirmūnai",
  });
  fireEvent.click(change as HTMLElement);
  const dialog = screen.getByRole("dialog", {
    name: "Prices at Kitchen Žirmūnai",
  });
  const internal = (await within(dialog).findByLabelText(
    "Internal price",
  )) as HTMLInputElement;
  expect(internal.value).toBe("1.10");
  expect(internal.readOnly).toBe(true);
  expect(within(dialog).queryByLabelText("External price")).toBeNull();
  const save = within(dialog).getByRole("button", {
    name: "Save",
  }) as HTMLButtonElement;
  expect(save.disabled).toBe(true);
  const end = () =>
    fireEvent.click(
      within(dialog).getByRole("button", { name: "End the internal price" }),
    );
  end();
  expect(internal.value).toBe("");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Keep the internal price" }),
  );
  expect(internal.value).toBe("1.10");
  expect(save.disabled).toBe(true);
  end();
  fireEvent.click(save);
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}/prices/{point_id}",
      {
        params: { path: { org_id: "o1", product_id: "p3", point_id: "pA" } },
        body: { kind: "internal" },
      },
    ),
  );
  expect(put).toHaveBeenCalledTimes(1);
});

test("on a product a left internal price is locked beside the external one, which is set as before", async () => {
  stubCard(withoutRecipe(true, true));
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  const section = await screen.findByRole("region", { name: "Prices" });
  const [change] = within(section).getAllByRole("button", {
    name: "Change the prices at Kitchen Žirmūnai",
  });
  fireEvent.click(change as HTMLElement);
  const dialog = screen.getByRole("dialog", {
    name: "Prices at Kitchen Žirmūnai",
  });
  const internal = (await within(dialog).findByLabelText(
    "Internal price",
  )) as HTMLInputElement;
  expect(internal.readOnly).toBe(true);
  const external = within(dialog).getByLabelText(
    "External price",
  ) as HTMLInputElement;
  expect(external.readOnly).toBe(false);
});

const ending = [
  {
    point_id: "pB",
    point_name: "Gedimino 12",
    kind: "external",
    price: "2.60",
  },
  { point_id: "pC", point_name: "Pilies 4", kind: "external" },
];

function stubEdit(endings: unknown[]) {
  const get = stubPrices();
  const base = get.getMockImplementation();
  get.mockImplementation((async (path: string, init: unknown) =>
    path === "/v1/orgs/{org_id}/product-categories"
      ? {
          data: [{ id: "k3", name: "Bakery", hidden: false, products: 1 }],
          error: undefined,
          response: new Response(),
        }
      : path === "/v1/orgs/{org_id}/products/{product_id}/ending-prices"
        ? { data: endings, error: undefined, response: new Response() }
        : (base as unknown as (p: string, i: unknown) => unknown)(
            path,
            init,
          )) as never);
  return get;
}

test("taking the Product mark off asks which prices end today, a price without prices.view named without its figure", async () => {
  const get = stubEdit(ending);
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: croissant.product,
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  await screen.findByRole("heading", { name: "Croissant" });
  const [edit] = screen.getAllByRole("button", { name: "Edit" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Change the card" });
  await offered(within(dialog).getByLabelText("Category"), "Bakery");
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /Product/ }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  const confirm = await screen.findByRole("dialog", {
    name: "These prices end today",
  });
  expect(get).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/products/{product_id}/ending-prices",
    {
      params: {
        path: { org_id: "o1", product_id: "p3" },
        query: { ingredient: true, product: false, recipe: true },
      },
    },
  );
  const gedimino = within(confirm)
    .getByText("External price at Gedimino 12")
    .closest("li") as HTMLElement;
  within(gedimino).getByText("2.60");
  const pilies = within(confirm)
    .getByText("External price at Pilies 4")
    .closest("li") as HTMLElement;
  expect(pilies.textContent).toBe("External price at Pilies 4");
  expect(put).not.toHaveBeenCalled();
  fireEvent.click(
    within(confirm).getByRole("button", { name: "Save and end them" }),
  );
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}",
      {
        params: { path: { org_id: "o1", product_id: "p3" } },
        body: {
          name: "Croissant",
          category_id: "k3",
          base_unit: "pcs",
          ingredient: true,
          product: false,
          hidden: false,
        },
      },
    ),
  );
});

test("with no price to end, or no mark taken off, the card saves without asking", async () => {
  const get = stubEdit([]);
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: croissant.product,
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  await screen.findByRole("heading", { name: "Croissant" });
  const [edit] = screen.getAllByRole("button", { name: "Edit" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Change the card" });
  await offered(within(dialog).getByLabelText("Category"), "Bakery");
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Croissant, butter" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1));
  expect(get).not.toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/products/{product_id}/ending-prices",
    expect.anything(),
  );
  cleanup();
  put.mockClear();
  stubEdit([]);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  await screen.findByRole("heading", { name: "Croissant" });
  const [again] = screen.getAllByRole("button", { name: "Edit" });
  fireEvent.click(again as HTMLElement);
  const second = screen.getByRole("dialog", { name: "Change the card" });
  await offered(within(second).getByLabelText("Category"), "Bakery");
  fireEvent.click(within(second).getByRole("checkbox", { name: /Ingredient/ }));
  fireEvent.click(within(second).getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1));
  expect(
    screen.queryByRole("dialog", { name: "These prices end today" }),
  ).toBeNull();
});

test("removing the recipe asks nothing and ends no price: it saves with no lines", async () => {
  const get = stubEdit([
    {
      point_id: "pA",
      point_name: "Kitchen Žirmūnai",
      kind: "internal",
      price: "1.10",
    },
  ]);
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: {},
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  const [edit] = await screen.findAllByRole("button", { name: "Edit recipe" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Recipe of Croissant" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Remove Eggs" }));
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Remove Flour, type 550" }),
  );
  within(dialog).getByText("Without ingredients the recipe is removed");
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}/recipe",
      {
        params: { path: { org_id: "o1", product_id: "p3" } },
        body: { lines: [] },
      },
    ),
  );
  expect(
    screen.queryByRole("dialog", { name: "These prices end today" }),
  ).toBeNull();
  expect(get).not.toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/products/{product_id}/ending-prices",
    expect.anything(),
  );
});

test("Edit locks the unit of a card that was used, and leaves it free on one used nowhere", async () => {
  stubEdit([]);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  await screen.findByRole("heading", { name: "Croissant" });
  const [edit] = screen.getAllByRole("button", { name: "Edit" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Change the card" });
  expect(
    (within(dialog).getByRole("radio", { name: "Pieces" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
  within(dialog).getByText("The unit does not change once the card was used");
  cleanup();
  stub({
    product: { ...ingredients[2], category_name: "Dairy" },
    on_hand: "0.0000",
    on_hand_points: 0,
    goes_into: [],
    sale: "not_sold",
    points: [],
  });
  renderAt("/orgs/o1/catalogue/i3", { catalogue: true });
  await screen.findByRole("heading", { name: "Milk 3.5%" });
  const [again] = screen.getAllByRole("button", { name: "Edit" });
  fireEvent.click(again as HTMLElement);
  const second = screen.getByRole("dialog", { name: "Change the card" });
  expect(
    (within(second).getByRole("radio", { name: "Grams" }) as HTMLButtonElement)
      .disabled,
  ).toBe(false);
});
test("once the change is saved the Prices part shows the ended price as empty", async () => {
  const get = stubEdit(ending);
  vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: croissant.product,
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  await screen.findByRole("heading", { name: "Croissant" });
  const base = get.getMockImplementation();
  const ended = {
    ...croissant,
    points: croissant.points.map((f) => ({
      ...f,
      external_price: undefined,
      external_markup: undefined,
    })),
  };
  const [edit] = screen.getAllByRole("button", { name: "Edit" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Change the card" });
  await offered(within(dialog).getByLabelText("Category"), "Bakery");
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /Product/ }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  const confirm = await screen.findByRole("dialog", {
    name: "These prices end today",
  });
  get.mockImplementation((async (path: string, init: unknown) =>
    path === "/v1/orgs/{org_id}/products/{product_id}"
      ? { data: ended, error: undefined, response: new Response() }
      : (base as unknown as (p: string, i: unknown) => unknown)(
          path,
          init,
        )) as never);
  fireEvent.click(
    within(confirm).getByRole("button", { name: "Save and end them" }),
  );
  const section = await screen.findByRole("region", { name: "Prices" });
  const row = within(within(section).getByRole("table"))
    .getByText("Gedimino 12")
    .closest("tr") as HTMLElement;
  await waitFor(() => expect(within(row).queryByText("2.60")).toBeNull());
  within(row).getByText("Not sold here");
});

const packed = {
  ...croissant,
  product: {
    ...croissant.product,
    content_quantity: "1000.0000",
    content_unit: "g",
  },
};

function stubPacked() {
  const get = stub(packed);
  const base = get.getMockImplementation();
  get.mockImplementation((async (path: string, init: unknown) =>
    path === "/v1/orgs/{org_id}/product-categories"
      ? {
          data: [{ id: "k3", name: "Bakery", hidden: false, products: 1 }],
          error: undefined,
          response: new Response(),
        }
      : (base as unknown as (p: string, i: unknown) => unknown)(
          path,
          init,
        )) as never);
  return get;
}

test("with pack_contents what is inside one piece stands among the details, a dash when not said", async () => {
  stub(packed);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true, packContents: true });
  await screen.findByRole("heading", { name: "Croissant" });
  const [label] = screen.getAllByText("Inside one piece");
  expect(label?.nextElementSibling?.textContent).toBe("1 kg");
  cleanup();

  stub();
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true, packContents: true });
  await screen.findByRole("heading", { name: "Croissant" });
  const [none] = screen.getAllByText("Inside one piece");
  expect(none?.nextElementSibling?.textContent).toBe("—");
  cleanup();

  // Without the feature it is not shown.
  stub(packed);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  await screen.findByRole("heading", { name: "Croissant" });
  expect(screen.queryByText("Inside one piece")).toBeNull();
});

test("Edit changes what is inside one piece while the unit is locked; Hide keeps it", async () => {
  stubPacked();
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: packed.product,
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true, packContents: true });
  await screen.findByRole("heading", { name: "Croissant" });
  const [edit] = screen.getAllByRole("button", { name: "Edit" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Change the card" });
  await offered(within(dialog).getByLabelText("Category"), "Bakery");
  // The card was used: its unit is locked, what is inside one is not.
  const unit = within(dialog).getByRole("radiogroup", { name: "Unit" });
  expect(
    (within(unit).getByRole("radio", { name: "Pieces" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
  const inside = within(dialog).getByLabelText(
    "Inside one piece",
  ) as HTMLInputElement;
  expect(inside.value).toBe("1000");
  const units = within(dialog).getByRole("radiogroup", {
    name: "Unit of what is inside one piece",
  });
  within(units).getByRole("radio", { name: "Grams", checked: true });
  fireEvent.change(inside, { target: { value: "1,5" } });
  fireEvent.click(within(units).getByRole("radio", { name: "ml" }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}",
      {
        params: { path: { org_id: "o1", product_id: "p3" } },
        body: {
          name: "Croissant",
          category_id: "k3",
          base_unit: "pcs",
          ingredient: true,
          product: true,
          hidden: false,
          content_quantity: "1.5",
          content_unit: "ml",
        },
      },
    ),
  );
  put.mockClear();
  const [hide] = screen.getAllByRole("button", { name: "Hide" });
  fireEvent.click(hide as HTMLElement);
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}",
      {
        params: { path: { org_id: "o1", product_id: "p3" } },
        body: {
          name: "Croissant",
          category_id: "k3",
          base_unit: "pcs",
          ingredient: true,
          product: true,
          hidden: true,
          content_quantity: "1000.0000",
          content_unit: "g",
        },
      },
    ),
  );
});

test("pieces inside one piece are shown, and Edit offers them while the unit is locked", async () => {
  stub({
    ...packed,
    product: {
      ...packed.product,
      content_quantity: "20.0000",
      content_unit: "pcs",
    },
  });
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true, packContents: true });
  await screen.findByRole("heading", { name: "Croissant" });
  const [label] = screen.getAllByText("Inside one piece");
  expect(label?.nextElementSibling?.textContent).toBe("20 pcs");
  const [edit] = screen.getAllByRole("button", { name: "Edit" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Change the card" });
  expect(
    within(dialog).getByLabelText<HTMLInputElement>("Inside one piece").value,
  ).toBe("20");
  const units = within(dialog).getByRole("radiogroup", {
    name: "Unit of what is inside one piece",
  });
  const pieces = within(units).getByRole("radio", {
    name: "Pieces",
    checked: true,
  }) as HTMLButtonElement;
  expect(pieces.disabled).toBe(false);
});

test("emptied, what is inside one piece is not sent", async () => {
  stubPacked();
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: croissant.product,
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true, packContents: true });
  await screen.findByRole("heading", { name: "Croissant" });
  const [edit] = screen.getAllByRole("button", { name: "Edit" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Change the card" });
  await offered(within(dialog).getByLabelText("Category"), "Bakery");
  fireEvent.change(within(dialog).getByLabelText("Inside one piece"), {
    target: { value: "" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalled());
  const [, init] = put.mock.calls[0] as [string, { body: object }];
  expect(init.body).not.toHaveProperty("content_quantity");
  expect(init.body).not.toHaveProperty("content_unit");
});

test("without catalog.edit what is inside one piece is shown and not changed", async () => {
  stub(packed, ["org.catalog.view"]);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true, packContents: true });
  await screen.findByRole("heading", { name: "Croissant" });
  const [label] = screen.getAllByText("Inside one piece");
  expect(label?.nextElementSibling?.textContent).toBe("1 kg");
  expect(screen.queryByRole("button", { name: "Edit" })).toBeNull();
});

const paperCup = {
  product: {
    id: "p5",
    name: "Paper cup, 250 ml",
    category_id: "k4",
    category_name: "Packaging",
    base_unit: "pcs",
    ingredient: false,
    product: false,
    consumable: true,
    hidden: false,
    points_sold: 0,
  },
  on_hand: "800.0000",
  on_hand_points: 2,
  goes_into: [],
  goes_with: [
    { id: "p1", name: "Cappuccino" },
    { id: "p2", name: "Latte" },
  ],
  sale: "not_sold",
  points: [
    {
      point_id: "pA",
      point_name: "Mira",
      costs_point: "0.05",
      missing_prices: [],
      without_minutes: [],
      production_missing: [],
    },
  ],
};

test("with consumables a consumable's card shows what is in stock and the products it goes with, no recipe and no prices", async () => {
  stub(paperCup);
  renderAt("/orgs/o1/catalogue/p5", { catalogue: true, consumables: true });
  await screen.findByRole("heading", { name: "Paper cup, 250 ml" });
  screen.getAllByText("Consumable");
  screen.getAllByText("800 pcs at 2 points");
  screen.getAllByText("Goes with");
  screen.getAllByRole("button", { name: "2 products" });
  expect(screen.queryByRole("region", { name: "Recipe" })).toBeNull();
  expect(screen.queryByText("Add a recipe")).toBeNull();
  expect(screen.queryByText("Mira")).toBeNull();
});

test("a consumable that goes with nothing yet says so", async () => {
  stub({ ...paperCup, goes_with: [] });
  renderAt("/orgs/o1/catalogue/p5", { catalogue: true, consumables: true });
  await screen.findByRole("heading", { name: "Paper cup, 250 ml" });
  screen.getAllByText("No product yet");
});

test("without consumables a card is shown as before, with its recipe section", async () => {
  stub({ ...paperCup, goes_with: undefined });
  renderAt("/orgs/o1/catalogue/p5", { catalogue: true });
  await screen.findByRole("heading", { name: "Paper cup, 250 ml" });
  screen.getByRole("region", { name: "Recipe" });
  expect(screen.queryByText("Goes with")).toBeNull();
  expect(screen.queryByText("Consumable")).toBeNull();
});

// An ingredient that is not a product, kept in stock, with an internal price left at one point.
const sugarSticks = {
  ...croissant,
  product: {
    ...croissant.product,
    id: "p7",
    name: "Sugar sticks",
    product: false,
    recipe_yield: undefined,
    points_sold: 0,
  },
  recipe: undefined,
  recipe_minutes: undefined,
  sale: "not_sold",
};

function stubSwitch(card: unknown, endings: unknown[] = []) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: ["org.catalog.edit", "org.catalog.view"].map((right) => ({
        right,
        via_platform_role: false,
      })),
      points: [],
    },
    "/v1/orgs/{org_id}/products/{product_id}": card,
    "/v1/orgs/{org_id}/products": ingredients,
    "/v1/orgs/{org_id}/product-categories": [
      { id: "k3", name: "Bakery", hidden: false, products: 1 },
    ],
    "/v1/orgs/{org_id}/products/{product_id}/ending-prices": endings,
    // A Product card shows its consumables with the feature.
    "/v1/orgs/{org_id}/products/{product_id}/consumables": {
      product_id: "p3",
      lines: [],
    },
  });
}

const openChange = async (name: string) => {
  await screen.findByRole("heading", { name });
  const [edit] = screen.getAllByRole("button", { name: "Edit" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Change the card" });
  await offered(within(dialog).getByLabelText("Category"), "Bakery");
  return dialog;
};

test("with consumables Change the card switches an ingredient to a consumable, naming the internal prices that end", async () => {
  const get = stubSwitch(sugarSticks, [
    {
      point_id: "pA",
      point_name: "Gedimino 12",
      kind: "internal",
      price: "0.08",
    },
  ]);
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: { ...sugarSticks.product, ingredient: false, consumable: true },
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p7", { catalogue: true, consumables: true });
  const dialog = await openChange("Sugar sticks");
  const ingredient = within(dialog).getByRole("checkbox", {
    name: /Ingredient/,
  });
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /Consumable/ }));
  expect((ingredient as HTMLInputElement).checked).toBe(false);
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  const confirm = await screen.findByRole("dialog", {
    name: "These prices end today",
  });
  expect(get).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/products/{product_id}/ending-prices",
    {
      params: {
        path: { org_id: "o1", product_id: "p7" },
        query: { ingredient: false, product: false, recipe: true },
      },
    },
  );
  within(confirm).getByText("Internal price at Gedimino 12");
  fireEvent.click(
    within(confirm).getByRole("button", { name: "Save and end them" }),
  );
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}",
      {
        params: { path: { org_id: "o1", product_id: "p7" } },
        body: {
          name: "Sugar sticks",
          category_id: "k3",
          base_unit: "pcs",
          ingredient: false,
          product: false,
          consumable: true,
          hidden: false,
        },
      },
    ),
  );
});

test("a refused switch names the recipes the ingredient stands in", async () => {
  stubSwitch(sugarSticks);
  vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: undefined,
    error: {
      code: "product_consumable_in_recipes",
      params: {
        recipes: [
          { id: "p1", name: "Latte" },
          { id: "p2", name: "Mocha" },
        ],
      },
    },
    response: new Response(null, { status: 409 }),
  })) as never);
  renderAt("/orgs/o1/catalogue/p7", { catalogue: true, consumables: true });
  const dialog = await openChange("Sugar sticks");
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /Consumable/ }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await within(dialog).findByText(/This card stands in recipes: Latte; Mocha/);
});

test("a consumable is offered Ingredient back; a product is not offered Consumable", async () => {
  stubSwitch({
    ...sugarSticks,
    product: { ...sugarSticks.product, ingredient: false, consumable: true },
  });
  renderAt("/orgs/o1/catalogue/p7", { catalogue: true, consumables: true });
  let dialog = await openChange("Sugar sticks");
  const consumable = within(dialog).getByRole("checkbox", {
    name: /Consumable/,
  });
  expect((consumable as HTMLInputElement).checked).toBe(true);
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /Ingredient/ }));
  expect((consumable as HTMLInputElement).checked).toBe(false);
  cleanup();

  stubSwitch(croissant);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true, consumables: true });
  dialog = await openChange("Croissant");
  expect(
    within(dialog).queryByRole("checkbox", { name: /Consumable/ }),
  ).toBeNull();
});

test("a refused switch back names the products the consumable goes with", async () => {
  stubSwitch({
    ...sugarSticks,
    product: { ...sugarSticks.product, ingredient: false, consumable: true },
  });
  vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: undefined,
    error: {
      code: "product_consumable_goes_with",
      params: { products: [{ id: "p1", name: "Latte" }] },
    },
    response: new Response(null, { status: 409 }),
  })) as never);
  renderAt("/orgs/o1/catalogue/p7", { catalogue: true, consumables: true });
  const dialog = await openChange("Sugar sticks");
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /Ingredient/ }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await within(dialog).findByText(/This consumable goes with products: Latte/);
});

const latteConsumables = {
  product_id: "p3",
  lines: [
    {
      order_type: "on_site",
      consumable_id: "c3",
      consumable_name: "Napkin",
      base_unit: "pcs",
      quantity: "1.0000",
    },
    {
      order_type: "takeaway",
      consumable_id: "c1",
      consumable_name: "Paper cup, 250 ml",
      base_unit: "pcs",
      quantity: "1.0000",
    },
    {
      order_type: "takeaway",
      consumable_id: "c3",
      consumable_name: "Napkin",
      base_unit: "pcs",
      quantity: "1.0000",
    },
  ],
};

const consumableCards = [
  {
    id: "c1",
    name: "Paper cup, 250 ml",
    category_id: "k9",
    category_name: "Packaging",
    base_unit: "pcs",
    ingredient: false,
    product: false,
    consumable: true,
    hidden: false,
    points_sold: 0,
  },
  {
    id: "c2",
    name: "Lid, 80 mm",
    category_id: "k9",
    category_name: "Packaging",
    base_unit: "pcs",
    ingredient: false,
    product: false,
    consumable: true,
    hidden: false,
    points_sold: 0,
  },
];

function stubConsumables(rights = ["org.catalog.edit", "org.catalog.view"]) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/products/{product_id}": croissant,
    "/v1/orgs/{org_id}/products/{product_id}/consumables": latteConsumables,
    "/v1/orgs/{org_id}/products": consumableCards,
  });
}

test("with consumables a Product card shows a row for each consumable and a column for each type of order", async () => {
  stubConsumables();
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true, consumables: true });
  const section = await screen.findByRole("region", { name: "Consumables" });
  const table = await within(section).findByRole("table");
  // The recipe, the consumables and the prices each scroll in a block of their own.
  for (const list of screen.getAllByRole("table")) {
    await scrollsInBlock(list);
  }
  expect(
    within(table)
      .getAllByRole("columnheader")
      .map((h) => h.textContent),
  ).toEqual(["Consumable", "On site", "Takeaway", "Delivery", "To stock"]);
  const napkin = within(table).getByText("Napkin").closest("tr") as HTMLElement;
  expect(
    within(napkin)
      .getAllByRole("cell")
      .map((c) => c.textContent),
  ).toEqual(["Napkin", "1", "1", "—", "—"]);
  // A phone shows a box for each type of order that has any.
  within(section).getByText("Paper cup, 250 ml", { selector: "span" });
});

test("Edit opens the dialog: a consumable is chosen and its quantity typed under each type, empty for none", async () => {
  stubConsumables();
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: latteConsumables,
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true, consumables: true });
  const section = await screen.findByRole("region", { name: "Consumables" });
  await within(section).findByRole("table");
  const [edit] = within(section).getAllByRole("button", { name: "Edit" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", {
    name: "Consumables of Croissant",
  });
  expect(
    (within(dialog).getByLabelText("Napkin, On site") as HTMLInputElement)
      .value,
  ).toBe("1");
  fireEvent.click(
    within(dialog).getByRole("button", { name: /Add a consumable/ }),
  );
  const consumable = within(dialog).getByLabelText("Consumable");
  await offers(consumable, ["Lid, 80 mm"]);
  await chooseWithSearch(consumable, "Lid, 80 mm");
  fireEvent.change(within(dialog).getByLabelText("Lid, 80 mm, Delivery"), {
    target: { value: "1" },
  });
  // The phone's and the desktop's remove buttons are both there; either removes the row.
  const [remove] = within(dialog).getAllByRole("button", {
    name: "Remove Napkin",
  });
  fireEvent.click(remove as HTMLElement);
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}/consumables",
      {
        params: { path: { org_id: "o1", product_id: "p3" } },
        body: {
          lines: [
            { order_type: "takeaway", consumable_id: "c1", quantity: "1" },
            { order_type: "delivery", consumable_id: "c2", quantity: "1" },
          ],
        },
      },
    ),
  );
});

test("without catalog.edit there is no Edit, and without consumables no section", async () => {
  stubConsumables(["org.catalog.view"]);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true, consumables: true });
  const section = await screen.findByRole("region", { name: "Consumables" });
  await within(section).findByRole("table");
  expect(within(section).queryByRole("button", { name: "Edit" })).toBeNull();
  cleanup();

  stubConsumables();
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true });
  await screen.findByRole("heading", { name: "Croissant" });
  expect(screen.queryByRole("region", { name: "Consumables" })).toBeNull();
});

test("with sales Edit says that a sale of a product without a recipe takes no ingredients (#1137)", async () => {
  stub({
    ...croissant,
    product: {
      ...croissant.product,
      ingredient: false,
      recipe_yield: undefined,
    },
    recipe: undefined,
    recipe_minutes: undefined,
    sale: "no_ingredients",
  });
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true, sales: true });
  await screen.findByRole("heading", { name: "Croissant" });
  const [edit] = screen.getAllByRole("button", { name: "Edit" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Change the card" });
  within(dialog).getByText(
    "A sale runs its recipe; without one it takes no ingredients",
  );
});

// The details of a card (#1247).
const withConsumables = { catalogue: true, consumables: true };

// The value of a detail in the desktop's list, which comes first.
const detail = (label: string) =>
  screen.getAllByText(label, { selector: "dt" })[0]
    ?.nextElementSibling as HTMLElement;

test("the details have the time to make", async () => {
  stub();
  renderAt("/orgs/o1/catalogue/p3", withConsumables);
  await screen.findByRole("heading", { name: "Croissant" });
  expect(detail("Time to make").textContent).toBe("60 min for 40 pcs");
  // In no recipe: plain text, not pressed.
  expect(detail("Goes into").textContent).toBe("No recipe");
  expect(within(detail("Goes into")).queryByRole("button")).toBeNull();
});

test("the time to make of one is said without the quantity, and is a dash without minutes", async () => {
  const one = { ...croissant.product, recipe_yield: "1.0000" };
  stub({ ...croissant, product: one, recipe_minutes: "2.00" });
  renderAt("/orgs/o1/catalogue/p3", withConsumables);
  await screen.findByRole("heading", { name: "Croissant" });
  expect(detail("Time to make").textContent).toBe("2 min");
  cleanup();

  stub({ ...croissant, recipe_minutes: undefined });
  renderAt("/orgs/o1/catalogue/p3", withConsumables);
  await screen.findByRole("heading", { name: "Croissant" });
  expect(detail("Time to make").textContent).toBe("—");
});

test("Goes into lists the products with their categories, a hidden one with its badge, and a press opens the card", async () => {
  stub({
    ...croissant,
    goes_into: [
      {
        id: "p7",
        name: "Breakfast set",
        category_name: "Sets",
        hidden: false,
      },
      {
        id: "p8",
        name: "Croissant sandwich",
        category_name: "Snacks",
        hidden: true,
      },
    ],
  });
  const router = renderAt("/orgs/o1/catalogue/p3", withConsumables);
  await screen.findByRole("heading", { name: "Croissant" });
  expect(screen.queryByText("Breakfast set")).toBeNull();
  const button = within(detail("Goes into")).getByRole("button", {
    name: "2 recipes",
  });

  fireEvent.click(button);
  const list = screen.getByRole("dialog", { name: "Goes into" });
  const [set, sandwich] = within(list).getAllByRole("link");
  within(set as HTMLElement).getByText("Breakfast set");
  within(set as HTMLElement).getByText("Sets");
  expect(within(set as HTMLElement).queryByText("Hidden")).toBeNull();
  within(sandwich as HTMLElement).getByText("Snacks");
  within(sandwich as HTMLElement).getByText("Hidden");

  fireEvent.keyDown(document, { key: "Escape" });
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(document.activeElement).toBe(button);

  fireEvent.click(button);
  fireEvent.click(screen.getByRole("link", { name: /Croissant sandwich/ }));
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/catalogue/p8"),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("a consumable's card opens the products it goes with", async () => {
  stub({
    ...paperCup,
    goes_with: [
      { id: "p1", name: "Cappuccino", category_name: "Coffee", hidden: false },
    ],
  });
  renderAt("/orgs/o1/catalogue/p5", withConsumables);
  await screen.findByRole("heading", { name: "Paper cup, 250 ml" });
  fireEvent.click(
    within(detail("Goes with")).getByRole("button", { name: "1 product" }),
  );
  const list = screen.getByRole("dialog", { name: "Goes with" });
  within(list).getByText("Coffee");
  expect(
    within(list)
      .getByRole("link", { name: /Cappuccino/ })
      .getAttribute("href"),
  ).toBe("/orgs/o1/catalogue/p1");
  cleanup();

  stub({ ...paperCup, goes_with: [] });
  renderAt("/orgs/o1/catalogue/p5", withConsumables);
  await screen.findByRole("heading", { name: "Paper cup, 250 ml" });
  expect(detail("Goes with").textContent).toBe("No product yet");
  expect(within(detail("Goes with")).queryByRole("button")).toBeNull();
});

test("a drink made for the guest has no stock and no recipes it goes into among its details", async () => {
  const drink = {
    ...croissant,
    product: {
      ...croissant.product,
      ingredient: false,
      recipe_yield: "1.0000",
    },
    recipe_minutes: "2.00",
    on_hand: "0",
    on_hand_points: 0,
  };
  const labels = () =>
    screen
      .getAllByRole("term")
      .map((d) => d.closest("dl"))
      .filter((l, i, all) => all.indexOf(l) === i)
      .map((l) =>
        within(l as HTMLElement)
          .getAllByRole("term")
          .map((d) => d.textContent),
      );
  stub(drink);
  renderAt("/orgs/o1/catalogue/p3", withConsumables);
  await screen.findByRole("heading", { name: "Croissant" });
  // The desktop's list, then the phone's.
  expect(labels()).toEqual([
    ["Category", "Unit", "Time to make"],
    ["Category", "Unit", "Time to make"],
  ]);
  expect(detail("Time to make").textContent).toBe("2 min");
  cleanup();

  // Anything there is to say is said.
  stub({ ...drink, on_hand: "3.0000", on_hand_points: 1 });
  renderAt("/orgs/o1/catalogue/p3", withConsumables);
  await screen.findByRole("heading", { name: "Croissant" });
  expect(labels()).toEqual([
    ["Category", "Unit", "In stock", "Goes into", "Time to make"],
    ["Category", "Unit", "In stock", "Goes into", "Time to make"],
  ]);
  cleanup();

  // Nothing is opened, so what is inside one piece is not there, also when the card once said it.
  stub({
    ...drink,
    product: {
      ...drink.product,
      content_quantity: "330.0000",
      content_unit: "ml",
    },
  });
  renderAt("/orgs/o1/catalogue/p3", { ...withConsumables, packContents: true });
  await screen.findByRole("heading", { name: "Croissant" });
  expect(labels()).toEqual([
    ["Category", "Unit", "Time to make"],
    ["Category", "Unit", "Time to make"],
  ]);
});

test("the details on a desktop take equal columns, as many as there are fields, for every kind of card", async () => {
  const drink = {
    ...croissant,
    product: { ...croissant.product, ingredient: false },
    on_hand: "0",
    on_hand_points: 0,
  };
  const inGrams = {
    ...croissant,
    product: { ...croissant.product, base_unit: "g" },
  };
  for (const [card, fields] of [
    [drink, 3],
    [paperCup, 4],
    [inGrams, 5],
    [croissant, 6],
  ] as const) {
    stub(card);
    renderAt("/orgs/o1/catalogue/p3", {
      ...withConsumables,
      packContents: true,
    });
    await screen.findByRole("heading", { name: card.product.name });
    const list = detail("Category").closest("dl") as HTMLElement;
    expect(within(list).getAllByRole("term")).toHaveLength(fields);
    // One row whose columns follow the fields, not a fixed number of them.
    const classes = list.className.split(" ");
    expect(classes).toContain("grid-flow-col");
    expect(classes).toContain("auto-cols-fr");
    expect(list.className).not.toMatch(/grid-cols-/);
    cleanup();
  }
});

test("a card that loses the mark Ingredient is not asked what is inside one, and keeps what was saved", async () => {
  stubSwitch(packed);
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: { ...packed.product, ingredient: false },
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue/p3", { catalogue: true, packContents: true });
  const dialog = await openChange("Croissant");
  // Typed, and then not asked any more: what was saved stays.
  fireEvent.change(within(dialog).getByLabelText("Inside one piece"), {
    target: { value: "5" },
  });
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /Ingredient/ }));
  expect(within(dialog).queryByLabelText("Inside one piece")).toBeNull();
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/products/{product_id}",
      {
        params: { path: { org_id: "o1", product_id: "p3" } },
        body: {
          name: "Croissant",
          category_id: "k3",
          base_unit: "pcs",
          ingredient: false,
          product: true,
          hidden: false,
          content_quantity: "1000.0000",
          content_unit: "g",
        },
      },
    ),
  );
});

test("the count and the time to make are said in Russian", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub({
    ...croissant,
    goes_into: [
      { id: "p7", name: "Breakfast set" },
      { id: "p8", name: "Croissant sandwich" },
    ],
  });
  renderAt("/orgs/o1/catalogue/p3", withConsumables);
  await screen.findByRole("heading", { name: "Croissant" });
  expect(detail("Время приготовления").textContent).toBe("60 мин на 40 шт.");
  within(detail("Входит в")).getByRole("button", { name: "2 рецепта" });
});

test("a phone has the details as rows of their own, and its button opens the same list", async () => {
  stub({
    ...croissant,
    goes_into: [
      { id: "p7", name: "Breakfast set", category_name: "Sets", hidden: false },
    ],
  });
  renderAt("/orgs/o1/catalogue/p3", withConsumables);
  await screen.findByRole("heading", { name: "Croissant" });
  const phone = screen
    .getAllByText("Goes into", { selector: "dt" })[1]
    ?.closest("dl") as HTMLElement;
  expect(
    within(phone)
      .getAllByRole("term")
      .map((d) => d.textContent),
  ).toEqual(["Category", "Unit", "In stock", "Goes into", "Time to make"]);
  within(phone).getByText("60 min for 40 pcs");
  fireEvent.click(within(phone).getByRole("button", { name: "1 recipe" }));
  const sheet = within(phone).getByRole("dialog", { name: "Goes into" });
  // The content of the sheet scrolls as a whole under its title, with no block scrolling inside.
  const link = within(sheet).getByRole("link", { name: /Breakfast set/ });
  expect(sheet.className).toContain("max-md:max-h-");
  const scrolling = link.closest('[class*="max-md:overflow-y-auto"]');
  expect(scrolling?.parentElement).toBe(sheet);
  expect(link.closest("ul")?.className.split(" ")).not.toContain(
    "overflow-y-auto",
  );
  fireEvent.click(within(sheet).getByRole("button", { name: "Close" }));
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("a consumable's count follows its Russian label", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub(paperCup);
  renderAt("/orgs/o1/catalogue/p5", withConsumables);
  await screen.findByRole("heading", { name: "Paper cup, 250 ml" });
  within(detail("Идёт с")).getByRole("button", { name: "2 продуктами" });
});
