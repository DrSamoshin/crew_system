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
import { renderAt, stubGet } from "../test/render";
import { chooseWithSearch } from "../test/select";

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

// An order for another point in Sales (#1367): its page while it is open, and the drawer of Completed after that.

const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Cook"],
};
const kitchen = {
  id: "m1",
  name: "Kitchen",
  on_site: false,
  takeaway: false,
  shipment: true,
  edit: true,
  timezone: "UTC",
};
const open = {
  id: "k4",
  point_id: "m1",
  number: 4,
  date: "2026-12-01",
  status: "open",
  type: "shipment",
  customer: "point",
  customer_point_id: "m2",
  customer_point_name: "Gedimino 12",
  needed_on: "2026-12-02",
  request_id: "q1",
  requested_by_name: "Ona",
  created_at: "2026-12-01T08:00:00Z",
  created_by_name: "Tomas",
  cancellable: false,
  brings: "65.00",
  ingredients: [],
  unpriced: [],
  lines: [
    {
      product_id: "p1",
      name: "Croissant",
      base_unit: "pcs",
      planned: "30.0000",
      asked: "30.0000",
      missing: "0.0000",
    },
    {
      product_id: "p2",
      name: "Syrup",
      base_unit: "ml",
      planned: "2000.0000",
      missing: "0.0000",
    },
  ],
};
const ended = {
  ...open,
  status: "completed",
  completed_at: "2026-12-01T09:51:00Z",
  shipment_id: "h1",
  shipment_status: "received",
  refunded: "partly_refunded",
  cost: "10.53",
  shipped: [
    {
      product_id: "p1",
      name: "Croissant",
      base_unit: "pcs",
      sent: "30.0000",
      came: "25.0000",
    },
  ],
  refunds: [
    {
      id: "r1",
      product_id: "p1",
      name: "Croissant",
      base_unit: "pcs",
      quantity: "5.0000",
      total: "10.00",
      back_in_stock: false,
      reason: "Squashed",
      refunded_at: "2026-12-02T07:05:00Z",
      date: "2026-12-02",
    },
  ],
};

const page = "/orgs/o1/points/m1/sales/orders/k4";

function stub(order: object, point: object = kitchen) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": {
      platform: false,
      currency: "EUR",
      organisations: [coffee],
    },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [{ point_id: "m1", rights: ["point.sales.edit"] }],
    },
    "/v1/orgs/{org_id}/sales/points": { points: [point] },
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders": {
      orders: [],
      point_orders: [],
      count: 0,
    },
    "/v1/orgs/{org_id}/sales/points/{point_id}/completed": {
      date: "2026-12-01",
      orders: [],
      point_orders: [],
      sum: "0.00",
      count: 0,
      cash: "0.00",
      card: "0.00",
      transfer: "0.00",
    },
    "/v1/orgs/{org_id}/sales/points/{point_id}/for-a-point": {
      points: [
        { id: "m2", name: "Gedimino 12" },
        { id: "m3", name: "Pilies 4" },
      ],
      products: [
        {
          id: "p1",
          name: "Croissant",
          base_unit: "pcs",
          category_id: "c1",
          category_name: "Bakery",
          available: "4.0000",
        },
        {
          id: "p3",
          name: "Cheesecake",
          base_unit: "pcs",
          category_id: "c1",
          category_name: "Bakery",
          available: "1.0000",
        },
      ],
    },
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}": order,
  });
}

function ok(data: unknown = {}) {
  return { data, error: undefined, response: new Response() } as never;
}

const path = { org_id: "o1", point_id: "m1", order_id: "k4" };

test("its page: for whom, the request, asked and in the order, and the sum at internal prices", async () => {
  stub(open);
  renderAt(page, { sales: true });
  await screen.findByRole("heading", { name: /Order 4 for Gedimino 12/ });
  screen.getByText("Kitchen · by the request of Ona");
  const table = screen.getByRole("table");
  const row = within(table).getByText("Croissant").closest("tr") as HTMLElement;
  within(row).getByText("30 pcs");
  expect(
    within(table)
      .getAllByRole("columnheader")
      .map((h) => h.textContent)
      .filter((x) => x !== ""),
  ).toEqual(["Product", "Asked", "In the order"]);
  screen.getByText("It brings €65.00 at internal prices");
});

