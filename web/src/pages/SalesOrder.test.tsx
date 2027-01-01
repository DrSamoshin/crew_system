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

// An order in Sales (#1134): a drawer from a card or a row, with its lines, payment, tags, comment and refunds.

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
  total: "12.50",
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
      unit_price: "4.50",
      total: "3.60",
      discount_id: "d1",
      discount_name: "Yesterday's, 20%",
      discount_amount: "0.90",
    }),
  ],
  tags: [{ id: "t1", name: "Regular guest" }],
  comment: "Table by the window",
  refunds: [
    {
      id: "r1",
      line_id: "l2",
      product_id: "p2",
      name: "V60",
      base_unit: "pcs",
      quantity: "1.0000",
      total: "4.50",
      back_in_stock: false,
      date: "2026-12-01",
      reason: "It was cold",
      method: "cash",
      refunded_at: "2026-12-01T10:40:00Z",
      refunded_by_name: "Ieva Kazlauskienė",
    },
  ],
  refunded: "partly_refunded",
  refundable: true,
  brings_now: "8.00",
  ships_again: false,
};

function stub(o: unknown = order, point: unknown = gedimino) {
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
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}": o,
    "/v1/orgs/{org_id}/sales/points/{point_id}/tags": {
      tags: [
        { id: "t1", name: "Regular guest" },
        { id: "t2", name: "No sugar" },
      ],
    },
  });
}

test("the number, the day and time, the type, who took it; the lines with their discounts; the payment; the refunds", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/sales?order=s11", { sales: true });
  const drawer = await screen.findByRole("dialog", { name: "Order 11" });
  await within(drawer).findByText("Partly refunded");
  within(drawer).getByText(
    `On site · 1 Dec 2026, ${formatTime(new Date("2026-12-01T10:24:00Z"), "en-GB")} · taken by Ieva Kazlauskienė`,
  );
  within(drawer).getByText("Latte 450 ml");
  within(drawer).getByText("Yesterday's, 20%");
  expect(within(drawer).getByText("4.50", { selector: "s" }).tagName).toBe("S");
  within(drawer).getByText(
    `Paid by card, 1 Dec, ${formatTime(new Date("2026-12-01T10:24:00Z"), "en-GB")}`,
  );
  within(drawer).getByText("12.50");
  within(drawer).getByText("V60 × 1");
  within(drawer).getByText("\u22124.50");
  within(drawer).getByText(
    `${formatTime(new Date("2026-12-01T10:40:00Z"), "en-GB")} · Ieva Kazlauskienė · Cash · It was cold`,
  );
});

test("tags and the comment are changed there with sales.edit", async () => {
  stub();
  const put = vi.spyOn(client, "PUT").mockResolvedValue({
    data: order,
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/sales?order=s11", { sales: true });
  const drawer = await screen.findByRole("dialog", { name: "Order 11" });
  fireEvent.click(
    await within(drawer).findByRole("button", { name: "No sugar" }),
  );
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}/tags",
      {
        params: { path: { org_id: "o1", point_id: "m1", order_id: "s11" } },
        body: { tag_ids: ["t1", "t2"], comment: "Table by the window" },
      },
    ),
  );
  const comment = within(drawer).getByRole("textbox", { name: "Comment" });
  fireEvent.change(comment, { target: { value: "By the door" } });
  fireEvent.blur(comment);
  await waitFor(() =>
    expect(put).toHaveBeenLastCalledWith(
      "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}/tags",
      {
        params: { path: { org_id: "o1", point_id: "m1", order_id: "s11" } },
        body: { tag_ids: ["t1"], comment: "By the door" },
      },
    ),
  );
});

test("Refund while something is left to give back opens the refund over the order; closing it goes back (#1135)", async () => {
  stub();
  const router = renderAt("/orgs/o1/points/m1/sales?order=s11", {
    sales: true,
  });
  const drawer = await screen.findByRole("dialog", { name: "Order 11" });
  fireEvent.click(
    await within(drawer).findByRole("button", { name: "Refund" }),
  );
  await waitFor(() =>
    expect(router.state.location.search).toBe("?order=s11&refund=s11"),
  );
  const refund = await screen.findByRole("dialog", {
    name: "Refund of order 11",
  });
  expect(screen.queryByRole("dialog", { name: "Order 11" })).toBeNull();
  fireEvent.click(within(refund).getByRole("button", { name: "Cancel" }));
  await waitFor(() => expect(router.state.location.search).toBe("?order=s11"));
  await screen.findByRole("dialog", { name: "Order 11" });
});

test("nothing left to refund, or a delivery whose shipment has not ended, has no Refund", async () => {
  stub({ ...order, refundable: false });
  renderAt("/orgs/o1/points/m1/sales?order=s11", { sales: true });
  const drawer = await screen.findByRole("dialog", { name: "Order 11" });
  await within(drawer).findByText(/^Paid by card, /);
  expect(within(drawer).queryByRole("button", { name: "Refund" })).toBeNull();
});

test("with sales.view only the tags do not change, the comment is text and there is no Refund", async () => {
  stub(order, { ...gedimino, edit: false });
  renderAt("/orgs/o1/points/m1/sales?order=s11", { sales: true });
  const drawer = await screen.findByRole("dialog", { name: "Order 11" });
  const tag = await within(drawer).findByRole("button", {
    name: "Regular guest",
  });
  expect((tag as HTMLButtonElement).disabled).toBe(true);
  expect(within(drawer).queryByRole("button", { name: "No sugar" })).toBeNull();
  expect(within(drawer).queryByRole("textbox", { name: "Comment" })).toBeNull();
  within(drawer).getByText("Table by the window");
  expect(within(drawer).queryByRole("button", { name: "Refund" })).toBeNull();
});

