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
import {
  choices,
  choose,
  chooseWithSearch,
  offered,
  shown,
} from "../test/select";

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

const shipOrder = {
  id: "s4",
  point_id: "m1",
  number: 4,
  date: "2026-12-01",
  status: "open",
  type: "shipment",
  customer: "point",
  customer_point_id: "g1",
  customer_point_name: "Gedimino 12",
  needed_on: "2026-12-02",
  request_id: "q1",
  created_by_name: "Tomas",
  cancellable: false,
  brings: "65.00",
  cost: "10.53",
  lines: [
    croissant({
      unit_cost: "0.53",
      planned: "30.0000",
      asked: "30.0000",
      missing: "0.0000",
    }),
    {
      product_id: "c1",
      name: "Syrup",
      base_unit: "pcs",
      planned: "10.0000",
      missing: "4.0000",
    },
  ],
  ingredients: order.ingredients,
  unpriced: [],
};

test("with shipments the list chooses the type and says for whom an order to ship is (#930)", async () => {
  const get = stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders": {
      orders: [
        {
          id: "s4",
          number: 4,
          date: "2026-12-01",
          status: "open",
          type: "shipment",
          customer: "point",
          customer_point_name: "Gedimino 12",
          created_by_name: "Tomas",
          lines: [croissant({ planned: "30.0000" })],
        },
      ],
    },
  });
  renderAt("/orgs/o1/points/m1/orders", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  const table = await screen.findByRole("table");
  within(table).getByText("For Gedimino 12 · 1 Dec · Tomas");
  await choose(
    screen.getByRole("combobox", { name: "Which type" }),
    "Shipment",
  );
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders",
      expect.objectContaining({
        params: {
          path: { org_id: "o1", point_id: "m1" },
          query: { type: "shipment" },
        },
      }),
    ),
  );
});

test("an order to ship: for whom, asked, the quantity, and only what is to buy; Complete waits while something is missing", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": shipOrder,
  });
  const put = vi.spyOn(client, "PUT").mockResolvedValue(ok(shipOrder));
  renderAt("/orgs/o1/points/m1/orders/s4", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findByRole("heading", { name: /Order 4 for Gedimino 12/ });
  const table = screen.getAllByRole("table")[0] as HTMLElement;
  const row = (name: string) =>
    within(table).getByText(name).closest("tr") as HTMLElement;
  within(row("Syrup")).getByText("4 pcs missing, to buy");
  // No line is divided into what is taken from stock and what is made (#1365), and no cost is said yet.
  expect(screen.queryByText("From stock")).toBeNull();
  expect(screen.queryByText("To make")).toBeNull();
  expect(screen.queryByText("20 pcs")).toBeNull();
  expect(screen.queryByText(/Material cost/)).toBeNull();
  expect(screen.getAllByRole("table")).toHaveLength(1);
  await scrollsInBlock(table);
  // What is short of ingredients warns.
  screen.getByText(/short\. The order can be completed/);
  for (const complete of screen.getAllByRole("button", {
    name: "Complete the order",
  })) {
    expect(complete).toHaveProperty("disabled", true);
  }
  screen.getByText("Missing, to buy first: Syrup. Or order less.");
  screen.getByText(/Completing it brings 65\.00 at internal prices/);

  // Lowered to what there is and saved, through changeOrder.
  fireEvent.change(
    within(row("Syrup")).getByRole("textbox", { name: "Syrup in the order" }),
    { target: { value: "6" } },
  );
  fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
  await waitFor(() => expect(put).toHaveBeenCalled());
  const [path, init] = put.mock.calls[0] as unknown as [
    string,
    { body: { type: string; customer_point_id: string; lines: object[] } },
  ];
  expect(path).toBe(
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}",
  );
  expect(init.body.type).toBe("shipment");
  expect(init.body.customer_point_id).toBe("g1");
  expect(init.body.lines[1]).toEqual({
    product_id: "c1",
    quantity: "6",
    unit: "pcs",
  });
});

