import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { en } from "../lib/dictionaries/en";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { amountOf, saleOf } from "./Catalogue";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};

const cards = [
  {
    id: "p1",
    name: "Butter 82%",
    category_id: "k1",
    category_name: "Dairy",
    base_unit: "g",
    ingredient: true,
    product: false,
    hidden: false,
    points_sold: 0,
  },
  {
    id: "p2",
    name: "Caramel syrup",
    category_id: "k2",
    category_name: "Syrups",
    base_unit: "ml",
    ingredient: true,
    product: false,
    recipe_yield: "2000.0000",
    hidden: false,
    points_sold: 0,
  },
  {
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
  {
    id: "p4",
    name: "Cola, 0.33 l can",
    category_id: "k4",
    category_name: "Drinks",
    base_unit: "pcs",
    ingredient: true,
    product: true,
    hidden: false,
    points_sold: 1,
  },
];

const categories = [
  { id: "k1", name: "Dairy", hidden: false, products: 1 },
  { id: "k2", name: "Syrups", hidden: false, products: 1 },
  { id: "k3", name: "Bakery", hidden: false, products: 1 },
  { id: "k4", name: "Drinks", hidden: false, products: 1 },
  { id: "k5", name: "Old", hidden: true, products: 0 },
];

function stub(
  answers: Record<string, unknown> = {},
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
    "/v1/orgs/{org_id}/products": cards,
    "/v1/orgs/{org_id}/product-categories": categories,
    ...answers,
  });
}

test("the list: name with category, marks, unit, at how many points it is sold, with no recipe", async () => {
  stub();
  renderAt("/orgs/o1/catalogue", { catalogue: true });

  const table = await screen.findByRole("table");
  const row = (name: string) =>
    within(table).getByText(name).closest("tr") as HTMLElement;
  for (const v of ["Dairy", "Ingredient", "g · kg", "—"]) {
    within(row("Butter 82%")).getAllByText(v);
  }
  within(row("Caramel syrup")).getByText("ml · l");
  // What a recipe is for is said on the card only.
  expect(
    within(table)
      .getAllByRole("columnheader")
      .map((h) => h.textContent),
  ).toEqual(["Name", "Marks", "Unit", "Sold at", "Open"]);
  expect(screen.queryByText(/Recipe for/)).toBeNull();
  expect(screen.queryByText(/No recipe/)).toBeNull();
  const croissant = row("Croissant");
  for (const v of ["Ingredient", "Product", "Pieces", "2 points"]) {
    within(croissant).getByText(v);
  }
  within(row("Cola, 0.33 l can")).getByText("1 point");
  screen.getByText("4 cards");
  // A phone shows cards with one mark and a line under the name.
  screen.getByText("Dairy · g, kg");
  screen.getByText("Syrups · ml, l");
  screen.getByText("Bakery · pieces");
  screen.getByText("Drinks · pieces");
  expect(screen.getAllByText("Both")).toHaveLength(2);
  // The section stands in the menu.
  screen.getAllByRole("link", { name: "Catalogue" });
});

test("a row opens the card", async () => {
  stub();
  const router = renderAt("/orgs/o1/catalogue", { catalogue: true });
  const table = await screen.findByRole("table");
  fireEvent.click(within(table).getByText("Croissant"));
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/catalogue/p3"),
  );
});

test("search, category, kind and Show only hidden filter the list; the address keeps them all", async () => {
  const get = stub();
  const router = renderAt("/orgs/o1/catalogue", { catalogue: true });

  const category = await screen.findByRole("combobox", { name: "Category" });
  await waitFor(() =>
    expect(
      within(category)
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["All categories", "Dairy", "Syrups", "Bakery", "Drinks", "Old"]),
  );
  fireEvent.change(category, { target: { value: "k3" } });
  fireEvent.click(screen.getByRole("radio", { name: "Products" }));
  // Beside Add a card on a desktop, under the filters on a phone.
  const toggles = screen.getAllByRole("switch", { name: "Show only hidden" });
  expect(toggles).toHaveLength(2);
  fireEvent.click(toggles[0] as HTMLElement);
  fireEvent.change(screen.getByRole("textbox", { name: "Search by name" }), {
    target: { value: " cro " },
  });
  await waitFor(() =>
    expect(router.state.location.search).toBe(
      "?search=+cro+&category=k3&kind=products&hidden=true",
    ),
  );
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/products", {
      params: {
        path: { org_id: "o1" },
        query: {
          search: "cro",
          category: "k3",
          kind: "products",
          hidden: true,
        },
      },
    }),
  );
  // While filtered, the count is of every card the toggle shows.
  await screen.findByText("4 of 4 cards");
});

