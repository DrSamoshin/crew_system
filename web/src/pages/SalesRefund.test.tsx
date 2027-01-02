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
import { choose } from "../test/select";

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

// The refund of a guest's order (#1135), the mock-up "sales refund": a latte 4.40 and a carrot cake 3.60 taken
// from stock.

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
const line = (o: Record<string, unknown>) => ({
  category_name: "Coffee",
  base_unit: "pcs",
  quantity: "1.0000",
  ...o,
});
const order = {
  id: "s11",
  number: 11,
  date: "2026-12-01",
  type: "on_site",
  status: "completed",
  payment_method: "card",
  paid_on: "2026-12-01",
  paid_at: "2026-12-01T10:24:00Z",
  total: "8.00",
  created_by_name: "Ieva Kazlauskienė",
  created_at: "2026-12-01T10:24:00Z",
  completed_at: "2026-12-01T10:30:00Z",
  lines: [
    line({
      id: "l1",
      product_id: "p1",
      name: "Latte 450 ml",
      unit_price: "4.40",
      total: "4.40",
    }),
    line({
      id: "l3",
      product_id: "p3",
      name: "Carrot cake",
      unit_price: "3.60",
      total: "3.60",
      from_stock: "1.0000",
    }),
  ],
  tags: [],
  comment: "",
  refunds: [],
  refundable: true,
  brings_now: "8.00",
};

function stub(o: unknown = order) {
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
    "/v1/orgs/{org_id}/sales/points": { points: [gedimino] },
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders": {
      orders: [],
      point_orders: [],
      count: 0,
    },
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}": o,
    "/v1/orgs/{org_id}/sales/points/{point_id}/tags": { tags: [] },
  });
}

function posted() {
  return vi.spyOn(client, "POST").mockResolvedValue({
    data: order,
    error: undefined,
    response: new Response(),
  } as never);
}

test("each line with what is left, Lost or Back in stock for what was taken from stock, a reason; the button says the sum", async () => {
  stub();
  const post = posted();
  const router = renderAt("/orgs/o1/points/m1/sales?order=s11&refund=s11", {
    sales: true,
  });
  const dialog = await screen.findByRole("dialog", {
    name: "Refund of order 11",
  });
  // All of what is left to begin with.
  expect(
    (
      within(dialog).getAllByRole("textbox", {
        name: "Give back — Latte 450 ml",
      })[0] as HTMLInputElement
    ).value,
  ).toBe("1");
  // The latte took nothing from stock: it has no choice.
  expect(
    within(dialog).queryAllByRole("combobox", {
      name: "The goods — Latte 450 ml",
    }),
  ).toHaveLength(0);
  within(dialog).getByRole("button", { name: /^Refund .*8\.00/ });

  fireEvent.change(
    within(dialog).getAllByRole("textbox", {
      name: "Give back — Latte 450 ml",
    })[0] as HTMLElement,
    {
      target: { value: "0" },
    },
  );
  await choose(
    within(dialog).getAllByRole("combobox", {
      name: "The goods — Carrot cake",
    })[0] as HTMLElement,
    "Back in stock",
  );
  fireEvent.change(within(dialog).getByRole("textbox", { name: "Reason" }), {
    target: { value: "Dropped" },
  });
  fireEvent.click(
    within(dialog).getByRole("button", { name: /^Refund .*3\.60/ }),
  );
  await waitFor(() => expect(post).toHaveBeenCalled());
  expect(post.mock.calls[0]?.[0]).toBe(
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}/refund",
  );
  expect(post.mock.calls[0]?.[1]).toMatchObject({
    body: {
      lines: [
        { line_id: "l3", quantity: "1", unit: "pcs", back_in_stock: true },
      ],
      method: "card",
      reason: "Dropped",
    },
  });
  // Done, it goes back to the order.
  await waitFor(() => expect(router.state.location.search).toBe("?order=s11"));
});

test("more than is left is refused before sending", async () => {
  stub();
  posted();
  renderAt("/orgs/o1/points/m1/sales?refund=s11", { sales: true });
  const dialog = await screen.findByRole("dialog", {
    name: "Refund of order 11",
  });
  fireEvent.change(
    within(dialog).getAllByRole("textbox", {
      name: "Give back — Latte 450 ml",
    })[0] as HTMLElement,
    {
      target: { value: "2" },
    },
  );
  within(dialog).getByText(/^Latte 450 ml: give back no more than is left/);
  expect(
    (
      within(dialog).getByRole("button", {
        name: /^Refund/,
      }) as HTMLButtonElement
    ).disabled,
  ).toBe(true);
});

