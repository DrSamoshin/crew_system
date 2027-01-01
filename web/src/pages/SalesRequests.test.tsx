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
import { scrollsInBlock } from "../test/block";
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

// Requests in Sales and an order by a request (#1369): what other points ask this one for, accepted together with the
// order that is written for it.

const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Barista"],
};
const gedimino = {
  id: "m1",
  name: "Gedimino 12",
  on_site: true,
  takeaway: true,
  shipment: true,
  edit: true,
  timezone: "UTC",
};
const line = (
  id: string,
  name: string,
  base_unit: string,
  quantity: string,
  extra: object = {},
) => ({ product_id: id, name, base_unit, quantity, ...extra });
const brownie = line("p1", "Brownie", "pcs", "10.0000");
const milk = line("p2", "Milk", "ml", "6000.0000");

const request = (extra: object) => ({
  id: "q1",
  point: { id: "m1", name: "Gedimino 12" },
  customer_point: { id: "m4", name: "Pilies 4" },
  asked_by_name: "Ona",
  from_restock: false,
  needed_on: "2026-12-02",
  comment: "Before eight",
  lines: [brownie, milk],
  status: "new",
  created_at: "2026-12-01T08:00:00Z",
  updated_at: "2026-12-01T08:00:00.123456Z",
  ...extra,
});
const waiting = [
  request({}),
  request({
    id: "q2",
    customer_point: { id: "m3", name: "Uzupio 3" },
    comment: undefined,
    needed_on: "2026-12-03",
    status: "accepted",
    order: { id: "k2", number: 2, status: "cancelled" },
  }),
];
const answered = [
  request({
    id: "q3",
    customer_point: { id: "m5", name: "Vokieciu 5" },
    status: "accepted",
    order: {
      id: "k9",
      number: 9,
      status: "open",
      lines: [
        line("p1", "Brownie", "pcs", "8.0000"),
        line("p3", "Napoleon", "pcs", "4.0000"),
      ],
    },
  }),
  request({
    id: "q4",
    customer_point: { id: "m6", name: "Zirmunu 6" },
    lines: [{ ...brownie, came: "7.0000" }],
    status: "accepted",
    order: {
      id: "k4",
      number: 4,
      status: "completed",
      lines: [line("p1", "Brownie", "pcs", "8.0000", { came: "7.0000" })],
    },
    shipment: { id: "h4", status: "received" },
  }),
  // More was put in the order than was asked, and what was asked came.
  request({
    id: "q6",
    customer_point: { id: "m8", name: "Basanaviciaus 8" },
    lines: [{ ...brownie, came: "10.0000" }],
    status: "accepted",
    order: {
      id: "k6",
      number: 6,
      status: "completed",
      lines: [line("p1", "Brownie", "pcs", "12.0000", { came: "10.0000" })],
    },
    shipment: { id: "h6", status: "received" },
  }),
  request({
    id: "q5",
    customer_point: { id: "m7", name: "Antakalnio 7" },
    status: "declined",
    decline_reason: "No flour",
  }),
];
const fromStock = {
  points: [],
  products: [
    {
      id: "p1",
      name: "Brownie",
      base_unit: "pcs",
      category_id: "c1",
      category_name: "Bakery",
      available: "14.0000",
    },
    {
      id: "p3",
      name: "Napoleon",
      base_unit: "pcs",
      category_id: "c1",
      category_name: "Bakery",
      available: "6.0000",
    },
  ],
};

const LIST = "/v1/orgs/{org_id}/sales/points/{point_id}/requests";
const ONE = `${LIST}/{request_id}`;
const ACCEPT =
  "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/accept";

function stub(point: object = gedimino, now?: object) {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [
        {
          point_id: "m1",
          point_name: "Gedimino 12",
          rights: ["point.sales.edit"],
        },
      ],
    },
    "/v1/orgs/{org_id}/sales/points": { points: [point] },
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders": {
      orders: [],
      point_orders: [],
      count: 0,
    },
    "/v1/orgs/{org_id}/sales/points/{point_id}/for-a-point": fromStock,
    ...(now !== undefined && { [ONE]: now }),
  });
  const answer = get.getMockImplementation() as unknown as (
    path: string,
  ) => Promise<unknown>;
  get.mockImplementation((async (
    path: string,
    init: { params?: { query?: { answered?: boolean } } },
  ) =>
    path === LIST
      ? {
          data: {
            requests:
              init.params?.query?.answered === true ? answered : waiting,
          },
          error: undefined,
          response: new Response(),
        }
      : answer(path)) as never);
  return get;
}