test("an order to ship: a product added; the type is not changed (#930, #1365)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": shipOrder,
  });
  const put = vi.spyOn(client, "PUT").mockResolvedValue(ok(shipOrder));
  renderAt("/orgs/o1/points/m1/orders/s4", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findByRole("heading", { name: /Order 4 for Gedimino 12/ });
  fireEvent.click(screen.getByRole("button", { name: "+ Add a product" }));
  await chooseWithSearch(
    await screen.findByRole("combobox", { name: "+ Add a product" }),
    "Flour",
  );
  const table = screen.getAllByRole("table")[0] as HTMLElement;
  fireEvent.change(
    within(table).getByRole("textbox", { name: "Flour in the order" }),
    { target: { value: "2" } },
  );
  fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1));
  const saved = put.mock.calls[0] as unknown as [
    string,
    { body: { lines: object[] } },
  ];
  expect(saved[1].body.lines[2]).toEqual({
    product_id: "f1",
    quantity: "2",
    unit: "kg",
  });

  expect(screen.queryByRole("combobox", { name: "Type" })).toBeNull();

  // The day is changed at the top, saved on leaving the field; lines being typed are not sent with it and stay.
  const typing = () =>
    within(table).getByRole("textbox", { name: "Syrup in the order" });
  fireEvent.change(typing(), { target: { value: "7" } });
  const day = screen.getByLabelText("Needed on");
  fireEvent.change(day, { target: { value: "2026-12-05" } });
  expect(put).toHaveBeenCalledTimes(1);
  fireEvent.blur(day);
  await waitFor(() => expect(put).toHaveBeenCalledTimes(2));
  expect(put.mock.calls[1]?.[1]).toMatchObject({
    body: {
      type: "shipment",
      needed_on: "2026-12-05",
      customer_point_id: "g1",
      lines: [{ quantity: "30" }, { quantity: "10" }],
    },
  });
  expect(typing()).toHaveProperty("value", "7");
});

test("a completed order to ship names its shipment and what left stock for it (#930)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": {
      ...shipOrder,
      status: "completed",
      shipment_id: "h1",
      shipment_status: "on_the_way",
      lines: [shipOrder.lines[0]],
    },
  });
  renderAt("/orgs/o1/points/m1/orders/s4", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findByText("Its shipment to Gedimino 12: On the way");
  const left = screen.getByRole("heading", { name: "What left stock for it" })
    .parentElement as HTMLElement;
  pinsTotal(within(left).getByText("Total").closest("tr") as HTMLElement);
  expect(screen.queryByRole("button", { name: "Complete the order" })).toBe(
    null,
  );
  expect(screen.queryByRole("button", { name: "+ Add a product" })).toBe(null);
});

