import { QueryClient } from "@tanstack/react-query";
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
import { choices } from "../test/select";
import { inOrder, sinceText } from "./SalesInProgress";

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

// In progress in Sales (#1132): cards, the oldest first; Complete and the type on the card.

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
};
const today = new Date().toLocaleDateString("sv");
const line = (id: string, name: string, quantity: string, unit = "pcs") => ({
  id,
  product_id: `p-${id}`,
  name,
  category_name: "Coffee",
  base_unit: unit,
  quantity,
  unit_price: "3.00",
  total: "3.00",
});
const order = (o: Record<string, unknown>) => ({
  status: "open",
  payment_method: "card",
  paid_on: today,
  paid_at: `${today}T10:24:00Z`,
  total: "9.00",
  created_by_name: "Tomas",
  created_at: new Date(Date.now() - 6 * 60000).toISOString(),
  tags: [],
  comment: "",
  date: today,
  ...o,
});
const orders = [
  order({
    id: "s0",
    number: 7,
    type: "on_site",
    date: "2026-12-01",
    created_at: "2026-12-01T09:00:00Z",
    lines: [line("l0", "Cake", "1")],
  }),
  order({
    id: "s1",
    number: 14,
    type: "takeaway",
    comment: "Extra hot, please",
    tags: [{ id: "t1", name: "No sugar" }],
    lines: [
      line("l1", "Cappuccino", "2.0000"),
      line("l2", "Brownie", "1.0000"),
    ],
  }),
  order({
    id: "s2",
    number: 16,
    type: "shipment",
    guest_name: "Mantas Ž.",
    needed_on: "2026-12-02",
    lines: [line("l3", "Beans", "250.0000", "g")],
  }),
];

const plan = {
  date: "2026-12-02",
  products: [
    {
      product_id: "p1",
      name: "Croissant",
      base_unit: "pcs",
      quantity: "21.0000",
      orders: [
        {
          order_id: "k17",
          number: 17,
          type: "shipment",
          customer: "point",
          customer_point: { id: "m2", name: "Pilies 4" },
          quantity: "20.0000",
        },
        {
          order_id: "s2",
          number: 16,
          type: "shipment",
          customer: "guest",
          guest_name: "Mantas Ž.",
          quantity: "1.0000",
        },
      ],
    },
  ],
};
/** An open order for another point, as the API answers it. */
const forPoint = (o: Record<string, unknown>) => ({
  id: "k17",
  point_id: "m1",
  number: 17,
  date: today,
  status: "open",
  type: "shipment",
  customer: "point",
  customer_point_id: "m2",
  customer_point_name: "Pilies 4",
  needed_on: "2099-12-02",
  created_at: new Date().toISOString(),
  created_by_name: "Tomas",
  cancellable: false,
  ingredients: [],
  unpriced: [],
  lines: [
    {
      product_id: "p1",
      name: "Croissant",
      base_unit: "pcs",
      planned: "20.0000",
      missing: "0.0000",
    },
  ],
  ...o,
});

function stub(point: unknown = gedimino, pointOrders: unknown[] = []) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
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
      orders,
      point_orders: pointOrders,
      count: 3 + pointOrders.length,
    },
    "/v1/orgs/{org_id}/stock/points/{point_id}/to-make": plan,
  });
}

const card = (n: number) =>
  screen
    .getByRole("button", { name: `Open order ${n}` })
    .closest("li") as HTMLElement;

test("how long ago: minutes, then hours", () => {
  const now = new Date("2026-12-30T12:00:00Z");
  expect(
    sinceText("2026-12-30T11:54:00Z", now, "{n} min", "{h} h {m} min"),
  ).toBe("6 min");
  expect(
    sinceText("2026-12-30T10:55:00Z", now, "{n} min", "{h} h {m} min"),
  ).toBe("1 h 5 min");
});

test("cards, the oldest first: an earlier day says its date; lines, comment, tags, a delivery's day and guest", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/sales", { sales: true });
  await screen.findByRole("button", { name: "Open order 14" });
  const numbers = screen
    .getAllByRole("button", { name: /^Open order/ })
    .map((b) => b.textContent);
  expect(numbers).toEqual(["7", "14", "16"]);
  within(card(7)).getByText(/Tue 1 Dec/);
  within(card(14)).getByText(/6 min/);
  within(card(14)).getByText("2 × Cappuccino");
  within(card(14)).getByText("1 × Brownie");
  within(card(14)).getByText("Extra hot, please");
  within(card(14)).getByText("No sugar");
  expect(
    within(card(14))
      .getByRole("radio", { name: "Takeaway" })
      .getAttribute("aria-checked"),
  ).toBe("true");
  within(card(16)).getByText("Delivery");
  within(card(16)).getByText("Beans, 250 g");
  within(card(16)).getByText("For 2 Dec");
  within(card(16)).getByText("Mantas Ž.");
  expect(within(card(16)).queryByRole("radiogroup")).toBeNull();
});