const ok = (data: unknown = {}) =>
  ({ data, error: undefined, response: new Response() }) as never;
const refusedWith = (code: string) =>
  ({
    data: undefined,
    error: { code },
    response: new Response(null, { status: 409 }),
  }) as never;
const rowOf = (name: string) =>
  within(screen.getByRole("table"))
    .getByText(name)
    .closest("tr") as HTMLElement;
const TITLE = "Order by the request of Pilies 4 Gedimino 12";
const till = () => screen.queryByRole("dialog", { name: TITLE });
const order = () => screen.getByRole("complementary", { name: "Order" });
const cross = () =>
  within(till() as HTMLElement).getAllByRole("button", {
    name: "Close",
  })[0] as HTMLElement;
const write = () =>
  within(order()).getByRole("button", { name: "Open the order" });

/** The window of the order by the request of Pilies 4. */
async function accept() {
  renderAt("/orgs/o1/points/m1/sales/requests", { sales: true });
  await screen.findAllByText("Pilies 4");
  fireEvent.click(
    within(rowOf("Pilies 4")).getByRole("button", { name: "Accept" }),
  );
  await screen.findByRole("list", { name: "Products" });
}

test("a row: from which point, for which day, what and the comment; one whose order was cancelled stands among the new", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/sales/requests", { sales: true });
  await screen.findAllByText("Pilies 4");
  await screen.findByRole("link", { name: "Requests 2" });
  const row = within(rowOf("Pilies 4"));
  row.getByText("Point \u00b7 Ona \u00b7 Before eight");
  row.getByText("Wed 2 Dec");
  row.getByText("Brownie 10 pcs, Milk 6 l");
  within(rowOf("Uzupio 3")).getByRole("button", { name: "Accept" });
  within(rowOf("Uzupio 3")).getByRole("button", { name: "Decline" });
  expect(screen.queryByRole("button", { name: /Cancel|Change/ })).toBeNull();
  await scrollsInBlock(screen.getByRole("table"));
});

