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
import { token } from "../lib/session";
import { keepsPlace, pinnedOnPhone, scrollsInBlock } from "../test/block";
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

const croissant = (quantity: string, extra: object = {}) => ({
  product_id: "p1",
  name: "Croissant",
  base_unit: "pcs",
  quantity,
  ...extra,
});

const request = (extra: object) => ({
  id: "q1",
  direction: "to",
  point: { id: "m1", name: "Kitchen" },
  customer: "point",
  customer_point: { id: "g1", name: "Gedimino" },
  needed_on: "2026-12-02",
  lines: [croissant("30.0000")],
  status: "new",
  created_at: "2026-12-01T08:00:00Z",
  ...extra,
});

const open = {
  requests: [
    request({ id: "q1" }),
    request({
      id: "q2",
      status: "accepted",
      order: { id: "o3", number: 3, status: "cancelled" },
      customer_point: { id: "p4", name: "Pilies" },
    }),
    request({
      id: "q3",
      direction: "from",
      point: { id: "s1", name: "Soho" },
      customer_point: { id: "m1", name: "Kitchen" },
    }),
    request({
      id: "q4",
      status: "accepted",
      order: { id: "o4", number: 4, status: "completed" },
      shipment: { id: "s9", status: "on_the_way" },
      customer_point: { id: "v1", name: "Vokieciu" },
    }),
    request({
      id: "q5",
      customer: "guest",
      customer_point: undefined,
      guest_name: "Ruta",
    }),
  ],
};

const closed = {
  requests: [
    ...open.requests,
    request({
      id: "q6",
      status: "accepted",
      order: { id: "o6", number: 6, status: "completed" },
      shipment: { id: "s6", status: "received" },
      lines: [croissant("30.0000", { came: "25.0000" })],
    }),
    request({ id: "q7", status: "declined", decline_reason: "No flour" }),
  ],
};

const plan = {
  date: "2026-12-02",
  products: [
    {
      product_id: "p1",
      name: "Croissant",
      base_unit: "pcs",
      quantity: "55.0000",
      orders: [
        {
          order_id: "o1",
          number: 1,
          type: "shipment",
          customer: "point",
          customer_point: { id: "g1", name: "Gedimino" },
          quantity: "30.0000",
        },
        {
          order_id: "o2",
          number: 2,
          type: "shipment",
          customer: "guest",
          guest_name: "Mantas",
          quantity: "24.0000",
        },
        {
          order_id: "o3",
          number: 3,
          type: "takeaway",
          customer: "guest",
          quantity: "1.0000",
        },
      ],
    },
  ],
};

function stub(rights = ["point.stock.edit"], point: object = kitchen) {
  vi.mocked(token).mockResolvedValue("t1");
  const answers: Record<string, unknown> = {
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [{ point_id: "m1", rights }],
    },
    "/v1/orgs/{org_id}/stock/points": [point],
    "/v1/orgs/{org_id}/stock/points/{point_id}/to-make": plan,
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": {
      products: [
        {
          product_id: "p1",
          name: "Croissant",
          category_name: "Bakery",
          base_unit: "pcs",
          hidden: false,
          on_hand: "4.0000",
          reserved: "0.0000",
          available: "4.0000",
        },
        {
          product_id: "p2",
          name: "Cheesecake",
          category_name: "Bakery",
          base_unit: "pcs",
          hidden: false,
          on_hand: "1.0000",
          reserved: "0.0000",
          available: "1.0000",
        },
      ],
    },
    "/v1/orgs/{org_id}/stock/points/{point_id}/guest-products": {
      products: [
        { id: "p2", name: "Cheesecake", base_unit: "pcs", price: "28.00" },
      ],
    },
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
        { id: "s1", name: "Soho", shipment: true },
        { id: "z1", name: "Zarasai", shipment: false },
      ],
    },
  };
  const get = stubGet(answers);
  get.mockImplementation((async (
    path: string,
    init: { params?: { query?: { closed?: boolean } } },
  ) => {
    if (path === "/v1/orgs/{org_id}/stock/points/{point_id}/requests") {
      return {
        data: init.params?.query?.closed === true ? closed : open,
        error: undefined,
        response: new Response(),
      };
    }
    if (path in answers) {
      return {
        data: answers[path],
        error: undefined,
        response: new Response(),
      };
    }
    return {
      data: undefined,
      error: { code: "not_found" },
      response: new Response(null, { status: 404 }),
    };
  }) as never);
  return get;
}

