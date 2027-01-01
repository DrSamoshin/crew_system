import {
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { formatTime } from "../lib/format";
import { token } from "../lib/session";
import { pinnedOnPhone, scrollsInBlock } from "../test/block";
import { renderAt, stubGet } from "../test/render";
import { choices, choose, chooseWithSearch, shown } from "../test/select";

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

// Completed in Sales (#1133): a day, a search by number, filters; what the day brought; the rows.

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
const done = (o: Record<string, unknown>) => ({
  status: "completed",
  paid_on: today,
  paid_at: `${today}T10:24:00Z`,
  created_by_name: "Tomas",
  created_at: "2026-12-01T10:30:00Z",
  completed_at: "2026-12-01T10:38:00Z",
  tags: [],
  comment: "",
  date: today,
  ...o,
});
const day = {
  date: today,
  sum: "195.90",
  count: 31,
  cash: "42.10",
  card: "139.30",
  transfer: "14.50",
  point_orders: [
    {
      id: "k7",
      point_id: "m1",
      number: 7,
      date: today,
      status: "completed",
      type: "shipment",
      customer: "point",
      customer_point_id: "m2",
      customer_point_name: "Užupio 3",
      created_by_name: "Tomas",
      created_at: "2026-12-01T07:30:00Z",
      completed_at: "2026-12-01T07:51:00Z",
      cancellable: false,
      ingredients: [],
      unpriced: [],
      shipment_status: "received",
      shipped: [
        {
          product_id: "p1",
          name: "Croissant",
          base_unit: "pcs",
          sent: "12.0000",
          came: "12.0000",
        },
      ],
      lines: [],
    },
    {
      id: "k6",
      point_id: "m1",
      number: 6,
      date: today,
      status: "cancelled",
      type: "shipment",
      customer: "point",
      customer_point_id: "m3",
      customer_point_name: "Pilies 4",
      created_by_name: "Tomas",
      created_at: "2026-12-01T06:30:00Z",
      cancelled_at: "2026-12-01T06:51:00Z",
      cancellable: false,
      ingredients: [],
      unpriced: [],
      lines: [
        {
          product_id: "p2",
          name: "Cake",
          base_unit: "pcs",
          planned: "2.0000",
        },
      ],
    },
  ],
  orders: [
    done({
      id: "s13",
      number: 13,
      type: "on_site",
      payment_method: "card",
      total: "8.80",
      lines: [
        line("a", "Flat white", "1.0000"),
        line("b", "Croissant", "2.0000"),
      ],
    }),
    done({
      id: "s12",
      number: 12,
      type: "takeaway",
      payment_method: "cash",
      total: "3.24",
      tags: [{ id: "t1", name: "Regular guest" }],
      lines: [line("c", "Brownie", "1.0000")],
    }),
    done({
      id: "s11",
      number: 11,
      type: "shipment",
      payment_method: "transfer",
      total: "12.50",
      refunded: "partly_refunded",
      shipment_status: "received",
      tags: [{ id: "t3", name: "Instagram" }],
      lines: [line("d", "Beans", "250.0000", "g")],
    }),
    done({
      id: "s9",
      number: 9,
      type: "takeaway",
      payment_method: "card",
      total: "8.40",
      refunded: "refunded",
      lines: [line("e", "Cappuccino", "2.0000")],
    }),
  ],
};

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
      orders: [],
      point_orders: [],
      count: 0,
    },
    "/v1/orgs/{org_id}/sales/points/{point_id}/completed": day,
    "/v1/orgs/{org_id}/sales/points/{point_id}/tags": {
      tags: [
        { id: "t1", name: "Regular guest" },
        { id: "t2", name: "Staff" },
      ],
    },
  });
}

/** The query of the latest request for the day. */
function lastQuery(get: ReturnType<typeof stub>) {
  const calls = get.mock.calls.filter(
    (c) =>
      (c[0] as string) ===
      "/v1/orgs/{org_id}/sales/points/{point_id}/completed",
  );
  const last = calls[calls.length - 1] as unknown as [
    string,
    { params: { query: Record<string, unknown> } },
  ];
  return last[1].params.query;
}

const rowOf = (n: string) =>
  screen
    .getAllByRole("row")
    .find(
      (r) => within(r).queryAllByRole("cell")[0]?.textContent === n,
    ) as HTMLElement;