test("a delivery gives back its price, whole, as an order to ship", async () => {
  stub({ ...order, type: "shipment", delivery_price: "3.50", total: "11.50" });
  const post = posted();
  renderAt("/orgs/o1/points/m1/sales?refund=s11", { sales: true });
  const dialog = await screen.findByRole("dialog", {
    name: "Refund of order 11",
  });
  const price = within(dialog).getByRole("checkbox", {
    name: /^The delivery price/,
  }) as HTMLInputElement;
  expect(price.checked).toBe(true);
  fireEvent.click(within(dialog).getByRole("radio", { name: "Transfer" }));
  fireEvent.click(
    within(dialog).getByRole("button", { name: /^Refund .*11\.50/ }),
  );
  await waitFor(() => expect(post).toHaveBeenCalled());
  expect(post.mock.calls[0]?.[0]).toBe(
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/refund",
  );
  expect(post.mock.calls[0]?.[1]).toMatchObject({
    body: {
      lines: [
        { product_id: "p1", quantity: "1", unit: "pcs" },
        { product_id: "p3", quantity: "1", unit: "pcs" },
      ],
      delivery: true,
      method: "transfer",
    },
  });
});

test("how the money was given back: the method it was paid by, chosen otherwise when it was (#1364)", async () => {
  stub();
  const post = posted();
  renderAt("/orgs/o1/points/m1/sales?refund=s11", { sales: true });
  const dialog = await screen.findByRole("dialog", {
    name: "Refund of order 11",
  });
  const how = within(dialog).getByRole("radiogroup", {
    name: "How it was given back",
  });
  expect(
    within(how)
      .getAllByRole("radio")
      .map((x) => [x.textContent, x.getAttribute("aria-checked")]),
  ).toEqual([
    ["Cash", "false"],
    ["Card", "true"],
    ["Transfer", "false"],
  ]);
  fireEvent.click(within(how).getByRole("radio", { name: "Cash" }));
  fireEvent.click(
    within(dialog).getByRole("button", { name: /^Refund .*8\.00/ }),
  );
  await waitFor(() => expect(post).toHaveBeenCalled());
  expect(post.mock.calls[0]?.[1]).toMatchObject({ body: { method: "cash" } });
});

test("in Russian", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub();
  renderAt("/orgs/o1/points/m1/sales?refund=s11", { sales: true });
  const dialog = await screen.findByRole("dialog", {
    name: "Возврат заказа 11",
  });
  within(dialog).getByRole("textbox", { name: "Причина" });
  within(
    within(dialog).getByRole("radiogroup", { name: "Как вернули деньги" }),
  ).getByRole("radio", { name: "Карта" });
});

test("back in stock no more than the order took from stock, less what came back already", async () => {
  stub({
    ...order,
    lines: [
      order.lines[0],
      {
        ...order.lines[1],
        quantity: "2.0000",
        total: "7.20",
        from_stock: "3.0000",
      },
    ],
    refunds: [
      {
        id: "r1",
        line_id: "l3",
        product_id: "p3",
        name: "Carrot cake",
        base_unit: "pcs",
        quantity: "1.0000",
        total: "3.60",
        back_in_stock: true,
        date: "2026-12-01",
        refunded_at: "2026-12-01T10:40:00Z",
        refunded_by_name: "Ieva Kazlauskienė",
      },
    ],
  });
  posted();
  renderAt("/orgs/o1/points/m1/sales?refund=s11", { sales: true });
  const dialog = await screen.findByRole("dialog", {
    name: "Refund of order 11",
  });
  // Took 3, 1 came back: 2 may come back, and 2 are left.
  await choose(
    within(dialog).getAllByRole("combobox", {
      name: "The goods — Carrot cake",
    })[0] as HTMLElement,
    "Back in stock",
  );
  expect(within(dialog).queryByText(/^Carrot cake: give back/)).toBeNull();
  // A line whose goods all came back has no choice.
  cleanup();
  stub({
    ...order,
    refunds: [
      {
        id: "r1",
        line_id: "l3",
        product_id: "p3",
        name: "Carrot cake",
        base_unit: "pcs",
        quantity: "1.0000",
        total: "3.60",
        back_in_stock: true,
        date: "2026-12-01",
        refunded_at: "2026-12-01T10:40:00Z",
        refunded_by_name: "Ieva Kazlauskienė",
      },
    ],
  });
  renderAt("/orgs/o1/points/m1/sales?refund=s11", { sales: true });
  const again = await screen.findByRole("dialog", {
    name: "Refund of order 11",
  });
  expect(
    within(again).queryAllByRole("combobox", {
      name: "The goods — Carrot cake",
    }),
  ).toHaveLength(0);
});

test("nothing of a deleted card comes back into stock: its line has no choice, and the money is given back", async () => {
  stub({
    ...order,
    lines: order.lines.map((l) => ({ ...l, card_deleted: true })),
  });
  renderAt("/orgs/o1/points/m1/sales?refund=s11", { sales: true });
  const dialog = await screen.findByRole("dialog", {
    name: "Refund of order 11",
  });
  expect(
    within(dialog).queryAllByRole("combobox", { name: /^The goods/ }),
  ).toHaveLength(0);
  within(dialog).getByRole("button", { name: /^Refund .*8\.00/ });
});
