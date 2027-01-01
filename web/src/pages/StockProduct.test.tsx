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

const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};

const butter = {
  balance: {
    product_id: "p3",
    name: "Butter 82%",
    category_name: "Dairy",
    base_unit: "g",
    hidden: false,
    on_hand: "9600.0000",
    reserved: "0.0000",
    available: "9600.0000",
    last_price: "8.40",
    sum: "80.64",
  },
  counted_on: "2026-11-29",
  batches: [
    {
      id: "b1",
      unit_price: "8.4000",
      quantity: "9600.0000",
      since: "2026-11-28T09:00:00Z",
      sum: "80.64",
    },
  ],
  movements: [
    {
      id: "m3",
      type: "supply",
      quantity: "5000.0000",
      amount: "42.00",
      occurred_on: "2026-12-01",
      entered_at: "2026-12-01T09:00:00Z",
      user_id: "u1",
      user_name: "Rasa",
      on_hand_after: "11200.0000",
    },
    {
      id: "m2",
      type: "supply",
      quantity: "50000.0000",
      amount: "420.00",
      occurred_on: "2026-12-01",
      entered_at: "2026-12-01T08:00:00Z",
      user_id: "u1",
      user_name: "Rasa",
      on_hand_after: "56200.0000",
      cancelled_at: "2026-12-01T08:30:00Z",
      cancelled_by_name: "Tomas",
    },
    {
      id: "m1",
      type: "supply",
      quantity: "5000.0000",
      amount: "42.00",
      occurred_on: "2026-11-28",
      entered_at: "2026-11-28T09:00:00Z",
      user_id: "u1",
      user_name: "Rasa",
      on_hand_after: "6400.0000",
    },
  ],
};

function stub(
  answers: Record<string, unknown> = {},
  rights = ["point.stock.edit", "point.prices.view", "point.prices.edit"],
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [{ point_id: "m1", rights }],
    },
    "/v1/orgs/{org_id}/stock/points": [
      { id: "m1", name: "Kitchen", stock: true, inventory: true },
    ],
    "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}": butter,
    ...answers,
  });
}

test("a product at a point: its figures, its batches and what came and went", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true });

  await screen.findByRole("heading", { name: "Butter 82%" });
  screen.getByText("Dairy · Kitchen");
  screen.getByText("Nothing");
  screen.getByText("29 Nov 2026");
  const [batches, moves] = screen.getAllByRole("table") as [
    HTMLElement,
    HTMLElement,
  ];
  await scrollsInBlock(batches);
  await scrollsInBlock(moves);
  within(batches).getByText("28 Nov 2026");
  within(batches).getByText("8.40 / kg");
  within(batches).getByText("80.64");
  const row = (text: string) =>
    within(moves).getAllByText(text)[0]?.closest("tr") as HTMLElement;
  within(row("Supply, cancelled later")).getByText("+50 kg");
  within(row("Supply, cancelled later")).getByText("+420.00");
  within(row("Supply, cancelled later")).getByText(
    "Cancelled by Tomas, 1 Dec 2026",
  );
  // The supply of 1 Dec is offered for cancelling; the one before the count of 29 Nov is not.
  const rows = within(moves).getAllByRole("row");
  within(rows[1] as HTMLElement).getByRole("button", { name: "Cancel" });
  expect(
    within(rows[3] as HTMLElement).queryByRole("button", { name: "Cancel" }),
  ).toBeNull();
  within(rows[3] as HTMLElement).getByText("6.4 kg");
  // Balances is one step back.
  screen.getByRole("link", { name: "Balances" });
});

test("a batch's price is changed with prices.edit", async () => {
  stub();
  const put = vi.spyOn(client, "PUT").mockResolvedValue({
    data: { id: "b1", quantity: "9600.0000", since: "2026-11-28T09:00:00Z" },
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true });

  await screen.findByRole("heading", { name: "Butter 82%" });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Change price" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  const field = within(dialog).getByLabelText("Price per kg");
  expect((field as HTMLInputElement).value).toBe("8.40");
  fireEvent.change(field, { target: { value: "8,04" } });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/batches/{batch_id}/price",
      {
        params: { path: { org_id: "o1", point_id: "m1", batch_id: "b1" } },
        body: { price: "8.04" },
      },
    ),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("a supply is cancelled, confirmed; a refusal says why", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: undefined,
    error: { code: "supply_counted" },
    response: new Response(null, { status: 409 }),
  } as never);
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true });

  await screen.findByRole("heading", { name: "Butter 82%" });
  const moves = screen.getAllByRole("table")[1] as HTMLElement;
  fireEvent.click(within(moves).getByRole("button", { name: "Cancel" }));
  const dialog = await screen.findByRole("dialog");
  within(dialog).getByText("Cancel the supply of 5 kg?");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Cancel the supply" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/supplies/{supply_id}/cancel",
      { params: { path: { org_id: "o1", point_id: "m1", supply_id: "m3" } } },
    ),
  );
  await within(dialog).findByText(/was counted since this supply/);
});

