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

// A guest's request in Stock with the sales feature (#1136): written down and acted on with sales.edit, with its
// payment; Accept of an unpaid one asks how it was paid; a paid one has no Decline, no Change and no Cancel.

const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};
const kitchen = {
  id: "m1",
  name: "Kitchen",
  stock: true,
  inventory: true,
  to_stock: true,
};
const guestRequest = (extra: object) => ({
  direction: "to",
  point: { id: "m1", name: "Kitchen" },
  customer: "guest",
  needed_on: "2026-12-02",
  lines: [
    {
      product_id: "p2",
      name: "Cheesecake",
      base_unit: "pcs",
      quantity: "1.0000",
      unit_price: "28.00",
      amount: "28.00",
    },
  ],
  status: "new",
  created_at: "2026-12-01T08:00:00Z",
  guest_phone: "+370 1",
  guest_address: "Pilies 1",
  delivery_price: "5.00",
  ...extra,
});
const requests = {
  requests: [
    guestRequest({ id: "q5", guest_name: "Ruta" }),
    guestRequest({
      id: "q7",
      guest_name: "Jonas",
      status: "accepted",
      order: { id: "o7", number: 7, status: "cancelled" },
      payment_method: "card",
      paid_on: "2026-12-01",
    }),
    guestRequest({
      id: "q8",
      guest_name: "Lina",
      status: "accepted",
      order: { id: "o8", number: 8, status: "open" },
      payment_method: "cash",
      paid_on: "2026-12-01",
    }),
    guestRequest({
      id: "q6",
      guest_name: "Egle",
      payment_method: "cash",
      paid_on: "2026-12-01",
    }),
  ],
};

function stub(rights: string[]) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [{ point_id: "m1", rights }],
    },
    "/v1/orgs/{org_id}/stock/points": [kitchen],
    "/v1/orgs/{org_id}/stock/points/{point_id}/requests": requests,
    "/v1/orgs/{org_id}/stock/points/{point_id}/to-make": {
      date: "2026-12-02",
      products: [],
    },
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": {
      products: [
        {
          product_id: "p2",
          name: "Cheesecake",
          category_name: "Bakery",
          base_unit: "pcs",
          hidden: false,
          on_hand: "1.0000",
          reserved: "0.0000",
          available: "1.0000",
        },
      ],
    },
    "/v1/orgs/{org_id}/stock/points/{point_id}/guest-products": {
      products: [
        { id: "p2", name: "Cheesecake", base_unit: "pcs", price: "28.00" },
      ],
    },
    "/v1/orgs/{org_id}/stock/directory": {
      cards: [],
      categories: [],
      points: [
        { id: "m1", name: "Kitchen", shipment: true },
        { id: "s1", name: "Soho", shipment: true },
      ],
    },
  });
}

const ok = () =>
  ({ data: {}, error: undefined, response: new Response() }) as never;
const flags = {
  stock: true,
  ordersToStock: true,
  shipments: true,
  sales: true,
};
const row = (name: string) =>
  screen
    .getAllByText(name)
    .map((e) => e.closest("tr"))
    .find((r) => r !== null) as HTMLElement;

test("Accept of an unpaid guest's request asks how it was paid; a paid one has only Accept", async () => {
  stub(["point.stock.edit", "point.sales.edit"]);
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/m1/requests", flags);
  await screen.findAllByText("Ruta");
  within(row("Ruta")).getByRole("button", { name: "Decline" });
  within(row("Ruta")).getByRole("button", { name: "Change" });
  within(row("Egle")).getByRole("button", { name: "Accept" });
  for (const name of ["Decline", "Change", "Cancel"]) {
    expect(within(row("Egle")).queryByRole("button", { name })).toBeNull();
  }

  // A paid one accepted whose order was cancelled gets a new order and is never declined.
  within(row("Jonas")).getByRole("button", { name: "Open an order" });
  expect(
    within(row("Jonas")).queryByRole("button", { name: "Decline" }),
  ).toBeNull();
  fireEvent.click(within(row("Ruta")).getByRole("button", { name: "Accept" }));
  const dialog = await screen.findByRole("dialog", {
    name: "How was it paid?",
  });
  const accept = within(dialog).getByRole("button", { name: "Accept" });
  expect((accept as HTMLButtonElement).disabled).toBe(true);
  fireEvent.click(within(dialog).getByRole("radio", { name: "Card" }));
  fireEvent.click(accept);
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/accept",
      {
        params: { path: { org_id: "o1", point_id: "m1", request_id: "q5" } },
        body: { payment_method: "card" },
      },
    ),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

  fireEvent.click(within(row("Egle")).getByRole("button", { name: "Accept" }));
  await waitFor(() =>
    expect(post).toHaveBeenLastCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/accept",
      { params: { path: { org_id: "o1", point_id: "m1", request_id: "q6" } } },
    ),
  );
});