test("what the day brought above the list, and a row for each order", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/sales/completed", { sales: true });
  const summary = await screen.findByRole("region", { name: "Sales" });
  await scrollsInBlock(screen.getByRole("table"));
  pinnedOnPhone(screen.getByRole("textbox", { name: "Number" }));
  within(summary).getAllByText("195.90");
  within(summary).getByText("31");
  within(summary).getAllByText("42.10");
  within(summary).getAllByText("139.30");
  within(summary).getAllByText("14.50");
  const time = formatTime(new Date("2026-12-01T10:38:00Z"), "en-GB");
  const row = rowOf("13");
  within(row).getByText(time);
  within(row).getByText("Flat white, 2 × Croissant");
  within(row).getByText("On site");
  within(row).getByText("Card");
  within(row).getByText("8.80");
  within(rowOf("12")).getByText("Regular guest");
  within(rowOf("11")).getByText("Beans, 250 g");
  within(rowOf("11")).getByText("Delivery");
  within(rowOf("11")).getByText("Partly refunded");
  // A delivery that has ended says how (#1368).
  within(rowOf("11")).getByText("Delivered");
});

test("today by default; the arrows, the number and the filters ask for what is shown", async () => {
  const get = stub();
  renderAt("/orgs/o1/points/m1/sales/completed", { sales: true });
  await screen.findByRole("region", { name: "Sales" });
  expect(lastQuery(get)).toEqual({});
  fireEvent.click(screen.getByRole("button", { name: "Previous day" }));
  const yesterday = new Date(`${today}T00:00:00Z`);
  yesterday.setUTCDate(yesterday.getUTCDate() - 1);
  await waitFor(() =>
    expect(lastQuery(get).date).toBe(yesterday.toISOString().slice(0, 10)),
  );
  fireEvent.click(screen.getByRole("button", { name: "Next day" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Number" }), {
    target: { value: "12" },
  });
  const selects = (name: string) =>
    screen.getAllByRole("combobox", { name })[0] as HTMLElement;
  // The tags are the organisation's, with search; the type and the payment are short lists.
  expect(selects("Tags")).toBeInstanceOf(HTMLInputElement);
  expect(selects("Type")).toBeInstanceOf(HTMLButtonElement);
  expect(selects("Payment")).toBeInstanceOf(HTMLButtonElement);
  await choose(selects("Type"), "Takeaway");
  await choose(selects("Payment"), "Cash");
  await chooseWithSearch(selects("Tags"), "Staff");
  await waitFor(() =>
    expect(lastQuery(get)).toEqual({
      date: today,
      number: 12,
      type: "takeaway",
      payment: "cash",
      tag_id: "t2",
    }),
  );
});

test("the day is chosen from the calendar", async () => {
  const get = stub();
  renderAt("/orgs/o1/points/m1/sales/completed", { sales: true });
  await screen.findByRole("region", { name: "Sales" });
  const first = `${today.slice(0, 7)}-01`;
  fireEvent.click(
    screen.getByRole("button", {
      name: new Intl.DateTimeFormat("en-GB", {
        day: "numeric",
        month: "short",
        year: "numeric",
        timeZone: "UTC",
      }).format(new Date(`${today}T00:00:00Z`)),
    }),
  );
  const calendar = await screen.findByRole("dialog", { name: "Choose a day" });
  fireEvent.click(
    within(calendar).getByRole("button", {
      name: new Intl.DateTimeFormat("en-GB", {
        weekday: "long",
        day: "numeric",
        month: "long",
        year: "numeric",
        timeZone: "UTC",
      }).format(new Date(`${first}T00:00:00Z`)),
    }),
  );
  await waitFor(() => expect(lastQuery(get).date).toBe(first));
});

test("a row opens the order", async () => {
  stub();
  const router = renderAt("/orgs/o1/points/m1/sales/completed", {
    sales: true,
  });
  await screen.findByRole("region", { name: "Sales" });
  fireEvent.click(rowOf("12"));
  await waitFor(() => expect(router.state.location.search).toBe("?order=s12"));
});

test("in Russian the filters and the statuses follow the glossary", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub();
  renderAt("/orgs/o1/points/m1/sales/completed", { sales: true });
  await screen.findByRole("region", { name: "Продажи" });
  const [payment, tags] = ["Оплата", "Маркеры"].map(
    (name) => screen.getAllByRole("combobox", { name })[0] as HTMLElement,
  );
  expect(shown(payment as HTMLElement)).toBe("Все оплаты");
  expect(shown(tags as HTMLElement)).toBe("Все маркеры");
  screen.getAllByText("Частично возвращён");
  screen.getAllByText("Доставлен");
  screen.getAllByText("Доставка");
});

test("Refunded on a row; on a phone a card opens the order too", async () => {
  stub();
  const router = renderAt("/orgs/o1/points/m1/sales/completed", {
    sales: true,
  });
  await screen.findByRole("region", { name: "Sales" });
  within(rowOf("9")).getByText("Refunded");
  fireEvent.click(screen.getByRole("button", { name: "Open order 9" }));
  await waitFor(() => expect(router.state.location.search).toBe("?order=s9"));
});