/** The table of the requests: the one with a From column. */
function requestsTable(): HTMLElement {
  return screen
    .getAllByRole("table")
    .find((t) => within(t).queryByText("From") !== null) as HTMLElement;
}

function ok(data: unknown = {}) {
  return { data, error: undefined, response: new Response() } as never;
}

test("Requests is a tab only with the shipments feature", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/stock", { stock: true, ordersToStock: true });
  await screen.findByRole("link", { name: "Orders" });
  expect(screen.queryByRole("link", { name: "Requests" })).toBeNull();
  cleanup();

  stub();
  renderAt("/orgs/o1/points/m1/stock", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findByRole("link", { name: "Requests" });
});

test("Ordered: each product, how much and for whom; it opens the orders and does not say what to make", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });

  await screen.findAllByRole("link", { name: "Order 1, Gedimino: 30" });
  screen.getByRole("heading", { name: "Ordered" });
  const [ordered] = screen.getAllByRole("table") as [HTMLElement];
  expect(
    within(ordered)
      .getAllByRole("columnheader")
      .map((h) => h.textContent),
  ).toEqual(["Product", "How many", "For whom"]);
  const row = within(ordered).getByText("Croissant").closest("tr");
  within(row as HTMLElement).getByText("55 pcs");
  // Each order it comes from opens; a guest without a name is named by the type of the order.
  expect(
    within(row as HTMLElement)
      .getByRole("link", { name: "Order 1, Gedimino: 30" })
      .getAttribute("href"),
  ).toBe("/orgs/o1/points/m1/orders/o1");
  within(row as HTMLElement).getByText("Order 2, Mantas: 24");
  within(row as HTMLElement).getByText("Order 3, Takeaway: 1");

  // The day is one of seven, in a short list without search.
  const day = screen.getByRole("combobox", { name: "Day" });
  const [today] = choices(day);
  expect(choices(day)).toHaveLength(7);
  await choose(day, today as string);

  // On a phone the orders stand under the product: both are in the page.
  expect(
    screen.getAllByRole("link", { name: "Order 1, Gedimino: 30" }),
  ).toHaveLength(2);
});

test.each([
  {
    rights: ["point.stock.edit", "point.sales.view"],
    href: "/orgs/o1/points/m1/sales?order=o2",
  },
  { rights: ["point.stock.edit"], href: undefined },
])(
  "Ordered: with sales a guest's order opens in Sales for whoever sees it: $rights",
  async ({ rights, href }) => {
    stub(rights);
    renderAt("/orgs/o1/points/m1/requests", {
      stock: true,
      ordersToStock: true,
      shipments: true,
      sales: true,
    });
    const [named] = await screen.findAllByText(/Order 2, Mantas: 24$/);
    expect(named?.closest("a")?.getAttribute("href") ?? undefined).toBe(href);
  },
);

test("Ordered is shown at a point that ships without working to stock (#931)", async () => {
  stub(["point.stock.edit"], { ...kitchen, to_stock: false });
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findAllByRole("link", { name: "Order 1, Gedimino: 30" });
  screen.getByRole("heading", { name: "Ordered" });
});

test("the requests: from whom, day, what, status and the next step", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });

  await screen.findAllByText("Gedimino");
  const list = requestsTable();
  const row = (name: string) =>
    within(list).getByText(name).closest("tr") as HTMLElement;
  within(row("Gedimino")).getByText("New");
  within(row("Gedimino")).getByRole("button", { name: "Accept" });
  // No shipment is made by hand (#911): an accepted request whose order was cancelled is declined (#924).
  within(row("Pilies")).getByRole("button", { name: "Decline" });
  within(row("Pilies")).getByRole("button", { name: "Open an order" });
  expect(
    within(row("Pilies")).queryByRole("button", { name: "Make a shipment" }),
  ).toBeNull();
  within(row("Soho")).getByText("Asked by this point");
  within(row("Soho")).getByRole("button", { name: "Change" });
  within(row("Vokieciu")).getByText("On the way");
  expect(within(row("Vokieciu")).queryByRole("button")).toBeNull();
  // A guest's request asks nothing about payment (#924).
  within(row("Ruta")).getByRole("button", { name: "Accept" });

  fireEvent.click(
    within(row("Gedimino")).getByRole("button", { name: "Accept" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/accept",
      { params: { path: { org_id: "o1", point_id: "m1", request_id: "q1" } } },
    ),
  );

  // Decline asks for an optional reason.
  fireEvent.click(
    within(row("Pilies")).getByRole("button", { name: "Decline" }),
  );
  const dialog = await screen.findByRole("dialog");
  fireEvent.change(within(dialog).getByLabelText("Reason"), {
    target: { value: "No flour" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Decline" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/decline",
      {
        params: { path: { org_id: "o1", point_id: "m1", request_id: "q2" } },
        body: { reason: "No flour" },
      },
    ),
  );
});