test("nothing found says to change the filters", async () => {
  const get = stub();
  get.mockImplementation((async (
    path: string,
    init: { params: { query?: object } },
  ) => ({
    data:
      path === "/v1/orgs/{org_id}/products"
        ? Object.keys(init.params.query ?? {}).length === 0
          ? cards
          : []
        : path === "/v1/orgs/{org_id}/product-categories"
          ? categories
          : path === "/v1/orgs/{org_id}/me/access"
            ? {
                employee_id: "e1",
                rights: [
                  { right: "org.catalog.view", via_platform_role: false },
                ],
                points: [],
              }
            : { platform: false, organisations: [coffee] },
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs/o1/catalogue?kind=ingredients", { catalogue: true });
  await screen.findByText("No cards match");
});

test("without org.catalog.edit there is no Add a card and no Categories", async () => {
  stub({}, ["org.catalog.view"]);
  renderAt("/orgs/o1/catalogue", { catalogue: true });
  await screen.findByRole("table");
  expect(screen.queryByRole("button", { name: "Add a card" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Categories" })).toBeNull();
});

test("with no category the section says to create one first and opens the window", async () => {
  stub({
    "/v1/orgs/{org_id}/products": [],
    "/v1/orgs/{org_id}/product-categories": [],
  });
  renderAt("/orgs/o1/catalogue", { catalogue: true });
  await screen.findByText("Create a category first");
  fireEvent.click(screen.getByRole("button", { name: "Open categories" }));
  screen.getByRole("dialog", { name: "Categories of the catalogue" });
  expect(screen.queryByRole("button", { name: "Add a card" })).toBeNull();
});

test("the categories window: New, Rename, Hide, Delete an empty one after asking, Show again", async () => {
  stub({
    "/v1/orgs/{org_id}/product-categories": [
      { id: "k1", name: "Dairy", hidden: false, products: 3 },
      { id: "k2", name: "Empty", hidden: false, products: 0 },
      { id: "k5", name: "Old", hidden: true, products: 0 },
    ],
  });
  const send = (method: "POST" | "PUT" | "DELETE") =>
    vi.spyOn(client, method).mockImplementation((async () => ({
      data: method === "DELETE" ? undefined : categories[0],
      error: undefined,
      response: new Response(null, { status: method === "DELETE" ? 204 : 200 }),
    })) as never);
  const post = send("POST");
  const put = send("PUT");
  const del = send("DELETE");
  renderAt("/orgs/o1/catalogue", { catalogue: true });
  await screen.findByRole("table");
  const [open] = screen.getAllByRole("button", { name: "Categories" });
  fireEvent.click(open as HTMLElement);
  const dialog = screen.getByRole("dialog", {
    name: "Categories of the catalogue",
  });
  within(dialog).getAllByText("3 cards");
  within(dialog).getAllByText("No cards");

  fireEvent.change(within(dialog).getByLabelText("New category"), {
    target: { value: "Syrups" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/product-categories", {
      params: { path: { org_id: "o1" } },
      body: { name: "Syrups" },
    }),
  );

  // A category with cards is hidden, not deleted.
  const shown = within(dialog).getByRole("list", {
    name: "Categories of the catalogue",
  });
  const dairy = within(shown).getByText("Dairy").closest("li") as HTMLElement;
  expect(within(dairy).queryByRole("button", { name: "Delete" })).toBeNull();
  fireEvent.click(within(dairy).getByRole("button", { name: "Hide" }));
  const path = (id: string) => ({
    params: { path: { org_id: "o1", product_category_id: id } },
  });
  const one = "/v1/orgs/{org_id}/product-categories/{product_category_id}";
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(one, {
      ...path("k1"),
      body: { name: "Dairy", hidden: true },
    }),
  );
  fireEvent.click(within(dairy).getByRole("button", { name: "Rename" }));
  fireEvent.change(within(dialog).getByLabelText("New name for Dairy"), {
    target: { value: "Milk" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(one, {
      ...path("k1"),
      body: { name: "Milk", hidden: false },
    }),
  );

  // An empty one is deleted after asking.
  const empty = within(shown).getByText("Empty").closest("li") as HTMLElement;
  fireEvent.click(within(empty).getByRole("button", { name: "Delete" }));
  const confirm = screen.getByRole("dialog", { name: "Delete Empty?" });
  within(confirm).getByText(
    "The category has no cards and is deleted for good.",
  );
  fireEvent.click(within(confirm).getByRole("button", { name: "Delete" }));
  await waitFor(() => expect(del).toHaveBeenCalledWith(one, path("k2")));

  const hidden = within(dialog).getByRole("list", { name: "Hidden" });
  fireEvent.click(within(hidden).getByRole("button", { name: "Show again" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(one, {
      ...path("k5"),
      body: { name: "Old", hidden: false },
    }),
  );
});

/** Answers the cards as the server does: the hidden ones alone or the shown ones, by the search. */
function stubCards(hidden: (typeof cards)[number][]) {
  const get = stub();
  const others = get.getMockImplementation() as unknown as (
    path: string,
  ) => Promise<unknown>;
  get.mockImplementation((async (
    path: string,
    init?: { params?: { query?: { search?: string; hidden?: boolean } } },
  ) => {
    if (path !== "/v1/orgs/{org_id}/products") {
      return others(path);
    }
    const query = init?.params?.query;
    const term = (query?.search ?? "").toLowerCase();
    return {
      data: (query?.hidden === true ? hidden : cards).filter((c) =>
        c.name.toLowerCase().includes(term),
      ),
      error: undefined,
      response: new Response(),
    };
  }) as never);
}

const oldCake = {
  ...(cards[2] as (typeof cards)[number]),
  id: "p8",
  name: "Old cake",
  hidden: true,
};
const oldTea = { ...oldCake, id: "p9", name: "Old tea" };

test("Show only hidden lists the hidden cards alone, and the count counts them", async () => {
  stubCards([oldCake, oldTea]);
  renderAt("/orgs/o1/catalogue?hidden=true", { catalogue: true });
  const table = await screen.findByRole("table");
  within(table).getByText("Old cake");
  expect(within(table).queryByText("Croissant")).toBeNull();
  screen.getByText("2 cards");

  const search = screen.getByRole("textbox", { name: "Search by name" });
  fireEvent.change(search, { target: { value: "tea" } });
  await screen.findByText("1 of 2 cards");
  // A search that fits nothing has the usual words.
  fireEvent.change(search, { target: { value: "bread" } });
  await screen.findByText("No cards match");
  fireEvent.change(search, { target: { value: "" } });

  const [toggle] = screen.getAllByRole("switch", { name: "Show only hidden" });
  fireEvent.click(toggle as HTMLElement);
  await screen.findByText("4 cards");
  expect(screen.queryByText("Old cake")).toBeNull();
});

test("with no hidden cards the list says so, a title alone, whatever is searched", async () => {
  stubCards([]);
  renderAt("/orgs/o1/catalogue?hidden=true", { catalogue: true });
  const title = await screen.findByText("Nothing hidden");
  expect(title.parentElement?.textContent).toBe("Nothing hidden");
  fireEvent.change(screen.getByRole("textbox", { name: "Search by name" }), {
    target: { value: "tea" },
  });
  await screen.findByText("Nothing hidden");
});

test("Add a card says what a sale takes with the marks chosen, sends the card and opens it", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: { ...cards[3], id: "p9" },
    error: undefined,
    response: new Response(null, { status: 201 }),
  })) as never);
  const router = renderAt("/orgs/o1/catalogue?category=k4", {
    catalogue: true,
  });

  const [add] = await screen.findAllByRole("button", { name: "Add a card" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "New card" });
  // The category filtered by is offered first; hidden categories are not offered.
  const category = within(dialog).getByLabelText("Category");
  expect((category as HTMLSelectElement).value).toBe("k4");
  expect(
    within(category)
      .getAllByRole("option")
      .map((o) => o.textContent),
  ).toEqual(["Choose a category", "Dairy", "Syrups", "Bakery", "Drinks"]);
  within(dialog).getByRole("radio", { name: "Pieces", checked: true });
  within(dialog).getByText("Not sold: kept in stock and goes into recipes");
  const ingredient = within(dialog).getByRole("checkbox", {
    name: /Ingredient/,
  });
  const product = within(dialog).getByRole("checkbox", { name: /Product/ });
  fireEvent.click(product);
  within(dialog).getByText("Without a recipe a sale takes the item itself");
  within(dialog).getByText("A recipe and prices are added on the card");
  fireEvent.click(ingredient);
  within(dialog).getByText(
    "A sale runs its recipe: it can be sold once it has one",
  );
  fireEvent.click(product);
  within(dialog).getByText("Mark it as an ingredient, a product or both");
  const submit = within(dialog).getByRole("button", { name: "Add" });
  expect((submit as HTMLButtonElement).disabled).toBe(true);

  fireEvent.click(ingredient);
  fireEvent.click(product);
  fireEvent.click(within(dialog).getByRole("radio", { name: "ml" }));
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Cola, 0.5 l bottle" },
  });
  fireEvent.click(submit);
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/products", {
      params: { path: { org_id: "o1" } },
      body: {
        name: "Cola, 0.5 l bottle",
        category_id: "k4",
        base_unit: "ml",
        ingredient: true,
        product: true,
      },
    }),
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/catalogue/p9"),
  );
});

