import {
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import { scrollsInBlock } from "../test/block";
import { renderAt, stubGet } from "../test/render";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

// It is 10:00 on 1 Dec at the point.
beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-01T10:00:00Z"));
});

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

// Shipments in Sales (#1368): what leaves the point and has not ended, with the next step in the row.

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
  timezone: "UTC",
};

const shipment = (extra: object) => ({
  direction: "out",
  point: { id: "m1", name: "Gedimino 12" },
  customer: "point",
  order_date: "2026-12-01",
  needed_on: "2026-12-01",
  lines: [
    {
      product_id: "p1",
      name: "Croissant",
      base_unit: "pcs",
      quantity: "12.0000",
    },
  ],
  since: "2026-12-01",
  created_at: "2026-12-01T09:20:00Z",
  ...extra,
});
const pilies = shipment({
  id: "h1",
  customer_point: { id: "m4", name: "Pilies 4" },
  order_id: "k9",
  order_number: 9,
  order_date: "2026-11-29",
  needed_on: "2026-11-30",
  status: "on_the_way",
  since: "2026-11-29",
  since_at: "2026-11-29T16:40:00Z",
  days_waiting: 2,
});
const uzupio = shipment({
  id: "h2",
  customer_point: { id: "m3", name: "Užupio 3" },
  order_id: "k5",
  order_number: 5,
  status: "ready",
  since_at: "2026-12-01T09:20:00Z",
});
const guest = (status: string) =>
  shipment({
    id: "h3",
    customer: "guest",
    guest_name: "Eglė Norkutė",
    guest_phone: "+370 1",
    guest_address: "Pilies 1",
    order_id: "s6",
    order_number: 6,
    payment_method: "card",
    status,
    since_at: "2026-12-01T09:30:00Z",
  });

function stub(shipments: unknown[], point: unknown = gedimino) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [{ point_id: "m1", rights: ["point.sales.edit"] }],
    },
    "/v1/orgs/{org_id}/sales/points": { points: [point] },
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders": {
      orders: [],
      point_orders: [],
      count: 0,
    },
    "/v1/orgs/{org_id}/sales/points/{point_id}/shipments": {
      timezone: "UTC",
      shipments,
    },
  });
}

function answers(method: "POST" | "PUT") {
  return vi.spyOn(client, method).mockResolvedValue({
    data: {},
    error: undefined,
    response: new Response(),
  } as never);
}

const path = "/orgs/o1/points/m1/sales/shipments";
const open = () => renderAt(path, { sales: true });
const row = (name: string) =>
  within(screen.getByRole("table"))
    .getByText(name)
    .closest("tr") as HTMLElement;
const at = (id: string) => ({
  params: { path: { org_id: "o1", point_id: "m1", shipment_id: id } },
});

test("a row: to whom, by which order, for which day, what, the status and since when; one waiting has a banner", async () => {
  stub([pilies, uzupio, guest("on_the_way")]);
  open();
  await screen.findByText(
    "A shipment to Pilies 4 has been on the way for 2 days: the point has not received it",
  );
  await scrollsInBlock(screen.getByRole("table"));
  const first = within(row("Pilies 4"));
  first.getByText("Point · order 9 of 29 Nov");
  first.getByText(/^Mon,? 30 Nov$/);
  first.getByText("Croissant 12 pcs");
  first.getByText("On the way");
  first.getByText("29 Nov, 16:40");
  // One to a point waits there until that point receives it.
  first.getByText("Waits for the point");
  expect(first.queryByRole("button")).toBeNull();
  within(row("Užupio 3")).getByText("Point · order 5");
  within(row("Užupio 3")).getByText("Ready");
  within(row("Užupio 3")).getByText("09:20");
  within(row("Eglė Norkutė")).getByText("Guest · order 6, paid by card");
  // The order of the answer is kept.
  const names = screen
    .getAllByRole("row")
    .slice(1)
    .map((r) => r.querySelector("td span")?.textContent);
  expect(names).toEqual(["Pilies 4", "Užupio 3", "Eglė Norkutė"]);
});

test("a guest's waiting for more than a day has a banner too", async () => {
  stub([{ ...guest("on_the_way"), days_waiting: 1 }]);
  open();
  await screen.findByText(
    "A shipment to Eglė Norkutė has been on the way for 1 day",
  );
});

test("a point without Shipment and with nothing left opens at In progress", async () => {
  stub([], { ...gedimino, shipment: false });
  const router = open();
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/sales"),
  );
});