test("done and declined: what came and the reason, with no step", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findAllByText("Gedimino");
  fireEvent.click(screen.getByRole("radio", { name: "Done and declined" }));
  await screen.findAllByText("Croissant 30 pcs, 25 pcs came");
  expect(screen.getAllByText("Declined: No flour").length).toBeGreaterThan(0);
  expect(screen.queryByRole("button", { name: "Accept" })).toBeNull();
});

test("a new request: the asked point, the day, products with what is left here, a comment", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "New request" })
    )[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  const asked = within(dialog).getByLabelText("Ask");
  await offered(asked, "Soho");
  expect(choices(asked)).not.toContain("Kitchen");
  // Only a point that ships is asked (#972).
  expect(choices(asked)).not.toContain("Zarasai");
  await chooseWithSearch(within(dialog).getByLabelText("Ask"), "Soho");
  fireEvent.change(within(dialog).getByLabelText("For"), {
    target: { value: "2026-12-30" },
  });
  await chooseWithSearch(
    within(dialog).getByLabelText("Product 1"),
    "Croissant",
  );
  await within(dialog).findByText("4 pcs left here");
  fireEvent.change(within(dialog).getByLabelText("Quantity 1, pcs"), {
    target: { value: "30" },
  });
  fireEvent.change(within(dialog).getByLabelText("Comment"), {
    target: { value: "By 7:30" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Ask" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/requests",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: {
          point_id: "s1",
          needed_on: "2026-12-30",
          comment: "By 7:30",
          lines: [{ product_id: "p1", quantity: "30", unit: "pcs" }],
        },
      },
    ),
  );
});

test("without stock.edit there is no step and no New request", async () => {
  stub(["point.stock.view"]);
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findAllByText("Gedimino");
  expect(screen.queryByRole("button", { name: "Accept" })).toBeNull();
  expect(screen.queryByRole("button", { name: "New request" })).toBeNull();
  // Ordered is shown to a reader with stock.view alone.
  await screen.findAllByRole("link", { name: "Order 1, Gedimino: 30" });
});

test("one's own new request is cancelled, confirmed", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findAllByText("Soho");
  const list = requestsTable();
  const soho = within(list).getByText("Soho").closest("tr") as HTMLElement;
  fireEvent.click(within(soho).getByRole("button", { name: "Cancel" }));
  const dialog = await screen.findByRole("dialog");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Cancel the request" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/cancel",
      { params: { path: { org_id: "o1", point_id: "m1", request_id: "q3" } } },
    ),
  );
});

