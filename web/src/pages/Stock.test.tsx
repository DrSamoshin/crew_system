import {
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
import { keepsPlace, pinnedOnPhone, scrollsInBlock } from "../test/block";
import { renderAt, stubGet } from "../test/render";
import { chooseWithSearch } from "../test/select";
import { decimalOf, holdsAt, quantityOf } from "./Stock";
import { openRequestOf } from "./StockRestock";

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

const kitchen = { id: "m1", name: "Kitchen", stock: true, inventory: true };
const soho = { id: "m2", name: "Soho", stock: true, inventory: false };

const balances = {
  sum: "226.36",
  bought: { month: "2026-12", sum: "184.50" },
  categories: [
    { id: "b", name: "Bakery", fields: [] },
    { id: "d", name: "Dairy", fields: [] },
    { id: "g", name: "Groceries", fields: [] },
  ],
  products: [
    {
      product_id: "p1",
      name: "Yeast, fresh",
      category_id: "g",
      category_name: "Groceries",
      base_unit: "g",
      hidden: false,
      on_hand: "-200.0000",
      reserved: "0.0000",
      available: "-200.0000",
      last_price: "6.00",
      sum: "-1.20",
    },
    {
      product_id: "p2",
      name: "Croissant",
      category_id: "b",
      category_name: "Bakery",
      base_unit: "pcs",
      hidden: false,
      on_hand: "40.0000",
      reserved: "30.0000",
      available: "10.0000",
      last_price: "0.53",
      sum: "21.05",
    },
    {
      product_id: "p3",
      name: "Butter 82%",
      category_id: "d",
      category_name: "Dairy",
      base_unit: "g",
      hidden: false,
      on_hand: "9600.0000",
      reserved: "0.0000",
      available: "9600.0000",
      last_price: "8.40",
      sum: "80.64",
    },
  ],
};

const directory = {
  cards: [
    { id: "p3", name: "Butter 82%", category_name: "Dairy", base_unit: "g" },
    { id: "p4", name: "Eggs", category_name: "Dairy", base_unit: "pcs" },
  ],
  points: [{ id: "m1", name: "Kitchen" }],
};

/** The balances as someone without point.prices.view reads them. */
function withoutPrices() {
  return {
    products: balances.products.map((b) => ({
      product_id: b.product_id,
      name: b.name,
      category_name: b.category_name,
      base_unit: b.base_unit,
      hidden: b.hidden,
      on_hand: b.on_hand,
      reserved: b.reserved,
      available: b.available,
    })),
  };
}

function stub(
  answers: Record<string, unknown> = {},
  rights = ["point.stock.edit", "point.prices.view"],
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [{ point_id: "m1", point_name: "Kitchen", rights }],
    },
    "/v1/orgs/{org_id}/stock/points": [kitchen],
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": balances,
    "/v1/orgs/{org_id}/stock/directory": directory,
    ...answers,
  });
}

test("a quantity reads in kg, l and pieces; a decimal takes a comma", () => {
  expect(quantityOf("-200.0000", "g", en, "en", "en-GB")).toBe("\u2212200 g");
  expect(quantityOf("9600.0000", "g", en, "en", "en-GB")).toBe("9.6 kg");
  expect(quantityOf("12000", "ml", en, "en", "en-GB")).toBe("12 l");
  expect(quantityOf("1", "pcs", en, "en", "en-GB")).toBe("1 pc");
  expect(quantityOf("40", "pcs", en, "en", "en-GB")).toBe("40 pcs");
  expect(decimalOf("8,5", 2)).toBe(8.5);
  expect(decimalOf("8.555", 2)).toBeUndefined();
  expect(decimalOf("-1", 2)).toBeUndefined();
  const access = {
    rights: [],
    points: [{ point_id: "m1", point_name: "K", rights: ["point.stock.edit"] }],
  };
  expect(holdsAt(access as never, "m1", "point.stock.edit")).toBe(true);
  expect(holdsAt(access as never, "m2", "point.stock.edit")).toBe(false);
});

