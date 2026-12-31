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
import { formatTime } from "../lib/format";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { sinceText } from "./SalesInProgress";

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

function stub(point: unknown = gedimino) {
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
      count: 3,
    },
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

test("cards in the order of the answer: an earlier day says its date; lines, comment, tags, a delivery's day and guest", async () => {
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
  within(card(16)).getByText("For 2 Dec · Mantas Ž.");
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

test("completing a delivery refreshes Stock's Shipments", async () => {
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
      queryKey: ["orgs", "o1", "stock", "points", "m1", "shipments"],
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

// The point's clock (#1210): times and which day is earlier are the point's, whatever the device's. The device is
// at UTC and it is 12:00 on 31 Dec there; the point is at UTC+14, where it is 02:00 on 1 Jan.
test("times and the earlier day on the point's clock, not the device's", async () => {
  const zone = "Pacific/Kiritimati";
  const deviceZone = process.env.TZ;
  process.env.TZ = "UTC";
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
        count: 2,
      },
    });
    renderAt("/orgs/o1/points/m1/sales", { sales: true });
    await screen.findByRole("button", { name: "Open order 14" });
    within(card(14)).getByText("01:54 · 6 min", { exact: false });
    expect(within(card(14)).queryByText(/11:54/)).toBeNull();
    within(card(9)).getByText(/Thu 31 Dec · 23:00/);
  } finally {
    vi.useRealTimers();
    process.env.TZ = deviceZone;
  }
});
