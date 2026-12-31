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
import { onPhone, pinnedOnPhone, scrollsAlone } from "../test/block";
import { renderAt, stubGet } from "../test/render";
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
  });
}

function posted(number = 15) {
  return vi.spyOn(client, "POST").mockResolvedValue({
    data: { number },
    error: undefined,
    response: new Response(),
  } as never);
}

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

test("a tap adds one, the next one more; Take payment waits for the payment, writes the order and empties the form", async () => {
  stub();
  const post = posted(15);
  renderAt("/orgs/o1/points/m1/sales/new", { sales: true });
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
  // The form is empty for the next guest, the first type chosen again.
  within(order()).getByText("Tap a product to add it");
  expect(
    within(order())
      .getByRole("radio", { name: "On site" })
      .getAttribute("aria-checked"),
  ).toBe("true");
  expect(within(tile("Cappuccino")).queryByText("× 2")).toBeNull();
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
  const dialog = await screen.findByRole("dialog");
  fireEvent.change(within(dialog).getByLabelText("Quantity, kg"), {
    target: { value: "0,25" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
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
  const page = await screen.findByRole("dialog");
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
  within(panel).getByRole("button", { name: "Оплатить и завершить" });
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
  // The form empties: no tag chosen, no comment.
  expect(
    within(order())
      .getByRole("button", { name: "No sugar" })
      .getAttribute("aria-pressed"),
  ).toBe("false");
  expect(
    (
      within(order()).getByRole("textbox", {
        name: "Comment",
      }) as HTMLInputElement
    ).value,
  ).toBe("");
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
  ).toEqual(["On site", "Takeaway", "Delivery"]);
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
  // The form empties, the first type chosen again.
  expect(within(order()).queryByLabelText("Name")).toBeNull();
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
  const page = await screen.findByRole("dialog");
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
  await scrollsAlone(list);
  expect(
    list.contains(screen.getByRole("searchbox", { name: "Search by name" })),
  ).toBe(false);
  // The order is no higher than the window: what is above To pay scrolls, the payment does not.
  await waitFor(() => expect(order().style.maxHeight).not.toBe(""));
  const above = within(order())
    .getByRole("textbox", { name: "Comment" })
    .closest('[class*="md:overflow-y-auto"]') as HTMLElement;
  expect(
    above.contains(
      within(order()).getByRole("button", { name: "Take payment" }),
    ),
  ).toBe(false);
  // The list of discounts stands over the page, so that this block does not cut it.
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