test("the day and the point are changed at the top; a product is added and another taken away", async () => {
  stub(open);
  const put = vi.spyOn(client, "PUT").mockResolvedValue(ok());
  renderAt(page, { sales: true });
  await screen.findByRole("heading", { name: /Order 4/ });
  const sent = {
    type: "shipment",
    lines: [
      { product_id: "p1", quantity: "30", unit: "pcs" },
      { product_id: "p2", quantity: "2", unit: "l" },
    ],
    needed_on: "2026-12-02",
    customer_point_id: "m2",
  };
  const day = screen.getByLabelText("Day");
  fireEvent.change(day, { target: { value: "2026-12-05" } });
  fireEvent.blur(day);
  await waitFor(() =>
    expect(put).toHaveBeenLastCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}",
      { params: { path }, body: { ...sent, needed_on: "2026-12-05" } },
    ),
  );
  await waitFor(() =>
    expect(screen.getByLabelText("Which point").hasAttribute("disabled")).toBe(
      false,
    ),
  );
  await chooseWithSearch(screen.getByLabelText("Which point"), "Pilies 4");
  await waitFor(() =>
    expect(put).toHaveBeenLastCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}",
      { params: { path }, body: { ...sent, customer_point_id: "m3" } },
    ),
  );

  fireEvent.click(
    screen.getAllByRole("button", {
      name: "Take Syrup off the order",
    })[0] as HTMLElement,
  );
  fireEvent.click(screen.getByRole("button", { name: "+ Add a product" }));
  await chooseWithSearch(
    screen.getByLabelText("+ Add a product"),
    "Cheesecake",
  );
  fireEvent.change(
    screen.getAllByLabelText("Cheesecake in the order")[0] as HTMLElement,
    { target: { value: "2" } },
  );
  // Complete waits until the change is saved.
  screen.getByText("Save the changes first");
  for (const b of screen.getAllByRole("button", {
    name: "Complete the order",
  })) {
    expect(b.hasAttribute("disabled")).toBe(true);
  }
  await waitFor(() =>
    expect(
      screen
        .getByRole("button", { name: "Save changes" })
        .hasAttribute("disabled"),
    ).toBe(false),
  );
  fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
  await waitFor(() =>
    expect(put).toHaveBeenLastCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}",
      {
        params: { path },
        body: {
          ...sent,
          lines: [
            { product_id: "p1", quantity: "30", unit: "pcs" },
            { product_id: "p3", quantity: "2", unit: "pcs" },
          ],
        },
      },
    ),
  );
});

test("what is missing is said in red beside the button, and Complete works all the same", async () => {
  stub({
    ...open,
    lines: [
      {
        product_id: "p9",
        name: "Box",
        base_unit: "pcs",
        planned: "10.0000",
        missing: "4.0000",
      },
    ],
  });
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  renderAt(page, { sales: true });
  // Beside the button of a desktop and over the pinned one of a phone.
  expect(await screen.findAllByText("Missing: Box")).toHaveLength(2);
  expect(screen.getAllByText("4 pcs missing, to buy").length).toBeGreaterThan(
    0,
  );
  const buttons = screen.getAllByRole("button", { name: "Complete the order" });
  for (const b of buttons) {
    expect(b.hasAttribute("disabled")).toBe(false);
  }
  fireEvent.click(buttons[0] as HTMLElement);
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/complete",
      { params: { path }, body: {} },
    ),
  );
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("Complete the order asks nothing more and goes back to In progress", async () => {
  stub(open);
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  const router = renderAt(page, { sales: true });
  await screen.findByRole("heading", { name: /Order 4/ });
  fireEvent.click(
    screen.getAllByRole("button", {
      name: "Complete the order",
    })[0] as HTMLElement,
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/complete",
      { params: { path }, body: {} },
    ),
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/sales"),
  );
});

test("Cancel the order is confirmed", async () => {
  stub(open);
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  renderAt(page, { sales: true });
  await screen.findByRole("heading", { name: /Order 4/ });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Cancel order" })[0] as HTMLElement,
  );
  expect(post).not.toHaveBeenCalled();
  fireEvent.click(
    within(await screen.findByRole("dialog")).getByRole("button", {
      name: "Cancel the order",
    }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/cancel",
      { params: { path } },
    ),
  );
});

test("the comment is changed on the page, and the change is sent with the order as it is saved", async () => {
  stub(open);
  const put = vi.spyOn(client, "PUT").mockResolvedValue(ok());
  renderAt(page, { sales: true });
  const comment = await screen.findByLabelText("Comment");
  fireEvent.change(comment, { target: { value: "Back door" } });
  fireEvent.blur(comment);
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}",
      {
        params: { path },
        body: expect.objectContaining({
          comment: "Back door",
          needed_on: "2026-12-02",
        }) as unknown,
      },
    ),
  );
});

test("a day that is refused goes back to the one the order has", async () => {
  stub(open);
  vi.spyOn(client, "PUT").mockResolvedValue({
    data: undefined,
    error: { code: "order_not_open" },
    response: new Response(null, { status: 409 }),
  } as never);
  renderAt(page, { sales: true });
  const day = (await screen.findByLabelText("Day")) as HTMLInputElement;
  fireEvent.change(day, { target: { value: "2026-12-05" } });
  fireEvent.blur(day);
  await waitFor(() => expect(day.value).toBe("2026-12-02"));
});

