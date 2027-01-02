import {
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import { keepsPlace, pinsTotal, scrollsInBlock } from "../test/block";
import { renderAt, stubGet } from "../test/render";
import { chooseWithSearch, offered } from "../test/select";
import { entryOf, entryUnit } from "./StockCounts";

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

const list = {
  last_counted_on: "2026-10-31",
  counts: [
    {
      id: "c4",
      counted_on: "2026-11-30",
      created_by_name: "Ona",
      counted: 9,
      of: 10,
      opening_only: false,
    },
    {
      id: "c3",
      counted_on: "2026-10-31",
      created_by_name: "Ona",
      counted: 10,
      of: 12,
      difference: "-1284.70",
      opening: "0.00",
      opening_only: false,
      applied_at: "2026-10-31T20:00:00Z",
    },
    {
      id: "c2",
      counted_on: "2026-10-14",
      // Of a category deleted since: the name it had, and no id (#1392).
      category_name: "Dairy",
      created_by_name: "Lukas",
      counted: 2,
      of: 3,
      difference: "-58.35",
      opening: "0.00",
      opening_only: false,
      applied_at: "2026-10-14T20:00:00Z",
    },
    {
      id: "c1",
      counted_on: "2026-08-31",
      created_by_name: "Ona",
      counted: 10,
      of: 10,
      difference: "0.00",
      opening: "300.00",
      opening_only: true,
      applied_at: "2026-08-31T20:00:00Z",
    },
  ],
};

const count = {
  id: "c4",
  point_id: "m1",
  counted_on: "2026-11-30",
  created_by_name: "Ona",
  not_counted: 1,
  shortage: "244.80",
  surplus: "2.10",
  difference: "-242.70",
  opening: "0.00",
  lines: [
    {
      product_id: "p1",
      name: "Coffee beans",
      category_name: "Coffee",
      base_unit: "g",
      has_price: true,
      opening: false,
      counted: "6200.0000",
      counted_at: "2026-11-30T10:00:00Z",
      expected: "21500.0000",
      difference: "-15300.0000",
      cost: "-244.80",
    },
    {
      product_id: "p2",
      name: "Caramel syrup",
      category_name: "Syrups",
      base_unit: "ml",
      has_price: true,
      opening: false,
      counted: "2300.0000",
      counted_at: "2026-11-30T10:00:00Z",
      expected: "2000.0000",
      difference: "300.0000",
      cost: "2.10",
    },
    {
      product_id: "p3",
      name: "Sugar",
      category_name: "Groceries",
      base_unit: "g",
      has_price: true,
      opening: false,
    },
    {
      product_id: "p4",
      name: "Lid",
      category_name: "Packaging",
      base_unit: "pcs",
      has_price: false,
      opening: false,
    },
  ],
};

function stub(
  answers: Record<string, unknown> = {},
  rights = ["point.inventory.edit", "point.prices.view", "point.stock.view"],
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [{ point_id: "m1", rights }],
    },
    "/v1/orgs/{org_id}/stock/points": [
      { id: "m1", name: "Gedimino", stock: true, inventory: true },
    ],
    "/v1/orgs/{org_id}/stock/points/{point_id}/counts": list,
    "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}": count,
    "/v1/orgs/{org_id}/stock/directory": {
      cards: [],
      categories: [{ id: "k1", name: "Dairy" }],
      points: [],
    },
    ...answers,
  });
}

function ok(data: unknown = {}) {
  return {
    data,
    error: undefined,
    response: new Response(),
  } as never;
}

test("a quantity is found in kg, l or pieces", () => {
  expect(entryUnit("g")).toBe("kg");
  expect(entryUnit("ml")).toBe("l");
  expect(entryUnit("pcs")).toBe("pcs");
  expect(entryOf("6200.0000", "g", "en-GB")).toBe("6.2");
  expect(entryOf("21.0000", "pcs", "en-GB")).toBe("21");
});

test("the counts: day, scope, who, counted, difference or Opening stock, status; New count waits for the open one", async () => {
  stub();
  const router = renderAt("/orgs/o1/points/m1/counts", { stock: true });

  const table = await screen.findByRole("table");
  await scrollsInBlock(table);
  const row = (day: string) =>
    within(table).getByText(day).closest("tr") as HTMLElement;
  for (const v of ["The whole stock", "Ona", "9 of 10", "Open", "\u2014"]) {
    within(row("30 Nov 2026")).getByText(v);
  }
  within(row("31 Oct 2026")).getByText("10");
  within(row("31 Oct 2026")).getByText("\u22121,284.70");
  within(row("31 Oct 2026")).getByText("Applied");
  within(row("14 Oct 2026")).getByText("Dairy");
  within(row("31 Aug 2026")).getByText("Opening stock");
  screen.getByText(
    "The count of 30 Nov 2026 is not applied yet. Apply or delete it to start another",
  );
  screen.getByText(/Last counted 31 Oct 2026/);
  for (const b of screen.getAllByRole("button", { name: "New count" })) {
    expect((b as HTMLButtonElement).disabled).toBe(true);
  }
  screen.getByRole("link", { name: "Balances" });
  screen.getByRole("link", { name: "Counts" });
  fireEvent.click(row("31 Oct 2026"));
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/counts/c3"),
  );
});

