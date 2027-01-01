import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { choices, chooseWithSearch } from "../test/select";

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

// The Sales section (#1128): Sales in the menu, a chosen point, its tabs and the button New order.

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
const kitchen = {
  id: "m2",
  name: "Kitchen",
  on_site: false,
  takeaway: false,
  shipment: true,
  edit: false,
};

function stub(
  points: unknown[],
  rights = ["point.sales.edit"],
  more: Record<string, unknown> = {},
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [{ point_id: "m1", point_name: "Gedimino 12", rights }],
    },
    "/v1/orgs/{org_id}/sales/points": { points },
    "/v1/orgs/{org_id}/sales/points/{point_id}/orders": {
      orders: [],
      point_orders: [],
      count: 3,
    },
    ...more,
  });
}

test("Sales is in the menu with sales; one point opens In progress at once, with its count", async () => {
  stub([gedimino]);
  const router = renderAt("/orgs/o1/sales", { sales: true });
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m1/sales"),
  );
  const nav = await screen.findByRole("navigation", { name: "Sales" });
  await within(nav).findByRole("link", { name: "In progress 3" });
  // New order is a button and not a tab (#1366).
  expect(within(nav).queryByRole("link", { name: "New order" })).toBeNull();
  screen.getByRole("button", { name: "New order" });
  within(nav).getByRole("link", { name: "Completed" });
  expect(
    within(nav).getByRole("link", { name: "Completed" }).getAttribute("href"),
  ).toBe("/orgs/o1/points/m1/sales/completed");
  expect(screen.getAllByRole("link", { name: "Sales" }).length).toBeGreaterThan(
    0,
  );
});

test("several points ask which; choosing one opens it", async () => {
  stub([gedimino, kitchen]);
  const router = renderAt("/orgs/o1/sales", { sales: true });
  const chooser = await screen.findByLabelText("Point");
  expect(choices(chooser)).toEqual(["Gedimino 12", "Kitchen"]);
  await chooseWithSearch(chooser, "Kitchen");
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m2/sales"),
  );
});

test("without sales.edit at the point there is no New order, and its address opens In progress", async () => {
  stub([kitchen], ["point.sales.view"]);
  const router = renderAt("/orgs/o1/points/m2/sales/new", { sales: true });
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/m2/sales"),
  );
  const nav = await screen.findByRole("navigation", { name: "Sales" });
  await within(nav).findByRole("link", { name: "In progress 3" });
  expect(screen.queryByRole("button", { name: "New order" })).toBeNull();
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("Shipments says how many have not ended, at a point that ships or while any is left there (#1368)", async () => {
  const key = "/v1/orgs/{org_id}/sales/points/{point_id}/shipments";
  const tab = (name: string) =>
    within(screen.getByRole("navigation", { name: "Sales" })).queryByRole(
      "link",
      { name },
    );
  stub([kitchen], undefined, { [key]: { timezone: "UTC", shipments: [] } });
  renderAt("/orgs/o1/points/m2/sales", { sales: true });
  await waitFor(() =>
    expect(tab("Shipments 0")?.getAttribute("href")).toBe(
      "/orgs/o1/points/m2/sales/shipments",
    ),
  );
  cleanup();
  // Shipment is off and nothing is left.
  stub([gedimino], undefined, { [key]: { timezone: "UTC", shipments: [] } });
  renderAt("/orgs/o1/points/m1/sales", { sales: true });
  await waitFor(() => expect(tab("In progress 3")).not.toBeNull());
  expect(screen.queryByRole("link", { name: /^Shipments/ })).toBeNull();
  cleanup();
  // Shipment is off and one is still on the way.
  const left = {
    id: "h1",
    direction: "out",
    point: { id: "m1", name: "Gedimino 12" },
    customer: "point",
    customer_point: { id: "m2", name: "Kitchen" },
    lines: [],
    status: "on_the_way",
    since: "2026-12-01",
    since_at: "2026-12-01T09:20:00Z",
    created_at: "2026-12-01T09:20:00Z",
  };
  stub([gedimino], undefined, {
    [key]: { timezone: "UTC", shipments: [left] },
  });
  renderAt("/orgs/o1/points/m1/sales", { sales: true });
  await waitFor(() => expect(tab("Shipments 1")).not.toBeNull());
});

test("Requests stands first and says how many are new, at a point that ships or while any is left there (#1369)", async () => {
  const key = "/v1/orgs/{org_id}/sales/points/{point_id}/requests";
  const nav = () => screen.getByRole("navigation", { name: "Sales" });
  const names = () =>
    within(nav())
      .getAllByRole("link")
      .map((l) => l.textContent);
  const asked = {
    id: "q1",
    point: { id: "m1", name: "Gedimino 12" },
    customer_point: { id: "m2", name: "Kitchen" },
    from_restock: false,
    needed_on: "2026-12-02",
    lines: [],
    status: "new",
    created_at: "2026-12-01T09:20:00Z",
    updated_at: "2026-12-01T09:20:00Z",
  };
  stub([kitchen], undefined, { [key]: { requests: [] } });
  const router = renderAt("/orgs/o1/points/m2/sales", { sales: true });
  await waitFor(() => expect(names()[0]).toBe("Requests 0"));
  // The section opens on In progress.
  expect(router.state.location.pathname).toBe("/orgs/o1/points/m2/sales");
  cleanup();
  // Shipment is off and nothing is left: no tab, and its address opens In progress.
  stub([gedimino], undefined, { [key]: { requests: [] } });
  const other = renderAt("/orgs/o1/points/m1/sales/requests", { sales: true });
  await waitFor(() =>
    expect(other.state.location.pathname).toBe("/orgs/o1/points/m1/sales"),
  );
  await waitFor(() => expect(names()[0]).toBe("In progress 3"));
  cleanup();
  // Shipment is off and one still waits.
  stub([gedimino], undefined, { [key]: { requests: [asked] } });
  renderAt("/orgs/o1/points/m1/sales", { sales: true });
  await waitFor(() => expect(names()[0]).toBe("Requests 1"));
});

test("in Russian the tabs follow the glossary", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub([{ ...gedimino, shipment: true }]);
  renderAt("/orgs/o1/points/m1/sales", { sales: true });
  const nav = await screen.findByRole("navigation", { name: "Продажи" });
  await within(nav).findByRole("link", { name: "Заявки" });
  await within(nav).findByRole("link", { name: "В процессе 3" });
  screen.getByRole("button", { name: "Новый заказ" });
  within(nav).getByRole("link", { name: "Завершённые" });
});