test("one point opens at once: balances with what is below zero first and a banner", async () => {
  stub();
  const router = renderAt("/orgs/o1/stock", { stock: true });

  const table = await screen.findByRole("table");
  await scrollsInBlock(table);
  // The search stays at the top of a phone; the sums scroll away with the cards.
  const filters = pinnedOnPhone(
    screen.getByRole("textbox", { name: "Search by name or value" }),
  );
  expect(filters.contains(screen.getByText("In stock 226.36"))).toBe(false);
  expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/stock");
  const rows = within(table).getAllByRole("row");
  expect(within(rows[1] as HTMLElement).getByText("Yeast, fresh")).toBeTruthy();
  const row = (name: string) =>
    within(table).getByText(name).closest("tr") as HTMLElement;
  expect(within(row("Yeast, fresh")).getAllByText("\u2212200 g")).toHaveLength(
    2,
  );
  within(row("Yeast, fresh")).getByText("6.00 / kg");
  within(row("Croissant")).getByText("30 pcs");
  within(row("Croissant")).getByText("0.53 / pc");
  within(row("Butter 82%")).getAllByText("9.6 kg");
  within(row("Butter 82%")).getByText("80.64");
  within(row("Yeast, fresh")).getByText("\u22121.20");
  screen.getByText("Yeast, fresh is below zero");
  screen.getByText(en.stock.belowWhy);
  screen.getByText("In stock at cost: 226.36");
  screen.getByText("Bought in December: 184.50");
  screen.getByText("In stock 226.36");
  screen.getByText("Bought in December 184.50");
  // The phone's line names what is reserved.
  screen.getByText("40 pcs on hand · 30 pcs reserved");
  // The section stands in the menu, with its tab.
  expect(screen.getAllByRole("link", { name: "Stock" }).length).toBeGreaterThan(
    0,
  );
  screen.getByRole("link", { name: "Balances" });

  // Search and categories filter the loaded list.
  fireEvent.change(
    screen.getByRole("textbox", { name: "Search by name or value" }),
    {
      target: { value: "butt" },
    },
  );
  expect(within(table).queryByText("Croissant")).toBeNull();
  within(table).getByText("Butter 82%");
  fireEvent.change(
    screen.getByRole("textbox", { name: "Search by name or value" }),
    {
      target: { value: "" },
    },
  );
  await chooseWithSearch(
    screen.getByRole("combobox", { name: "Category" }),
    "Bakery",
  );
  expect(within(table).queryByText("Butter 82%")).toBeNull();
  within(table).getByText("Croissant");
  // Neither changes what was bought (#1308).
  screen.getByText("Bought in December: 184.50");

  // A row opens the product at this point.
  fireEvent.click(row("Croissant"));
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/stock/p2"),
  );
});

test("without prices.view the price and cost columns and the total are absent; without stock.edit no supply", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/stock/points/{point_id}/balances": withoutPrices(),
    },
    ["point.stock.view"],
  );
  renderAt("/orgs/o1/points/m1/stock", { stock: true });

  const table = await screen.findByRole("table");
  expect(within(table).queryByText("Price")).toBeNull();
  expect(within(table).queryByText("At cost")).toBeNull();
  expect(screen.queryByText(/In stock/)).toBeNull();
  expect(screen.queryByText(/Bought in/)).toBeNull();
  expect(screen.queryByRole("button", { name: "Add a supply" })).toBeNull();
});

test("what was bought this month in Russian", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub();
  renderAt("/orgs/o1/points/m1/stock", { stock: true });

  await screen.findByText("Куплено за декабрь: 184.50");
  screen.getByText("Куплено за декабрь 184.50");
});

