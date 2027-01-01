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
import {
  keepsPlace,
  onPhone,
  pinnedOnPhone,
  pinnedToBottom,
  pinsTotal,
  scrollsInBlock,
} from "../test/block";
import { renderAt, stubGet } from "../test/render";
import { choices, chooseWithSearch, offered } from "../test/select";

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

const kitchen = {
  id: "m1",
  name: "Kitchen",
  stock: true,
  inventory: true,
  to_stock: true,
};

const croissant = (extra: object) => ({
  product_id: "p1",
  name: "Croissant",
  base_unit: "pcs",
  planned: "45.0000",
  ...extra,
});

const list = {
  orders: [
    {
      id: "r3",
      number: 3,
      date: "2026-12-01",
      status: "open",
      created_by_name: "Tomas",
      lines: [croissant({})],
    },
    {
      id: "r2",
      number: 2,
      date: "2026-12-01",
      status: "completed",
      created_by_name: "Tomas",
      lines: [croissant({ planned: "40.0000", made: "40.0000" })],
      material_cost: "21.05",
    },
    {
      id: "r1",
      number: 1,
      date: "2026-11-30",
      status: "cancelled",
      created_by_name: "Tomas",
      lines: [croissant({ planned: "60.0000", made: "570.0000" })],
    },
  ],
};

const order = {
  id: "r3",
  point_id: "m1",
  number: 3,
  date: "2026-12-01",
  status: "open",
  created_by_name: "Tomas",
  cancellable: false,
  lines: [croissant({ unit_cost: "0.53", cost: "23.85" })],
  ingredients: [
    {
      product_id: "y1",
      name: "Yeast, fresh",
      base_unit: "g",
      leaves: "96.7500",
      on_hand: "-200.0000",
      stays: "-296.7500",
      short: true,
      cost: "0.58",
    },
    {
      product_id: "f1",
      name: "Flour",
      base_unit: "g",
      leaves: "2580.0000",
      on_hand: "42500.0000",
      stays: "39920.0000",
      short: false,
      cost: "2.32",
    },
  ],
  cost: "2.90",
  unpriced: [],
};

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
      points: [{ point_id: "m1", rights }],
    },
    "/v1/orgs/{org_id}/stock/points": [kitchen],
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders": list,
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": order,
    "/v1/orgs/{org_id}/stock/directory": {
      cards: [
        {
          id: "p1",
          name: "Croissant",
          category_id: "k",
          category_name: "Bakery",
          base_unit: "pcs",
          recipe: true,
        },
        {
          id: "f1",
          name: "Flour",
          category_id: "k",
          category_name: "Bakery",
          base_unit: "g",
          recipe: false,
        },
      ],
      categories: [],
      points: [{ id: "m1", name: "Kitchen", shipment: true }],
    },
    ...answers,
  });
}

function ok(data: unknown = {}) {
  return { data, error: undefined, response: new Response() } as never;
}

test("the orders: number, day, who, what, planned, made, material cost and status, with a filter", async () => {
  const get = stub();
  const router = renderAt("/orgs/o1/points/m1/orders", {
    stock: true,
    ordersToStock: true,
  });

  const table = await screen.findByRole("table");
  await scrollsInBlock(table);
  pinnedOnPhone(screen.getByRole("radio", { name: "Completed" }));
  const row = (name: string) =>
    within(table).getByText(name).closest("tr") as HTMLElement;
  within(row("Order 3")).getByText("1 Dec · Tomas");
  within(row("Order 3")).getByText("45 pcs");
  expect(within(row("Order 3")).getAllByText("\u2014")).toHaveLength(2);
  within(row("Order 3")).getByText("Open");
  within(row("Order 2")).getByText("21.05");
  within(row("Order 2")).getByText("Completed");
  within(row("Order 1")).getByText("570 pcs");
  within(row("Order 1")).getByText("\u2014");
  screen.getByRole("link", { name: "Orders" });

  fireEvent.click(screen.getByRole("radio", { name: "Completed" }));
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders",
      expect.objectContaining({
        params: {
          path: { org_id: "o1", point_id: "m1" },
          query: { status: "completed" },
        },
      }),
    ),
  );
  const again = await screen.findByRole("table");
  fireEvent.click(
    within(again).getByText("Order 3").closest("tr") as HTMLElement,
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/orders/r3"),
  );
});

