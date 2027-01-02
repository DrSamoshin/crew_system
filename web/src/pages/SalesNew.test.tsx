import { onlineManager } from "@tanstack/react-query";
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
import { onPhone, pinnedOnPhone, pinnedToBottom } from "../test/block";
import { renderAt, stubGet } from "../test/render";
import { chooseWithSearch } from "../test/select";
import { lineCents, priceOrder } from "./SalesNew";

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

// New order in Sales (#1129): the till — tiles, the order beside them, the type and the payment.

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
  shipment: false,
  edit: true,
};
const products = [
  {
    id: "p1",
    name: "Cappuccino",
    base_unit: "pcs",
    category_id: "c1",
    category_name: "Coffee",
    price: "3.20",
  },
  {
    id: "p2",
    name: "Filter coffee",
    base_unit: "pcs",
    category_id: "c1",
    category_name: "Coffee",
    price: "3.00",
  },
  {
    id: "p3",
    name: "Beans",
    base_unit: "g",
    category_id: "c2",
    category_name: "Beans",
    price: "30.00",
  },
];

const yesterday = {
  id: "d1",
  name: "Yesterday's",
  kind: "percent",
  value: "20.00",
};
const staff = { id: "d2", name: "Staff", kind: "percent", value: "50.00" };
const ownCup = { id: "d3", name: "Own cup", kind: "amount", value: "1.00" };

function stub(point: unknown = gedimino, more: Record<string, unknown> = {}) {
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
    "/v1/orgs/{org_id}/sales/points/{point_id}/products": { products },
    "/v1/orgs/{org_id}/sales/points/{point_id}/discounts": {
      discounts: [yesterday, staff, ownCup],
    },
    "/v1/orgs/{org_id}/sales/points/{point_id}/tags": {
      tags: [
        { id: "t1", name: "Regular guest" },
        { id: "t2", name: "No sugar" },
      ],
    },
    ...more,
  });
}

function posted(number = 15) {
  return vi.spyOn(client, "POST").mockResolvedValue({
    data: { number },
    error: undefined,
    response: new Response(),
  } as never);
}

/** The window New order, named with the point; null while it is closed. */
const till = () =>
  screen.queryByRole("dialog", { name: "New order Gedimino 12" });
const order = () => screen.getByRole("complementary", { name: "Order" });
const tile = (name: string) =>
  screen
    .getByText(name, { selector: "button span" })
    .closest("button") as HTMLElement;

test("a line's sum is rounded half up to cents, by weight per kilogram", () => {
  expect(lineCents("3.20", "2")).toBe(640);
  expect(lineCents("30.00", "0.25")).toBe(750);
  expect(lineCents("2.65", "0.5")).toBe(133);
});

test("tiles with the name and the price; a search and the categories narrow them", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  within(tile("Cappuccino")).getByText("3.20");
  const categories = screen.getByRole("group", { name: "Categories" });
  expect(
    within(categories)
      .getAllByRole("button")
      .map((b) => b.textContent),
  ).toEqual(["All", "Coffee", "Beans"]);
  fireEvent.click(within(categories).getByRole("button", { name: "Beans" }));
  expect(screen.queryByText("Cappuccino")).toBeNull();
  screen.getByText("Beans", { selector: "button span" });
  fireEvent.click(within(categories).getByRole("button", { name: "All" }));
  fireEvent.change(screen.getByRole("searchbox", { name: "Search by name" }), {
    target: { value: "filt" },
  });
  expect(screen.queryByText("Cappuccino")).toBeNull();
  screen.getByText("Filter coffee", { selector: "button span" });
});