test("a new order to ship for a guest: who, the day, products at external prices, delivery; Complete asks how it was paid (#816)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/guest-products": {
      products: [
        { id: "p1", name: "Croissant", base_unit: "pcs", price: "2.50" },
      ],
    },
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": {
      products: [
        {
          product_id: "p1",
          name: "Croissant",
          category_name: "Bakery",
          base_unit: "pcs",
          hidden: false,
          on_hand: "10.0000",
          reserved: "0.0000",
          available: "10.0000",
        },
      ],
    },
  });
  const created = {
    ...shipOrder,
    id: "s7",
    number: 7,
    customer: "guest",
    customer_point_id: undefined,
    customer_point_name: undefined,
    guest_name: "Mantas",
    delivery_price: "5.00",
    brings: "10.00",
  };
  const post = vi
    .spyOn(client, "POST")
    .mockResolvedValueOnce(ok(created))
    .mockResolvedValue(ok({ ...created, status: "completed" }));
  renderAt("/orgs/o1/points/m1/orders/new", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findByRole("radiogroup", { name: "How it is handed over" });
  expect(
    screen
      .getByRole("radio", { name: "Shipment" })
      .getAttribute("aria-checked"),
  ).toBe("true");
  fireEvent.click(screen.getByRole("radio", { name: "A guest" }));
  fireEvent.change(screen.getByLabelText("Name"), {
    target: { value: "Mantas" },
  });
  fireEvent.change(screen.getByLabelText("Telephone"), {
    target: { value: "+370 1" },
  });
  fireEvent.change(screen.getByLabelText("Address"), {
    target: { value: "Pilies 1" },
  });
  fireEvent.change(screen.getByLabelText("Needed on"), {
    target: { value: "2026-12-30" },
  });
  const table = screen.getAllByRole("table")[0] as HTMLElement;
  await chooseWithSearch(
    within(table).getByLabelText("Product 1"),
    "Croissant",
  );
  fireEvent.change(within(table).getByLabelText("Quantity 1"), {
    target: { value: "2" },
  });
  await within(table).findByText("10 pcs");
  expect(within(table).queryByLabelText("From stock 1")).toBeNull();
  within(table).getByText("2.50");
  expect(within(table).getAllByText("5.00").length).toBe(1);
  fireEvent.change(screen.getByLabelText("Delivery"), {
    target: { value: "5" },
  });
  screen.getByText("10.00");
  screen.getByText(
    "An open order reserves what is in it. How it was paid is asked when it is completed",
  );

  fireEvent.click(screen.getByRole("button", { name: "Complete the order" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: {
          type: "shipment",
          needed_on: "2026-12-30",
          guest: {
            name: "Mantas",
            phone: "+370 1",
            address: "Pilies 1",
            delivery_price: "5",
          },
          lines: [{ product_id: "p1", quantity: "2", unit: "pcs" }],
        },
      },
    ),
  );
  const dialog = await screen.findByRole("dialog");
  within(dialog).getByText("Goods");
  // The goods and the delivery, 5.00 each.
  expect(within(dialog).getAllByText("5.00").length).toBe(2);
  expect(
    within(dialog).getByRole("button", { name: "Complete" }),
  ).toHaveProperty("disabled", true);
  fireEvent.click(within(dialog).getByRole("radio", { name: "Card" }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Complete" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/complete",
      {
        params: { path: { org_id: "o1", point_id: "m1", order_id: "s7" } },
        body: { payment_method: "card" },
      },
    ),
  );
});

test("a new order to ship for a point: Complete the order asks nothing more (#816)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": { products: [] },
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
      ],
      categories: [],
      points: [
        { id: "m1", name: "Kitchen", shipment: true },
        { id: "g1", name: "Gedimino 12", shipment: true },
      ],
    },
  });
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok(shipOrder));
  const router = renderAt("/orgs/o1/points/m1/orders/new", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  const point = await screen.findByLabelText("Point");
  await offered(point, "Gedimino 12");
  expect(choices(point)).not.toContain("Kitchen");
  await chooseWithSearch(screen.getByLabelText("Point"), "Gedimino 12");
  const table = screen.getAllByRole("table")[0] as HTMLElement;
  await chooseWithSearch(
    within(table).getByLabelText("Product 1"),
    "Croissant",
  );
  fireEvent.change(within(table).getByLabelText("Quantity 1"), {
    target: { value: "20" },
  });
  // Nothing is here: what is to be made is not said.
  within(table).getByText("0 pcs");
  expect(within(table).queryByText("20 pcs")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Complete the order" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/complete",
      {
        params: { path: { org_id: "o1", point_id: "m1", order_id: "s4" } },
        body: {},
      },
    ),
  );
  expect(post.mock.calls[0]?.[1]).toMatchObject({
    body: { type: "shipment", customer_point_id: "g1" },
  });
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/orders/s4"),
  );
  expect(screen.queryByRole("radio", { name: "Card" })).toBeNull();
});

test("completing a guest's order to ship asks how it was paid (#816)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": {
      ...shipOrder,
      customer: "guest",
      customer_point_id: undefined,
      customer_point_name: undefined,
      guest_name: "Mantas",
      delivery_price: "5.00",
      brings: "52.00",
      lines: [shipOrder.lines[0]],
    },
  });
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/m1/orders/s4", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findByRole("heading", { name: /Order 4 for Mantas/ });
  fireEvent.click(
    screen.getAllByRole("button", {
      name: "Complete the order",
    })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  within(dialog).getByText("47.00");
  within(dialog).getByText("52.00");
  within(dialog).getByText(
    "The goods leave stock and the shipment is ready to go",
  );
  fireEvent.click(within(dialog).getByRole("radio", { name: "Transfer" }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Complete" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/complete",
      {
        params: { path: { org_id: "o1", point_id: "m1", order_id: "s4" } },
        body: { payment_method: "transfer" },
      },
    ),
  );
});

