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
import { lineCents } from "./SalesNew";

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