test("a tap adds one, the next one more; Take payment waits for the payment, writes the order and closes the window", async () => {
  stub();
  const post = posted(15);
  const router = renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  // The type at the top of the order, the first chosen.
  const type = within(order()).getByRole("radiogroup", { name: "Type" });
  expect(
    within(type)
      .getByRole("radio", { name: "On site" })
      .getAttribute("aria-checked"),
  ).toBe("true");
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(tile("Filter coffee"));
  within(tile("Cappuccino")).getByText("× 2");
  within(order()).getByText("6.40");
  within(order()).getByText("9.40");
  // Nothing is chosen beforehand, and the two buttons wait for it.
  const take = within(order()).getByRole("button", { name: "Take payment" });
  const both = within(order()).getByRole("button", {
    name: "Paid and completed",
  });
  expect((take as HTMLButtonElement).disabled).toBe(true);
  expect((both as HTMLButtonElement).disabled).toBe(true);
  const payment = within(order()).getByRole("radiogroup", { name: "Payment" });
  expect(
    within(payment)
      .getAllByRole("radio")
      .some((r) => r.getAttribute("aria-checked") === "true"),
  ).toBe(false);
  fireEvent.click(within(order()).getByRole("radio", { name: "Takeaway" }));
  fireEvent.click(within(payment).getByRole("radio", { name: "Card" }));
  expect((take as HTMLButtonElement).disabled).toBe(false);
  fireEvent.click(take);
  await screen.findByText("Order 15 is paid");
  expect(post).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders",
    {
      params: { path: { org_id: "o1", point_id: "m1" } },
      body: {
        type: "takeaway",
        payment_method: "card",
        lines: [
          { product_id: "p1", quantity: "2", unit: "pcs" },
          { product_id: "p2", quantity: "1", unit: "pcs" },
        ],
      },
    },
  );
  // The window is closed over In progress; the next order begins with the button, empty, and the message goes.
  await waitFor(() => expect(till()).toBeNull());
  expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/sales");
  expect(router.state.location.search).toBe("");
  fireEvent.click(screen.getByRole("button", { name: "New order" }));
  await screen.findByText("Cappuccino");
  expect(screen.queryByText("Order 15 is paid")).toBeNull();
  within(order()).getByText("Tap a product to add it");
  expect(
    within(order())
      .getByRole("radio", { name: "On site" })
      .getAttribute("aria-checked"),
  ).toBe("true");
  expect(within(tile("Cappuccino")).queryByText("× 2")).toBeNull();
});

/** The buttons at the bottom of the order, from the top down. */
const buttonsOf = (panel: HTMLElement, main: string) =>
  Array.from(
    within(panel).getByRole("button", { name: main }).parentElement?.children ??
      [],
  ).map((b) => b.textContent);

test("the main button stands above the other, on a desktop and on a phone; a delivery has it alone (#1382)", async () => {
  stub({ ...gedimino, shipment: true });
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  const both = ["Take payment", "Paid and completed"];
  expect(buttonsOf(order(), "Take payment")).toEqual(both);
  // One column, and as tall as on a phone.
  const take = within(order()).getByRole("button", { name: "Take payment" });
  expect(take.parentElement?.className).toContain("grid");
  expect(take.parentElement?.className).not.toContain("grid-cols");
  for (const button of Array.from(take.parentElement?.children ?? [])) {
    expect(button.className).toContain("h-11");
  }
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(
    screen.getByRole("button", { name: "1 · 3.20 — to the order" }),
  );
  const page = await screen.findByRole("dialog", { name: "Order" });
  expect(buttonsOf(page, "Take payment")).toEqual(both);
  fireEvent.click(within(page).getByRole("radio", { name: "Delivery" }));
  expect(buttonsOf(page, "Take payment")).toEqual(["Take payment"]);
  expect(buttonsOf(order(), "Take payment")).toEqual(["Take payment"]);
});

test("For a point: Open the order stands above Open and complete (#1382)", async () => {
  await forAPoint();
  fireEvent.click(within(order()).getByRole("radio", { name: "For a point" }));
  expect(buttonsOf(order(), "Open the order")).toEqual([
    "Open the order",
    "Open and complete",
  ]);
});

test("minus at one takes the line away; plus adds one", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(
    within(order()).getByRole("button", { name: "More: Cappuccino" }),
  );
  expect(within(order()).getAllByText("6.40")).toHaveLength(2);
  fireEvent.click(
    within(order()).getByRole("button", { name: "Less: Cappuccino" }),
  );
  expect(within(order()).getAllByText("3.20")).toHaveLength(2);
  fireEvent.click(
    within(order()).getByRole("button", { name: "Less: Cappuccino" }),
  );
  within(order()).getByText("Tap a product to add it");
});