test("with pack_contents Add a card in pieces asks what is inside one, which may be left empty", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: { ...cards[3], id: "p9" },
    error: undefined,
    response: new Response(null, { status: 201 }),
  })) as never);
  renderAt("/orgs/o1/catalogue?category=k4", {
    catalogue: true,
    packContents: true,
  });
  const [add] = await screen.findAllByRole("button", { name: "Add a card" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "New card" });
  const inside = within(dialog).getByLabelText("Inside one piece");
  within(dialog).getByText(
    "May be left empty. Used when a pack is converted into another ingredient",
  );
  const units = within(dialog).getByRole("radiogroup", {
    name: "Unit of what is inside one piece",
  });
  // Not a positive number: Add waits.
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Cola, 0.33 l can" },
  });
  fireEvent.change(inside, { target: { value: "0" } });
  const submit = within(dialog).getByRole("button", { name: "Add" });
  expect((submit as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(inside, { target: { value: "0.00001" } });
  expect((submit as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(inside, { target: { value: "330" } });
  fireEvent.click(within(units).getByRole("radio", { name: "ml" }));
  fireEvent.click(submit);
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/products", {
      params: { path: { org_id: "o1" } },
      body: {
        name: "Cola, 0.33 l can",
        category_id: "k4",
        base_unit: "pcs",
        ingredient: true,
        product: false,
        content_quantity: "330",
        content_unit: "ml",
      },
    }),
  );
});

