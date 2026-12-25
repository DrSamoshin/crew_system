import { fireEvent, screen, waitFor, within } from "@testing-library/react";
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

const november = {
  month: "2026-11",
  costs: [
    {
      cost: {
        id: "c1",
        name: "Rent",
        category_id: "k1",
        category_name: "Rent",
        point_id: "pA",
        point_name: "Gedimino 12",
        kind: "recurring",
        period_months: 1,
        amount: "1200.00",
        starts_on: "2025-03-01",
      },
      in_month: "1200.00",
    },
    {
      cost: {
        id: "c2",
        name: "Painting the walls",
        category_id: "k2",
        category_name: "Repairs",
        point_id: "pA",
        point_name: "Gedimino 12",
        kind: "one_off",
        amount: "300.00",
        starts_on: "2026-11-12",
      },
      in_month: "300.00",
    },
    {
      cost: {
        id: "c3",
        name: "Property insurance",
        category_id: "k3",
        category_name: "Insurance",
        point_id: "pB",
        point_name: "Pilies 4",
        kind: "recurring",
        period_months: 12,
        amount: "1200.00",
        starts_on: "2026-04-01",
        ends_on: "2027-03-31",
      },
      in_month: "100.00",
    },
    {
      cost: {
        id: "c4",
        name: "Bookkeeper",
        category_id: "k4",
        category_name: "Accounting",
        kind: "recurring",
        period_months: 1,
        amount: "400.00",
        starts_on: "2025-03-01",
      },
      in_month: "400.00",
    },
  ],
  total: "2000.00",
};

const categories = [
  { id: "k1", name: "Rent", hidden: false, costs: 1 },
  { id: "k2", name: "Repairs", hidden: false, costs: 1 },
];

const points = [
  { id: "pA", name: "Gedimino 12", hours: [] },
  { id: "pB", name: "Pilies 4", hours: [] },
];

function stub(
  answers: Record<string, unknown>,
  rights = ["org.costs.view", "org.payroll.view"],
  pointRights: { point_id: string; rights: string[] }[] = [],
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: pointRights,
    },
    "/v1/orgs/{org_id}/cost-categories": categories,
    "/v1/orgs/{org_id}/points": points,
    ...answers,
  });
}

test("the costs of a month: name with category, point or Shared, when, amount, the month's part, total", async () => {
  stub({ "/v1/orgs/{org_id}/costs": november });
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const table = await screen.findByRole("table");
  within(table).getByText("In November");
  const row = (name: string) =>
    within(table).getAllByText(name)[0]?.closest("tr") as HTMLElement;
  for (const v of ["Rent", "Gedimino 12", "Monthly since 1 Mar 2025"]) {
    within(row("Rent")).getAllByText(v);
  }
  within(row("Painting the walls")).getByText("12 Nov 2026");
  within(row("Painting the walls")).getByText("Repairs");
  const insurance = row("Property insurance");
  for (const v of [
    "Pilies 4",
    "Yearly, 1 Apr 2026 – 31 Mar 2027",
    "1200.00",
    "100.00",
  ]) {
    within(insurance).getByText(v);
  }
  within(row("Bookkeeper")).getByText("Shared");
  const total = within(table)
    .getByRole("rowheader", { name: "Total" })
    .closest("tr") as HTMLElement;
  within(total).getByText("2000.00");

  // A phone shows cards: the month's part, the category and how often a cost repeats; with more
  // than one point or Shared shown, the point or Shared too.
  screen.getByText("Insurance · Pilies 4");
  screen.getByText("Accounting · Shared");
  screen.getByText("4 costs in November");
  screen.getByText("Yearly 1200.00");
  screen.getByText("12 Nov");
});

test("filters by point, Shared among them, and by category; the address keeps them", async () => {
  const get = stub({ "/v1/orgs/{org_id}/costs": november });
  const router = renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const point = await screen.findByRole("combobox", { name: "Point" });
  await waitFor(() =>
    expect(
      within(point)
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["All points and shared", "Gedimino 12", "Pilies 4", "Shared"]),
  );
  fireEvent.change(point, { target: { value: "shared" } });
  await waitFor(() =>
    expect(router.state.location.search).toBe("?month=2026-11&point=shared"),
  );
  const category = screen.getByRole("combobox", { name: "Category" });
  expect(
    within(category)
      .getAllByRole("option")
      .map((o) => o.textContent),
  ).toEqual(["All categories", "Rent", "Repairs"]);
  fireEvent.change(category, { target: { value: "k2" } });
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/costs", {
      params: {
        path: { org_id: "o1" },
        query: { month: "2026-11", point: "shared", category: "k2" },
      },
    }),
  );
});

