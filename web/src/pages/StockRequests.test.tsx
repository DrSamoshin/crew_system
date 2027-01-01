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

const croissant = (quantity: string, extra: object = {}) => ({
  product_id: "p1",
  name: "Croissant",
  base_unit: "pcs",
  quantity,
  ...extra,
});

// What the Kitchen asks others for (#1369).
const request = (extra: object) => ({
  id: "q1",
  point: { id: "g1", name: "Gedimino" },
  customer_point: { id: "m1", name: "Kitchen" },
  asked_by_name: "Ona",
  from_restock: false,
  needed_on: "2026-12-02",
  lines: [croissant("30.0000")],
  status: "new",
  created_at: "2026-12-01T08:00:00Z",
  updated_at: "2026-12-01T08:00:00Z",
  ...extra,
});
const inOrder = (quantity: string, extra: object = {}) => ({
  lines: [croissant(quantity, extra)],
});

const open = {
  requests: [
    request({ id: "q1" }),
    request({
      id: "q2",
      status: "accepted",
      order: { id: "o3", number: 3, status: "open", ...inOrder("25.0000") },
      point: { id: "p4", name: "Pilies" },
    }),
    request({
      id: "q3",
      from_restock: true,
      point: { id: "s1", name: "Soho" },
    }),
    request({
      id: "q4",
      status: "accepted",
      order: {
        id: "o4",
        number: 4,
        status: "completed",
        ...inOrder("30.0000"),
      },
      shipment: { id: "s9", status: "on_the_way" },
      point: { id: "v1", name: "Vokieciu" },
    }),
    request({
      id: "q5",
      status: "accepted",
      order: { id: "o5", number: 5, status: "cancelled" },
      point: { id: "u1", name: "Uzupio" },
    }),
  ],
};

const closed = {
  requests: [
    ...open.requests,
    request({
      id: "q6",
      status: "accepted",
      order: {
        id: "o6",
        number: 6,
        status: "completed",
        ...inOrder("25.0000", { came: "25.0000" }),
      },
      shipment: { id: "s6", status: "received" },
      lines: [croissant("30.0000", { came: "25.0000" })],
    }),
    request({ id: "q7", status: "declined", decline_reason: "No flour" }),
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

/** The table of the requests: the one with a To column. */
function requestsTable(): HTMLElement {
  return screen
    .getAllByRole("table")
    .find((t) => within(t).queryByText("To") !== null) as HTMLElement;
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

const flags = { stock: true, ordersToStock: true, shipments: true };
const rowOf = (name: string) =>
  within(requestsTable()).getByText(name).closest("tr") as HTMLElement;

test("the list: of whom, day, what and how far it has got, with no step in a row", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/requests", flags);
  await screen.findAllByText("Gedimino");
  within(rowOf("Gedimino")).getByText("New");
  within(rowOf("Gedimino")).getByText("Point");
  within(rowOf("Gedimino")).getByText("Wed 2 Dec");
  within(rowOf("Gedimino")).getByText("Croissant 30 pcs");
  // What is in the order, where it differs from what was asked.
  within(rowOf("Pilies")).getByText("Being made");
  within(rowOf("Pilies")).getByText("Croissant 30 pcs, 25 pcs in the order");
  within(rowOf("Soho")).getByText("From Purchasing");
  within(rowOf("Vokieciu")).getByText("On the way");
  within(rowOf("Vokieciu")).getByText("Croissant 30 pcs");
  // Its order was cancelled: it is still accepted.
  within(rowOf("Uzupio")).getByText("Accepted");
  expect(within(requestsTable()).queryByRole("button")).toBeNull();
  expect(within(requestsTable()).queryByRole("link")).toBeNull();
});

test("done and declined: what came and the reason, only read", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/requests", flags);
  await screen.findAllByText("Gedimino");
  fireEvent.click(screen.getByRole("radio", { name: "Done and declined" }));
  await screen.findAllByText("Croissant 30 pcs, 25 pcs came", {
    exact: false,
  });
  expect(screen.getAllByText("Declined: No flour").length).toBeGreaterThan(0);
  fireEvent.click(
    within(requestsTable())
      .getByText("Declined: No flour")
      .closest("tr") as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog", {
    name: "Request to Gedimino",
  });
  within(dialog).getByText("Declined: No flour");
  expect(within(dialog).queryByRole("textbox")).toBeNull();
  expect(
    within(dialog).queryByRole("button", { name: "Cancel the request" }),
  ).toBeNull();
});