test("what is inside one is asked only of an ingredient in pieces, and not without pack_contents", async () => {
  stub();
  renderAt("/orgs/o1/catalogue", { catalogue: true, packContents: true });
  const [add] = await screen.findAllByRole("button", { name: "Add a card" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "New card" });
  within(dialog).getByLabelText("Inside one piece");
  const unit = within(dialog).getByRole("radiogroup", { name: "Unit" });
  fireEvent.click(within(unit).getByRole("radio", { name: "Grams" }));
  expect(within(dialog).queryByLabelText("Inside one piece")).toBeNull();
  // A product made for the guest has nothing to open.
  fireEvent.click(within(unit).getByRole("radio", { name: "Pieces" }));
  within(dialog).getByLabelText("Inside one piece");
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /Product/ }));
  within(dialog).getByLabelText("Inside one piece");
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /Ingredient/ }));
  expect(within(dialog).queryByLabelText("Inside one piece")).toBeNull();
  cleanup();

  stub();
  renderAt("/orgs/o1/catalogue", { catalogue: true });
  const [again] = await screen.findAllByRole("button", { name: "Add a card" });
  fireEvent.click(again as HTMLElement);
  expect(
    within(screen.getByRole("dialog", { name: "New card" })).queryByLabelText(
      "Inside one piece",
    ),
  ).toBeNull();
});