test("an open order follows the Made field, warns of what is short, completes and cancels", async () => {
  const get = stub();
  const post = vi
    .spyOn(client, "POST")
    .mockResolvedValue(ok({ ...order, status: "completed" }));
  renderAt("/orgs/o1/points/m1/orders/r3", {
    stock: true,
    ordersToStock: true,
  });

  await screen.findByRole("heading", { name: /Order 3 to stock/ });
  screen.getByText(/Yeast, fresh is short/);
  const [made, leaves] = screen.getAllByRole("table") as [
    HTMLElement,
    HTMLElement,
  ];
  await scrollsInBlock(made);
  await scrollsInBlock(leaves);
  pinsTotal(within(leaves).getByText("Total").closest("tr") as HTMLElement);
  within(made).getByText("0.53");
  const yeast = within(leaves)
    .getByText("Yeast, fresh")
    .closest("tr") as HTMLElement;
  within(yeast).getByText("\u2212200 g");
  within(leaves).getByText("2.90");

  fireEvent.change(screen.getByLabelText("Made — Croissant"), {
    target: { value: "43" },
  });
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}",
      {
        params: {
          path: { org_id: "o1", point_id: "m1", order_id: "r3" },
          query: { made: ["p1:43"] },
        },
      },
    ),
  );
  fireEvent.click(screen.getByRole("button", { name: "Complete the order" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/complete",
      {
        params: { path: { org_id: "o1", point_id: "m1", order_id: "r3" } },
        body: { made: [{ product_id: "p1", quantity: "43", unit: "pcs" }] },
      },
    ),
  );

  fireEvent.click(screen.getByRole("button", { name: "Cancel order" }));
  const dialog = await screen.findByRole("dialog");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Cancel the order" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenLastCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/cancel",
      { params: { path: { org_id: "o1", point_id: "m1", order_id: "r3" } } },
    ),
  );
});

test("a completed order shows Cancel only while it may be cancelled; the refusal names what is in the way", async () => {
  const completed = {
    ...order,
    status: "completed",
    cancellable: true,
    lines: [croissant({ made: "40.0000", unit_cost: "0.53", cost: "21.05" })],
    ingredients: [
      {
        product_id: "f1",
        name: "Flour",
        base_unit: "g",
        leaves: "2400.0000",
        short: false,
        cost: "2.16",
      },
    ],
  };
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": completed,
  });
  vi.spyOn(client, "POST").mockResolvedValue({
    data: undefined,
    error: {
      code: "order_made_gone",
      params: { products: [{ id: "p1", name: "Croissant" }] },
    },
    response: new Response(null, { status: 409 }),
  } as never);
  renderAt("/orgs/o1/points/m1/orders/r3", {
    stock: true,
    ordersToStock: true,
  });

  await screen.findByRole("heading", { name: /Order 3 to stock/ });
  expect(
    screen.queryByRole("button", { name: "Complete the order" }),
  ).toBeNull();
  expect(screen.queryByLabelText("Made — Croissant")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Cancel order" }));
  const dialog = await screen.findByRole("dialog");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Cancel the order" }),
  );
  await within(dialog).findByText(
    /What the order made is not all here any more/,
  );
  cleanup();

  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": {
      ...completed,
      cancellable: false,
    },
  });
  renderAt("/orgs/o1/points/m1/orders/r3", {
    stock: true,
    ordersToStock: true,
  });
  await screen.findByRole("heading", { name: /Order 3 to stock/ });
  expect(screen.queryByRole("button", { name: "Cancel order" })).toBeNull();
});

test("a new order is opened, or completed at once with what was made", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok(order));
  const router = renderAt("/orgs/o1/points/m1/orders/new", {
    stock: true,
    ordersToStock: true,
  });

  const product = await screen.findByLabelText("Product");
  await offered(product, "Croissant");
  expect(choices(product)).not.toContain("Flour");
  await chooseWithSearch(product, "Croissant");
  fireEvent.change(screen.getByLabelText("Planned, pcs"), {
    target: { value: "60" },
  });
  fireEvent.change(screen.getByLabelText("Made, pcs"), {
    target: { value: "57" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Complete the order" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: {
          lines: [{ product_id: "p1", quantity: "60", unit: "pcs" }],
          made: [{ product_id: "p1", quantity: "57", unit: "pcs" }],
        },
      },
    ),
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/orders/r3"),
  );
});