test("filtered to one point a phone card names no point", async () => {
  stub({
    "/v1/orgs/{org_id}/costs": {
      ...november,
      costs: november.costs.filter((m) => m.cost.point_id === "pA"),
      total: "1500.00",
    },
  });
  renderAt("/orgs/o1/costs?month=2026-11&point=pA", { costs: true });

  await screen.findByText("2 costs in November");
  expect(screen.queryByText("Rent · Gedimino 12")).toBeNull();
});

test("a point's name comes with its cost, with or without points.view", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [{ right: "org.costs.view", via_platform_role: false }],
      points: [],
    },
    "/v1/orgs/{org_id}/cost-categories": categories,
    // Without points.view the list of points holds only the reader's own.
    "/v1/orgs/{org_id}/points": [points[1]],
    "/v1/orgs/{org_id}/costs": november,
  });
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const table = await screen.findByRole("table");
  const rent = within(table)
    .getAllByText("Rent")[0]
    ?.closest("tr") as HTMLElement;
  within(rent).getByText("Gedimino 12");
  const point = screen.getByRole("combobox", { name: "Point" });
  await waitFor(() =>
    expect(
      within(point)
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["All points and shared", "Gedimino 12", "Pilies 4", "Shared"]),
  );
});

test("a reader of one point is offered that point only, with no shared costs", async () => {
  // The server answers only the costs of the reader's point.
  const own = {
    ...november,
    costs: november.costs.filter((m) => m.cost.point_id === "pB"),
    total: "100.00",
  };
  stub(
    { "/v1/orgs/{org_id}/costs": own },
    [],
    [{ point_id: "pB", rights: ["point.costs.view"] }],
  );
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const point = await screen.findByRole("combobox", { name: "Point" });
  await waitFor(() =>
    expect(
      within(point)
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["All points", "Pilies 4"]),
  );
});

test("Economics shows the Costs tab beside Payroll, and the month is kept between them", async () => {
  stub({
    "/v1/orgs/{org_id}/costs": { ...november, costs: [], total: "0.00" },
  });
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  await screen.findByText("No costs in November");
  const tabs = screen.getByRole("navigation", { name: "Economics" });
  expect(
    within(tabs).getByRole("link", { name: "Payroll" }).getAttribute("href"),
  ).toBe("/orgs/o1/payroll?month=2026-11");
  expect(
    within(tabs).getByRole("link", { name: "Costs" }).getAttribute("href"),
  ).toBe("/orgs/o1/costs?month=2026-11");
});

test("without the feature there is no Costs tab and no page", async () => {
  stub({ "/v1/orgs/{org_id}/costs": november });
  renderAt("/orgs/o1/costs?month=2026-11");

  await screen.findAllByText("Economics");
  expect(screen.queryByRole("link", { name: "Costs" })).toBeNull();
  expect(screen.queryByRole("table")).toBeNull();
});

test("the texts are in Russian with the glossary's terms", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub({ "/v1/orgs/{org_id}/costs": november });
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const table = await screen.findByRole("table");
  within(table).getByText("За ноябрь");
  within(table).getAllByText("Ежемесячно с 1 мар. 2025");
  within(table).getByText("Общий");
  screen.getByText("4 расхода за ноябрь");
});

const managed = [
  { id: "k1", name: "Rent", hidden: false, costs: 3 },
  { id: "k2", name: "Taxes", hidden: false, costs: 0 },
  { id: "k3", name: "Opening of Užupio 3", hidden: true, costs: 6 },
];

function send(method: "POST" | "PUT" | "DELETE") {
  return vi.spyOn(client, method).mockImplementation((async () => ({
    data: method === "DELETE" ? undefined : managed[0],
    error: undefined,
    response: new Response(null, { status: method === "DELETE" ? 204 : 200 }),
  })) as never);
}