test("a refusal of Add a card is shown by its code", async () => {
  stub();
  vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: undefined,
    error: { code: "product_name_taken" },
    response: new Response(null, { status: 409 }),
  })) as never);
  renderAt("/orgs/o1/catalogue?category=k1", { catalogue: true });
  const [add] = await screen.findAllByRole("button", { name: "Add a card" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "New card" });
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Butter 82%" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));
  await within(dialog).findByText(
    "The catalogue already has a card with this name.",
  );
});

test("without the feature there is no Catalogue in the menu and no page", async () => {
  stub();
  renderAt("/orgs/o1/catalogue");
  await screen.findAllByText("Mine");
  expect(screen.queryByRole("link", { name: "Catalogue" })).toBeNull();
  expect(screen.queryByRole("table")).toBeNull();
});

test("the texts are in Russian", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub();
  renderAt("/orgs/o1/catalogue", { catalogue: true });
  const table = await screen.findByRole("table");
  expect(within(table).getAllByText("Штуки")).toHaveLength(2);
  screen.getByText("Bakery · штуки");
  within(table).getByText("2 точки");
  screen.getByText("4 карточки");
  screen.getAllByRole("link", { name: "Каталог" });
});

test("how much a recipe makes is said in the larger unit from 1000", () => {
  expect(amountOf("40.0000", "pcs", en, "en-GB")).toBe("40");
  expect(amountOf("500.0000", "g", en, "en-GB")).toBe("500 g");
  expect(amountOf("2500.0000", "g", en, "en-GB")).toBe("2.5 kg");
  expect(amountOf("2000.0000", "ml", en, "en-GB")).toBe("2 l");
  expect(saleOf(true, true)).toBe("both");
  expect(saleOf(false, false)).toBe("none");
  // With sales a product without a recipe is sold (#1137).
  expect(saleOf(false, true)).toBe("product");
  expect(saleOf(false, true, false, true)).toBe("productSales");
  expect(saleOf(true, true, false, true)).toBe("both");
});

test("with sales Add a card says a product without a recipe takes no ingredients (#1137)", async () => {
  stub();
  renderAt("/orgs/o1/catalogue", { catalogue: true, sales: true });
  const [add] = await screen.findAllByRole("button", { name: "Add a card" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "New card" });
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /Product/ }));
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /Ingredient/ }));
  within(dialog).getByText(
    "A sale runs its recipe; without one it takes no ingredients",
  );
  expect(
    within(dialog).queryByText(
      "A sale runs its recipe: it can be sold once it has one",
    ),
  ).toBeNull();
});

const cup = {
  id: "p5",
  name: "Paper cup, 250 ml",
  category_id: "k4",
  category_name: "Drinks",
  base_unit: "pcs",
  ingredient: false,
  product: false,
  consumable: true,
  hidden: false,
  points_sold: 0,
};