test("a product sold by weight asks its quantity; Paid and completed writes and completes", async () => {
  stub();
  const post = posted(16);
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  fireEvent.click(tile("Beans"));
  const dialog = await screen.findByRole("dialog", { name: "How much" });
  fireEvent.change(within(dialog).getByLabelText("Quantity, kg"), {
    target: { value: "0,25" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));
  await waitFor(() =>
    expect(screen.queryByRole("dialog", { name: "How much" })).toBeNull(),
  );
  within(order()).getByText("250 g");
  expect(within(order()).getAllByText("7.50").length).toBeGreaterThan(0);
  fireEvent.click(within(order()).getByRole("radio", { name: "Cash" }));
  fireEvent.click(
    within(order()).getByRole("button", { name: "Paid and completed" }),
  );
  await screen.findByText("Order 16 is paid");
  expect(post).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders",
    {
      params: { path: { org_id: "o1", point_id: "m1" } },
      body: {
        type: "on_site",
        payment_method: "cash",
        lines: [{ product_id: "p3", quantity: "0.25", unit: "kg" }],
        complete: true,
      },
    },
  );
});

test("a point that sells only to go has Takeaway chosen; on a phone the bar says how many and the sum", async () => {
  stub({ ...gedimino, on_site: false });
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  const type = within(order()).getByRole("radiogroup", { name: "Type" });
  expect(
    within(type)
      .getAllByRole("radio")
      .map((r) => r.textContent),
  ).toEqual(["Takeaway"]);
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(tile("Filter coffee"));
  fireEvent.click(
    screen.getByRole("button", { name: "3 · 9.40 — to the order" }),
  );
  const page = await screen.findByRole("dialog", { name: "Order" });
  within(page).getByRole("button", { name: "Take payment" });
});

test("in Russian the till follows the glossary", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub();
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  const panel = screen.getByRole("complementary", { name: "Заказ" });
  within(panel).getByRole("radio", { name: "На месте" });
  within(panel).getByRole("radio", { name: "С собой" });
  within(panel).getByRole("radio", { name: "Наличные" });
  within(panel).getByRole("radio", { name: "Карта" });
  within(panel).getByRole("radio", { name: "Перевод" });
  within(panel).getByRole("button", { name: "Оплатить" });
  within(panel).getByRole("button", { name: "Оплатить и выдать" });
});

test("discounts are counted as the server counts them", () => {
  const pct = { id: "d", name: "", kind: "percent", value: "20.00" } as const;
  const sum = { id: "d", name: "", kind: "amount", value: "0.30" } as const;
  expect(
    priceOrder([
      { price: "3.60", quantity: "1", discount: pct },
      { price: "3.00", quantity: "1", discount: sum },
      { price: "0.20", quantity: "1", discount: sum },
    ]),
  ).toEqual([
    { gross: 360, total: 288 },
    { gross: 300, total: 270 },
    { gross: 20, total: 0 },
  ]);
  // A sum on the order is shared by the lines' grosses, the last taking what is left.
  expect(
    priceOrder(
      [
        { price: "3.20", quantity: "2" },
        { price: "3.00", quantity: "1" },
      ],
      { id: "d", name: "", kind: "amount", value: "1.00" },
    ),
  ).toEqual([
    { gross: 640, total: 572 },
    { gross: 300, total: 268 },
  ]);
});