test("New count: a category from the stock directory, without the right to the catalogue, and a day; it opens the count", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/counts": {
      counts: list.counts.slice(1),
      last_counted_on: "2026-10-31",
    },
  });
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok(count));
  const router = renderAt("/orgs/o1/points/m1/counts", { stock: true });

  await screen.findByRole("table");
  fireEvent.click(
    screen.getAllByRole("button", { name: "New count" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  await offered(within(dialog).getByLabelText("What is counted"), "Dairy");
  expect(within(dialog).queryByText(/right to see the catalogue/)).toBeNull();
  await chooseWithSearch(
    within(dialog).getByLabelText("What is counted"),
    "Dairy",
  );
  fireEvent.change(within(dialog).getByLabelText("For the day"), {
    target: { value: "2026-11-30" },
  });
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Start the count" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/counts",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: { category_id: "k1", counted_on: "2026-11-30" },
      },
    ),
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/counts/c4"),
  );
});

test("a count: what should be there only beside a quantity, Not counted left as it is, saved when left", async () => {
  stub();
  const put = vi.spyOn(client, "PUT").mockResolvedValue(ok({}));
  const del = vi.spyOn(client, "DELETE").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/m1/counts/c4", { stock: true });

  await screen.findByRole("heading", { name: "Count at Gedimino" });
  screen.getByText("3 of 4 products");
  screen.getAllByText("244.80");
  const table = screen.getByRole("table");
  await scrollsInBlock(table);
  const row = (name: string) =>
    within(table).getByText(name).closest("tr") as HTMLElement;
  within(row("Coffee beans")).getByText("21.5 kg");
  within(row("Coffee beans")).getByText("\u221215.3 kg");
  within(row("Coffee beans")).getByText("\u2212244.80");
  within(row("Caramel syrup")).getByText("+300 ml");
  within(row("Caramel syrup")).getByText("+2.10");
  within(row("Sugar")).getByText("Left as it is");
  expect(within(row("Sugar")).queryByText(/kg/)).toBeNull();
  within(row("Total")).getByText("\u2212242.70");
  pinsTotal(row("Total"));

  // A quantity is saved when the field is left, in kg for grams.
  const sugar = within(row("Sugar")).getByLabelText("Found — Sugar");
  fireEvent.change(sugar, { target: { value: "1,5" } });
  fireEvent.blur(sugar);
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}/lines/{product_id}",
      {
        params: {
          path: {
            org_id: "o1",
            point_id: "m1",
            count_id: "c4",
            product_id: "p3",
          },
        },
        body: { counted: "1.5", unit: "kg" },
      },
    ),
  );
  // An emptied field leaves the product not counted.
  const beans = within(row("Coffee beans")).getByLabelText(
    "Found — Coffee beans",
  );
  expect((beans as HTMLInputElement).value).toBe("6.2");
  fireEvent.change(beans, { target: { value: "" } });
  fireEvent.blur(beans);
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}/lines/{product_id}",
      {
        params: {
          path: {
            org_id: "o1",
            point_id: "m1",
            count_id: "c4",
            product_id: "p1",
          },
        },
      },
    ),
  );
  // A product with no price at the point asks for one, saved with its quantity.
  const lid = within(row("Lid")).getByLabelText("Found — Lid");
  fireEvent.change(lid, { target: { value: "330" } });
  fireEvent.change(within(row("Lid")).getByLabelText("Price per pc — Lid"), {
    target: { value: "0.06" },
  });
  fireEvent.blur(within(row("Lid")).getByLabelText("Price per pc — Lid"));
  await waitFor(() =>
    expect(put).toHaveBeenLastCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}/lines/{product_id}",
      expect.objectContaining({
        body: { counted: "330", unit: "pcs", unit_price: "0.06" },
      }),
    ),
  );
});