test("while VAT is paid the whole stock and what was bought say so, and no other sum", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": {
      ...balances,
      with_vat: true,
    },
  });
  renderAt("/orgs/o1/points/m1/stock", { stock: true });

  await screen.findByText("In stock at cost: 226.36 with VAT");
  screen.getByText("Bought in December: 184.50 with VAT");
  screen.getByText("In stock 226.36 with VAT");
  screen.getByText("Bought in December 184.50 with VAT");
  expect(screen.getAllByText(/VAT/)).toHaveLength(4);
  cleanup();

  window.localStorage.setItem("crew.language", "ru");
  renderAt("/orgs/o1/points/m1/stock", { stock: true });
  await screen.findByText("На складе по себестоимости: 226.36 с НДС");
  screen.getByText("Куплено за декабрь: 184.50 с НДС");
  screen.getByText("На складе 226.36 с НДС");
  screen.getByText("Куплено за декабрь 184.50 с НДС");
  cleanup();
  window.localStorage.clear();

  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": {
      ...balances,
      with_vat: false,
    },
  });
  renderAt("/orgs/o1/points/m1/stock", { stock: true });
  await screen.findByText("In stock at cost: 226.36");
  expect(screen.queryByText(/VAT/)).toBeNull();
});

test("several points ask which; the feature off shows no Stock", async () => {
  stub({ "/v1/orgs/{org_id}/stock/points": [kitchen, soho] });
  const router = renderAt("/orgs/o1/stock", { stock: true });

  await screen.findByText(en.stock.choosePointHelp);
  await chooseWithSearch(
    screen.getByRole("combobox", { name: "Point" }),
    "Soho",
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m2/stock"),
  );
  cleanup();

  stub();
  renderAt("/orgs/o1/points/m1/stock", { stock: false });
  await waitFor(() => expect(screen.queryByRole("table")).toBeNull());
});

test("Add a supply: what came, how much, the price for all of it, and Add and enter another", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: { id: "s1" },
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/stock", { stock: true });

  await screen.findByRole("table");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Add a supply" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  await chooseWithSearch(
    await within(dialog).findByLabelText("What came"),
    "Butter 82%",
  );
  within(dialog).getByText("Now 9.6 kg at Kitchen");
  fireEvent.change(within(dialog).getByLabelText("Quantity"), {
    target: { value: "10" },
  });
  fireEvent.change(within(dialog).getByRole("textbox", { name: "Price" }), {
    target: { value: "85" },
  });
  within(dialog).getByText("8.50 per kg. The last price was 8.40");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Add and enter another" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/supplies",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: { product_id: "p3", quantity: "10", unit: "kg", total: "85" },
      },
    ),
  );
  // It stays open for the next line, emptied.
  await within(dialog).findByText("Butter 82% added");
  expect(
    (within(dialog).getByLabelText("Quantity") as HTMLInputElement).value,
  ).toBe("");

  // Per piece, on another day, and Add closes it.
  await chooseWithSearch(within(dialog).getByLabelText("What came"), "Eggs");
  fireEvent.change(within(dialog).getByLabelText("Quantity"), {
    target: { value: "90" },
  });
  fireEvent.click(within(dialog).getByRole("radio", { name: "Per pc" }));
  fireEvent.change(within(dialog).getByRole("textbox", { name: "Price" }), {
    target: { value: "0,22" },
  });
  fireEvent.change(within(dialog).getByLabelText("Date"), {
    target: { value: "2026-12-26" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));
  await waitFor(() =>
    expect(post).toHaveBeenLastCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/supplies",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: {
          product_id: "p4",
          quantity: "90",
          unit: "pcs",
          price: "0.22",
          date: "2026-12-26",
        },
      },
    ),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("with stock.edit and no prices.view, Add a supply gives no last price", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/stock/points/{point_id}/balances": withoutPrices(),
    },
    ["point.stock.edit"],
  );
  renderAt("/orgs/o1/points/m1/stock", { stock: true });

  await screen.findByRole("table");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Add a supply" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  await chooseWithSearch(
    await within(dialog).findByLabelText("What came"),
    "Butter 82%",
  );
  fireEvent.change(within(dialog).getByLabelText("Quantity"), {
    target: { value: "10" },
  });
  fireEvent.change(within(dialog).getByRole("textbox", { name: "Price" }), {
    target: { value: "85" },
  });
  within(dialog).getByText("8.50 per kg.");
  expect(within(dialog).queryByText(/The last price was/)).toBeNull();
});

// What is low in Balances (#1019). See docs/web/stock.md#balances.
const withLow = {
  ...balances,
  low: 1,
  products: balances.products.map((b) =>
    b.product_id === "p2"
      ? {
          ...b,
          limits: { minimum: "15.0000", up_to: "50.0000" },
          low: true,
        }
      : { ...b, low: false },
  ),
};

