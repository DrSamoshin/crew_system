import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { STORAGE_KEY } from "../lib/language";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";

// The Limits part of a card (#1234, the limits_tab_and_card feature). See docs/web/catalogue.md#a-card.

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

const LIMITS = "/v1/orgs/{org_id}/products/{product_id}/limits";
const flags = { catalogue: true, consumables: true, limitsTabAndCard: true };

const card = (product: Record<string, unknown> = {}) => ({
  product: {
    id: "p1",
    name: "Bagel",
    category_id: "k1",
    category_name: "Bakery",
    base_unit: "pcs",
    ingredient: true,
    product: false,
    hidden: false,
    points_sold: 0,
    ...product,
  },
  on_hand: "50.0000",
  on_hand_points: 3,
  goes_into: [],
  goes_with: [],
  sale: "not_sold",
  points: [],
});

const rows = [
  { point_id: "pA", point_name: "Harbour", available: "36.0000", coming: [] },
  {
    point_id: "pB",
    point_name: "Mill",
    available: "3.0000",
    limits: { minimum: "12.0000", up_to: "25.0000" },
    coming: [],
  },
  {
    point_id: "pC",
    point_name: "Old Town",
    available: "7.0000",
    limits: { minimum: "7.0000", up_to: "21.0000" },
    coming: [],
  },
];

function stub(product?: Record<string, unknown>, limits?: unknown) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": {
      platform: false,
      organisations: [
        {
          id: "o1",
          name: "Coffee",
          active: true,
          employee: true,
          roles: ["Owner"],
        },
      ],
    },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [{ right: "org.catalog.view", via_platform_role: false }],
      points: [],
    },
    "/v1/orgs/{org_id}/products/{product_id}": card(product),
    ...(limits !== undefined && { [LIMITS]: limits }),
  });
}

const region = () => screen.findByRole("region", { name: "Limits" });
const cells = (table: HTMLElement, point: string) =>
  within(within(table).getByText(point).closest("tr") as HTMLElement)
    .getAllByRole("cell")
    .map((c) => c.textContent);
const RED = "text-status-missed-text";

test("an ingredient's card lists each point with what is available, minimum and up to, a dash without limits", async () => {
  const get = stub({}, rows);
  renderAt("/orgs/o1/catalogue/p1", flags);
  const table = within(await region()).getByRole("table");
  expect(
    within(table)
      .getAllByRole("columnheader")
      .map((h) => h.textContent),
  ).toEqual(["Point", "Available", "Minimum", "Up to"]);
  expect(cells(table, "Harbour")).toEqual(["Harbour", "36 pcs", "—", "—"]);
  expect(cells(table, "Mill")).toEqual(["Mill", "3 pcs", "12 pcs", "25 pcs"]);
  expect(get).toHaveBeenCalledWith(LIMITS, {
    params: { path: { org_id: "o1", product_id: "p1" } },
  });
});

test("what is available is red only below the minimum, in the table and on a phone", async () => {
  stub({}, rows);
  renderAt("/orgs/o1/catalogue/p1", flags);
  const part = within(await region());
  const table = within(part.getByRole("table"));
  const list = within(part.getByRole("list"));
  expect(table.getByText("3 pcs").className).toContain(RED);
  expect(list.getByText("3 pcs available").className).toContain(RED);
  // As much as the minimum is not low, and nothing is low without limits.
  for (const n of ["7 pcs", "36 pcs"]) {
    expect(table.getAllByText(n)[0]?.className ?? "").not.toContain(RED);
    expect(list.getByText(`${n} available`).className).not.toContain(RED);
  }
});

test("a phone shows the limits in one line, Not set without them", async () => {
  stub({}, rows);
  renderAt("/orgs/o1/catalogue/p1", flags);
  const list = within(within(await region()).getByRole("list"));
  list.getByText("12, up to 25");
  expect(list.getAllByText("Not set")).toHaveLength(1);
});

test("grams keep their units on a phone, as the two figures may differ in them", async () => {
  stub({ base_unit: "g" }, [
    {
      point_id: "pA",
      point_name: "Harbour",
      available: "-200.0000",
      limits: { minimum: "500.0000", up_to: "2500.0000" },
      coming: [],
    },
  ]);
  renderAt("/orgs/o1/catalogue/p1", flags);
  const part = within(await region());
  part.getByText("500 g, up to 2.5 kg");
  expect(cells(part.getByRole("table"), "Harbour")).toEqual([
    "Harbour",
    "\u2212200 g",
    "500 g",
    "2.5 kg",
  ]);
});

test("a consumable's card has the limits too", async () => {
  stub({ ingredient: false, consumable: true }, rows);
  renderAt("/orgs/o1/catalogue/p1", flags);
  within(await region()).getByRole("table");
});

test("with no point to list the part is absent", async () => {
  const get = stub({}, []);
  renderAt("/orgs/o1/catalogue/p1", flags);
  await screen.findByRole("heading", { name: "Bagel" });
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith(LIMITS, expect.anything()),
  );
  // The empty answer is taken in before looking: while it loads there is no part either.
  await act(async () => {
    await Promise.all(get.mock.results.map((r) => r.value));
    await new Promise((done) => setTimeout(done, 20));
  });
  expect(screen.queryByText("Limits")).toBeNull();
  expect(screen.queryByText("The limits could not be loaded")).toBeNull();
});

test.each([
  ["a card with neither mark", { ingredient: false, product: true }, flags],
  ["the feature off", {}, { ...flags, limitsTabAndCard: false }],
])("%s: no limits, and they are not asked for", async (_, product, on) => {
  const get = stub(product, rows);
  renderAt("/orgs/o1/catalogue/p1", on);
  await screen.findByRole("heading", { name: "Bagel" });
  expect(screen.queryByRole("region", { name: "Limits" })).toBeNull();
  expect(get).not.toHaveBeenCalledWith(LIMITS, expect.anything());
});

test("limits that could not be loaded say so and are asked for again", async () => {
  const get = stub();
  renderAt("/orgs/o1/catalogue/p1", flags);
  await screen.findByText("The limits could not be loaded");
  const asked = () =>
    get.mock.calls.filter((call) => String(call[0]) === LIMITS).length;
  const before = asked();
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  await waitFor(() => expect(asked()).toBe(before + 1));
});

test("the texts in Russian", async () => {
  window.localStorage.setItem(STORAGE_KEY, "ru");
  stub({}, rows);
  renderAt("/orgs/o1/catalogue/p1", flags);
  const part = within(await screen.findByRole("region", { name: "Лимиты" }));
  expect(part.getAllByRole("columnheader").map((h) => h.textContent)).toEqual([
    "Точка",
    "Доступно",
    "Минимум",
    "До",
  ]);
  part.getByText("Не заданы");
  part.getByText("12, до 25");
  part.getByText("Доступно 3 шт.");
});