test("with org.costs.edit Categories opens the window: counts, Rename, Hide or Delete, hidden ones last with Show again", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/costs": november,
      "/v1/orgs/{org_id}/cost-categories": managed,
    },
    ["org.costs.edit", "org.costs.view"],
  );
  const post = send("POST");
  const put = send("PUT");
  const del = send("DELETE");
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Categories" })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Categories of costs" });
  const shown = within(dialog).getByRole("list", {
    name: "Categories of costs",
  });
  const rent = within(shown).getByText("Rent").closest("li") as HTMLElement;
  within(rent).getAllByText("3 costs");
  within(rent).getByRole("button", { name: "Rename" });
  expect(within(rent).queryByRole("button", { name: "Delete" })).toBeNull();
  const taxes = within(shown).getByText("Taxes").closest("li") as HTMLElement;
  within(taxes).getAllByText("No costs");
  const hidden = within(dialog).getByRole("list", { name: "Hidden" });
  within(hidden).getByText("Opening of Užupio 3");
  within(hidden).getByRole("button", { name: "Show again" });
  within(dialog).getByText("A hidden category stays on its costs");

  fireEvent.change(within(dialog).getByLabelText("New category"), {
    target: { value: "Cleaning" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/cost-categories", {
      params: { path: { org_id: "o1" } },
      body: { name: "Cleaning" },
    }),
  );
  fireEvent.click(within(rent).getByRole("button", { name: "Hide" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/cost-categories/{category_id}",
      {
        params: { path: { org_id: "o1", category_id: "k1" } },
        body: { name: "Rent", hidden: true },
      },
    ),
  );
  const remove = within(taxes).getByRole("button", { name: "Delete" });
  await waitFor(() =>
    expect((remove as HTMLButtonElement).disabled).toBe(false),
  );
  fireEvent.click(remove);
  // Deleting is confirmed.
  const confirm = screen.getByRole("dialog", { name: "Delete Taxes?" });
  within(confirm).getByText(
    "The category has no costs, so nothing else changes.",
  );
  expect(del).not.toHaveBeenCalled();
  fireEvent.click(within(confirm).getByRole("button", { name: "Delete" }));
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/cost-categories/{category_id}",
      { params: { path: { org_id: "o1", category_id: "k2" } } },
    ),
  );
  const rename = within(rent).getByRole("button", { name: "Rename" });
  await waitFor(() =>
    expect((rename as HTMLButtonElement).disabled).toBe(false),
  );
  fireEvent.click(rename);
  fireEvent.change(within(dialog).getByLabelText("New name for Rent"), {
    target: { value: "Lease" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/cost-categories/{category_id}",
      {
        params: { path: { org_id: "o1", category_id: "k1" } },
        body: { name: "Lease", hidden: false },
      },
    ),
  );
  const again = within(hidden).getByRole("button", { name: "Show again" });
  await waitFor(() =>
    expect((again as HTMLButtonElement).disabled).toBe(false),
  );
  fireEvent.click(again);
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/cost-categories/{category_id}",
      {
        params: { path: { org_id: "o1", category_id: "k3" } },
        body: { name: "Opening of Užupio 3", hidden: false },
      },
    ),
  );
  // On a phone the actions sit under the dots.
  fireEvent.click(
    within(rent).getByRole("button", { name: "Actions for Rent" }),
  );
  expect(within(rent).getAllByRole("button", { name: "Hide" })).toHaveLength(2);
});

test("without org.costs.edit there is no Categories button", async () => {
  stub({ "/v1/orgs/{org_id}/costs": november });
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  await screen.findByRole("table");
  expect(screen.queryByRole("button", { name: "Categories" })).toBeNull();
});

test("with no category the tab says to create one first and opens the window; without org.costs.edit to ask", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/costs": { ...november, costs: [], total: "0.00" },
      "/v1/orgs/{org_id}/cost-categories": [],
    },
    ["org.costs.edit", "org.costs.view"],
  );
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  await screen.findByText("Create a category first");
  fireEvent.click(screen.getByRole("button", { name: "Open categories" }));
  screen.getByRole("dialog", { name: "Categories of costs" });
});

test("with no category a reader without org.costs.edit is told to ask for one", async () => {
  stub({
    "/v1/orgs/{org_id}/costs": { ...november, costs: [], total: "0.00" },
    "/v1/orgs/{org_id}/cost-categories": [],
  });
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  await screen.findByText("There are no categories of costs yet");
  expect(screen.queryByRole("button", { name: "Open categories" })).toBeNull();
});