test("without sales.edit the tags offered are those the day's orders carry", async () => {
  const get = stub({ ...gedimino, edit: false });
  renderAt("/orgs/o1/points/m1/sales/completed", { sales: true });
  await screen.findByRole("region", { name: "Sales" });
  const tags = screen.getAllByRole("combobox", {
    name: "Tags",
  })[0] as HTMLElement;
  expect(choices(tags)).toEqual(["All tags", "Regular guest", "Instagram"]);
  expect(
    get.mock.calls.some(
      (c) =>
        (c[0] as string) === "/v1/orgs/{org_id}/sales/points/{point_id}/tags",
    ),
  ).toBe(false);
});

test("a number past the largest there can be matches nothing and is not asked for", async () => {
  const get = stub();
  renderAt("/orgs/o1/points/m1/sales/completed", { sales: true });
  await screen.findByRole("region", { name: "Sales" });
  fireEvent.change(screen.getByRole("textbox", { name: "Number" }), {
    target: { value: "2000000" },
  });
  await screen.findByText("Nothing was completed this day");
  expect(lastQuery(get).number).toBeUndefined();
});

test("how a shipment ended, of a guest's order and of one for a point (#1368)", async () => {
  const get = stub();
  const base = get.getMockImplementation() as (
    path: string,
    init: unknown,
  ) => Promise<unknown>;
  const [received] = day.point_orders;
  const delivery = day.orders[2] as Record<string, unknown>;
  get.mockImplementation((async (path: string, init: unknown) =>
    path === "/v1/orgs/{org_id}/sales/points/{point_id}/completed"
      ? {
          data: {
            ...day,
            orders: [
              {
                ...delivery,
                id: "s21",
                number: 21,
                refunded: undefined,
                shipment_status: "not_accepted",
              },
              {
                ...delivery,
                id: "s22",
                number: 22,
                refunded: undefined,
                shipment_status: "cancelled",
              },
            ],
            point_orders: [
              { ...received, id: "k23", number: 23 },
              {
                ...received,
                id: "k24",
                number: 24,
                shipment_status: "cancelled",
              },
            ],
          },
          error: undefined,
          response: new Response(),
        }
      : base(path, init)) as never);
  renderAt("/orgs/o1/points/m1/sales/completed", { sales: true });
  await screen.findByRole("region", { name: "Sales" });
  within(rowOf("21")).getByText("Not accepted");
  within(rowOf("22")).getByText("Shipment cancelled");
  within(rowOf("23")).getByText("Received");
  within(rowOf("24")).getByText("Shipment cancelled");
});

test("an address with a day and filters opens the same view", async () => {
  const get = stub();
  renderAt(
    "/orgs/o1/points/m1/sales/completed?day=2026-11-30&number=12&type=takeaway&payment=cash&tag=t2",
    { sales: true },
  );
  await screen.findByRole("region", { name: "Sales" });
  expect(lastQuery(get)).toEqual({
    date: "2026-11-30",
    number: 12,
    type: "takeaway",
    payment: "cash",
    tag_id: "t2",
  });
  screen.getByRole("button", { name: "30 Nov 2026" });
});

test("an order for a point: For and its name, dashes, how far its shipment got; one cancelled says so; it opens (#1367)", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [{ point_id: "m1", rights: ["point.sales.edit"] }],
    },
    "/v1/orgs/{org_id}/sales/points": { points: [gedimino] },
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders": {
      orders: [],
      point_orders: [],
      count: 0,
    },
    "/v1/orgs/{org_id}/sales/points/{point_id}/completed": day,
  });
  const router = renderAt("/orgs/o1/points/m1/sales/completed", {
    sales: true,
  });
  const table = await screen.findByRole("table");
  const row = (text: string) =>
    within(table).getByText(text).closest("tr") as HTMLElement;
  within(row("For Užupio 3")).getByText("Croissant 12 pcs");
  within(row("For Užupio 3")).getByText("Received");
  expect(within(row("For Užupio 3")).getAllByText("\u2014")).toHaveLength(2);
  within(row("For Pilies 4")).getByText("Cancelled");
  // The latest first, guests' and points' together.
  const numbers = within(table)
    .getAllByRole("row")
    .slice(1)
    .map((r) => r.querySelector("td")?.textContent);
  expect(numbers.slice(-2)).toEqual(["7", "6"]);
  fireEvent.click(row("For Užupio 3"));
  await waitFor(() =>
    expect(router.state.location.search).toBe("?point_order=k7"),
  );
});