test("a line's discount opens the list and shows its name, the old sum struck through and the new one", async () => {
  stub();
  const post = posted(17);
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(tile("Filter coffee"));
  fireEvent.click(
    within(order()).getByRole("button", { name: "Discount: Cappuccino" }),
  );
  const list = await screen.findByRole("dialog", {
    name: "Discount on Cappuccino",
  });
  within(list).getByRole("button", { name: "No discount" });
  within(list).getByRole("button", { name: /^Own cup\s*1\.00$/ });
  fireEvent.click(
    within(list).getByRole("button", { name: /^Yesterday's\s*20%$/ }),
  );
  within(order()).getByText("Yesterday's, 20%");
  within(order()).getByText("5.12");
  expect(within(order()).getByText("6.40").tagName).toBe("S");
  within(order()).getByText("8.12");
  // Tags, any number, and a comment.
  fireEvent.click(within(order()).getByRole("button", { name: "No sugar" }));
  fireEvent.click(
    within(order()).getByRole("button", { name: "Regular guest" }),
  );
  fireEvent.change(within(order()).getByRole("textbox", { name: "Comment" }), {
    target: { value: " Extra hot " },
  });
  fireEvent.click(within(order()).getByRole("radio", { name: "Cash" }));
  fireEvent.click(
    within(order()).getByRole("button", { name: "Take payment" }),
  );
  await screen.findByText("Order 17 is paid");
  expect(post).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders",
    {
      params: { path: { org_id: "o1", point_id: "m1" } },
      body: {
        type: "on_site",
        payment_method: "cash",
        lines: [
          { product_id: "p1", quantity: "2", unit: "pcs", discount_id: "d1" },
          { product_id: "p2", quantity: "1", unit: "pcs" },
        ],
        tag_ids: ["t2", "t1"],
        comment: "Extra hot",
      },
    },
  );
});

test("Discount on the order gives one to every line, in place of theirs", async () => {
  stub();
  const post = posted(18);
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(tile("Filter coffee"));
  fireEvent.click(
    within(order()).getByRole("button", { name: "Discount: Cappuccino" }),
  );
  fireEvent.click(
    within(
      await screen.findByRole("dialog", { name: "Discount on Cappuccino" }),
    ).getByRole("button", { name: /^Yesterday's\s*20%$/ }),
  );
  fireEvent.click(
    within(order()).getByRole("button", { name: "Discount on the order" }),
  );
  fireEvent.click(
    within(
      await screen.findByRole("dialog", { name: "Discount on the order" }),
    ).getByRole("button", { name: /^Staff\s*50%$/ }),
  );
  expect(within(order()).getAllByText("Staff, 50%")).toHaveLength(2);
  within(order()).getByText("1.60");
  within(order()).getByText("1.50");
  within(order()).getByText("3.10");
  fireEvent.click(within(order()).getByRole("radio", { name: "Card" }));
  fireEvent.click(
    within(order()).getByRole("button", { name: "Take payment" }),
  );
  await screen.findByText("Order 18 is paid");
  expect(post).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders",
    {
      params: { path: { org_id: "o1", point_id: "m1" } },
      body: {
        type: "on_site",
        payment_method: "card",
        lines: [
          { product_id: "p1", quantity: "1", unit: "pcs" },
          { product_id: "p2", quantity: "1", unit: "pcs" },
        ],
        discount_id: "d2",
      },
    },
  );
});

test("Delivery at a point with Shipment on adds the guest, the day and the price; it has Take payment and no Paid and completed", async () => {
  stub({ ...gedimino, shipment: true });
  const post = posted(19);
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  const type = within(order()).getByRole("radiogroup", { name: "Type" });
  expect(
    within(type)
      .getAllByRole("radio")
      .map((r) => r.textContent),
  ).toEqual(["On site", "Takeaway", "Delivery", "For a point"]);
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(within(type).getByRole("radio", { name: "Delivery" }));
  expect(
    within(order()).queryByRole("button", { name: "Paid and completed" }),
  ).toBeNull();
  const take = within(order()).getByRole("button", { name: "Take payment" });
  fireEvent.click(within(order()).getByRole("radio", { name: "Transfer" }));
  // It waits for the guest.
  expect((take as HTMLButtonElement).disabled).toBe(true);
  const field = (name: string, value: string) =>
    fireEvent.change(within(order()).getByLabelText(name), {
      target: { value },
    });
  // The day is tomorrow until changed.
  const next = new Date();
  next.setDate(next.getDate() + 1);
  expect(
    (within(order()).getByLabelText("Day") as HTMLInputElement).value,
  ).toBe(next.toLocaleDateString("sv"));
  field("Name", "Mantas Ž.");
  field("Telephone", "+370 612 04417");
  field("Address", "Pylimo 21-8, Vilnius");
  field("Day", "2027-01-02");
  expect((take as HTMLButtonElement).disabled).toBe(true);
  field("Delivery price", "5,00");
  expect((take as HTMLButtonElement).disabled).toBe(false);
  // The delivery price is in what is to pay.
  within(order()).getByText("8.20");
  fireEvent.click(take);
  await screen.findByText("Order 19 is paid");
  expect(post).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders",
    {
      params: { path: { org_id: "o1", point_id: "m1" } },
      body: {
        type: "shipment",
        payment_method: "transfer",
        lines: [{ product_id: "p1", quantity: "1", unit: "pcs" }],
        delivery: {
          guest_name: "Mantas Ž.",
          guest_phone: "+370 612 04417",
          guest_address: "Pylimo 21-8, Vilnius",
          needed_on: "2027-01-02",
          delivery_price: "5.00",
        },
      },
    },
  );
});

test("in Russian Delivery follows the glossary", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub({ ...gedimino, shipment: true });
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  fireEvent.click(
    within(screen.getByRole("complementary", { name: "Заказ" })).getByRole(
      "radio",
      { name: "Доставка" },
    ),
  );
  screen.getByLabelText("Стоимость доставки");
});