test("with consumables the list filters by Consumables and a row carries the mark", async () => {
  const get = stub({ "/v1/orgs/{org_id}/products": [...cards, cup] });
  const router = renderAt("/orgs/o1/catalogue", {
    catalogue: true,
    consumables: true,
  });
  const table = await screen.findByRole("table");
  const row = within(table).getByText("Paper cup, 250 ml").closest("tr");
  within(row as HTMLElement).getByText("Consumable");
  // The phone's one mark.
  expect(screen.getAllByText("Consumable").length).toBeGreaterThanOrEqual(2);
  fireEvent.click(screen.getByRole("radio", { name: "Consumables" }));
  await waitFor(() =>
    expect(router.state.location.search).toBe("?kind=consumables"),
  );
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/products", {
      params: { path: { org_id: "o1" }, query: { kind: "consumables" } },
    }),
  );
});

test("without consumables there is no Consumables filter", async () => {
  stub();
  renderAt("/orgs/o1/catalogue?kind=consumables", { catalogue: true });
  await screen.findByRole("table");
  expect(screen.queryByRole("radio", { name: "Consumables" })).toBeNull();
  screen.getByRole("radio", { name: "All", checked: true });
});

test("Add a card offers Consumable, which takes the other marks off and is taken off by them", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: cup,
    error: undefined,
    response: new Response(null, { status: 201 }),
  })) as never);
  renderAt("/orgs/o1/catalogue?category=k4", {
    catalogue: true,
    consumables: true,
    packContents: true,
  });
  const [add] = await screen.findAllByRole("button", { name: "Add a card" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "New card" });
  const ingredient = within(dialog).getByRole("checkbox", {
    name: /Ingredient/,
  });
  const product = within(dialog).getByRole("checkbox", { name: /Product/ });
  const consumable = within(dialog).getByRole("checkbox", {
    name: /Consumable/,
  });
  within(dialog).getByText("Cups, lids, napkins: go with orders by their type");
  fireEvent.click(product);
  fireEvent.click(consumable);
  expect((ingredient as HTMLInputElement).checked).toBe(false);
  expect((product as HTMLInputElement).checked).toBe(false);
  within(dialog).getByText(
    "Not sold: kept in stock, orders take it by their type",
  );
  // A consumable is never converted: what is inside one is not asked.
  expect(within(dialog).queryByLabelText("Inside one piece")).toBeNull();
  fireEvent.click(ingredient);
  expect((consumable as HTMLInputElement).checked).toBe(false);
  within(dialog).getByLabelText("Inside one piece");
  fireEvent.click(consumable);
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Paper cup, 250 ml" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/products", {
      params: { path: { org_id: "o1" } },
      body: {
        name: "Paper cup, 250 ml",
        category_id: "k4",
        base_unit: "pcs",
        ingredient: false,
        product: false,
        consumable: true,
      },
    }),
  );
});

test("without consumables Add a card has two marks and sends none", async () => {
  stub();
  renderAt("/orgs/o1/catalogue", { catalogue: true });
  const [add] = await screen.findAllByRole("button", { name: "Add a card" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "New card" });
  expect(
    within(dialog).queryByRole("checkbox", { name: /Consumable/ }),
  ).toBeNull();
});

test("Consumable is Расходник in Russian", async () => {
  expect(saleOf(false, false, true)).toBe("consumable");
  window.localStorage.setItem("crew.language", "ru");
  stub({ "/v1/orgs/{org_id}/products": [...cards, cup] });
  renderAt("/orgs/o1/catalogue", { catalogue: true, consumables: true });
  const table = await screen.findByRole("table");
  within(table).getByText("Расходник");
  screen.getByRole("radio", { name: "Расходники" });
});

test("a card opened from a filtered list leads back to the same list", async () => {
  stub();
  const address = "?search=cro&category=k3&kind=products";
  const router = renderAt(`/orgs/o1/catalogue${address}`, { catalogue: true });
  fireEvent.click(
    within(await screen.findByRole("table")).getByText("Croissant"),
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/catalogue/p3"),
  );
  // The card's answer is not stubbed: the link stands over the error too.
  fireEvent.click(
    await within(screen.getByRole("main")).findByRole("link", {
      name: en.catalogue.card.back,
    }),
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/catalogue"),
  );
  expect(router.state.location.search).toBe(address);
  const search = await screen.findByRole("textbox", { name: "Search by name" });
  expect((search as HTMLInputElement).value).toBe("cro");
});