test("a ready one is sent; a guest's on the way is delivered at once, and not accepted once confirmed", async () => {
  stub([uzupio, guest("on_the_way")]);
  const post = answers("POST");
  open();
  await screen.findByRole("table");
  fireEvent.click(
    within(row("Užupio 3")).getByRole("button", { name: "Send" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/send",
      at("h2"),
    ),
  );
  const delivered = () =>
    within(row("Eglė Norkutė")).getByRole("button", { name: "Delivered" });
  await waitFor(() => expect(delivered()).toHaveProperty("disabled", false));
  fireEvent.click(delivered());
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/deliver",
      at("h3"),
    ),
  );
  await waitFor(() => expect(delivered()).toHaveProperty("disabled", false));
  post.mockClear();
  fireEvent.click(
    within(row("Eglė Norkutė")).getByRole("button", { name: "Not accepted" }),
  );
  const confirm = await screen.findByRole("dialog");
  expect(post).not.toHaveBeenCalled();
  fireEvent.click(
    within(confirm).getByRole("button", { name: "Not accepted" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/not-accepted",
      at("h3"),
    ),
  );
});

test("a row opens the shipment: its lines, its order, and Cancel, which says what becomes of the order", async () => {
  stub([uzupio]);
  const post = answers("POST");
  open();
  await screen.findByRole("table");
  fireEvent.click(row("Užupio 3"));
  const drawer = await screen.findByRole("dialog", { name: "To Užupio 3" });
  within(drawer).getByText("12 pcs");
  expect(within(drawer).queryByRole("textbox")).toBeNull();
  expect(
    within(drawer)
      .getByRole("link", { name: "Open the order" })
      .getAttribute("href"),
  ).toBe(`${path}?point_order=k5`);
  fireEvent.click(
    within(drawer).getByRole("button", { name: "Cancel the shipment" }),
  );
  const confirm = (await screen.findAllByRole("dialog")).at(-1) as HTMLElement;
  within(confirm).getByText(
    "The order stays completed and can be shipped again or refunded.",
  );
  fireEvent.click(
    within(confirm).getByRole("button", { name: "Cancel the shipment" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/cancel",
      at("h2"),
    ),
  );
});

test("a guest's details are corrected until it leaves", async () => {
  stub([guest("ready")]);
  const put = answers("PUT");
  open();
  await screen.findByRole("table");
  fireEvent.click(row("Eglė Norkutė"));
  const drawer = await screen.findByRole("dialog", { name: "To Eglė Norkutė" });
  fireEvent.change(within(drawer).getByLabelText("Address"), {
    target: { value: "Pilies 2" },
  });
  fireEvent.click(within(drawer).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/guest",
      {
        ...at("h3"),
        body: {
          name: "Eglė Norkutė",
          phone: "+370 1",
          address: "Pilies 2",
          comment: "",
        },
      },
    ),
  );
  cleanup();

  stub([guest("on_the_way")]);
  open();
  await screen.findByRole("table");
  fireEvent.click(row("Eglė Norkutė"));
  const left = await screen.findByRole("dialog", { name: "To Eglė Norkutė" });
  expect(within(left).getByLabelText("Address")).toHaveProperty(
    "disabled",
    true,
  );
  expect(within(left).queryByRole("button", { name: "Save" })).toBeNull();
});

test("with sales.view only it is read: no step and no Cancel", async () => {
  stub([uzupio, guest("on_the_way")], { ...gedimino, edit: false });
  open();
  await screen.findByRole("table");
  for (const name of ["Send", "Delivered", "Not accepted"]) {
    expect(screen.queryByRole("button", { name })).toBeNull();
  }
  fireEvent.click(row("Užupio 3"));
  const drawer = await screen.findByRole("dialog", { name: "To Užupio 3" });
  expect(
    within(drawer).queryByRole("button", { name: "Cancel the shipment" }),
  ).toBeNull();
});

test("in Russian the words follow the glossary", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub([uzupio, guest("on_the_way")]);
  open();
  await screen.findByRole("link", { name: "Отгрузки 2" });
  await screen.findByRole("table");
  within(row("Užupio 3")).getByRole("button", { name: "Отправить" });
  within(row("Eglė Norkutė")).getByRole("button", { name: "Доставлен" });
  within(row("Eglė Norkutė")).getByRole("button", { name: "Не принят" });
});