test("a point that does not work to stock has no Orders", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points": [{ ...kitchen, to_stock: false }],
  });
  const router = renderAt("/orgs/o1/points/m1/orders", {
    stock: true,
    ordersToStock: true,
  });
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/stock"),
  );
  expect(screen.queryByRole("link", { name: "Orders" })).toBeNull();
});

test("Orders holds only what is made for stock: no filter of types, and at a point that only ships no Orders (#1367)", async () => {
  const get = stub();
  renderAt("/orgs/o1/points/m1/orders", {
    stock: true,
    ordersToStock: true,
    shipments: true,
    sales: true,
  });
  await screen.findByRole("table");
  expect(screen.queryByRole("combobox", { name: "Which type" })).toBeNull();
  expect(get).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders",
    { params: { path: { org_id: "o1", point_id: "m1" }, query: {} } },
  );
  cleanup();

  stub({
    "/v1/orgs/{org_id}/stock/points": [{ ...kitchen, to_stock: false }],
  });
  const router = renderAt("/orgs/o1/points/m1/orders", {
    stock: true,
    ordersToStock: true,
    shipments: true,
    sales: true,
  });
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/stock"),
  );
  expect(screen.queryByRole("link", { name: "Orders" })).toBeNull();
});

test("a new order asks the day and the products, and not how it is handed over (#1367)", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/orders/new", {
    stock: true,
    ordersToStock: true,
    shipments: true,
    sales: true,
  });
  await screen.findByRole("heading", { name: "New order to stock" });
  screen.getByLabelText("Day");
  await screen.findByLabelText("Product");
  expect(screen.queryByRole("radiogroup")).toBeNull();
});

test("the address of an order for another point leads to Sales (#1367)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": {
      ...order,
      id: "s4",
      type: "shipment",
      customer: "point",
    },
    "/v1/orgs/{org_id}/sales/points": {
      points: [
        {
          id: "m1",
          name: "Kitchen",
          on_site: false,
          takeaway: false,
          shipment: true,
          edit: true,
          timezone: "UTC",
        },
      ],
    },
  });
  const router = renderAt("/orgs/o1/points/m1/orders/s4", {
    stock: true,
    ordersToStock: true,
    shipments: true,
    sales: true,
  });
  await waitFor(() =>
    expect(router.state.location.pathname).toBe(
      "/orgs/o1/points/m1/sales/orders/s4",
    ),
  );
});

test("the status chosen is kept in the address and by the link over an order", async () => {
  stub();
  const router = renderAt("/orgs/o1/points/m1/orders", {
    stock: true,
    ordersToStock: true,
  });
  await screen.findByRole("table");
  fireEvent.click(screen.getByRole("radio", { name: "Open" }));
  await waitFor(() =>
    expect(router.state.location.search).toBe("?status=open"),
  );
  fireEvent.click(
    within(await screen.findByRole("table")).getByText("Order 3"),
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/orders/r3"),
  );
  const back = await screen.findByRole("link", {
    name: /^(Back to )?orders$/i,
  });
  await waitFor(() =>
    expect(back.getAttribute("href")).toBe(
      "/orgs/o1/points/m1/orders?status=open",
    ),
  );
});

test("coming back from a card brings the same place in the list", async () => {
  stub();
  const router = renderAt("/orgs/o1/points/m1/orders", {
    stock: true,
    ordersToStock: true,
  });
  await keepsPlace(
    router,
    () => screen.findByRole("table"),
    async (table) => {
      fireEvent.click(within(table).getByText("Order 3"));
      await waitFor(() =>
        expect(router.state.location.pathname).toBe(
          "/orgs/o1/points/m1/orders/r3",
        ),
      );
    },
  );
});

test("on a phone the actions of an order stay at the bottom", async () => {
  onPhone();
  stub();
  renderAt("/orgs/o1/points/m1/orders/r3", {
    stock: true,
    ordersToStock: true,
  });
  pinnedToBottom(
    await screen.findByRole("button", { name: "Complete the order" }),
  );
  pinnedToBottom(screen.getByRole("button", { name: "Cancel order" }));
});