test("a press on an accepted one opens what was asked and what is in the order, only read", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/requests", flags);
  await screen.findAllByText("Pilies");
  fireEvent.click(rowOf("Pilies"));
  const dialog = await screen.findByRole("dialog", {
    name: "Request to Pilies",
  });
  within(dialog).getByText("In the order");
  within(dialog).getByText("30 pcs");
  within(dialog).getByText("25 pcs");
  expect(within(dialog).queryByRole("button", { name: "Save" })).toBeNull();
});

test("a press on a new one opens the form it was written in, and it is changed there", async () => {
  stub();
  const put = vi.spyOn(client, "PUT").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/m1/requests", flags);
  await screen.findAllByText("Gedimino");
  fireEvent.click(rowOf("Gedimino"));
  const dialog = await screen.findByRole("dialog", {
    name: "Change the request",
  });
  fireEvent.change(within(dialog).getByLabelText("Quantity 1, pcs"), {
    target: { value: "20" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}",
      {
        params: { path: { org_id: "o1", point_id: "m1", request_id: "q1" } },
        body: {
          needed_on: "2026-12-02",
          lines: [{ product_id: "p1", quantity: "20", unit: "pcs" }],
        },
      },
    ),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test.each([
  ["Gedimino", "Change the request", "q1"],
  // Made from restocking it is not changed, only cancelled.
  ["Soho", "Request to Soho", "q3"],
])(
  "Cancel the request stands inside the new one to %s, confirmed",
  async (name, title, id) => {
    stub();
    const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
    renderAt("/orgs/o1/points/m1/requests", flags);
    await screen.findAllByText(name);
    fireEvent.click(rowOf(name));
    const dialog = await screen.findByRole("dialog", { name: title });
    fireEvent.click(
      within(dialog).getByRole("button", { name: "Cancel the request" }),
    );
    const confirm = await screen.findByRole("dialog", {
      name: "Cancel the request?",
    });
    expect(post).not.toHaveBeenCalled();
    fireEvent.click(
      within(confirm).getByRole("button", { name: "Cancel the request" }),
    );
    await waitFor(() =>
      expect(post).toHaveBeenCalledWith(
        "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/cancel",
        { params: { path: { org_id: "o1", point_id: "m1", request_id: id } } },
      ),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  },
);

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
  // Nobody writes a request for a guest (#1369).
  expect(within(dialog).queryByRole("radio")).toBeNull();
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
  expect(screen.queryByRole("button", { name: "New request" })).toBeNull();
  // A new one is only read.
  fireEvent.click(rowOf("Gedimino"));
  const dialog = await screen.findByRole("dialog", {
    name: "Request to Gedimino",
  });
  expect(
    within(dialog).queryByRole("button", { name: "Cancel the request" }),
  ).toBeNull();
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
  // Restocking and the requests each scroll in a block of their own.
  await waitFor(() => expect(screen.getAllByRole("table")).toHaveLength(2));
  for (const list of screen.getAllByRole("table")) {
    await scrollsInBlock(list);
  }
  // On a phone the filters stay at the top.
  pinnedOnPhone(screen.getByRole("radio", { name: "Done and declined" }));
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

test("coming back from an order brings the same place in the requests", async () => {
  stub();
  const router = renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });
  await keepsPlace(
    router,
    async () => {
      await waitFor(() => expect(requestsTable()).toBeDefined());
      return requestsTable();
    },
    async () => {
      await act(() => router.navigate("/orgs/o1/points/m1/orders/o1"));
      await waitFor(() => expect(screen.queryAllByText("Pilies")).toEqual([]));
    },
  );
});