test("the type of a new order is of those the point works with (#816)", async () => {
  // A point that works to stock and does not ship: no choice, the order to stock.
  stub({
    "/v1/orgs/{org_id}/stock/directory": {
      cards: [],
      categories: [],
      points: [{ id: "m1", name: "Kitchen", shipment: false }],
    },
  });
  renderAt("/orgs/o1/points/m1/orders/new", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findByLabelText("Day");
  expect(
    screen.queryByRole("radiogroup", { name: "How it is handed over" }),
  ).toBeNull();
  cleanup();

  // A point that ships and works to stock: both, Shipment first; To stock opens the order to stock.
  stub();
  renderAt("/orgs/o1/points/m1/orders/new", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  const group = await screen.findByRole("radiogroup", {
    name: "How it is handed over",
  });
  within(group).getByRole("radio", { name: "Shipment" });
  fireEvent.click(within(group).getByRole("radio", { name: "To stock" }));
  await screen.findByLabelText("Day");
});

test("a new order to ship waits, with the reason, while a product without a recipe is missing (#816)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": { products: [] },
    "/v1/orgs/{org_id}/stock/directory": {
      cards: [
        {
          id: "c1",
          name: "Syrup",
          category_id: "k",
          category_name: "Drinks",
          base_unit: "pcs",
          recipe: false,
        },
      ],
      categories: [],
      points: [
        { id: "m1", name: "Kitchen", shipment: true },
        { id: "g1", name: "Gedimino 12", shipment: true },
      ],
    },
  });
  renderAt("/orgs/o1/points/m1/orders/new", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await offered(await screen.findByLabelText("Point"), "Gedimino 12");
  await chooseWithSearch(screen.getByLabelText("Point"), "Gedimino 12");
  const table = screen.getAllByRole("table")[0] as HTMLElement;
  await chooseWithSearch(within(table).getByLabelText("Product 1"), "Syrup");
  fireEvent.change(within(table).getByLabelText("Quantity 1"), {
    target: { value: "4" },
  });
  within(table).getByText("4 pcs missing, to buy");
  expect(
    screen.getByRole("button", { name: "Complete the order" }),
  ).toHaveProperty("disabled", true);
  screen.getByText("Missing, to buy first: Syrup. Or order less.");
  expect(screen.getByRole("button", { name: "Open the order" })).toHaveProperty(
    "disabled",
    false,
  );
});

const notAccepted = {
  ...shipOrder,
  status: "completed",
  customer: "guest",
  customer_point_id: undefined,
  customer_point_name: undefined,
  guest_name: "Mantas",
  payment_method: "card",
  delivery_price: "5.00",
  brings: "47.00",
  shipment_id: "h3",
  shipment_status: "not_accepted",
  lines: [
    croissant({
      planned: "2.0000",
      missing: "0.0000",
      total: "28.00",
    }),
    // Less what was refunded, as the server answers it.
    {
      product_id: "c1",
      name: "Syrup",
      base_unit: "pcs",
      planned: "1.0000",
      total: "7.00",
    },
  ],
  refunds: [
    {
      id: "r1",
      product_id: "c1",
      name: "Syrup",
      base_unit: "pcs",
      quantity: "1.0000",
      total: "7.00",
      back_in_stock: false,
      date: "2026-12-02",
    },
  ],
  refunded: "partly_refunded",
};