test("an accepted request: being made with Open the order, and a new order once its order was cancelled (#931)", async () => {
  const get = stub();
  get.mockImplementation((async (path: string) => {
    if (path === "/v1/orgs/{org_id}/stock/points/{point_id}/requests") {
      return {
        data: {
          requests: [
            request({
              id: "q8",
              status: "accepted",
              order: { id: "o8", number: 8, status: "open" },
              customer_point: { id: "z1", name: "Zirmunai" },
            }),
            request({
              id: "q2",
              status: "accepted",
              order: { id: "o3", number: 3, status: "cancelled" },
              customer_point: { id: "p4", name: "Pilies" },
            }),
          ],
        },
        error: undefined,
        response: new Response(),
      };
    }
    if (path === "/v1/orgs/{org_id}/stock/points/{point_id}/to-make") {
      return {
        data: undefined,
        error: { code: "to_make_point" },
        response: new Response(null, { status: 409 }),
      };
    }
    if (path === "/v1/orgs/{org_id}/stock/points") {
      return { data: [kitchen], error: undefined, response: new Response() };
    }
    if (path === "/v1/orgs/{org_id}/me/access") {
      return {
        data: {
          employee_id: "e1",
          rights: [],
          points: [{ point_id: "m1", rights: ["point.stock.edit"] }],
        },
        error: undefined,
        response: new Response(),
      };
    }
    if (path === "/v1/me/organisations") {
      return {
        data: { platform: false, organisations: [coffee] },
        error: undefined,
        response: new Response(),
      };
    }
    return {
      data: undefined,
      error: { code: "not_found" },
      response: new Response(null, { status: 404 }),
    };
  }) as never);
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findAllByText("Zirmunai");
  const list = requestsTable();
  const row = (name: string) =>
    within(list).getByText(name).closest("tr") as HTMLElement;
  within(row("Zirmunai")).getByText("Being made");
  expect(
    within(row("Zirmunai"))
      .getByRole("link", { name: "Open the order" })
      .getAttribute("href"),
  ).toBe("/orgs/o1/points/m1/orders/o8");
  expect(within(row("Zirmunai")).queryByRole("button")).toBeNull();
  // A point that neither ships nor works to stock has no Ordered.
  await waitFor(() => expect(screen.queryByText("Ordered")).toBeNull());

  fireEvent.click(
    within(row("Pilies")).getByRole("button", { name: "Open an order" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/order",
      { params: { path: { org_id: "o1", point_id: "m1", request_id: "q2" } } },
    ),
  );
});

test("a guest's request: name, telephone, address, products at external prices, the delivery price, nothing paid (#814)", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "New request" })
    )[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  fireEvent.click(within(dialog).getByRole("radio", { name: "A guest" }));
  // A guest asks this point first, as it ships, and never a point that does not (#972).
  const asked = within(dialog).getByLabelText("Ask");
  await offered(asked, "Kitchen");
  expect(choices(asked)).not.toContain("Zarasai");
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Egle" },
  });
  fireEvent.change(within(dialog).getByLabelText("Telephone"), {
    target: { value: "+370 600 00001" },
  });
  fireEvent.change(within(dialog).getByLabelText("Address"), {
    target: { value: "Subaciaus 9" },
  });
  // The point itself is asked first.
  expect(shown(within(dialog).getByLabelText("Ask"))).toBe("Kitchen");
  fireEvent.change(within(dialog).getByLabelText("For"), {
    target: { value: "2026-12-30" },
  });
  await chooseWithSearch(
    within(dialog).getByLabelText("Product 1"),
    "Cheesecake",
  );
  fireEvent.change(within(dialog).getByLabelText("Quantity 1, pcs"), {
    target: { value: "1" },
  });
  fireEvent.change(within(dialog).getByLabelText("Delivery"), {
    target: { value: "5" },
  });
  within(dialog).getByText("× 28.00");
  // What is available at the asked point.
  expect(within(dialog).getAllByText("1 pc available").length).toBeGreaterThan(
    0,
  );
  within(dialog).getByText("33.00");
  within(dialog).getByText("Nothing is paid now");
  expect(within(dialog).queryByText(/cash|card|transfer/i)).toBeNull();
  fireEvent.click(within(dialog).getByRole("button", { name: "Create" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/guest-requests",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: {
          needed_on: "2026-12-30",
          guest_name: "Egle",
          guest_phone: "+370 600 00001",
          guest_address: "Subaciaus 9",
          delivery_price: "5",
          lines: [{ product_id: "p2", quantity: "1", unit: "pcs" }],
        },
      },
    ),
  );
});