test("what is low has the badge Low, and Low narrows the list to it with its limits", async () => {
  stub({ "/v1/orgs/{org_id}/stock/points/{point_id}/balances": withLow });
  renderAt("/orgs/o1/points/m1/stock", { stock: true, stockLimits: true });

  const table = await screen.findByRole("table");
  const row = (name: string) =>
    within(table).getByText(name).closest("tr") as HTMLElement;
  within(row("Croissant")).getByText("Low");
  expect(within(row("Butter 82%")).queryByText("Low")).toBeNull();
  const filter = screen.getByRole("radiogroup", { name: "Show" });
  within(filter).getByRole("radio", { name: "All" });

  fireEvent.click(within(filter).getByRole("radio", { name: "Low 1" }));
  const low = await screen.findByRole("table");
  await scrollsInBlock(low);
  expect(within(low).queryByText("Butter 82%")).toBeNull();
  within(low).getByRole("columnheader", { name: "Minimum" });
  within(low).getByRole("columnheader", { name: "Up to" });
  expect(within(low).queryByRole("columnheader", { name: "Price" })).toBeNull();
  expect(
    within(low).queryByRole("columnheader", { name: "At cost" }),
  ).toBeNull();
  const croissant = within(low)
    .getByText("Croissant")
    .closest("tr") as HTMLElement;
  within(croissant).getByText("15 pcs");
  within(croissant).getByText("50 pcs");
  expect(screen.queryByText("In stock at cost: 226.36")).toBeNull();
  screen.getByText("Minimum 15 pcs · up to 50 pcs");
  screen.getByText("Low: less is available than the minimum");

  // All brings back the whole list with its price and cost columns and the total.
  fireEvent.click(
    within(screen.getByRole("radiogroup", { name: "Show" })).getByRole(
      "radio",
      {
        name: "All",
      },
    ),
  );
  const all = await screen.findByRole("table");
  within(all).getByText("Butter 82%");
  within(all).getByRole("columnheader", { name: "Price" });
  expect(
    within(all).queryByRole("columnheader", { name: "Minimum" }),
  ).toBeNull();
  screen.getByText("In stock at cost: 226.36");
  screen.getByText("Bought in December: 184.50");
});

test("without the flag Balances are as before", async () => {
  stub({ "/v1/orgs/{org_id}/stock/points/{point_id}/balances": withLow });
  renderAt("/orgs/o1/points/m1/stock", { stock: true });

  const table = await screen.findByRole("table");
  expect(within(table).queryByText("Low")).toBeNull();
  expect(screen.queryByRole("radiogroup", { name: "Show" })).toBeNull();
  screen.getByText("In stock at cost: 226.36");
});

// The empty Low list (#1084). See docs/web/stock.md#balances.
test("when nothing is low Low says so; a search that finds nothing says so as in All", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": {
      ...balances,
      low: 0,
      products: balances.products.map((b) => ({ ...b, low: false })),
    },
  });
  renderAt("/orgs/o1/points/m1/stock", { stock: true, stockLimits: true });

  await screen.findByRole("table");
  fireEvent.click(
    within(screen.getByRole("radiogroup", { name: "Show" })).getByRole(
      "radio",
      { name: "Low 0" },
    ),
  );
  await screen.findByText(en.stock.nothingLow);
  screen.getByText(en.stock.nothingLowHelp);
  expect(screen.queryByText(en.stock.nothingFound)).toBeNull();

  fireEvent.change(
    screen.getByRole("textbox", { name: en.catalogue.find.search }),
    {
      target: { value: "Croissant" },
    },
  );
  await screen.findByText(en.stock.nothingFound);
  expect(screen.queryByText(en.stock.nothingLow)).toBeNull();

  // A category alone narrows it too.
  fireEvent.change(
    screen.getByRole("textbox", { name: en.catalogue.find.search }),
    {
      target: { value: "" },
    },
  );
  await screen.findByText(en.stock.nothingLow);
  await chooseWithSearch(
    screen.getByRole("combobox", { name: en.catalogue.category }),
    "Dairy",
  );
  await screen.findByText(en.stock.nothingFound);
  expect(screen.queryByText(en.stock.nothingLow)).toBeNull();
});