test("a completed order whose shipment was not accepted: Ship again, Refund, its refunds listed (#932)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": notAccepted,
  });
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok(notAccepted));
  renderAt("/orgs/o1/points/m1/orders/s4", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findByRole("heading", { name: /Order 4 for Mantas/ });
  const refunds = (await screen.findByRole("heading", { name: "Refunds" }))
    .parentElement as HTMLElement;
  await scrollsInBlock(within(refunds).getByRole("table"));
  within(refunds).getByText("Syrup");
  within(refunds).getByText("Lost");
  within(refunds).getByText("7.00");

  fireEvent.click(screen.getByRole("button", { name: "Ship again" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/ship-again",
      { params: { path: { org_id: "o1", point_id: "m1", order_id: "s4" } } },
    ),
  );

  fireEvent.click(screen.getByRole("button", { name: "Refund" }));
  const dialog = await screen.findByRole("dialog");
  within(dialog).getByText("Order 4 · paid by card · Not accepted");
  const [table] = within(dialog).getAllByRole("table") as [HTMLElement];
  const row = (name: string) =>
    within(table).getByText(name).closest("tr") as HTMLElement;
  // What is not refunded yet: 2 croissants, 1 syrup; all of it given back, lost by default.
  within(row("Croissant")).getByText("2 pcs");
  within(row("Syrup")).getByText("1 pc");
  within(row("Syrup")).getByText("7.00");
  // Lost by default.
  expect(
    shown(
      within(row("Syrup")).getByRole("combobox", {
        name: "The goods — Syrup",
      }),
    ),
  ).toBe("Lost");
  await choose(
    within(row("Croissant")).getByRole("combobox", {
      name: "The goods — Croissant",
    }),
    "Back in stock",
  );
  fireEvent.change(
    within(row("Syrup")).getByRole("textbox", { name: "Give back — Syrup" }),
    { target: { value: "0" } },
  );
  within(dialog).getByText("The money itself is given back outside the system");
  // 28.00 for the croissants and 5.00 for the delivery.
  fireEvent.click(within(dialog).getByRole("button", { name: "Refund 33.00" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/refund",
      {
        params: { path: { org_id: "o1", point_id: "m1", order_id: "s4" } },
        body: {
          lines: [
            {
              product_id: "p1",
              quantity: "2",
              unit: "pcs",
              back_in_stock: true,
            },
          ],
          delivery: true,
        },
      },
    ),
  );
});

test.each([
  ["on_the_way", "point", "none", false, false],
  ["ready", "guest", "none", false, false],
  ["received", "point", "none", false, false],
  ["received", "guest", "none", false, true],
  ["cancelled", "point", "none", true, true],
  ["cancelled", "point", "refunded", false, false],
] as const)(
  "a completed order whose shipment is %s, for a %s, refunded %s: Ship again %s, Refund %s (#932)",
  async (status, customer, refunded, again, refund) => {
    stub({
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": {
        ...shipOrder,
        status: "completed",
        customer,
        shipment_status: status,
        ...(refunded === "refunded" && { refunded }),
      },
    });
    renderAt("/orgs/o1/points/m1/orders/s4", {
      stock: true,
      ordersToStock: true,
      shipments: true,
    });
    await screen.findByRole("heading", { name: /Order 4 for/ });
    expect(screen.queryByRole("button", { name: "Ship again" }) !== null).toBe(
      again,
    );
    expect(screen.queryByRole("button", { name: "Refund" }) !== null).toBe(
      refund,
    );
  },
);

test("the system's refund for a shortage and a delivery price given back are listed (#932)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": {
      ...notAccepted,
      shipment_status: "received",
      customer: "point",
      refunds: [
        {
          id: "r9",
          product_id: "p1",
          name: "Croissant",
          base_unit: "pcs",
          quantity: "5.0000",
          back_in_stock: false,
          date: "2026-12-03",
        },
      ],
      delivery_refunded_on: "2026-12-03",
    },
  });
  renderAt("/orgs/o1/points/m1/orders/s4", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  const refunds = (await screen.findByRole("heading", { name: "Refunds" }))
    .parentElement as HTMLElement;
  within(refunds).getByText("5 pcs");
  within(refunds).getByText("The delivery price was given back on 3 Dec 2026");
});