test("Apply the count confirms with the sums and how many were not counted; a refusal is shown", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: undefined,
    error: {
      code: "count_price_missing",
      params: { products: [{ id: "p4", name: "Lid" }] },
    },
    response: new Response(null, { status: 409 }),
  } as never);
  renderAt("/orgs/o1/points/m1/counts/c4", { stock: true });

  await screen.findByRole("heading", { name: "Count at Gedimino" });
  fireEvent.click(
    screen.getAllByRole("button", {
      name: "Apply the count",
    })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  within(dialog).getByText("Apply the count of 30 Nov 2026?");
  within(dialog).getByText("244.80");
  within(dialog).getByText("2.10");
  within(dialog).getByText("1 not counted, left as they are");
  fireEvent.click(within(dialog).getByRole("button", { name: "Apply" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}/apply",
      {
        params: { path: { org_id: "o1", point_id: "m1", count_id: "c4" } },
      },
    ),
  );
  await within(dialog).findByText(/Lid/);
});

test("an open count is deleted; an applied one changes nothing", async () => {
  stub();
  const del = vi.spyOn(client, "DELETE").mockResolvedValue(ok());
  const router = renderAt("/orgs/o1/points/m1/counts/c4", { stock: true });

  await screen.findByRole("heading", { name: "Count at Gedimino" });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Delete" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Delete the count" }),
  );
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}",
      {
        params: { path: { org_id: "o1", point_id: "m1", count_id: "c4" } },
      },
    ),
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/counts"),
  );
  cleanup();

  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}": {
      ...count,
      applied_at: "2026-11-30T20:00:00Z",
    },
  });
  renderAt("/orgs/o1/points/m1/counts/c4", { stock: true });
  await screen.findByRole("heading", { name: "Count at Gedimino" });
  screen.getByText("3 products");
  expect(screen.queryByRole("button", { name: "Apply the count" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Delete" })).toBeNull();
  for (const field of screen.getAllByLabelText(/^Found — /)) {
    expect((field as HTMLInputElement).disabled).toBe(true);
  }
});

test("without inventory.edit and prices.view: no New count, no difference, no buttons, fields locked", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/stock/points/{point_id}/counts": {
        last_counted_on: "2026-10-31",
        counts: list.counts.map((c) => ({
          ...c,
          difference: undefined,
          opening: undefined,
        })),
      },
      "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}": {
        ...count,
        shortage: undefined,
        surplus: undefined,
        difference: undefined,
        opening: undefined,
        lines: count.lines.map((l) => ({ ...l, cost: undefined })),
      },
    },
    ["point.inventory.view"],
  );
  const router = renderAt("/orgs/o1/points/m1/counts", { stock: true });

  const table = await screen.findByRole("table");
  expect(within(table).queryByText("Difference")).toBeNull();
  expect(screen.queryByRole("button", { name: "New count" })).toBeNull();
  await router.navigate("/orgs/o1/points/m1/counts/c4");
  await screen.findByRole("heading", { name: "Count at Gedimino" });
  expect(screen.queryByText("Shortages at cost")).toBeNull();
  expect(screen.queryByText("\u2212244.80")).toBeNull();
  expect(screen.queryByRole("button", { name: "Apply the count" })).toBeNull();
  for (const field of screen.getAllByLabelText(/^Found — /)) {
    expect((field as HTMLInputElement).disabled).toBe(true);
  }
});

test("a point with inventory only opens at Counts, and its tabs are Counts alone", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points": [
      { id: "m1", name: "Gedimino", stock: false, inventory: true },
    ],
  });
  const router = renderAt("/orgs/o1/stock", { stock: true });

  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/counts"),
  );
  await screen.findByRole("table");
  expect(screen.queryByRole("link", { name: "Balances" })).toBeNull();
  await router.navigate("/orgs/o1/points/m1/stock");
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/counts"),
  );
});

test("a count names what is ready to ship under a product, also before a quantity is entered (#865)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}": {
      ...count,
      lines: count.lines.map((l) =>
        l.product_id === "p4" ? { ...l, ready: "100.0000" } : l,
      ),
    },
  });
  renderAt("/orgs/o1/points/m1/counts/c4", { stock: true, shipments: true });
  await screen.findByRole("heading", { name: "Count at Gedimino" });
  const table = screen.getByRole("table");
  within(table).getByText(
    "Packaging · 100 pcs ready to ship, not to be counted",
  );
  screen.getByText("100 pcs ready to ship");
});

test("coming back from a card brings the same place in the list", async () => {
  stub();
  const router = renderAt("/orgs/o1/points/m1/counts", { stock: true });
  await keepsPlace(
    router,
    () => screen.findByRole("table"),
    async (table) => {
      fireEvent.click(within(table).getByText("31 Oct 2026"));
      await waitFor(() =>
        expect(router.state.location.pathname).toBe(
          "/orgs/o1/points/m1/counts/c3",
        ),
      );
    },
  );
});