test("on a phone a delivery's order page has Take payment and no Paid and completed", async () => {
  stub({ ...gedimino, shipment: true });
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(within(order()).getByRole("radio", { name: "Delivery" }));
  fireEvent.click(
    screen.getByRole("button", { name: "1 · 3.20 — to the order" }),
  );
  const page = await screen.findByRole("dialog", { name: "Order" });
  within(page).getByRole("button", { name: "Take payment" });
  expect(
    within(page).queryByRole("button", { name: "Paid and completed" }),
  ).toBeNull();
});

test("a delivery's day is the point's tomorrow (#1210)", async () => {
  // 12:00 UTC on 31 Dec is 02:00 on 1 Jan at UTC+14: the point's tomorrow is 2 Jan, whatever the device's.
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-31T12:00:00Z"));
  try {
    stub({ ...gedimino, shipment: true, timezone: "Pacific/Kiritimati" });
    renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
    await screen.findByText("Cappuccino");
    fireEvent.click(
      within(
        within(order()).getByRole("radiogroup", { name: "Type" }),
      ).getByRole("radio", { name: "Delivery" }),
    );
    expect(
      (within(order()).getByLabelText("Day") as HTMLInputElement).value,
    ).toBe("2027-01-02");
  } finally {
    vi.useRealTimers();
  }
});

test("the products scroll under the search and the categories, and the order stays in view", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  const list = await screen.findByRole("list", { name: "Products" });
  expect(list.className.split(" ")).toContain("md:overflow-y-auto");
  expect(
    list.contains(screen.getByRole("searchbox", { name: "Search by name" })),
  ).toBe(false);
  // What is above To pay scrolls, the payment does not.
  const above = within(order())
    .getByRole("textbox", { name: "Comment" })
    .closest('[class*="md:overflow-y-auto"]') as HTMLElement;
  expect(
    above.contains(
      within(order()).getByRole("button", { name: "Take payment" }),
    ),
  ).toBe(false);
  // The list of discounts stands over the window, so that this block does not cut it.
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(
    within(order()).getByRole("button", { name: "Discount: Cappuccino" }),
  );
  const discounts = await screen.findByRole("dialog", {
    name: "Discount on Cappuccino",
  });
  expect(discounts.style.position).toBe("fixed");
});

test("on a phone the products scroll with the page under the search and the categories", async () => {
  onPhone();
  stub();
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  const list = await screen.findByRole("list", { name: "Products" });
  expect(list.style.maxHeight).toBe("");
  const search = screen.getByRole("searchbox", { name: "Search by name" });
  expect(pinnedOnPhone(search)).toBe(
    pinnedOnPhone(screen.getByRole("group", { name: "Categories" })),
  );
});