test("without prices.view and the edit rights: no prices, no Change price, no Cancel, no supply", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}": {
        ...butter,
        balance: { ...butter.balance, last_price: undefined, sum: undefined },
        batches: butter.batches.map((b) => ({
          id: b.id,
          quantity: b.quantity,
          since: b.since,
        })),
        movements: butter.movements.map((m) => ({ ...m, amount: undefined })),
      },
    },
    ["point.stock.view"],
  );
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true });

  await screen.findByRole("heading", { name: "Butter 82%" });
  expect(screen.queryByText("8.40 / kg")).toBeNull();
  expect(screen.queryByText("+42.00")).toBeNull();
  expect(screen.queryByRole("button", { name: "Change price" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Cancel" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Add a supply" })).toBeNull();
});

test("while VAT is paid the sum at cost says so, and no other sum", async () => {
  const answer = (with_vat: boolean) => ({
    "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}": {
      ...butter,
      with_vat,
    },
  });
  stub(answer(true));
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true });
  await screen.findByText("At cost, with VAT");
  expect(screen.getAllByText(/VAT/)).toHaveLength(1);
  cleanup();

  window.localStorage.setItem("crew.language", "ru");
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true });
  await screen.findByText("По себестоимости, с НДС");
  cleanup();
  window.localStorage.clear();

  stub(answer(false));
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true });
  await screen.findByRole("heading", { name: "Butter 82%" });
  expect(screen.queryByText(/VAT/)).toBeNull();
});

test("a supply of the day of the last count is offered; cancelled, the product is read again", async () => {
  const get = stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}": {
      ...butter,
      counted_on: "2026-12-01",
    },
  });
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: { id: "m3" },
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true });

  await screen.findByRole("heading", { name: "Butter 82%" });
  const moves = screen.getAllByRole("table")[1] as HTMLElement;
  fireEvent.click(within(moves).getByRole("button", { name: "Cancel" }));
  const dialog = await screen.findByRole("dialog");
  const productReads = () =>
    (get.mock.calls as unknown as [string][]).filter(
      (call) =>
        call[0] ===
        "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}",
    ).length;
  const reads = productReads();
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Cancel the supply" }),
  );
  await waitFor(() => expect(post).toHaveBeenCalled());
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  await waitFor(() => expect(productReads()).toBeGreaterThan(reads));
});

const reservedButter = {
  "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}": {
    ...butter,
    balance: {
      ...butter.balance,
      reserved: "800.0000",
      available: "8800.0000",
    },
    reserving: [
      {
        order_id: "s4",
        number: 4,
        type: "shipment",
        customer: "point",
        customer_point_name: "Gedimino 12",
        use: "makes",
        making: "Croissant",
        since: "2026-12-01T16:20:00Z",
        quantity: "800.0000",
      },
      {
        order_id: "r2",
        number: 2,
        type: "to_stock",
        customer: "point",
        use: "takes",
        since: "2026-12-01T18:00:00Z",
        quantity: "50.0000",
      },
      {
        order_id: "t9",
        number: 9,
        type: "on_site",
        customer: "guest",
        use: "takes",
        since: "2026-12-01T17:00:00Z",
        quantity: "100.0000",
      },
    ],
  },
};

