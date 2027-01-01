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
import { pinnedOnPhone, scrollsInBlock } from "../test/block";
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

const gedimino = {
  id: "g1",
  name: "Gedimino",
  stock: true,
  inventory: true,
  to_stock: false,
};

const croissant = (quantity: string) => ({
  product_id: "p1",
  name: "Croissant",
  base_unit: "pcs",
  quantity,
});

const shipment = (extra: object) => ({
  id: "h1",
  direction: "in",
  point: { id: "k1", name: "Kitchen" },
  customer: "point",
  customer_point: { id: "g1", name: "Gedimino" },
  order_id: "o2",
  order_number: 2,
  needed_on: "2026-12-02",
  lines: [croissant("12.0000")],
  status: "on_the_way",
  since: "2026-11-30",
  since_at: "2026-11-30T07:10:00Z",
  order_date: "2026-11-30",
  created_at: "2026-11-30T07:10:00Z",
  ...extra,
});

const open = {
  timezone: "UTC",
  shipments: [
    shipment({ id: "h1", days_waiting: 2 }),
    shipment({
      id: "h2",
      point: { id: "k2", name: "Bakery" },
      order_id: "o6",
      order_number: 6,
      request_id: "r1",
      status: "ready",
      since: "2026-12-01",
      since_at: "2026-12-01T06:50:00Z",
    }),
  ],
};

function stub(rights = ["point.stock.edit"]) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [{ point_id: "g1", rights }],
    },
    "/v1/orgs/{org_id}/stock/points": [gedimino],
    "/v1/orgs/{org_id}/stock/points/{point_id}/shipments": open,
  });
}

function ok(data: unknown = {}) {
  return { data, error: undefined, response: new Response() } as never;
}

const flags = { stock: true, ordersToStock: true, shipments: true };

function row(name: string): HTMLElement {
  return within(screen.getByRole("table"))
    .getByText(name)
    .closest("tr") as HTMLElement;
}

test("Shipments is a tab only with the shipments feature (#815)", async () => {
  stub();
  renderAt("/orgs/o1/points/g1/stock", { stock: true, ordersToStock: true });
  await screen.findByRole("link", { name: "Balances" });
  expect(screen.queryByRole("link", { name: "Shipments" })).toBeNull();
  cleanup();

  stub();
  renderAt("/orgs/o1/points/g1/stock", flags);
  await screen.findByRole("link", { name: "Shipments" });
});

test("what comes to the point: from whom, by which request, what, status, since, Receive; one waiting first with a banner (#815, #1368)", async () => {
  const get = stub();
  renderAt("/orgs/o1/points/g1/shipments", flags);

  await screen.findByText(
    "A shipment from Kitchen has been on the way for 2 days: accept it, or the sender cancels it",
  );
  await scrollsInBlock(screen.getByRole("table"));
  pinnedOnPhone(screen.getByRole("radio", { name: "Cancelled" }));
  within(row("Kitchen")).getByText("Order 2 of 30 Nov · for 2 Dec");
  within(row("Kitchen")).getByText("Croissant 12 pcs");
  within(row("Kitchen")).getByText("On the way");
  within(row("Kitchen")).getByText("30 Nov, 07:10");
  within(row("Kitchen")).getByRole("button", { name: "Receive" });
  // A forgotten Send does not stop the goods.
  within(row("Bakery")).getByText("Order 6, by the request for 2 Dec");
  within(row("Bakery")).getByText("Ready");
  within(row("Bakery")).getByRole("button", { name: "Receive" });
  // What leaves the point is in Sales: no direction, nothing to send.
  expect(screen.queryByRole("combobox", { name: "In or out" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Send" })).toBeNull();

  // The filters ask the server.
  fireEvent.click(screen.getByRole("radio", { name: "Cancelled" }));
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/shipments",
      {
        params: {
          path: { org_id: "o1", point_id: "g1" },
          query: { status: "cancelled" },
        },
      },
    ),
  );
});

test("the order opens for whoever sees Sales at the sending point (#1367)", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [
        { point_id: "g1", rights: ["point.stock.view"] },
        { point_id: "k1", rights: ["point.sales.view"] },
      ],
    },
    "/v1/orgs/{org_id}/stock/points": [gedimino],
    "/v1/orgs/{org_id}/stock/points/{point_id}/shipments": open,
  });
  renderAt("/orgs/o1/points/g1/shipments", flags);
  await screen.findAllByText("Kitchen");
  fireEvent.click(row("Kitchen"));
  const drawer = await screen.findByRole("dialog", { name: "From Kitchen" });
  within(drawer).getByText("12 pcs");
  expect(
    within(drawer)
      .getByRole("link", { name: "Open the order" })
      .getAttribute("href"),
  ).toBe("/orgs/o1/points/k1/sales/orders/o2");
});

test("an incoming shipment has no Cancel, and no link to its order without Sales at the sending point (#1367); Receive is filled with what was sent (#815, #888)", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/g1/shipments", flags);
  await screen.findAllByText("Kitchen");

  fireEvent.click(row("Kitchen"));
  const drawer = await screen.findByRole("dialog");
  expect(
    within(drawer).queryByRole("link", { name: "Open the order" }),
  ).toBeNull();
  expect(
    within(drawer).queryByRole("button", { name: "Cancel the shipment" }),
  ).toBeNull();
  fireEvent.click(
    within(drawer).getAllByRole("button", { name: "Close" })[0] as HTMLElement,
  );

  fireEvent.click(
    within(row("Kitchen")).getByRole("button", { name: "Receive" }),
  );
  const receiving = await screen.findByRole("dialog");
  fireEvent.click(within(receiving).getByRole("button", { name: "Receive" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/receive",
      {
        params: { path: { org_id: "o1", point_id: "g1", shipment_id: "h1" } },
        body: {
          lines: [{ product_id: "p1", quantity: "12", unit: "pcs" }],
        },
      },
    ),
  );
});