test("Complete at once with no question; the type changes on the card", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: {},
    error: undefined,
    response: new Response(),
  } as never);
  const put = vi.spyOn(client, "PUT").mockResolvedValue({
    data: {},
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/sales", { sales: true });
  await screen.findByRole("button", { name: "Open order 14" });
  fireEvent.click(within(card(14)).getByRole("button", { name: "Complete" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}/complete",
      { params: { path: { org_id: "o1", point_id: "m1", order_id: "s1" } } },
    ),
  );
  expect(screen.queryByRole("dialog")).toBeNull();
  fireEvent.click(within(card(14)).getByRole("radio", { name: "On site" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}/type",
      {
        params: { path: { org_id: "o1", point_id: "m1", order_id: "s1" } },
        body: { type: "on_site" },
      },
    ),
  );
});

test("the order opens from the card", async () => {
  stub();
  const router = renderAt("/orgs/o1/points/m1/sales", { sales: true });
  fireEvent.click(await screen.findByRole("button", { name: "Open order 14" }));
  await waitFor(() => expect(router.state.location.search).toBe("?order=s1"));
});

test("without sales.edit there is no Complete and the type does not change", async () => {
  stub({ ...gedimino, edit: false });
  renderAt("/orgs/o1/points/m1/sales", { sales: true });
  await screen.findByRole("button", { name: "Open order 14" });
  expect(
    within(card(14)).queryByRole("button", { name: "Complete" }),
  ).toBeNull();
  expect(
    (
      within(card(14)).getByRole("radio", {
        name: "On site",
      }) as HTMLButtonElement
    ).disabled,
  ).toBe(true);
});

test("nothing in progress says so", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [],
    },
    "/v1/orgs/{org_id}/sales/points": { points: [gedimino] },
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders": {
      orders: [],
      point_orders: [],
      count: 0,
    },
  });
  renderAt("/orgs/o1/points/m1/sales", { sales: true });
  await screen.findByText("Nothing is in progress");
});

test("in Russian: Complete and Delivery follow the glossary", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub();
  renderAt("/orgs/o1/points/m1/sales", { sales: true });
  await screen.findByRole("button", { name: "Открыть заказ 14" });
  expect(screen.getAllByRole("button", { name: "Завершить" })).toHaveLength(3);
  screen.getByText("Доставка");
});