test("Reserved by stands first: the order, for whom, takes it or makes something, since when, how much (#865)", async () => {
  stub(reservedButter, ["point.stock.view", "point.sales.view"]);
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true, shipments: true });

  await screen.findByRole("heading", { name: "Reserved by" });
  const [reserved] = screen.getAllByRole("table") as [HTMLElement];
  await scrollsInBlock(reserved);
  const row = (text: string) =>
    within(reserved).getByText(text).closest("tr") as HTMLElement;
  within(row("Order 4 for Gedimino 12")).getByText("To make Croissant");
  within(row("Order 4 for Gedimino 12")).getByText("800 g");
  expect(
    within(row("Order 4 for Gedimino 12"))
      .getByRole("link", { name: "Order 4 for Gedimino 12" })
      .getAttribute("href"),
  ).toBe("/orgs/o1/points/m1/sales/orders/s4");
  within(row("Order 4 for Gedimino 12")).getByText(
    new Intl.DateTimeFormat("en-GB", {
      day: "numeric",
      month: "short",
      hour: "2-digit",
      minute: "2-digit",
    }).format(new Date("2026-12-01T16:20:00Z")),
  );
  within(row("Order 2 to stock")).getByText("Takes it");
  within(row("Order 9")).getByText("Takes it");
  // The phone opens the order from what it is for.
  const phone = screen.getAllByRole("link", { name: "To make Croissant" });
  expect(phone[0]?.getAttribute("href")).toBe(
    "/orgs/o1/points/m1/sales/orders/s4",
  );
  expect(within(row("Order 9")).queryByRole("link")).toBeNull();
});

test("Reserved by: an order for another point is no link for whoever does not see Sales (#1367)", async () => {
  stub(reservedButter, ["point.stock.view"]);
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true, shipments: true });
  await screen.findByRole("heading", { name: "Reserved by" });
  screen.getAllByText("Order 4 for Gedimino 12");
  expect(
    screen.queryByRole("link", { name: "Order 4 for Gedimino 12" }),
  ).toBeNull();
  // One to stock opens as before.
  expect(
    screen
      .getAllByRole("link", { name: "Order 2 to stock" })[0]
      ?.getAttribute("href"),
  ).toBe("/orgs/o1/points/m1/orders/r2");
});

test("nothing reserved: no Reserved by (#865)", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true, shipments: true });
  await screen.findByRole("heading", { name: "Butter 82%" });
  expect(screen.queryByRole("heading", { name: "Reserved by" })).toBeNull();
});

test("without the shipments feature no Reserved by is shown (#865)", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}": {
      ...butter,
      reserving: [
        {
          order_id: "s4",
          number: 4,
          type: "shipment",
          customer: "point",
          customer_point_name: "Gedimino 12",
          use: "takes",
          since: "2026-12-01T16:20:00Z",
          quantity: "800.0000",
        },
      ],
    },
  });
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true });
  await screen.findByRole("heading", { name: "Butter 82%" });
  expect(screen.queryByRole("heading", { name: "Reserved by" })).toBeNull();
});

// The limits of a product (#1018). See docs/web/stock.md#limits-of-a-product.
const limited = {
  ...butter,
  balance: {
    ...butter.balance,
    limits: { minimum: "5000.0000", up_to: "15000.0000" },
    low: false,
  },
};

test("the limits stand under the name; without the flag the page is as before", async () => {
  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}": limited,
  });
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true, stockLimits: true });
  await screen.findByRole("heading", { name: "Butter 82%" });
  screen.getByText("Dairy · Kitchen · minimum 5 kg, up to 15 kg");
  screen.getByText("Minimum 5 kg, up to 15 kg · counted 29 Nov");
  // Without purchasing.edit there is no Change.
  expect(screen.queryByRole("button", { name: "Change" })).toBeNull();
  cleanup();

  stub();
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true, stockLimits: true });
  await screen.findByRole("heading", { name: "Butter 82%" });
  screen.getByText("Dairy · Kitchen · limits not set");
  screen.getByText("Limits not set · counted 29 Nov");
  cleanup();

  stub({
    "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}": limited,
  });
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true });
  await screen.findByRole("heading", { name: "Butter 82%" });
  screen.getByText("Dairy · Kitchen");
  expect(screen.queryByText(/minimum/i)).toBeNull();
});