// What is coming beside what is low (#1032). See docs/web/stock.md#balances.
const withComing = (coming: unknown[]) => ({
  ...withLow,
  products: withLow.products.map((b) =>
    b.product_id === "p2" ? { ...b, coming } : { ...b, coming: [] },
  ),
});

test("in Low a Coming column says what is coming, Nothing when nothing comes", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": withComing([
      { kind: "asked", quantity: "5.0000" },
      { kind: "point", point_name: "Kitchen", quantity: "3.0000" },
      { kind: "ordered", quantity: "10.0000" },
    ]),
  });
  renderAt("/orgs/o1/points/m1/stock", {
    stock: true,
    stockLimits: true,
    restocking: true,
  });
  await screen.findByRole("table");
  fireEvent.click(
    within(screen.getByRole("radiogroup", { name: "Show" })).getByRole(
      "radio",
      { name: "Low 1" },
    ),
  );
  const low = await screen.findByRole("table");
  within(low).getByRole("columnheader", { name: "Coming" });
  const row = within(low).getByText("Croissant").closest("tr") as HTMLElement;
  within(row).getByText("Asked 5 pcs");
  within(row).getByText("3 pcs from Kitchen");
  within(row).getByText("Ordered 10 pcs");
  screen.getByText("asked 5 pcs · 3 pcs coming · ordered 10 pcs");
  screen.getByText(
    "Low: less is available than the minimum. What is already coming is not asked for again",
  );
  cleanup();

  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": withComing([]),
  });
  renderAt("/orgs/o1/points/m1/stock", {
    stock: true,
    stockLimits: true,
    restocking: true,
  });
  await screen.findByRole("table");
  fireEvent.click(
    within(screen.getByRole("radiogroup", { name: "Show" })).getByRole(
      "radio",
      { name: "Low 1" },
    ),
  );
  const empty = await screen.findByRole("table");
  within(empty.querySelector("tbody") as HTMLElement).getByText("Nothing");
});

test("without restocking Low has no Coming column", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": withComing([
      { kind: "asked", quantity: "5.0000" },
    ]),
  });
  renderAt("/orgs/o1/points/m1/stock", { stock: true, stockLimits: true });
  await screen.findByRole("table");
  fireEvent.click(
    within(screen.getByRole("radiogroup", { name: "Show" })).getByRole(
      "radio",
      { name: "Low 1" },
    ),
  );
  const low = await screen.findByRole("table");
  expect(
    within(low).queryByRole("columnheader", { name: "Coming" }),
  ).toBeNull();
  expect(screen.queryByText("Asked 5 pcs")).toBeNull();
  expect(screen.queryByText(/asked 5 pcs/)).toBeNull();
  screen.getByText("Low: less is available than the minimum");
});

// Ask to restock (#1033). See docs/web/stock.md#ask-to-restock.
const offered = [
  {
    product_id: "p2",
    name: "Croissant",
    category_name: "Bakery",
    base_unit: "pcs",
    hidden: false,
    available: "10.0000",
    coming: "0.0000",
    limits: { minimum: "15.0000", up_to: "50.0000" },
    quantity: "40.0000",
  },
];
const waitingLine = {
  id: "l1",
  restock_id: "r1",
  product_id: "p3",
  product_name: "Butter 82%",
  base_unit: "g",
  quantity: "1000.0000",
  status: "waiting",
  asked_by_name: "Ona",
  asked_at: "2026-12-29T10:00:00Z",
};