test("without sales.edit there is neither Accept nor Decline", async () => {
  stub({ ...gedimino, edit: false });
  renderAt("/orgs/o1/points/m1/sales/requests", { sales: true });
  await screen.findAllByText("Pilies 4");
  expect(screen.queryByRole("button", { name: "Accept" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Decline" })).toBeNull();
});

test.each([
  ["", {}],
  ["No flour", { reason: "No flour" }],
])(
  "Decline asks for a reason, which may be empty: %o",
  async (reason, body) => {
    stub();
    const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
    renderAt("/orgs/o1/points/m1/sales/requests", { sales: true });
    await screen.findAllByText("Pilies 4");
    fireEvent.click(
      within(rowOf("Pilies 4")).getByRole("button", { name: "Decline" }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: "Decline the request?",
    });
    fireEvent.change(within(dialog).getByLabelText("Reason"), {
      target: { value: reason },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Decline" }));
    await waitFor(() =>
      expect(post).toHaveBeenCalledWith(
        "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/decline",
        {
          params: { path: { org_id: "o1", point_id: "m1", request_id: "q1" } },
          body,
        },
      ),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  },
);

test("Accepted and declined: how far the order has got, what differs, the reason; an accepted one opens its order", async () => {
  stub();
  const router = renderAt("/orgs/o1/points/m1/sales/requests", {
    sales: true,
  });
  await screen.findAllByText("Pilies 4");
  fireEvent.click(screen.getByRole("radio", { name: "Accepted and declined" }));
  await screen.findAllByText("Vokieciu 5");
  within(rowOf("Vokieciu 5")).getByText("Being made");
  within(rowOf("Vokieciu 5")).getByText(
    "Brownie 10 pcs, 8 pcs in the order; Milk 6 l, not in the order; Napoleon 4 pcs added",
  );
  within(rowOf("Zirmunu 6")).getByText("Received");
  within(rowOf("Zirmunu 6")).getByText(
    "Brownie 10 pcs, 8 pcs in the order, 7 pcs came",
  );
  within(rowOf("Basanaviciaus 8")).getByText(
    "Brownie 10 pcs, 12 pcs in the order, 10 pcs came",
  );
  within(rowOf("Antakalnio 7")).getByText("Declined: No flour");
  expect(screen.queryByRole("button", { name: "Accept" })).toBeNull();
  fireEvent.click(rowOf("Vokieciu 5"));
  await waitFor(() =>
    expect(router.state.location.pathname).toBe(
      "/orgs/o1/points/m1/sales/orders/k9",
    ),
  );
});

test("Accept writes nothing: it opens the window filled in from the request, for whom fixed", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok({ number: 15 }));
  await accept();
  expect(till()).not.toBeNull();
  expect(post).not.toHaveBeenCalled();
  within(order()).getByText("For Pilies 4");
  within(order()).getByText("asked by Ona");
  within(order()).getByText("asked 10 pcs");
  within(order()).getByText("asked 6 l");
  expect(within(order()).queryByRole("radio")).toBeNull();
  expect(
    (within(order()).getByLabelText("Day") as HTMLInputElement).value,
  ).toBe("2026-12-02");
  expect(
    (within(order()).getByLabelText("Comment") as HTMLInputElement).value,
  ).toBe("Before eight");
  // Nothing was changed: it closes at once.
  fireEvent.click(cross());
  await waitFor(() => expect(till()).toBeNull());
  expect(post).not.toHaveBeenCalled();
});

test("products are changed, taken away, put back and added, and the order is written with the request accepted", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok({ number: 15 }));
  await accept();
  fireEvent.click(
    within(order()).getByRole("button", { name: "Less: Brownie" }),
  );
  fireEvent.click(
    within(order()).getByRole("button", { name: "Less: Brownie" }),
  );
  within(order()).getByText("8 pcs");
  within(order()).getByText("asked 10 pcs");
  // Taken away, it stays at the end, struck through.
  const putBack = { name: "Put back: Milk" };
  fireEvent.click(within(order()).getByRole("button", { name: "Less: Milk" }));
  expect(within(order()).getByText("Milk").tagName).toBe("S");
  fireEvent.click(within(order()).getByRole("button", putBack));
  expect(within(order()).queryByRole("button", putBack)).toBeNull();
  fireEvent.click(within(order()).getByRole("button", { name: "Less: Milk" }));
  // Another one in its place.
  fireEvent.click(
    within(screen.getByRole("list", { name: "Products" })).getByRole("button", {
      name: /Napoleon/,
    }),
  );
  within(order()).getByText("Added");
  const items = within(order()).getAllByRole("listitem");
  expect(items[items.length - 1]?.textContent).toContain("Milk");
  fireEvent.change(within(order()).getByLabelText("Day"), {
    target: { value: "2026-12-04" },
  });
  fireEvent.change(within(order()).getByLabelText("Comment"), {
    target: { value: "In two boxes" },
  });
  fireEvent.click(write());
  await screen.findByText("Order 15 is open");
  expect(till()).toBeNull();
  expect(post).toHaveBeenCalledTimes(1);
  expect(post).toHaveBeenCalledWith(ACCEPT, {
    params: { path: { org_id: "o1", point_id: "m1", request_id: "q1" } },
    body: {
      request_updated_at: "2026-12-01T08:00:00.123456Z",
      needed_on: "2026-12-04",
      comment: "In two boxes",
      lines: [
        { product_id: "p1", quantity: "8", unit: "pcs" },
        { product_id: "p3", quantity: "1", unit: "pcs" },
      ],
    },
  });
});

test("a quantity left as it was asked goes as it was asked", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok({ number: 15 }));
  await accept();
  fireEvent.click(write());
  await waitFor(() => expect(post).toHaveBeenCalled());
  expect(post.mock.calls[0]?.[1]).toMatchObject({
    body: {
      lines: [
        { product_id: "p1", quantity: "10.0000", unit: "pcs" },
        { product_id: "p2", quantity: "6000.0000", unit: "ml" },
      ],
    },
  });
});