test("with purchasing.edit the limits are changed in kilograms", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}":
        limited,
    },
    ["point.stock.view", "point.purchasing.edit"],
  );
  const put = vi.spyOn(client, "PUT").mockResolvedValue({
    data: { minimum: "4000.0000", up_to: "12500.0000" },
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true, stockLimits: true });
  await screen.findByRole("heading", { name: "Butter 82%" });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Change" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  const minimum = within(dialog).getByLabelText("Minimum, kg");
  const upTo = within(dialog).getByLabelText("Up to, kg");
  expect((minimum as HTMLInputElement).value).toBe("5");
  expect((upTo as HTMLInputElement).value).toBe("15");
  // One field alone says that the other is needed, and Save waits.
  fireEvent.change(upTo, { target: { value: "" } });
  within(dialog).getByText("Fill in the other figure too, or empty both.");
  expect(
    (within(dialog).getByRole("button", { name: "Save" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
  fireEvent.change(minimum, { target: { value: "4" } });
  fireEvent.change(upTo, { target: { value: "12,5" } });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}/limits",
      {
        params: { path: { org_id: "o1", point_id: "m1", product_id: "p3" } },
        body: { minimum: "4000.0000", up_to: "12500.0000" },
      },
    ),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("emptying both removes the limits; a refusal is shown as the API names it", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}":
        limited,
    },
    ["point.stock.view", "point.purchasing.edit"],
  );
  const del = vi.spyOn(client, "DELETE").mockResolvedValue({
    data: undefined,
    error: undefined,
    response: new Response(null, { status: 204 }),
  } as never);
  const put = vi.spyOn(client, "PUT").mockResolvedValue({
    data: undefined,
    error: { code: "stock_limits_not_ingredient" },
    response: new Response(null, { status: 400 }),
  } as never);
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true, stockLimits: true });
  await screen.findByRole("heading", { name: "Butter 82%" });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Change" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  // Up to not above the minimum is said in the field, and Save waits.
  fireEvent.change(within(dialog).getByLabelText("Up to, kg"), {
    target: { value: "4" },
  });
  within(dialog).getByText("Up to is above the minimum.");
  expect(
    (within(dialog).getByRole("button", { name: "Save" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
  fireEvent.change(within(dialog).getByLabelText("Up to, kg"), {
    target: { value: "6" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await within(dialog).findByText("Limits are set for an ingredient.");
  expect(put).toHaveBeenCalled();
  fireEvent.change(within(dialog).getByLabelText("Minimum, kg"), {
    target: { value: "" },
  });
  fireEvent.change(within(dialog).getByLabelText("Up to, kg"), {
    target: { value: "" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}/limits",
      { params: { path: { org_id: "o1", point_id: "m1", product_id: "p3" } } },
    ),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("the limits of a product in pieces are in pieces", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}": {
        ...butter,
        balance: { ...butter.balance, name: "Croissant", base_unit: "pcs" },
      },
    },
    ["point.stock.view", "point.purchasing.edit"],
  );
  const put = vi.spyOn(client, "PUT").mockResolvedValue({
    data: { minimum: "10.0000", up_to: "30.0000" },
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true, stockLimits: true });
  await screen.findByRole("heading", { name: "Croissant" });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Change" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  fireEvent.change(within(dialog).getByLabelText("Minimum, pcs"), {
    target: { value: "10" },
  });
  fireEvent.change(within(dialog).getByLabelText("Up to, pcs"), {
    target: { value: "30" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}/limits",
      {
        params: { path: { org_id: "o1", point_id: "m1", product_id: "p3" } },
        body: { minimum: "10.0000", up_to: "30.0000" },
      },
    ),
  );
});

test("a batch's price is changed with the VAT rate it has", async () => {
  stub({
    "/v1/orgs/{org_id}/vat": [],
    "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}": {
      ...butter,
      batches: [{ ...butter.batches[0], vat_rate: "21.00" }],
    },
  });
  const put = vi.spyOn(client, "PUT").mockResolvedValue({
    data: { id: "b1", quantity: "9600.0000", since: "2026-11-28T09:00:00Z" },
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/stock/p3", { stock: true, vat: true });

  await screen.findByRole("heading", { name: "Butter 82%" });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Change price" })[0] as HTMLElement,
  );
  const dialog = within(await screen.findByRole("dialog"));
  const vat = dialog.getByLabelText("VAT") as HTMLInputElement;
  expect(vat.value).toBe("21%");
  dialog.getByText(
    "For a price entered wrongly. What was already taken keeps the old price. VAT in it 1.46. 0% when the seller charged none",
  );
  fireEvent.change(vat, { target: { value: "0" } });
  fireEvent.click(dialog.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/batches/{batch_id}/price",
      {
        params: { path: { org_id: "o1", point_id: "m1", batch_id: "b1" } },
        body: { price: "8.40", vat_rate: "0" },
      },
    ),
  );
});