// The window over the tab (#1366).

const day = {
  date: "2026-12-31",
  sum: "0.00",
  count: 0,
  cash: "0.00",
  card: "0.00",
  transfer: "0.00",
  orders: [],
  point_orders: [],
};

/** The close button of the window; the other one is the phone's. */
const cross = () =>
  within(till() as HTMLElement).getAllByRole("button", {
    name: "Close",
  })[0] as HTMLElement;

test("it opens over Completed, keeps its filters, and after the order is written the day is read again", async () => {
  const get = stub();
  const answer = get.getMockImplementation() as unknown as (
    path: string,
  ) => Promise<unknown>;
  get.mockImplementation((async (path: string) =>
    path.endsWith("/completed")
      ? { data: day, error: undefined, response: new Response() }
      : answer(path)) as never);
  const post = posted(20);
  const router = renderAt("/orgs/o1/points/m1/sales/completed?type=takeaway", {
    sales: true,
  });
  await screen.findByText("Nothing was completed this day");
  const asked = () =>
    (get.mock.calls as unknown as [string][]).filter(([path]) =>
      path.endsWith("/completed"),
    ).length;
  const before = asked();
  fireEvent.click(await screen.findByRole("button", { name: "New order" }));
  await screen.findByText("Cappuccino");
  expect(router.state.location.pathname).toBe(
    "/orgs/o1/points/m1/sales/completed",
  );
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(within(order()).getByRole("radio", { name: "Card" }));
  fireEvent.click(
    within(order()).getByRole("button", { name: "Paid and completed" }),
  );
  await screen.findByText("Order 20 is paid");
  expect(post).toHaveBeenCalledTimes(1);
  await waitFor(() => expect(till()).toBeNull());
  expect(router.state.location.pathname).toBe(
    "/orgs/o1/points/m1/sales/completed",
  );
  expect(router.state.location.search).toBe("?type=takeaway");
  await waitFor(() => expect(asked()).toBeGreaterThan(before));
});

test("a refused order stays in the window with everything in it, and it says why", async () => {
  stub();
  vi.spyOn(client, "POST").mockResolvedValue({
    data: undefined,
    error: { code: "something_went_wrong" },
    response: new Response(null, { status: 500 }),
  } as never);
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(within(order()).getByRole("radio", { name: "Card" }));
  fireEvent.click(
    within(order()).getByRole("button", { name: "Take payment" }),
  );
  await within(order()).findByRole("alert");
  within(tile("Cappuccino")).getByText("× 1");
  expect(
    within(order())
      .getByRole("radio", { name: "Card" })
      .getAttribute("aria-checked"),
  ).toBe("true");
});

test("empty it closes at once, by the cross and by Escape; a press beside it does nothing", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  const scrim = screen.getByTestId("scrim");
  fireEvent.mouseDown(scrim);
  fireEvent.click(scrim);
  expect(till()).not.toBeNull();
  fireEvent.click(cross());
  await waitFor(() => expect(till()).toBeNull());
  fireEvent.click(screen.getByRole("button", { name: "New order" }));
  await screen.findByText("Cappuccino");
  fireEvent.keyDown(document, { key: "Escape" });
  await waitFor(() => expect(till()).toBeNull());
});

test.each([
  ["Requests", "/requests", "No new requests"],
  ["In progress", "", "Nothing is in progress"],
  ["Shipments", "/shipments", "Nothing waits to leave or is on the way"],
  ["Completed", "/completed", "Nothing was completed this day"],
])(
  "opened and closed twice over %s, it leaves what the tab shows there once (#1384)",
  async (_, tab, shown) => {
    const at = "/v1/orgs/{org_id}/sales/points/{point_id}";
    stub(
      { ...gedimino, shipment: true },
      {
        [`${at}/requests`]: { requests: [] },
        [`${at}/shipments`]: { timezone: "UTC", shipments: [] },
        [`${at}/completed`]: day,
      },
    );
    renderAt(`/orgs/o1/points/m1/sales${tab}`, { sales: true });
    await screen.findByText(shown);
    for (let time = 0; time < 2; time++) {
      fireEvent.click(screen.getByRole("button", { name: "New order" }));
      await screen.findByText("Cappuccino");
      fireEvent.click(cross());
      await waitFor(() => expect(till()).toBeNull());
      expect(screen.getAllByText(shown)).toHaveLength(1);
    }
  },
);