test("completing a delivery refreshes Shipments (#1368)", async () => {
  stub();
  vi.spyOn(client, "POST").mockResolvedValue({
    data: {},
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/sales", { sales: true });
  await screen.findByRole("button", { name: "Open order 16" });
  const invalidate = vi.spyOn(QueryClient.prototype, "invalidateQueries");
  fireEvent.click(within(card(16)).getByRole("button", { name: "Complete" }));
  await waitFor(() =>
    expect(invalidate).toHaveBeenCalledWith({
      queryKey: ["orgs", "o1", "sales", "points", "m1", "shipments"],
    }),
  );
});

test("at a point with one of On site and Takeaway the type stands as text", async () => {
  stub({ ...gedimino, on_site: false });
  renderAt("/orgs/o1/points/m1/sales", { sales: true });
  await screen.findByRole("button", { name: "Open order 14" });
  expect(within(card(14)).queryByRole("radiogroup")).toBeNull();
  within(card(14)).getByText("Takeaway");
});

// The point's clock (#1210): times and which day is earlier are the point's, whatever the device's. It is 12:00 UTC
// on 31 Dec; the point is at UTC+14, where it is 02:00 on 1 Jan — a day no other device's clock shows then.
test("times and the earlier day on the point's clock, not the device's", async () => {
  const zone = "Pacific/Kiritimati";
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-31T12:00:00Z"));
  try {
    vi.mocked(token).mockResolvedValue("t1");
    stubGet({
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
      "/v1/orgs/{org_id}/sales/points": {
        points: [{ ...gedimino, timezone: zone }],
      },
      "/v1/orgs/{org_id}/sales/points/{point_id}/orders": {
        orders: [
          // Of the point's today, written six minutes ago.
          order({
            id: "s1",
            number: 14,
            type: "takeaway",
            date: "2027-01-01",
            created_at: "2026-12-31T11:54:00Z",
            lines: [line("l1", "Cappuccino", "2.0000")],
          }),
          // The device's today, the point's yesterday: an earlier day.
          order({
            id: "s2",
            number: 9,
            type: "on_site",
            date: "2026-12-31",
            created_at: "2026-12-31T09:00:00Z",
            lines: [line("l2", "Cake", "1")],
          }),
        ],
        point_orders: [],
        count: 2,
      },
    });
    renderAt("/orgs/o1/points/m1/sales", { sales: true });
    await screen.findByRole("button", { name: "Open order 14" });
    within(card(14)).getByText("01:54 · 6 min", { exact: false });
    within(card(9)).getByText(/Thu 31 Dec · 23:00/);
  } finally {
    vi.useRealTimers();
  }
});

// Orders for other points among the guests' (#1367).

test("an order for a point is a card among them: its name and its day; the tab counts it; it opens its page", async () => {
  stub(gedimino, [forPoint({ comment: "Back door" })]);
  const router = renderAt("/orgs/o1/points/m1/sales", { sales: true });
  await screen.findByRole("button", { name: "Open order 17" });
  screen.getByRole("link", { name: "In progress 4" });
  within(card(17)).getByText("For Pilies 4");
  within(card(17)).getByText("For 2 Dec");
  within(card(17)).getByText("20 × Croissant");
  within(card(17)).getByText("Back door");
  // The later day comes after all of today and before.
  expect(
    screen
      .getAllByRole("button", { name: /^Open order/ })
      .map((b) => b.textContent),
  ).toEqual(["7", "14", "16", "17"]);
  fireEvent.click(screen.getByRole("button", { name: "Open order 17" }));
  await waitFor(() =>
    expect(router.state.location.pathname).toBe(
      "/orgs/o1/points/m1/sales/orders/k17",
    ),
  );
});

test("Complete for a point asks nothing; what is missing is named and it works all the same", async () => {
  stub(gedimino, [
    forPoint({}),
    forPoint({
      id: "k18",
      number: 18,
      lines: [
        {
          product_id: "p9",
          name: "Syrup",
          base_unit: "pcs",
          planned: "10.0000",
          missing: "4.0000",
        },
      ],
    }),
  ]);
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: {},
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/sales", { sales: true });
  await screen.findByRole("button", { name: "Open order 18" });
  within(card(18)).getByText("Missing: Syrup");
  expect(within(card(17)).queryByText(/^Missing/)).toBeNull();
  // A guest's card says nothing about a shortage.
  expect(within(card(7)).queryByText(/^Missing/)).toBeNull();
  fireEvent.click(within(card(18)).getByRole("button", { name: "Complete" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/complete",
      {
        params: { path: { org_id: "o1", point_id: "m1", order_id: "k18" } },
        body: {},
      },
    ),
  );
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("Ordered stands above the cards: the days there are orders for, each product, how much and for whom", async () => {
  const get = stub(gedimino, [forPoint({})]);
  renderAt("/orgs/o1/points/m1/sales", { sales: true });
  const ordered = await screen.findByRole("region", { name: "Ordered" });
  const link = (
    await within(ordered).findAllByRole("link", {
      name: "Order 17, Pilies 4: 20",
    })
  )[0];
  expect(link?.getAttribute("href")).toBe(
    "/orgs/o1/points/m1/sales/orders/k17",
  );
  expect(
    within(ordered)
      .getAllByRole("link", { name: "Order 16, Mantas Ž.: 1" })[0]
      ?.getAttribute("href"),
  ).toBe("/orgs/o1/points/m1/sales?order=s2");
  expect(within(ordered).getAllByText("21 pcs").length).toBeGreaterThan(0);
  // The nearest day to come is chosen.
  expect(get).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/stock/points/{point_id}/to-make",
    {
      params: {
        path: { org_id: "o1", point_id: "m1" },
        query: { date: "2099-12-02" },
      },
    },
  );
  expect(
    choices(within(ordered).getByRole("combobox", { name: "Day" })),
  ).toHaveLength(2);
});

test("the order of the cards: no day, today and before by age; then the later days, the nearest first", () => {
  const g = (number: number, date: string, needed_on?: string) =>
    ({
      number,
      date,
      created_at: `${date}T10:00:00Z`,
      ...(needed_on !== undefined && { needed_on }),
    }) as never;
  const numbers = inOrder(
    [g(5, "2026-12-02"), g(1, "2026-12-01", "2026-12-05")],
    [g(2, "2026-12-01", "2026-12-02"), g(3, "2026-12-01", "2026-12-03")],
    "2026-12-02",
  ).map((c) => (c.guest ?? c.point).number);
  expect(numbers).toEqual([2, 5, 3, 1]);
});