test("Ask to restock opens with what is offered; a line is changed, removed and added, and it is asked", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": withComing([]),
    "/v1/orgs/{org_id}/stock/points/{point_id}/restock-offer": offered,
    "/v1/orgs/{org_id}/stock/points/{point_id}/restock-lines": [waitingLine],
  });
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: [],
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/stock", {
    stock: true,
    stockLimits: true,
    restocking: true,
  });
  await screen.findByRole("table");
  // Ask to restock stands in Low.
  expect(screen.queryByRole("button", { name: "Ask to restock" })).toBeNull();
  fireEvent.click(
    within(screen.getByRole("radiogroup", { name: "Show" })).getByRole(
      "radio",
      { name: "Low 1" },
    ),
  );
  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Ask to restock" })
    )[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog", { name: "Ask to restock" });
  // The offered croissants, with what is available and the limits, 40 pieces up to the upper figure.
  await within(dialog).findByText("10 pcs of 50 pcs");
  within(dialog).getByText("10 pcs available, up to 50 pcs");
  const croissants = within(dialog).getByLabelText("How much of Croissant");
  expect((croissants as HTMLInputElement).value).toBe("40");
  // A request is open: the lines join it.
  within(dialog).getByText(
    "A request is still open: these lines are added to it",
  );
  fireEvent.change(croissants, { target: { value: "30" } });
  // Any ingredient is added: butter, in kilograms.
  fireEvent.click(
    within(dialog).getByRole("button", { name: "+ Add a product" }),
  );
  await chooseWithSearch(
    within(dialog).getByLabelText("Product 2"),
    "Butter 82%",
  );
  within(dialog).getByText("9.6 kg, no limits");
  fireEvent.change(within(dialog).getByLabelText("How much of Butter 82%"), {
    target: { value: "2,5" },
  });
  fireEvent.change(within(dialog).getByLabelText("Comment"), {
    target: { value: "By Friday" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Ask" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/restocks",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: {
          lines: [
            { product_id: "p2", quantity: "30", unit: "pcs" },
            { product_id: "p3", quantity: "2.5", unit: "kg" },
          ],
          comment: "By Friday",
        },
      },
    ),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("a line is removed, and a refusal is shown as the API names it", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": withComing([]),
    "/v1/orgs/{org_id}/stock/points/{point_id}/restock-offer": offered,
    "/v1/orgs/{org_id}/stock/points/{point_id}/restock-lines": [],
  });
  vi.spyOn(client, "POST").mockResolvedValue({
    data: undefined,
    error: { code: "request_product" },
    response: new Response(null, { status: 409 }),
  } as never);
  renderAt("/orgs/o1/points/m1/stock", {
    stock: true,
    stockLimits: true,
    restocking: true,
  });
  await screen.findByRole("table");
  fireEvent.click(
    within(screen.getByRole("radiogroup", { name: "Show" })).getByRole(
      "radio",
      { name: "Low 1" },
    ),
  );
  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Ask to restock" })
    )[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog", { name: "Ask to restock" });
  await within(dialog).findByLabelText("How much of Croissant");
  expect(
    within(dialog).queryByText(
      "A request is still open: these lines are added to it",
    ),
  ).toBeNull();
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Remove Croissant" }),
  );
  expect(within(dialog).queryByLabelText("How much of Croissant")).toBeNull();
  expect(
    (within(dialog).getByRole("button", { name: "Ask" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
  fireEvent.click(
    within(dialog).getByRole("button", { name: "+ Add a product" }),
  );
  await chooseWithSearch(within(dialog).getByLabelText("Product 1"), "Eggs");
  fireEvent.change(within(dialog).getByLabelText("How much of Eggs"), {
    target: { value: "30" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Ask" }));
  await within(dialog).findByText(
    "Only a shown product kept in stock is asked for.",
  );
});

test("a request is open while its lines not withdrawn all wait", () => {
  const line = (id: string, restock: string, status: string) =>
    ({ ...waitingLine, id, restock_id: restock, status }) as never;
  expect(openRequestOf([line("a", "r1", "waiting")], [])).toBe(true);
  // A line of it decided: a new one begins.
  expect(
    openRequestOf([line("a", "r1", "waiting"), line("b", "r1", "ordered")], []),
  ).toBe(false);
  expect(
    openRequestOf([line("a", "r1", "waiting")], [line("c", "r1", "declined")]),
  ).toBe(false);
  // Withdrawn lines do not count; another request may still be open.
  expect(
    openRequestOf([line("a", "r1", "waiting")], [line("c", "r1", "withdrawn")]),
  ).toBe(true);
  expect(
    openRequestOf(
      [
        line("a", "r1", "waiting"),
        line("b", "r1", "requested"),
        line("d", "r2", "waiting"),
      ],
      [],
    ),
  ).toBe(true);
});

test("Ask to restock needs stock.edit and the restocking feature", async () => {
  stub(
    { "/v1/orgs/{org_id}/stock/points/{point_id}/balances": withComing([]) },
    ["point.stock.view"],
  );
  renderAt("/orgs/o1/points/m1/stock", {
    stock: true,
    stockLimits: true,
    restocking: true,
  });
  await screen.findByRole("table");
  fireEvent.click(
    within(screen.getByRole("radiogroup", { name: "Show" })).getByRole(
      "radio",
      { name: "Low 1" },
    ),
  );
  await screen.findByRole("columnheader", { name: "Coming" });
  expect(screen.queryByRole("button", { name: "Ask to restock" })).toBeNull();
  cleanup();

  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": withComing([]),
  });
  renderAt("/orgs/o1/points/m1/stock", { stock: true, stockLimits: true });
  await screen.findByRole("table");
  fireEvent.click(
    within(screen.getByRole("radiogroup", { name: "Show" })).getByRole(
      "radio",
      { name: "Low 1" },
    ),
  );
  await screen.findByRole("columnheader", { name: "Up to" });
  expect(screen.queryByRole("button", { name: "Ask to restock" })).toBeNull();
});

test("coming back from a card brings the same place in the list", async () => {
  stub();
  const router = renderAt("/orgs/o1/points/m1/stock", { stock: true });
  await keepsPlace(
    router,
    () => screen.findByRole("table"),
    async (table) => {
      fireEvent.click(within(table).getByText("Croissant"));
      await waitFor(() =>
        expect(router.state.location.pathname).toBe(
          "/orgs/o1/points/m1/stock/p2",
        ),
      );
    },
  );
});

test("a supply is entered with the VAT rate while the organisation pays it on its date", async () => {
  stub({
    "/v1/orgs/{org_id}/vat": [
      { id: "v1", month: "2026-12", pays: true, rate: "21.00" },
    ],
  });
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: { id: "s1" },
    error: undefined,
    response: new Response(null, { status: 201 }),
  } as never);
  renderAt("/orgs/o1/points/m1/stock", { stock: true, vat: true });

  await screen.findByRole("table");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Add a supply" })[0] as HTMLElement,
  );
  const dialog = within(await screen.findByRole("dialog"));
  await chooseWithSearch(
    await dialog.findByLabelText("What came"),
    "Butter 82%",
  );
  fireEvent.change(dialog.getByLabelText("Quantity"), {
    target: { value: "10" },
  });
  fireEvent.change(dialog.getByRole("textbox", { name: "Price" }), {
    target: { value: "85" },
  });
  const date = (value: string) =>
    fireEvent.change(dialog.getByLabelText("Date"), { target: { value } });
  // Before VAT was paid there is no field.
  date("2026-11-30");
  expect(dialog.queryByRole("textbox", { name: "VAT" })).toBeNull();
  dialog.getByText("8.50 per kg. The last price was 8.40");
  date("2026-12-01");
  const vat = (await dialog.findByRole("textbox", {
    name: "VAT",
  })) as HTMLInputElement;
  expect(vat.value).toBe("21%");
  dialog.getByText("8.50 per kg. The last price was 8.40");
  dialog.getByText("VAT in it 14.75. 0% when the seller charged none");
  const add = dialog.getByRole("button", { name: "Add" }) as HTMLButtonElement;
  fireEvent.change(vat, { target: { value: "101" } });
  dialog.getByText("0 to 100, up to 2 decimals");
  expect(add.disabled).toBe(true);
  fireEvent.change(vat, { target: { value: "9,5" } });
  fireEvent.click(add);
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/supplies",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: {
          product_id: "p3",
          quantity: "10",
          unit: "kg",
          total: "85",
          vat_rate: "9.5",
          date: "2026-12-01",
        },
      },
    ),
  );
});
