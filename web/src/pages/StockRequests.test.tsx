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
  has_open_shipment: false,
  created_at: "2026-12-01T08:00:00Z",
  ...extra,
});

const open = {
  requests: [
    request({ id: "q1" }),
    request({
      id: "q2",
      status: "accepted",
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
      has_open_shipment: true,
      customer_point: { id: "v1", name: "Vokieciu" },
    }),
    request({
      id: "q5",
      customer: "guest",
      customer_point: undefined,
      guest_name: "Ruta",
      paid: false,
    }),
  ],
};

const closed = {
  requests: [
    ...open.requests,
    request({
      id: "q6",
      status: "done",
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
      asked: "55.0000",
      available: "10.0000",
      to_make: "45.0000",
      missing: false,
      requests: [
        {
          request_id: "q1",
          customer: "point",
          customer_point: { id: "g1", name: "Gedimino" },
          quantity: "30.0000",
        },
        {
          request_id: "q2",
          customer: "point",
          customer_point: { id: "p4", name: "Pilies" },
          quantity: "25.0000",
        },
      ],
    },
    {
      product_id: "c1",
      name: "Cheesecake",
      base_unit: "pcs",
      asked: "2.0000",
      available: "2.0000",
      to_make: "0.0000",
      missing: false,
      requests: [],
    },
    {
      product_id: "b1",
      name: "Butter",
      base_unit: "g",
      asked: "500.0000",
      available: "0.0000",
      to_make: "500.0000",
      missing: true,
      requests: [],
    },
  ],
};

function stub(rights = ["point.stock.edit"]) {
  vi.mocked(token).mockResolvedValue("t1");
  const answers: Record<string, unknown> = {
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [{ point_id: "m1", rights }],
    },
    "/v1/orgs/{org_id}/stock/points": [kitchen],
    "/v1/orgs/{org_id}/stock/points/{point_id}/to-make": plan,
    "/v1/orgs/{org_id}/stock/points/{point_id}/shipments": {
      shipments: [
        {
          id: "s9",
          direction: "out",
          point: { id: "m1", name: "Kitchen" },
          customer: "point",
          request_id: "q4",
          lines: [],
          status: "on_the_way",
          since: "2026-12-01",
          created_at: "2026-12-01T08:00:00Z",
        },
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
          on_hand: "4.0000",
          reserved: "0.0000",
          available: "4.0000",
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
        { id: "m1", name: "Kitchen" },
        { id: "s1", name: "Soho" },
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

test("To make: asked, by whom, available and what is left; Start an order fills a new order", async () => {
  stub();
  const router = renderAt("/orgs/o1/points/m1/requests", {
    stock: true,
    ordersToStock: true,
    shipments: true,
  });

  await screen.findByText("Gedimino: 30 · Pilies: 25");
  const [toMake] = screen.getAllByRole("table") as [HTMLElement];
  const row = (name: string) =>
    within(toMake).getByText(name).closest("tr") as HTMLElement;
  within(row("Croissant")).getByText("55 pcs");
  within(row("Croissant")).getByText("45 pcs");
  within(row("Cheesecake")).getByText("Enough");
  within(row("Butter")).getByText("No recipe: to buy");

  fireEvent.click(
    screen.getAllByRole("button", { name: "Start an order" })[0] as HTMLElement,
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe(
      "/orgs/o1/points/m1/orders/new",
    ),
  );
  expect(router.state.location.state).toEqual({
    lines: [{ product: "p1", planned: "45" }],
  });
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
  within(row("Pilies")).getByRole("button", { name: "Make a shipment" });
  within(row("Soho")).getByText("Asked by this point");
  within(row("Soho")).getByRole("button", { name: "Change" });
  within(row("Vokieciu")).getByText("On the way");
  expect(within(row("Vokieciu")).queryByRole("button")).toBeNull();
  within(row("Ruta")).getByText("Not paid: cannot be accepted yet");
  expect(within(row("Ruta")).queryByRole("button")).toBeNull();

  fireEvent.click(
    within(row("Gedimino")).getByRole("button", { name: "Accept" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/accept",
      { params: { path: { org_id: "o1", point_id: "m1", request_id: "q1" } } },
    ),
  );
  fireEvent.click(
    within(row("Pilies")).getByRole("button", { name: "Make a shipment" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/shipments",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: { request_id: "q2" },
      },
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
  await within(dialog).findByRole("option", { name: "Soho" });
  expect(within(dialog).queryByRole("option", { name: "Kitchen" })).toBeNull();
  fireEvent.change(within(dialog).getByLabelText("Ask"), {
    target: { value: "s1" },
  });
  fireEvent.change(within(dialog).getByLabelText("For"), {
    target: { value: "2026-12-30" },
  });
  fireEvent.change(within(dialog).getByLabelText("Product 1"), {
    target: { value: "p1" },
  });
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
  // To make is shown to a reader with stock.view alone.
  await screen.findByText("Gedimino: 30 · Pilies: 25");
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