test("without stock.edit there is no step (#815)", async () => {
  stub(["point.stock.view"]);
  renderAt("/orgs/o1/points/g1/shipments", flags);
  await screen.findAllByText("Kitchen");
  expect(screen.queryByRole("button", { name: "Send" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Receive" })).toBeNull();
});

test("Receive: what came, less than sent warns, and with prices.view what the point pays follows the quantities (#888)", async () => {
  const get = stub(["point.stock.edit", "point.prices.view"]);
  const base = get.getMockImplementation() as (
    path: string,
    init: unknown,
  ) => Promise<unknown>;
  get.mockImplementation((async (
    path: string,
    init: { params?: { query?: { accepted?: string[] } } },
  ) => {
    if (
      path ===
      "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}"
    ) {
      const asked = init.params?.query?.accepted?.[0]?.split(":")[1];
      const n = asked === undefined ? 12 : Number(asked);
      const pays = (n * 1.1).toFixed(2);
      return {
        data: shipment({
          id: "h1",
          lines: [{ ...croissant("12.0000"), pays }],
          pays,
        }),
        error: undefined,
        response: new Response(),
      };
    }
    return base(path, init);
  }) as never);
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/g1/shipments", flags);
  await screen.findAllByText("Kitchen");
  fireEvent.click(
    within(row("Kitchen")).getByRole("button", { name: "Receive" }),
  );
  const dialog = await screen.findByRole("dialog");
  within(dialog).getByText("To Gedimino · on the way since 30 Nov");
  const [table] = within(dialog).getAllByRole("table") as [HTMLElement];
  await within(table).findByText("1.10");
  expect((await within(table).findAllByText("13.20")).length).toBe(2);
  const field = within(table).getByRole("textbox", {
    name: "Croissant received",
  });
  expect((field as HTMLInputElement).value).toBe("12");
  fireEvent.change(field, { target: { value: "11" } });
  expect((await within(table).findAllByText("12.10")).length).toBe(2);
  within(dialog).getByText("Missing: Croissant 1 pc");
  within(dialog).getByText(
    "Gedimino does not pay for it: 1.10 is refunded, and Kitchen bears the loss",
  );
  expect(within(dialog).getAllByText(/12\.10/).length).toBeGreaterThan(2);
  within(table).getByText("Costs Gedimino");

  // More than was sent is not received.
  fireEvent.change(field, { target: { value: "13" } });
  expect(
    within(dialog).getByRole("button", { name: "Receive" }),
  ).toHaveProperty("disabled", true);
  fireEvent.change(field, { target: { value: "11" } });
  fireEvent.click(within(dialog).getByRole("button", { name: "Receive" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/receive",
      {
        params: { path: { org_id: "o1", point_id: "g1", shipment_id: "h1" } },
        body: {
          lines: [{ product_id: "p1", quantity: "11", unit: "pcs" }],
        },
      },
    ),
  );
});

test("a received one shows what came beside what was sent, and its drawer both quantities with the settled sum (#888)", async () => {
  const received = shipment({
    id: "h9",
    status: "received",
    since: "2026-12-02",
    lines: [{ ...croissant("30.0000"), accepted: "25.0000" }],
  });
  const get = stub(["point.stock.edit", "point.prices.view"]);
  const base = get.getMockImplementation() as (
    path: string,
    init: unknown,
  ) => Promise<unknown>;
  get.mockImplementation((async (path: string, init: unknown) => {
    if (path === "/v1/orgs/{org_id}/stock/points/{point_id}/shipments") {
      return {
        data: { timezone: "UTC", shipments: [received] },
        error: undefined,
        response: new Response(),
      };
    }
    if (
      path ===
      "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}"
    ) {
      return {
        data: {
          ...received,
          lines: [{ ...received.lines[0], settled: "27.50" }],
          settled: "27.50",
        },
        error: undefined,
        response: new Response(),
      };
    }
    return base(path, init);
  }) as never);
  renderAt("/orgs/o1/points/g1/shipments", flags);
  await screen.findAllByText("Kitchen");
  within(row("Kitchen")).getByText("Croissant 25 pcs of 30 pcs");
  within(row("Kitchen")).getByText("2 Dec");
  expect(within(row("Kitchen")).queryByRole("button")).toBeNull();

  fireEvent.click(row("Kitchen"));
  const drawer = await screen.findByRole("dialog");
  within(drawer).getByText("30 pcs");
  within(drawer).getByText("25 pcs");
  expect((await within(drawer).findAllByText("27.50")).length).toBe(2);
});

test("Receive without prices.view: no price, no sum, a warning without money (#888)", async () => {
  stub();
  renderAt("/orgs/o1/points/g1/shipments", flags);
  await screen.findAllByText("Kitchen");
  fireEvent.click(
    within(row("Kitchen")).getByRole("button", { name: "Receive" }),
  );
  const dialog = await screen.findByRole("dialog");
  const [table] = within(dialog).getAllByRole("table") as [HTMLElement];
  expect(within(table).queryByText("Price")).toBeNull();
  expect(within(table).queryByText("Sum")).toBeNull();
  fireEvent.change(
    within(table).getByRole("textbox", { name: "Croissant received" }),
    { target: { value: "10" } },
  );
  within(dialog).getByText(
    "Gedimino does not pay for it: it is refunded, and Kitchen bears the loss",
  );
  // The phone line says what was sent and what is missing.
  within(dialog).getByText("sent 12 pcs · 2 pcs missing");
});