test("a completed order refunded in part or whole reads Partly refunded or Refunded, in the list and on the order (#943)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders": {
      orders: [
        {
          id: "s4",
          number: 4,
          date: "2026-12-01",
          status: "completed",
          refunded: "partly_refunded",
          type: "shipment",
          customer: "point",
          customer_point_name: "Gedimino 12",
          created_by_name: "Tomas",
          lines: [croissant({ planned: "30.0000" })],
        },
        {
          id: "s6",
          number: 6,
          date: "2026-12-01",
          status: "completed",
          refunded: "refunded",
          type: "shipment",
          customer: "point",
          customer_point_name: "Zirmunai",
          created_by_name: "Tomas",
          lines: [croissant({ planned: "5.0000" })],
        },
        {
          id: "s7",
          number: 7,
          date: "2026-12-01",
          status: "cancelled",
          refunded: "refunded",
          type: "shipment",
          customer: "point",
          customer_point_name: "Antakalnis",
          created_by_name: "Tomas",
          lines: [croissant({ planned: "5.0000" })],
        },
        {
          id: "s5",
          number: 5,
          date: "2026-12-01",
          status: "completed",
          type: "shipment",
          customer: "point",
          customer_point_name: "Pilies 4",
          created_by_name: "Tomas",
          lines: [croissant({ planned: "10.0000" })],
        },
      ],
    },
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": {
      ...notAccepted,
      refunded: "refunded",
    },
  });
  const router = renderAt("/orgs/o1/points/m1/orders", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  const table = await screen.findByRole("table");
  const row = (text: string) =>
    within(table).getByText(text).closest("tr") as HTMLElement;
  within(row("For Gedimino 12 · 1 Dec · Tomas")).getByText("Partly refunded");
  within(row("For Pilies 4 · 1 Dec · Tomas")).getByText("Completed");
  within(row("For Zirmunai · 1 Dec · Tomas")).getByText("Refunded");
  // Only a completed order reads as refunded.
  within(row("For Antakalnis · 1 Dec · Tomas")).getByText("Cancelled");

  await router.navigate("/orgs/o1/points/m1/orders/s4");
  const heading = await screen.findByRole("heading", {
    name: /Order 4 for Mantas/,
  });
  within(heading).getByText("Refunded");
});

test("Orders is shown at a point that only ships, with New order (#972)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points": [{ ...kitchen, to_stock: false }],
  });
  renderAt("/orgs/o1/points/m1/orders", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findByRole("link", { name: "Orders" });
  await screen.findAllByRole("button", { name: "New order" });
  cleanup();

  // Without the shipments feature such a point has no Orders.
  stub({
    "/v1/orgs/{org_id}/stock/points": [{ ...kitchen, to_stock: false }],
  });
  renderAt("/orgs/o1/points/m1/stock", { stock: true, ordersToStock: true });
  await screen.findByRole("link", { name: "Balances" });
  expect(screen.queryByRole("link", { name: "Orders" })).toBeNull();
});

test("with sales a new order is for a point, and a guest's delivery is not shipped again or refunded here (#1136)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": { products: [] },
    "/v1/orgs/{org_id}/stock/directory": {
      cards: [],
      categories: [],
      points: [
        { id: "m1", name: "Kitchen", shipment: true },
        { id: "g1", name: "Gedimino 12", shipment: true },
      ],
    },
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": notAccepted,
  });
  const flags = {
    stock: true,
    ordersToStock: true,
    shipments: true,
    sales: true,
  };
  renderAt("/orgs/o1/points/m1/orders/new", flags);
  await offered(await screen.findByLabelText("Point"), "Gedimino 12");
  expect(screen.queryByRole("radio", { name: "A guest" })).toBeNull();
  cleanup();
  renderAt("/orgs/o1/points/m1/orders/s4", flags);
  await screen.findByRole("heading", { name: /Order 4 for Mantas/ });
  expect(screen.queryByRole("button", { name: "Ship again" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Refund" })).toBeNull();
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
  cleanup();

  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": notAccepted,
  });
  renderAt("/orgs/o1/points/m1/orders/s4", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  pinnedToBottom(await screen.findByRole("button", { name: "Ship again" }));
  pinnedToBottom(screen.getByRole("button", { name: "Refund" }));
});