test("in Russian the page follows the glossary", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub(open);
  renderAt(page, { sales: true });
  await screen.findByRole("heading", { name: /Заказ 4 для Gedimino 12/ });
  screen.getByRole("link", { name: "В процессе" });
  expect(
    screen.getAllByRole("button", { name: "Завершить заказ" }).length,
  ).toBeGreaterThan(0);
});

test("without sales.edit it is only read, and without prices.view no sum is said", async () => {
  stub({ ...open, brings: undefined }, { ...kitchen, edit: false });
  renderAt(page, { sales: true });
  await screen.findByRole("heading", { name: /Order 4/ });
  expect(screen.queryByRole("textbox")).toBeNull();
  expect(screen.queryByText(/It brings/)).toBeNull();
  for (const name of [
    "Complete the order",
    "Cancel order",
    "+ Add a product",
  ]) {
    expect(screen.queryByRole("button", { name })).toBeNull();
  }
});

test("completed, it opens in Completed: sent and came, the shipment, the refund for the shortage and the sums", async () => {
  stub(ended);
  const router = renderAt(page, { sales: true });
  const drawer = await screen.findByRole("dialog", { name: "Order 4" });
  expect(router.state.location.pathname).toBe(
    "/orgs/o1/points/m1/sales/completed",
  );
  expect(router.state.location.search).toBe("?day=2026-12-01&point_order=k4");
  within(drawer).getByText(
    "For Gedimino 12 · 1 Dec 2026, 08:00 · taken by Tomas",
  );
  within(drawer).getByText("For 2 Dec 2026 · by the request of Ona");
  // Nobody pays between points (#1376).
  expect(within(drawer).queryByText(/Paid/)).toBeNull();
  const row = within(within(drawer).getByRole("table"))
    .getByText("Croissant")
    .closest("tr") as HTMLElement;
  within(row).getByText("30 pcs");
  within(row).getByText("25 pcs");
  within(drawer).getByText("Received");
  within(drawer).getByText("Partly refunded");
  within(drawer).getByText("Croissant, 5 pcs");
  within(drawer).getByText("2 Dec 2026 · 07:05 · Lost · Squashed");
  within(drawer).getByText("€10.53");
  within(drawer).getByText("€65.00");
  // What another point received is not refunded by hand.
  expect(within(drawer).queryByRole("button", { name: "Refund" })).toBeNull();
  expect(
    within(drawer).queryByRole("button", { name: "Ship again" }),
  ).toBeNull();
});

test("completed with a shipment that has not ended, it opens in Shipments (#1368)", async () => {
  stub({ ...ended, shipment_status: "on_the_way", refunded: undefined });
  const router = renderAt(page, { sales: true });
  await waitFor(() =>
    expect(router.state.location.pathname).toBe(
      "/orgs/o1/points/m1/sales/shipments",
    ),
  );
  expect(router.state.location.search).toBe("?point_order=k4");
  const drawer = await screen.findByRole("dialog", { name: "Order 4" });
  await within(drawer).findByText("On the way");
});

test("its shipment cancelled, it is shipped again or refunded", async () => {
  stub({
    ...ended,
    shipment_status: "cancelled",
    refunded: undefined,
    refunds: [],
    lines: [{ ...open.lines[0], total: "60.00" }],
  });
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/m1/sales/completed?point_order=k4", {
    sales: true,
  });
  const drawer = await screen.findByRole("dialog", { name: "Order 4" });
  fireEvent.click(
    await within(drawer).findByRole("button", { name: "Ship again" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/ship-again",
      { params: { path } },
    ),
  );
  fireEvent.click(within(drawer).getByRole("button", { name: "Refund" }));
  const refund = await screen.findByRole("dialog", {
    name: "Refund of order 4",
  });
  // Nobody paid it: no method is asked.
  expect(within(refund).queryByRole("radiogroup")).toBeNull();
  fireEvent.change(within(refund).getByLabelText("Give back — Croissant"), {
    target: { value: "5" },
  });
  fireEvent.click(
    within(refund).getByRole("button", { name: "Refund €10.00" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenLastCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/refund",
      {
        params: { path },
        body: { lines: [{ product_id: "p1", quantity: "5", unit: "pcs" }] },
      },
    ),
  );
});

test("a line of a deleted card is refunded without the choice of Back in stock", async () => {
  stub({
    ...ended,
    shipment_status: "cancelled",
    refunded: undefined,
    refunds: [],
    lines: [{ ...open.lines[0], total: "60.00", card_deleted: true }],
  });
  renderAt("/orgs/o1/points/m1/sales/completed?point_order=k4", {
    sales: true,
  });
  const drawer = await screen.findByRole("dialog", { name: "Order 4" });
  fireEvent.click(
    await within(drawer).findByRole("button", { name: "Refund" }),
  );
  const refund = await screen.findByRole("dialog", {
    name: "Refund of order 4",
  });
  within(refund).getByLabelText("Give back — Croissant");
  expect(within(refund).queryByLabelText(/^The goods/)).toBeNull();
});