test("a delivery shows its guest and its price", async () => {
  stub({
    ...order,
    type: "shipment",
    guest_name: "Mantas Ž.",
    guest_phone: "+370 612 04417",
    guest_address: "Pylimo 21-8",
    delivery_price: "5.00",
  });
  renderAt("/orgs/o1/points/m1/sales?order=s11", { sales: true });
  const drawer = await screen.findByRole("dialog", { name: "Order 11" });
  await within(drawer).findByText("Mantas Ž. · +370 612 04417 · Pylimo 21-8");
  within(drawer).getByText("Delivery");
  within(drawer).getByText("5.00");
});

test("in Russian the order follows the glossary", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub();
  renderAt("/orgs/o1/points/m1/sales?order=s11", { sales: true });
  const drawer = await screen.findByRole("dialog", { name: "Заказ 11" });
  await within(drawer).findByText(
    `Оплачено картой, 1 дек., ${formatTime(new Date("2026-12-01T10:24:00Z"), "ru")}`,
  );
  within(drawer).getByText("Возвраты");
  within(drawer).getByText(/ · Наличные · It was cold$/);
  within(drawer).getByRole("button", { name: "Возврат" });
});

test("a delivery whose shipment was cancelled or not accepted has Ship again (#1155)", async () => {
  stub({
    ...order,
    type: "shipment",
    guest_name: "Mantas",
    guest_phone: "+370 600",
    guest_address: "Gedimino 1",
    needed_on: "2026-12-02",
    delivery_price: "3.50",
    ships_again: true,
    shipment_status: "not_accepted",
  });
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: { ...order, type: "shipment", ships_again: false },
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/sales?order=s11", { sales: true });
  const drawer = await screen.findByRole("dialog", { name: "Order 11" });
  await within(drawer).findByText("Not accepted");
  const invalidate = vi.spyOn(QueryClient.prototype, "invalidateQueries");
  fireEvent.click(
    await within(drawer).findByRole("button", { name: "Ship again" }),
  );
  await waitFor(() => expect(post).toHaveBeenCalled());
  // It leaves Completed and stands in Shipments again (#1368).
  for (const list of ["shipments", "completed"]) {
    await waitFor(() =>
      expect(invalidate).toHaveBeenCalledWith({
        queryKey: ["orgs", "o1", "sales", "points", "m1", list],
      }),
    );
  }
  expect(post.mock.calls[0]?.[0]).toBe(
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}/ship-again",
  );
  expect(post.mock.calls[0]?.[1]).toMatchObject({
    params: { path: { org_id: "o1", point_id: "m1", order_id: "s11" } },
  });
  // Shipped again, it waits for the new shipment.
  await waitFor(() =>
    expect(
      within(drawer).queryByRole("button", { name: "Ship again" }),
    ).toBeNull(),
  );
});

test("no Ship again when the answer says it is not shipped again, or with sales.view only (#1155)", async () => {
  stub({ ...order, type: "shipment", ships_again: false });
  renderAt("/orgs/o1/points/m1/sales?order=s11", { sales: true });
  const drawer = await screen.findByRole("dialog", { name: "Order 11" });
  await within(drawer).findByText(/^Paid by card, /);
  expect(
    within(drawer).queryByRole("button", { name: "Ship again" }),
  ).toBeNull();
  cleanup();
  stub(
    { ...order, type: "shipment", ships_again: true },
    { ...gedimino, edit: false },
  );
  renderAt("/orgs/o1/points/m1/sales?order=s11", { sales: true });
  const read = await screen.findByRole("dialog", { name: "Order 11" });
  await within(read).findByText(/^Paid by card, /);
  expect(within(read).queryByRole("button", { name: "Ship again" })).toBeNull();
});

test("the day and time and the refunds' times are on the point's clock (#1210)", async () => {
  // At UTC+14 the order written at 10:24 UTC was written at 00:24 on 2 Dec, its refund at 00:40.
  stub(order, { ...gedimino, timezone: "Pacific/Kiritimati" });
  renderAt("/orgs/o1/points/m1/sales?order=s11", { sales: true });
  const drawer = await screen.findByRole("dialog", { name: "Order 11" });
  await within(drawer).findByText("Partly refunded");
  within(drawer).getByText(
    "On site · 1 Dec 2026, 00:24 · taken by Ieva Kazlauskienė",
  );
  within(drawer).getByText("00:40 · Ieva Kazlauskienė · Cash · It was cold");
});

test("how and when it was paid stand beside the total, on the point's clock, in progress too (#1376)", async () => {
  // Written and paid apart: the moment is the payment's, not the order's. At UTC+14 it is 2 Dec.
  for (const [payment_method, text] of [
    ["cash", "Paid in cash, 2 Dec, 01:05"],
    ["card", "Paid by card, 2 Dec, 01:05"],
    ["transfer", "Paid by transfer, 2 Dec, 01:05"],
  ]) {
    for (const status of ["open", "completed"]) {
      stub(
        { ...order, status, payment_method, paid_at: "2026-12-01T11:05:00Z" },
        { ...gedimino, timezone: "Pacific/Kiritimati" },
      );
      renderAt("/orgs/o1/points/m1/sales?order=s11", { sales: true });
      const drawer = await screen.findByRole("dialog", { name: "Order 11" });
      await within(drawer).findByText(text as string);
      cleanup();
    }
  }
});