test("with something changed it asks before closing", async () => {
  stub();
  await accept();
  fireEvent.click(
    within(order()).getByRole("button", { name: "More: Brownie" }),
  );
  fireEvent.click(cross());
  let dialog = await screen.findByRole("dialog", { name: "Drop the order?" });
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Back to the order" }),
  );
  within(order()).getByText("11 pcs");
  fireEvent.click(cross());
  dialog = await screen.findByRole("dialog", { name: "Drop the order?" });
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Drop the order" }),
  );
  await waitFor(() => expect(till()).toBeNull());
  // Nothing of the window is kept.
  fireEvent.click(
    within(rowOf("Pilies 4")).getByRole("button", { name: "Accept" }),
  );
  await waitFor(() => expect(till()).not.toBeNull());
  within(order()).getByText("10 pcs");
});

test("changed meanwhile, nothing is written: the window says so, shows the request as it is now, and it is accepted so", async () => {
  stub(
    gedimino,
    request({
      lines: [line("p1", "Brownie", "pcs", "12.0000")],
      needed_on: "2026-12-05",
      updated_at: "2026-12-01T09:00:00Z",
    }),
  );
  const post = vi
    .spyOn(client, "POST")
    .mockResolvedValueOnce(refusedWith("request_changed"))
    .mockResolvedValue(ok({ number: 16 }));
  await accept();
  fireEvent.click(write());
  await within(order()).findByText(
    "The request was changed meanwhile. This is how it is now.",
  );
  within(order()).getByText("asked 12 pcs");
  expect(within(order()).queryByText("Milk")).toBeNull();
  expect(
    (within(order()).getByLabelText("Day") as HTMLInputElement).value,
  ).toBe("2026-12-05");
  fireEvent.click(write());
  await screen.findByText("Order 16 is open");
  expect(post.mock.calls[1]?.[1]).toMatchObject({
    body: { request_updated_at: "2026-12-01T09:00:00Z" },
  });
});

test("cancelled meanwhile, the window says so and writes no order", async () => {
  stub(gedimino, request({ status: "cancelled" }));
  const post = vi
    .spyOn(client, "POST")
    .mockResolvedValue(refusedWith("request_not_new"));
  await accept();
  fireEvent.click(write());
  await within(order()).findByText(
    "The request was cancelled meanwhile. The order is not written.",
  );
  within(order()).getByText("Brownie");
  expect((write() as HTMLButtonElement).disabled).toBe(true);
  expect(screen.queryByRole("list", { name: "Products" })).toBeNull();
  fireEvent.click(cross());
  await waitFor(() => expect(till()).toBeNull());
  expect(post).toHaveBeenCalledTimes(1);
});

test("refused for another reason, the window stays with everything in it and says why", async () => {
  stub();
  vi.spyOn(client, "POST").mockResolvedValue(refusedWith("order_not_shipment"));
  await accept();
  fireEvent.click(
    within(order()).getByRole("button", { name: "More: Brownie" }),
  );
  fireEvent.click(write());
  await within(order()).findByRole("alert");
  within(order()).getByText("11 pcs");
});

test("on a phone it opens on the order, and Add a product leads to the tiles", async () => {
  stub();
  await accept();
  const tiles = () =>
    screen.getByRole("searchbox", { name: "Search by name" }).parentElement
      ?.parentElement?.parentElement as HTMLElement;
  expect(tiles().className).toContain("max-md:hidden");
  expect(order().className.split(" ")).not.toContain("hidden");
  fireEvent.click(screen.getByRole("button", { name: "Add a product" }));
  expect(tiles().className).not.toContain("max-md:hidden");
  expect(order().className.split(" ")).toContain("hidden");
  fireEvent.click(screen.getByRole("button", { name: "To the order" }));
  expect(tiles().className).toContain("max-md:hidden");
});
