import { QueryClient } from "@tanstack/react-query";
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
import { STORAGE_KEY } from "../lib/language";
import { token } from "../lib/session";
import { scrollsInBlock } from "../test/block";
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

function stub(
  product?: Record<string, unknown>,
  limits?: unknown,
  // Rights by point, from point roles.
  pointRights: Record<string, string[]> = {},
  // Rights from an organisation role, which reach every point.
  orgRights: string[] = [],
) {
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
      rights: ["org.catalog.view", ...orgRights].map((right) => ({
        right,
        via_platform_role: false,
      })),
      points: Object.entries(pointRights).map(([point_id, rights]) => ({
        point_id,
        rights,
      })),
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
  await scrollsInBlock(table);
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

// Changing them (#1235).

const SET =
  "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}/limits";
const BUYER = { pB: ["point.stock.view", "point.purchasing.edit"] };
const answered = (data?: unknown) =>
  ({ data, error: undefined, response: new Response() }) as never;

/** Opens the limits at Mill from the table. */
async function openAtMill() {
  const table = within(await region()).getByRole("table");
  fireEvent.click(
    await within(table).findByRole("button", {
      name: "Change the limits at Mill",
    }),
  );
  return within(await screen.findByRole("dialog"));
}
const saveOf = (dialog: Awaited<ReturnType<typeof openAtMill>>) =>
  dialog.getByRole<HTMLButtonElement>("button", { name: "Save" });
const type = (field: HTMLElement, value: string) =>
  fireEvent.change(field, { target: { value } });

test("Change stands only at the points with purchasing.edit, in the table and on a phone", async () => {
  stub({}, rows, { ...BUYER, pA: ["point.stock.view"] });
  renderAt("/orgs/o1/catalogue/p1", flags);
  const part = within(await region());
  for (const role of ["table", "list"]) {
    const buttons = await within(part.getByRole(role)).findAllByRole("button");
    expect(buttons.map((b) => b.getAttribute("aria-label"))).toEqual([
      "Change the limits at Mill",
    ]);
  }
});

test("purchasing.edit in an organisation role gives Change at every point", async () => {
  stub({}, rows, {}, ["point.stock.view", "point.purchasing.edit"]);
  renderAt("/orgs/o1/catalogue/p1", flags);
  const part = within(await region());
  for (const role of ["table", "list"]) {
    expect(
      await within(part.getByRole(role)).findAllByRole("button"),
    ).toHaveLength(3);
  }
});

test("a press on the row of a phone opens the limits of the point", async () => {
  stub({}, rows, BUYER);
  renderAt("/orgs/o1/catalogue/p1", flags);
  const list = within(await region()).getByRole("list");
  fireEvent.click(await within(list).findByRole("button"));
  await screen.findByRole("dialog", { name: "Limits at Mill" });
});

test("the dialog says the product, what is available and that nothing is coming", async () => {
  stub({}, rows, BUYER);
  renderAt("/orgs/o1/catalogue/p1", flags);
  const dialog = await openAtMill();
  dialog.getByRole("heading", { name: "Limits at Mill" });
  dialog.getByText("Bagel");
  dialog.getByText("3 pcs");
  dialog.getByText("Nothing");
  dialog.getByText("3 pcs available · nothing coming");
  expect(dialog.getByLabelText<HTMLInputElement>("Minimum, pcs").value).toBe(
    "12",
  );
  expect(dialog.getByLabelText<HTMLInputElement>("Up to, pcs").value).toBe(
    "25",
  );
});

test("the dialog says each thing that is coming", async () => {
  stub(
    {},
    [
      {
        ...rows[1],
        coming: [
          { kind: "asked", quantity: "4.0000" },
          { kind: "point", point_name: "Harbour", quantity: "5.0000" },
          { kind: "ordered", quantity: "6.0000" },
        ],
      },
    ],
    BUYER,
  );
  renderAt("/orgs/o1/catalogue/p1", flags);
  const dialog = await openAtMill();
  dialog.getByText("Asked 4 pcs");
  dialog.getByText("5 pcs from Harbour");
  dialog.getByText("Ordered 6 pcs");
  dialog.getByText(
    "3 pcs available · asked 4 pcs · 5 pcs coming · ordered 6 pcs",
  );
  expect(dialog.queryByText("Nothing")).toBeNull();
});

test("a mistake is said at its field, and Save waits", async () => {
  stub({}, rows, BUYER);
  const put = vi.spyOn(client, "PUT");
  renderAt("/orgs/o1/catalogue/p1", flags);
  const dialog = await openAtMill();
  const minimum = dialog.getByLabelText("Minimum, pcs");
  const upTo = dialog.getByLabelText("Up to, pcs");
  const said = (field: HTMLElement) =>
    document.getElementById(field.getAttribute("aria-describedby") ?? "")
      ?.textContent;

  type(minimum, "");
  expect(said(minimum)).toBe("Fill in the other figure too, or empty both.");
  expect(saveOf(dialog).disabled).toBe(true);
  type(minimum, "0");
  expect(said(minimum)).toBe("A number above zero, with up to three decimals.");
  expect(saveOf(dialog).disabled).toBe(true);
  // As much as the other is not below it.
  type(minimum, "25");
  expect(said(upTo)).toBe("Up to is above the minimum.");
  expect(saveOf(dialog).disabled).toBe(true);
  type(minimum, "24");
  expect(said(minimum)).toBe("Less than this is low");
  expect(said(upTo)).toBe("Empty both to remove the limits");
  expect(saveOf(dialog).disabled).toBe(false);
  expect(put).not.toHaveBeenCalled();
});

test("saving sends the base unit, closes the dialog and shows the new figures on the card", async () => {
  const gram = {
    ...rows[1],
    limits: { minimum: "500.0000", up_to: "2500.0000" },
  };
  const get = stub({ base_unit: "g" }, [gram], BUYER);
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => {
    // From now on the server answers what was saved.
    const answer = get.getMockImplementation() as unknown as (
      path: string,
    ) => Promise<unknown>;
    get.mockImplementation((async (path: string) =>
      path === LIMITS
        ? answered([
            { ...gram, limits: { minimum: "1500.0000", up_to: "4000.0000" } },
          ])
        : answer(path)) as never);
    return answered({ minimum: "1500.0000", up_to: "4000.0000" });
  }) as never);
  renderAt("/orgs/o1/catalogue/p1", flags);
  const dialog = await openAtMill();
  const invalidate = vi.spyOn(QueryClient.prototype, "invalidateQueries");
  const minimum = dialog.getByLabelText<HTMLInputElement>("Minimum, kg");
  expect(minimum.value).toBe("0.5");
  type(minimum, "1,5");
  type(dialog.getByLabelText("Up to, kg"), "4");
  fireEvent.click(saveOf(dialog));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(put).toHaveBeenCalledWith(SET, {
    params: { path: { org_id: "o1", point_id: "pB", product_id: "p1" } },
    body: { minimum: "1500.0000", up_to: "4000.0000" },
  });
  const table = within(await region()).getByRole("table");
  await waitFor(() =>
    expect(cells(table, "Mill").slice(2, 4)).toEqual(["1.5 kg", "4 kg"]),
  );
  // The tab Limits and the product's page at the point are read again too.
  for (const queryKey of [
    ["orgs", "o1", "purchasing"],
    ["orgs", "o1", "stock", "points", "pB"],
  ]) {
    expect(invalidate).toHaveBeenCalledWith({ queryKey });
  }
});

test("emptying both removes the limits", async () => {
  stub({}, rows, BUYER);
  const del = vi.spyOn(client, "DELETE").mockResolvedValue(answered());
  renderAt("/orgs/o1/catalogue/p1", flags);
  const dialog = await openAtMill();
  type(dialog.getByLabelText("Minimum, pcs"), "");
  type(dialog.getByLabelText("Up to, pcs"), "");
  fireEvent.click(saveOf(dialog));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(del).toHaveBeenCalledWith(SET, {
    params: { path: { org_id: "o1", point_id: "pB", product_id: "p1" } },
  });
});

test("a refusal is said in the dialog, which stays open", async () => {
  stub({}, rows, BUYER);
  vi.spyOn(client, "PUT").mockResolvedValue({
    data: undefined,
    error: { code: "stock_limits_not_ingredient" },
    response: new Response(null, { status: 409 }),
  } as never);
  renderAt("/orgs/o1/catalogue/p1", flags);
  const dialog = await openAtMill();
  type(dialog.getByLabelText("Minimum, pcs"), "10");
  fireEvent.click(saveOf(dialog));
  await dialog.findByText("Limits are set for an ingredient.");
});