test("a guest's new request carries its payment: not paid yet, cash, card or transfer", async () => {
  stub(["point.stock.edit", "point.sales.edit"]);
  const post = vi.spyOn(client, "POST").mockResolvedValue(ok());
  renderAt("/orgs/o1/points/m1/requests", flags);
  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "New request" })
    )[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  fireEvent.click(within(dialog).getByRole("radio", { name: "A guest" }));
  const payment = within(dialog).getByRole("radiogroup", { name: "Payment" });
  expect(
    within(payment)
      .getAllByRole("radio")
      .map((r) => r.textContent),
  ).toEqual(["Not paid", "Cash", "Card", "Transfer"]);
  expect(within(dialog).queryByText("Nothing is paid now")).toBeNull();
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Egle" },
  });
  fireEvent.change(within(dialog).getByLabelText("Telephone"), {
    target: { value: "+370 600 00001" },
  });
  fireEvent.change(within(dialog).getByLabelText("Address"), {
    target: { value: "Subaciaus 9" },
  });
  fireEvent.change(within(dialog).getByLabelText("For"), {
    target: { value: "2026-12-30" },
  });
  await within(dialog).findByRole("option", { name: "Cheesecake" });
  fireEvent.change(within(dialog).getByLabelText("Product 1"), {
    target: { value: "p2" },
  });
  fireEvent.change(within(dialog).getByLabelText("Quantity 1, pcs"), {
    target: { value: "1" },
  });
  fireEvent.click(within(payment).getByRole("radio", { name: "Card" }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Create" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/guest-requests",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: {
          needed_on: "2026-12-30",
          guest_name: "Egle",
          guest_phone: "+370 600 00001",
          guest_address: "Subaciaus 9",
          delivery_price: "0",
          payment_method: "card",
          lines: [{ product_id: "p2", quantity: "1", unit: "pcs" }],
        },
      },
    ),
  );
});

test("with stock.edit alone a guest's request has no steps and New request offers no guest", async () => {
  stub(["point.stock.edit"]);
  renderAt("/orgs/o1/points/m1/requests", flags);
  await screen.findAllByText("Ruta");
  expect(within(row("Ruta")).queryByRole("button")).toBeNull();
  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "New request" })
    )[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  expect(within(dialog).queryByRole("radio", { name: "A guest" })).toBeNull();
});

test("with sales.edit alone New request writes down a guest's", async () => {
  stub(["point.stock.view", "point.sales.edit"]);
  renderAt("/orgs/o1/points/m1/requests", flags);
  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "New request" })
    )[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  expect(
    within(dialog).queryByRole("radiogroup", { name: "Who asks" }),
  ).toBeNull();
  within(dialog).getByLabelText("Name");
  within(dialog).getByRole("radiogroup", { name: "Payment" });
});

test("with sales Open the order of an accepted guest's request opens it in Sales (#1155)", async () => {
  stub(["point.stock.view", "point.sales.edit"]);
  renderAt("/orgs/o1/points/m1/requests", flags);
  await screen.findAllByText("Lina");
  expect(
    within(row("Lina"))
      .getByRole("link", { name: "Open the order" })
      .getAttribute("href"),
  ).toBe("/orgs/o1/points/m1/sales?order=o8");
});

test("without sales Open the order of a guest's request opens the Stock order (#1155)", async () => {
  stub(["point.stock.edit", "point.stock.view"]);
  renderAt("/orgs/o1/points/m1/requests", { ...flags, sales: false });
  await screen.findAllByText("Lina");
  expect(
    within(row("Lina"))
      .getByRole("link", { name: "Open the order" })
      .getAttribute("href"),
  ).toBe("/orgs/o1/points/m1/orders/o8");
});