test("a guest's new request is changed with the same form (#814)", async () => {
  stub();
  const put = vi.spyOn(client, "PUT").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findAllByText("Ruta");
  const list = requestsTable();
  const ruta = within(list).getByText("Ruta").closest("tr") as HTMLElement;
  fireEvent.click(within(ruta).getByRole("button", { name: "Change" }));
  const dialog = await screen.findByRole("dialog");
  expect(
    (within(dialog).getByLabelText("Name") as HTMLInputElement).value,
  ).toBe("Ruta");
  fireEvent.change(within(dialog).getByLabelText("Telephone"), {
    target: { value: "+370 1" },
  });
  fireEvent.change(within(dialog).getByLabelText("Address"), {
    target: { value: "Pilies 1" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/guest-requests/{request_id}",
      {
        params: { path: { org_id: "o1", point_id: "m1", request_id: "q5" } },
        body: {
          needed_on: "2026-12-02",
          guest_name: "Ruta",
          guest_phone: "+370 1",
          guest_address: "Pilies 1",
          delivery_price: "0",
          lines: [{ product_id: "p1", quantity: "30", unit: "pcs" }],
        },
      },
    ),
  );
});

test("Ordered is not asked for at a point that neither works to stock nor ships (#972)", async () => {
  const get = stub(["point.stock.edit"], { ...kitchen, to_stock: false });
  const base = get.getMockImplementation() as (
    path: string,
    init: unknown,
  ) => Promise<unknown>;
  get.mockImplementation((async (path: string, init: unknown) => {
    if (path === "/v1/orgs/{org_id}/stock/directory") {
      return {
        data: {
          cards: [],
          categories: [],
          points: [{ id: "m1", name: "Kitchen", shipment: false }],
        },
        error: undefined,
        response: new Response(),
      };
    }
    return base(path, init);
  }) as never);
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await screen.findAllByText("Gedimino");
  expect(screen.queryByRole("heading", { name: "Ordered" })).toBeNull();
  expect(get).not.toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/stock/points/{point_id}/to-make",
    expect.anything(),
  );
});

// The Restocking part of a point's Requests (#1034). See docs/web/stock.md#requests.
const restockLine = (over: object) => ({
  id: "l1",
  restock_id: "r1",
  product_id: "p1",
  product_name: "Croissant",
  base_unit: "pcs",
  quantity: "26.0000",
  status: "waiting",
  asked_by_name: "Rasa",
  asked_at: "2026-12-01T09:00:00Z",
  came: "0.0000",
  ...over,
});
const openLines = [
  restockLine({
    id: "l1",
    product_name: "Paper cup",
    product_id: "c9",
    quantity: "880.0000",
    status: "ordered",
    decided_quantity: "880.0000",
  }),
  restockLine({
    id: "l2",
    status: "requested",
    decided_quantity: "26.0000",
    request: {
      id: "q9",
      point_name: "Kitchen Žirmūnai",
      status: "accepted",
      order_status: "open",
    },
  }),
  restockLine({
    id: "l3",
    product_name: "Milk",
    product_id: "m9",
    base_unit: "ml",
    quantity: "32000.0000",
    asked_by_name: "Tomas",
  }),
];
const closedLines = [
  restockLine({
    id: "l4",
    product_name: "Vanilla syrup",
    status: "declined",
    reason: "Out of season",
  }),
];

function withRestocking(get: ReturnType<typeof stub>) {
  const before = get.getMockImplementation() as (
    path: string,
    init: { params?: { query?: { closed?: boolean } } },
  ) => Promise<unknown>;
  get.mockImplementation((async (
    path: string,
    init: { params?: { query?: { closed?: boolean } } },
  ) => {
    if (path === "/v1/orgs/{org_id}/stock/points/{point_id}/restock-lines") {
      return {
        data: init.params?.query?.closed === true ? closedLines : openLines,
        error: undefined,
        response: new Response(),
      };
    }
    return before(path, init);
  }) as never);
}

test("Restocking stands at the top: the lines with who and when, the status and the step", async () => {
  withRestocking(stub());
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok({}));
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    shipments: true,
    restocking: true,
  });
  await screen.findByRole("heading", { name: "Restocking" });
  const table = screen
    .getAllByRole("table")
    .find((t) => within(t).queryByText("When and who") !== null) as HTMLElement;
  const row = (name: string) =>
    within(table).getByText(name).closest("tr") as HTMLElement;
  // Restocking, Ordered and the requests each scroll in a block of their own.
  await screen.findAllByRole("link", { name: "Order 1, Gedimino: 30" });
  expect(screen.getAllByRole("table")).toHaveLength(3);
  for (const list of screen.getAllByRole("table")) {
    await scrollsInBlock(list);
  }
  // On a phone the filters stay at the top.
  pinnedOnPhone(screen.getByRole("radio", { name: "Done and declined" }));
  pinnedOnPhone(screen.getByRole("combobox", { name: "Day" }));
  within(row("Paper cup")).getByText("880 pcs");
  within(row("Paper cup")).getByText("Ordered");
  within(row("Paper cup")).getByRole("button", { name: "Receive" });
  within(row("Croissant")).getByText("Kitchen Žirmūnai: Being made");
  within(row("Milk")).getByText("32 l");
  within(row("Milk")).getByText("1 Dec, Tomas");
  within(row("Milk")).getByText("Waiting");
  screen.getByText("26 pcs · from Kitchen Žirmūnai");
  // Withdraw at a waiting line.
  fireEvent.click(
    within(row("Milk")).getByRole("button", { name: "Withdraw" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/restock-lines/{line_id}/withdraw",
      { params: { path: { org_id: "o1", point_id: "m1", line_id: "l3" } } },
    ),
  );
  // Received, declined and withdrawn lines stand behind the switch of the requests below.
  expect(screen.queryByText("Vanilla syrup")).toBeNull();
  fireEvent.click(screen.getByRole("radio", { name: "Done and declined" }));
  await screen.findAllByText("Vanilla syrup");
  screen.getAllByText("Declined: Out of season");
});