test("at another point the window starts afresh (#1384)", async () => {
  const pilies = { ...gedimino, id: "m2", name: "Pilies 4" };
  stub(gedimino, {
    "/v1/orgs/{org_id}/sales/points": { points: [gedimino, pilies] },
  });
  const router = renderAt("/orgs/o1/points/m1/sales?new=1", { sales: true });
  await screen.findByText("Cappuccino");
  fireEvent.click(tile("Cappuccino"));
  within(tile("Cappuccino")).getByText("× 1");
  await act(() => router.navigate("/orgs/o1/points/m2/sales?new=1"));
  await screen.findByRole("dialog", { name: "New order Pilies 4" });
  await screen.findByText("Cappuccino");
  expect(within(tile("Cappuccino")).queryByText("× 1")).toBeNull();
});

test("with products in it the cross and Escape ask whether to drop the order", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  fireEvent.click(tile("Cappuccino"));
  const question = () =>
    screen.queryByRole("dialog", { name: "Drop the order?" });
  fireEvent.click(cross());
  fireEvent.click(
    within(question() as HTMLElement).getByRole("button", {
      name: "Back to the order",
    }),
  );
  expect(question()).toBeNull();
  within(tile("Cappuccino")).getByText("× 1");
  // Escape asks, and once more takes the question away, not the window.
  fireEvent.keyDown(document, { key: "Escape" });
  expect(question()).not.toBeNull();
  fireEvent.keyDown(document, { key: "Escape" });
  expect(question()).toBeNull();
  expect(till()).not.toBeNull();
  fireEvent.click(cross());
  fireEvent.click(
    within(question() as HTMLElement).getByRole("button", {
      name: "Drop the order",
    }),
  );
  await waitFor(() => expect(till()).toBeNull());
});

test("Escape in the list of discounts closes the list alone", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  fireEvent.click(tile("Cappuccino"));
  fireEvent.click(
    within(order()).getByRole("button", { name: "Discount: Cappuccino" }),
  );
  await screen.findByRole("dialog", { name: "Discount on Cappuccino" });
  fireEvent.keyDown(document, { key: "Escape" });
  expect(
    screen.queryByRole("dialog", { name: "Discount on Cappuccino" }),
  ).toBeNull();
  expect(screen.queryByRole("dialog", { name: "Drop the order?" })).toBeNull();
  expect(till()).not.toBeNull();
});

test.each(["sales", "sales/completed"])(
  "on a phone New order is pinned to the bottom of %s",
  async (tab) => {
    onPhone();
    stub();
    renderAt(`/orgs/o1/points/m1/${tab}`, { sales: true });
    pinnedToBottom(await screen.findByRole("button", { name: "New order" }));
  },
);

test("with no connection the order is refused at once and the window stays", async () => {
  stub();
  vi.spyOn(client, "POST").mockRejectedValue(new TypeError("Failed to fetch"));
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  onlineManager.setOnline(false);
  try {
    fireEvent.click(tile("Cappuccino"));
    fireEvent.click(within(order()).getByRole("radio", { name: "Card" }));
    fireEvent.click(
      within(order()).getByRole("button", { name: "Take payment" }),
    );
    await within(order()).findByRole("alert");
    expect(till()).not.toBeNull();
  } finally {
    onlineManager.setOnline(true);
  }
});

test("in Russian the window and its question follow the glossary", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub();
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByText("Cappuccino");
  screen.getByRole("dialog", { name: "Новый заказ Gedimino 12" });
  fireEvent.click(tile("Cappuccino"));
  fireEvent.keyDown(document, { key: "Escape" });
  screen.getByRole("dialog", { name: "Сбросить заказ?" });
});

// For a point (#1367): an order for another point without a request.