// The list scrolls inside its block (catalogue_list_scrolls). See docs/web/catalogue.md#the-list.

test("the rows scroll inside the block under the head of the table, and a phone's cards under the filters", async () => {
  vi.stubGlobal("innerHeight", 900);
  stub();
  renderAt("/orgs/o1/catalogue", {
    catalogue: true,
    catalogueListScrolls: true,
  });
  const table = await screen.findByRole("table");
  // The block scrolls on its own, so the title and the filters stay above it.
  const block = table.parentElement as HTMLElement;
  expect(block.className.split(" ")).toContain("overflow-y-auto");
  // Down to the bottom of the window from where the block starts, 0 here, less the count of cards
  // and the page's padding: the last row is never below the edge.
  await waitFor(() => expect(block.style.maxHeight).toBe("836px"));
  const heads = within(table).getAllByRole("columnheader");
  expect(heads).toHaveLength(5);
  for (const head of heads) {
    expect(head.className.split(" ")).toContain("sticky");
    expect(head.className.split(" ")).toContain("top-0");
  }
  const search = screen.getByRole("textbox", { name: "Search by name" });
  const filters = search.closest('[class*="sticky"]') as HTMLElement;
  expect(filters.className.split(" ")).toContain("max-md:sticky");
  expect(filters.className.split(" ")).toContain("max-md:top-0");
  // The search, the category and the kind stay together, and the cards are not among them.
  within(filters).getByRole("combobox", { name: "Category" });
  within(filters).getByRole("radio", { name: "All" });
  const card = screen.getByText("Bakery · pieces");
  expect(filters.contains(card)).toBe(false);
  // Room under the last card for the pinned Add a card.
  await waitFor(() =>
    expect(card.closest("section")?.className).toContain("max-md:pb-20"),
  );
});

test("in a low window the block keeps a few rows", async () => {
  vi.stubGlobal("innerHeight", 200);
  stub();
  renderAt("/orgs/o1/catalogue", {
    catalogue: true,
    catalogueListScrolls: true,
  });
  const table = await screen.findByRole("table");
  await waitFor(() =>
    expect(table.parentElement?.style.maxHeight).toBe("320px"),
  );
});

test("without catalogue_list_scrolls the list scrolls with the page, as before", async () => {
  stub();
  renderAt("/orgs/o1/catalogue", { catalogue: true });
  const table = await screen.findByRole("table");
  const block = table.parentElement as HTMLElement;
  expect(block.className).not.toContain("overflow-y-auto");
  expect(block.style.maxHeight).toBe("");
  for (const head of within(table).getAllByRole("columnheader")) {
    expect(head.className.split(" ")).not.toContain("sticky");
  }
  expect(
    screen
      .getByRole("textbox", { name: "Search by name" })
      .closest('[class*="sticky"]'),
  ).toBeNull();
});

test("coming back from a card scrolls the block to where it was", async () => {
  stub();
  const router = renderAt("/orgs/o1/catalogue?kind=products", {
    catalogue: true,
    catalogueListScrolls: true,
  });
  const block = async () =>
    (await screen.findByRole("table")).parentElement as HTMLElement;
  const first = await block();
  await waitFor(() => expect(first.style.maxHeight).not.toBe(""));
  first.scrollTop = 240;
  fireEvent.scroll(first);
  fireEvent.click(within(first).getByText("Croissant"));
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/catalogue/p3"),
  );
  fireEvent.click(
    await within(screen.getByRole("main")).findByRole("link", {
      name: en.catalogue.card.back,
    }),
  );
  const again = await block();
  expect(again).not.toBe(first);
  await waitFor(() => expect(again.scrollTop).toBe(240));

  // The browser's Back does the same.
  fireEvent.click(within(again).getByText("Croissant"));
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/catalogue/p3"),
  );
  await act(() => router.navigate(-1));
  const back = await block();
  expect(back).not.toBe(again);
  await waitFor(() => expect(back.scrollTop).toBe(240));
});