test("without stock.edit there is no step; without the feature no Restocking", async () => {
  withRestocking(stub(["point.stock.view"]));
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    shipments: true,
    restocking: true,
  });
  await screen.findByRole("heading", { name: "Restocking" });
  expect(screen.queryByRole("button", { name: "Withdraw" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Receive" })).toBeNull();
  cleanup();

  withRestocking(stub());
  renderAt("/orgs/o1/points/m1/requests", { stock: true, shipments: true });
  await screen.findAllByRole("table");
  expect(screen.queryByRole("heading", { name: "Restocking" })).toBeNull();
});

test("Restocking is absent while there is nothing", async () => {
  const get = stub();
  const before = get.getMockImplementation() as (
    path: string,
    init: unknown,
  ) => Promise<unknown>;
  get.mockImplementation((async (path: string, init: unknown) =>
    path === "/v1/orgs/{org_id}/stock/points/{point_id}/restock-lines"
      ? { data: [], error: undefined, response: new Response() }
      : before(path, init)) as never);
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    shipments: true,
    restocking: true,
  });
  await screen.findAllByRole("table");
  expect(screen.queryByRole("heading", { name: "Restocking" })).toBeNull();
  cleanup();
});

// Receive what was ordered (#1035). See docs/web/stock.md#requests.
test("Receive opens the supply with the product and the quantity filled in; less asks about the rest", async () => {
  const get = stub();
  const before = get.getMockImplementation() as (
    path: string,
    init: unknown,
  ) => Promise<unknown>;
  const ordered = restockLine({
    id: "l7",
    product_id: "p1",
    product_name: "Croissant",
    quantity: "30.0000",
    status: "ordered",
    decided_quantity: "30.0000",
    decided_at: "2026-12-01T09:00:00Z",
  });
  get.mockImplementation((async (path: string, init: unknown) =>
    path === "/v1/orgs/{org_id}/stock/points/{point_id}/restock-lines"
      ? { data: [ordered], error: undefined, response: new Response() }
      : before(path, init)) as never);
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok({}));
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    shipments: true,
    restocking: true,
  });
  await screen.findByRole("heading", { name: "Restocking" });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Receive" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog", { name: "Receive" });
  const quantity = await within(dialog).findByLabelText("Quantity");
  await waitFor(() => expect((quantity as HTMLInputElement).value).toBe("30"));
  within(dialog).getByText("Ordered 30 pcs on 1 Dec. Now 4 pcs at Kitchen");
  expect(within(dialog).queryByText(/The other/)).toBeNull();
  // Less came: it asks whether the rest is still coming.
  fireEvent.change(quantity, { target: { value: "20" } });
  within(dialog).getByText("The other 10 pcs");
  fireEvent.click(within(dialog).getByRole("radio", { name: "Will not come" }));
  fireEvent.change(within(dialog).getByLabelText("Price"), {
    target: { value: "35" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Receive" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/supplies",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: {
          product_id: "p1",
          quantity: "20",
          unit: "pcs",
          total: "35",
          restock_line_id: "l7",
          rest_coming: false,
        },
      },
    ),
  );
});