const fromStock = {
  points: [
    { id: "m2", name: "Užupio 3" },
    { id: "m3", name: "Pilies 4" },
  ],
  products: [
    {
      id: "p3",
      name: "Beans",
      base_unit: "g",
      category_id: "c2",
      category_name: "Beans",
      available: "12400.0000",
    },
    {
      id: "p9",
      name: "Croissant",
      base_unit: "pcs",
      category_id: "c9",
      category_name: "Bakery",
      available: "4.0000",
    },
  ],
};

/** The window with For a point chosen, at a point with Shipment on. */
async function forAPoint() {
  const get = stub({ ...gedimino, shipment: true, timezone: "UTC" });
  const answer = get.getMockImplementation() as unknown as (
    path: string,
  ) => Promise<unknown>;
  get.mockImplementation(((path: string) =>
    path === "/v1/orgs/{org_id}/sales/points/{point_id}/for-a-point"
      ? Promise.resolve({
          data: fromStock,
          error: undefined,
          response: new Response(),
        })
      : answer(path)) as never);
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
  await screen.findByRole("list", { name: "Products" });
}

test("For a point: tiles of what is kept in stock with how much is available; no discounts, tags and payment", async () => {
  await forAPoint();
  fireEvent.click(within(order()).getByRole("radio", { name: "For a point" }));
  await screen.findByText("4 available");
  screen.getByText("12.4 kg available");
  fireEvent.click(tile("Croissant"));
  within(order()).getByText("1 pc");
  within(order()).getByLabelText("Which point");
  within(order()).getByLabelText("Day");
  within(order()).getByRole("textbox", { name: "Comment" });
  expect(within(order()).queryByText("To pay")).toBeNull();
  expect(
    within(order()).queryByRole("radiogroup", { name: "Payment" }),
  ).toBeNull();
  expect(within(order()).queryByRole("group", { name: "Tags" })).toBeNull();
  expect(within(order()).queryByText(/Discount/)).toBeNull();
});

test.each([
  ["Open the order", false, "Order 15 is open"],
  ["Open and complete", true, "Order 15 is completed"],
] as const)(
  "For a point: %s waits for the point and writes the order",
  async (button, complete, said) => {
    await forAPoint();
    const post = posted();
    fireEvent.click(
      within(order()).getByRole("radio", { name: "For a point" }),
    );
    await screen.findByText("4 available");
    fireEvent.click(tile("Croissant"));
    const write = () => within(order()).getByRole("button", { name: button });
    expect(write().hasAttribute("disabled")).toBe(true);
    await chooseWithSearch(
      within(order()).getByLabelText("Which point"),
      "Pilies 4",
    );
    fireEvent.change(within(order()).getByLabelText("Day"), {
      target: { value: "2026-12-29" },
    });
    fireEvent.click(write());
    await screen.findByText(said);
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/orders",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: {
          type: "shipment",
          customer_point_id: "m3",
          needed_on: "2026-12-29",
          lines: [{ product_id: "p9", quantity: "1", unit: "pcs" }],
          ...(complete && { complete: true }),
        },
      },
    );
    // The window goes with its parameter of the address, a moment after the message.
    await waitFor(() => expect(till()).toBeNull());
  },
);

test("changing the type to For a point keeps what is offered there too and names what is not", async () => {
  await forAPoint();
  fireEvent.click(tile("Beans"));
  const dialog = await screen.findByRole("dialog", { name: /How much/ });
  fireEvent.change(within(dialog).getByLabelText("Quantity, kg"), {
    target: { value: "0.5" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));
  const other = products[0]?.name ?? "";
  fireEvent.click(tile(other));
  fireEvent.click(within(order()).getByRole("radio", { name: "For a point" }));
  await within(order()).findByText(
    `${other} is not offered here and is left out`,
  );
  within(order()).getByText("Beans");
  // Back to a guest it is there again.
  fireEvent.click(within(order()).getByRole("radio", { name: "On site" }));
  within(order()).getByText(other);
  expect(within(order()).queryByText(/is left out/)).toBeNull();
});