test("Receive takes the VAT rate while the organisation pays it", async () => {
  const get = stub();
  const before = get.getMockImplementation() as (
    path: string,
    init: unknown,
  ) => Promise<unknown>;
  const answers: Record<string, unknown> = {
    "/v1/orgs/{org_id}/stock/points/{point_id}/restock-lines": [
      restockLine({
        id: "l7",
        product_id: "p1",
        product_name: "Croissant",
        quantity: "30.0000",
        status: "ordered",
        decided_quantity: "30.0000",
        decided_at: "2026-12-01T09:00:00Z",
      }),
    ],
    "/v1/orgs/{org_id}/vat": [
      { id: "v1", month: "2026-01", pays: true, rate: "21.00" },
    ],
  };
  get.mockImplementation((async (path: string, init: unknown) =>
    path in answers
      ? { data: answers[path], error: undefined, response: new Response() }
      : before(path, init)) as never);
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok({}));
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    shipments: true,
    restocking: true,
    vat: true,
  });
  await screen.findByRole("heading", { name: "Restocking" });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Receive" })[0] as HTMLElement,
  );
  const dialog = within(await screen.findByRole("dialog", { name: "Receive" }));
  await dialog.findByLabelText("VAT");
  await waitFor(() =>
    expect((dialog.getByLabelText("Quantity") as HTMLInputElement).value).toBe(
      "30",
    ),
  );
  fireEvent.change(dialog.getByLabelText("Price"), { target: { value: "35" } });
  fireEvent.click(dialog.getByRole("button", { name: "Receive" }));
  await waitFor(() => expect(post).toHaveBeenCalled());
  expect(post.mock.calls[0]?.[1]).toMatchObject({
    body: { total: "35", vat_rate: "21.00", restock_line_id: "l7" },
  });
});

test("a second Receive fills in what is left; more asks nothing; the lines are read again", async () => {
  const get = stub();
  const before = get.getMockImplementation() as (
    path: string,
    init: unknown,
  ) => Promise<unknown>;
  const ordered = restockLine({
    id: "l8",
    product_id: "p1",
    product_name: "Croissant",
    quantity: "30.0000",
    status: "ordered",
    decided_quantity: "30.0000",
    decided_at: "2026-12-01T09:00:00Z",
    came: "10.0000",
  });
  let reads = 0;
  get.mockImplementation((async (path: string, init: unknown) => {
    if (path === "/v1/orgs/{org_id}/stock/points/{point_id}/restock-lines") {
      reads++;
      return { data: [ordered], error: undefined, response: new Response() };
    }
    return before(path, init);
  }) as never);
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok({}));
  renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    shipments: true,
    restocking: true,
  });
  await screen.findByRole("heading", { name: "Restocking" });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Receive" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog", { name: "Receive" });
  const quantity = await within(dialog).findByLabelText("Quantity");
  // 10 of 30 came: the other 20 are filled in, and the order is said whole.
  await waitFor(() => expect((quantity as HTMLInputElement).value).toBe("20"));
  within(dialog).getByText("Ordered 30 pcs on 1 Dec. Now 4 pcs at Kitchen");
  // More came: nothing is asked.
  fireEvent.change(quantity, { target: { value: "25" } });
  expect(within(dialog).queryByText(/The other/)).toBeNull();
  // Less came, and the rest is still coming by default.
  fireEvent.change(quantity, { target: { value: "15" } });
  within(dialog).getByText("The other 5 pcs");
  fireEvent.change(within(dialog).getByLabelText("Price"), {
    target: { value: "20" },
  });
  const before_ = reads;
  fireEvent.click(within(dialog).getByRole("button", { name: "Receive" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/supplies",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: {
          product_id: "p1",
          quantity: "15",
          unit: "pcs",
          total: "20",
          restock_line_id: "l8",
          rest_coming: true,
        },
      },
    ),
  );
  // The Restocking part reads its lines again, to show the line as it now is.
  await waitFor(() => expect(reads).toBeGreaterThan(before_));
});

test("coming back from an order brings the same place in Ordered and in the requests", async () => {
  stub();
  const router = renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  const link = { name: "Order 1, Gedimino: 30" };
  const ordered = async () =>
    (await screen.findAllByRole("link", link))[0]?.closest(
      "table",
    ) as HTMLElement;
  const leave = async () => {
    await act(() => router.navigate("/orgs/o1/points/m1/orders/o1"));
    await waitFor(() =>
      expect(screen.queryAllByRole("link", link)).toEqual([]),
    );
  };
  await keepsPlace(router, ordered, leave);
  await keepsPlace(
    router,
    async () => {
      await waitFor(() => expect(requestsTable()).toBeDefined());
      return requestsTable();
    },
    leave,
  );
});
