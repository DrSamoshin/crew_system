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
import { monthly } from "./CostDialogs";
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

// Adding a cost and a cost's actions (task #582).

/** Answers a method by path: a body with a status; a path with no answer fails as a 404. */
function answer(
  method: "POST" | "PUT" | "DELETE",
  answers: Record<string, { status: number; body?: unknown }>,
) {
  return vi.spyOn(client, method).mockImplementation((async (path: string) => {
    const a = answers[path] ?? { status: 404, body: { code: "not_found" } };
    return a.status < 300
      ? {
          data: a.body,
          error: undefined,
          response: new Response(null, { status: a.status }),
        }
      : {
          data: undefined,
          error: a.body,
          response: new Response(null, { status: a.status }),
        };
  }) as never);
}

const editor = ["org.costs.edit", "org.costs.view"];

test("monthly spreads an amount over its period, rounded half-up to cents", () => {
  expect(monthly("1200.00", 12)).toBe("100.00");
  expect(monthly("960", 12)).toBe("80.00");
  expect(monthly("1000", 3)).toBe("333.33");
  expect(monthly("0.05", 6)).toBe("0.01");
  expect(monthly("0.03", 12)).toBe("0.00");
  expect(monthly("950.5", 1)).toBe("950.50");
});

test("Add cost: recurring by default, says what a month will cost, and sends the cost", async () => {
  stub({ "/v1/orgs/{org_id}/costs": november }, editor);
  const post = answer("POST", {
    "/v1/orgs/{org_id}/costs": { status: 201, body: november.costs[0]?.cost },
  });
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const [add] = await screen.findAllByRole("button", { name: "Add cost" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Add a cost" });
  within(dialog).getByRole("radio", { name: "Recurring", checked: true });
  // Hidden categories are not offered; For offers the points and Shared.
  expect(
    within(within(dialog).getByLabelText("Category"))
      .getAllByRole("option")
      .map((o) => o.textContent),
  ).toEqual(["Choose a category", "Rent", "Repairs"]);
  const place = within(dialog).getByLabelText("For");
  expect(
    within(place)
      .getAllByRole("option")
      .map((o) => o.textContent),
  ).toEqual(["Choose a point", "Gedimino 12", "Pilies 4", "Shared"]);
  const submit = within(dialog).getByRole("button", { name: "Add cost" });
  expect((submit as HTMLButtonElement).disabled).toBe(true);

  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Property insurance" },
  });
  fireEvent.change(within(dialog).getByLabelText("Category"), {
    target: { value: "k2" },
  });
  fireEvent.change(place, { target: { value: "pB" } });
  fireEvent.change(within(dialog).getByLabelText("Amount"), {
    target: { value: "960" },
  });
  within(dialog).getByText("As it is billed, for the whole period");
  fireEvent.click(within(dialog).getByRole("radio", { name: "Year" }));
  fireEvent.change(within(dialog).getByLabelText("Starts"), {
    target: { value: "2027-01-01" },
  });
  within(dialog).getByText("80.00 a month at Pilies 4 from January 2027");
  fireEvent.click(submit);
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/costs", {
      params: { path: { org_id: "o1" } },
      body: {
        name: "Property insurance",
        category_id: "k2",
        point_id: "pB",
        kind: "recurring",
        amount: "960.00",
        starts_on: "2027-01-01",
        period_months: 12,
      },
    }),
  );
  await waitFor(() =>
    expect(screen.queryByRole("dialog", { name: "Add a cost" })).toBeNull(),
  );
});

test("Add cost: a one-off shared cost with its date, and a refusal shown by its code", async () => {
  stub({ "/v1/orgs/{org_id}/costs": november }, editor);
  const post = answer("POST", {
    "/v1/orgs/{org_id}/costs": {
      status: 409,
      body: { code: "cost_category_hidden" },
    },
  });
  renderAt("/orgs/o1/costs?month=2026-11&point=shared", { costs: true });

  const [add] = await screen.findAllByRole("button", { name: "Add cost" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Add a cost" });
  // For starts at what the list is filtered to.
  expect(
    (within(dialog).getByLabelText("For") as HTMLSelectElement).value,
  ).toBe("shared");
  fireEvent.click(within(dialog).getByRole("radio", { name: "One-off" }));
  expect(within(dialog).queryByLabelText("Starts")).toBeNull();
  expect(within(dialog).queryByRole("radio", { name: "Year" })).toBeNull();
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Audit" },
  });
  fireEvent.change(within(dialog).getByLabelText("Category"), {
    target: { value: "k1" },
  });
  fireEvent.change(within(dialog).getByLabelText("Amount"), {
    target: { value: "300,5" },
  });
  fireEvent.change(within(dialog).getByLabelText("Date"), {
    target: { value: "2026-11-12" },
  });
  within(dialog).getByText("300.50 in November 2026 in shared costs");
  fireEvent.click(within(dialog).getByRole("button", { name: "Add cost" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/costs", {
      params: { path: { org_id: "o1" } },
      body: {
        name: "Audit",
        category_id: "k1",
        kind: "one_off",
        amount: "300.50",
        starts_on: "2026-11-12",
      },
    }),
  );
  await within(dialog).findByText(
    "That category is hidden. Choose another one or show it again.",
  );
});

test("a closed point is not offered for a date on or after it closes", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/costs": november,
      "/v1/orgs/{org_id}/points": [
        { id: "pA", name: "Gedimino 12", hours: [] },
        { id: "pB", name: "Pilies 4", hours: [], closes_on: "2026-12-01" },
      ],
    },
    editor,
  );
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const [add] = await screen.findAllByRole("button", { name: "Add cost" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Add a cost" });
  const options = () =>
    within(within(dialog).getByLabelText("For"))
      .getAllByRole("option")
      .map((o) => o.textContent);
  fireEvent.change(within(dialog).getByLabelText("Starts"), {
    target: { value: "2026-11-30" },
  });
  expect(options()).toContain("Pilies 4");
  fireEvent.change(within(dialog).getByLabelText("For"), {
    target: { value: "pB" },
  });
  fireEvent.change(within(dialog).getByLabelText("Starts"), {
    target: { value: "2026-12-01" },
  });
  expect(options()).not.toContain("Pilies 4");
  // A point chosen before is not left chosen.
  expect(
    (within(dialog).getByLabelText("For") as HTMLSelectElement).value,
  ).toBe("");
});

test("without costs.edit there is no Add cost, and a row opens the cost without actions", async () => {
  stub({ "/v1/orgs/{org_id}/costs": november });
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const table = await screen.findByRole("table");
  expect(screen.queryByRole("button", { name: "Add cost" })).toBeNull();
  fireEvent.click(
    within(table).getByText("Property insurance").closest("tr") as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Property insurance" });
  within(dialog).getByText("Yearly, 1 Apr 2026 – 31 Mar 2027");
  within(dialog).getByText("In November");
  within(dialog).getByText("100.00");
  expect(within(dialog).queryByRole("button", { name: "Correct" })).toBeNull();
  expect(within(dialog).queryByRole("button", { name: "Delete" })).toBeNull();
});

test("a point's editor has the actions on that point's costs only", async () => {
  stub(
    { "/v1/orgs/{org_id}/costs": november },
    [],
    [{ point_id: "pA", rights: ["point.costs.view", "point.costs.edit"] }],
  );
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const table = await screen.findByRole("table");
  fireEvent.click(
    within(table).getByText("Painting the walls").closest("tr") as HTMLElement,
  );
  let dialog = screen.getByRole("dialog", { name: "Painting the walls" });
  // A one-off cost is corrected or deleted, not changed or ended.
  within(dialog).getByRole("button", { name: "Correct" });
  within(dialog).getByRole("button", { name: "Delete" });
  expect(
    within(dialog).queryByRole("button", { name: "Change from a date" }),
  ).toBeNull();
  expect(
    within(dialog).queryByRole("button", { name: "End on a date" }),
  ).toBeNull();
  fireEvent.click(
    within(dialog).getAllByRole("button", { name: "Close" })[0] as HTMLElement,
  );
  fireEvent.click(
    within(table).getByText("Property insurance").closest("tr") as HTMLElement,
  );
  dialog = screen.getByRole("dialog", { name: "Property insurance" });
  expect(within(dialog).queryByRole("button", { name: "Correct" })).toBeNull();
});

test("a recurring cost is changed from a date and ended on a date", async () => {
  stub({ "/v1/orgs/{org_id}/costs": november }, editor);
  const post = answer("POST", {
    "/v1/orgs/{org_id}/costs/{cost_id}/change": {
      status: 201,
      body: november.costs[0]?.cost,
    },
    "/v1/orgs/{org_id}/costs/{cost_id}/end": {
      status: 409,
      body: { code: "cost_end_date" },
    },
  });
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const table = await screen.findByRole("table");
  const open = () => {
    fireEvent.click(
      within(table).getAllByText("Rent")[0]?.closest("tr") as HTMLElement,
    );
    return screen.getByRole("dialog", { name: "Rent" });
  };
  fireEvent.click(
    within(open()).getByRole("button", { name: "Change from a date" }),
  );
  const change = screen.getByRole("dialog", {
    name: "Change Rent from a date",
  });
  within(change).getByText("The months before the date stay as they are.");
  fireEvent.change(within(change).getByLabelText("From"), {
    target: { value: "2026-12-01" },
  });
  fireEvent.change(within(change).getByLabelText("New amount"), {
    target: { value: "1300" },
  });
  fireEvent.click(within(change).getByRole("button", { name: "Change" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/costs/{cost_id}/change",
      {
        params: { path: { org_id: "o1", cost_id: "c1" } },
        body: { from: "2026-12-01", amount: "1300.00" },
      },
    ),
  );
  await waitFor(() =>
    expect(screen.queryByRole("dialog", { name: "Rent" })).toBeNull(),
  );

  fireEvent.click(
    within(open()).getByRole("button", { name: "End on a date" }),
  );
  const end = screen.getByRole("dialog", { name: "End Rent" });
  fireEvent.change(within(end).getByLabelText("Last day"), {
    target: { value: "2026-11-30" },
  });
  fireEvent.click(within(end).getByRole("button", { name: "End" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/costs/{cost_id}/end", {
      params: { path: { org_id: "o1", cost_id: "c1" } },
      body: { on: "2026-11-30" },
    }),
  );
  await within(end).findByText("A cost cannot end before its first day.");
});

test("Correct and Delete say which months they recalculate", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/costs": november,
      "/v1/orgs/{org_id}/costs/{cost_id}/months": {
        months: [{ from: "2026-04", to: "2027-03" }],
      },
    },
    editor,
  );
  const post = answer("POST", {
    "/v1/orgs/{org_id}/costs/{cost_id}/correction-months": {
      status: 200,
      body: { months: [{ from: "2026-04" }] },
    },
  });
  const put = answer("PUT", {
    "/v1/orgs/{org_id}/costs/{cost_id}": {
      status: 200,
      body: november.costs[2]?.cost,
    },
  });
  const del = answer("DELETE", {
    "/v1/orgs/{org_id}/costs/{cost_id}": { status: 204 },
  });
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const table = await screen.findByRole("table");
  const open = () => {
    fireEvent.click(
      within(table)
        .getByText("Property insurance")
        .closest("tr") as HTMLElement,
    );
    return screen.getByRole("dialog", { name: "Property insurance" });
  };
  fireEvent.click(within(open()).getByRole("button", { name: "Correct" }));
  const correct = screen.getByRole("dialog", {
    name: "Correct Property insurance",
  });
  // The form holds the cost as entered, its hidden category kept.
  expect(
    (within(correct).getByLabelText("Name") as HTMLInputElement).value,
  ).toBe("Property insurance");
  expect(
    (within(correct).getByLabelText("Category") as HTMLSelectElement).value,
  ).toBe("k3");
  expect(
    (within(correct).getByLabelText("Ends") as HTMLInputElement).value,
  ).toBe("2027-03-31");
  fireEvent.change(within(correct).getByLabelText("Ends"), {
    target: { value: "" },
  });
  await within(correct).findByText("Correcting recalculates April 2026 on.");
  expect(post).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/costs/{cost_id}/correction-months",
    {
      params: { path: { org_id: "o1", cost_id: "c3" } },
      body: {
        name: "Property insurance",
        category_id: "k3",
        point_id: "pB",
        kind: "recurring",
        amount: "1200.00",
        starts_on: "2026-04-01",
        period_months: 12,
      },
    },
  );
  fireEvent.click(within(correct).getByRole("button", { name: "Correct" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith("/v1/orgs/{org_id}/costs/{cost_id}", {
      params: { path: { org_id: "o1", cost_id: "c3" } },
      body: {
        name: "Property insurance",
        category_id: "k3",
        point_id: "pB",
        kind: "recurring",
        amount: "1200.00",
        starts_on: "2026-04-01",
        period_months: 12,
      },
    }),
  );
  await waitFor(() =>
    expect(
      screen.queryByRole("dialog", { name: "Property insurance" }),
    ).toBeNull(),
  );

  fireEvent.click(within(open()).getByRole("button", { name: "Delete" }));
  const remove = screen.getByRole("dialog", {
    name: "Delete Property insurance?",
  });
  await within(remove).findByText(
    "Deleting recalculates April 2026 – March 2027. Nothing else changes.",
  );
  expect(del).not.toHaveBeenCalled();
  fireEvent.click(within(remove).getByRole("button", { name: "Delete" }));
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith("/v1/orgs/{org_id}/costs/{cost_id}", {
      params: { path: { org_id: "o1", cost_id: "c3" } },
    }),
  );
});

test("the dialog's texts are in Russian with the glossary's terms", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub({ "/v1/orgs/{org_id}/costs": november }, editor);
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const [add] = await screen.findAllByRole("button", {
    name: "Добавить расход",
  });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Новый расход" });
  within(dialog).getByRole("radio", { name: "Разовый" });
  within(dialog).getByRole("radio", { name: "Постоянный" });
  for (const p of ["Месяц", "Квартал", "Полгода", "Год"]) {
    within(dialog).getByRole("radio", { name: p });
  }
});

const closingPoints = [
  { id: "pA", name: "Gedimino 12", hours: [] },
  { id: "pB", name: "Pilies 4", hours: [], closes_on: "2026-12-01" },
];

test("Add cost: a recurring cost of a closed point needs an end by its last day", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/costs": november,
      "/v1/orgs/{org_id}/points": closingPoints,
    },
    editor,
  );
  const post = answer("POST", {
    "/v1/orgs/{org_id}/costs": { status: 201, body: november.costs[2]?.cost },
  });
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const [add] = await screen.findAllByRole("button", { name: "Add cost" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Add a cost" });
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Cleaning" },
  });
  fireEvent.change(within(dialog).getByLabelText("Category"), {
    target: { value: "k1" },
  });
  fireEvent.change(within(dialog).getByLabelText("Amount"), {
    target: { value: "100" },
  });
  fireEvent.change(within(dialog).getByLabelText("Starts"), {
    target: { value: "2026-11-01" },
  });
  fireEvent.change(within(dialog).getByLabelText("For"), {
    target: { value: "pB" },
  });
  const submit = within(dialog).getByRole("button", { name: "Add cost" });
  const ends = within(dialog).getByLabelText("Ends") as HTMLInputElement;
  const text =
    "Pilies 4 is closed: the cost ends by its last day, 30 Nov 2026.";
  within(dialog).getByText(text);
  expect(ends.required).toBe(true);
  expect(ends.max).toBe("2026-11-30");
  expect((submit as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(ends, { target: { value: "2026-12-15" } });
  expect(ends.getAttribute("aria-invalid")).toBe("true");
  expect((submit as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(ends, { target: { value: "2026-11-30" } });
  expect((submit as HTMLButtonElement).disabled).toBe(false);
  fireEvent.click(submit);
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/costs", {
      params: { path: { org_id: "o1" } },
      body: {
        name: "Cleaning",
        category_id: "k1",
        point_id: "pB",
        kind: "recurring",
        amount: "100.00",
        starts_on: "2026-11-01",
        period_months: 1,
        ends_on: "2026-11-30",
      },
    }),
  );
});

test("Add cost: a one-off cost or an open point needs no end", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/costs": november,
      "/v1/orgs/{org_id}/points": closingPoints,
    },
    editor,
  );
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const [add] = await screen.findAllByRole("button", { name: "Add cost" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Add a cost" });
  fireEvent.change(within(dialog).getByLabelText("For"), {
    target: { value: "pA" },
  });
  expect(
    (within(dialog).getByLabelText("Ends") as HTMLInputElement).required,
  ).toBe(false);
  expect(within(dialog).queryByText(/is closed/)).toBeNull();
  fireEvent.change(within(dialog).getByLabelText("For"), {
    target: { value: "pB" },
  });
  fireEvent.click(within(dialog).getByRole("radio", { name: "One-off" }));
  expect(within(dialog).queryByText(/is closed/)).toBeNull();
});

test("Change from a date and End on a date of a closed point's cost name its last day", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/costs": november,
      "/v1/orgs/{org_id}/points": closingPoints,
    },
    editor,
  );
  answer("POST", {});
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const table = await screen.findByRole("table");
  const open = () => {
    fireEvent.click(
      within(table)
        .getByText("Property insurance")
        .closest("tr") as HTMLElement,
    );
    return screen.getByRole("dialog", { name: "Property insurance" });
  };
  const text =
    "Pilies 4 is closed: the cost ends by its last day, 30 Nov 2026.";
  fireEvent.click(
    within(open()).getByRole("button", { name: "Change from a date" }),
  );
  const change = screen.getByRole("dialog", {
    name: "Change Property insurance from a date",
  });
  within(change).getByText(text);
  const from = within(change).getByLabelText("From") as HTMLInputElement;
  expect(from.max).toBe("2026-11-30");
  fireEvent.change(within(change).getByLabelText("New amount"), {
    target: { value: "1300" },
  });
  fireEvent.change(from, { target: { value: "2026-12-01" } });
  expect(from.getAttribute("aria-invalid")).toBe("true");
  within(change).getByText(text);
  expect(
    (
      within(change).getByRole("button", {
        name: "Change",
      }) as HTMLButtonElement
    ).disabled,
  ).toBe(true);
  fireEvent.change(from, { target: { value: "2026-11-01" } });
  expect(
    (
      within(change).getByRole("button", {
        name: "Change",
      }) as HTMLButtonElement
    ).disabled,
  ).toBe(false);
  fireEvent.click(within(change).getByRole("button", { name: "Cancel" }));

  fireEvent.click(
    within(
      screen.getByRole("dialog", { name: "Property insurance" }),
    ).getByRole("button", { name: "Correct" }),
  );
  const correct = screen.getByRole("dialog", {
    name: "Correct Property insurance",
  });
  const ends = within(correct).getByLabelText("Ends") as HTMLInputElement;
  expect(ends.required).toBe(true);
  expect(ends.max).toBe("2026-11-30");
  within(correct).getByText(text);
  expect(
    (
      within(correct).getByRole("button", {
        name: "Correct",
      }) as HTMLButtonElement
    ).disabled,
  ).toBe(true);
  fireEvent.change(ends, { target: { value: "2026-11-30" } });
  expect(
    (
      within(correct).getByRole("button", {
        name: "Correct",
      }) as HTMLButtonElement
    ).disabled,
  ).toBe(false);
  fireEvent.click(within(correct).getByRole("button", { name: "Cancel" }));

  fireEvent.click(
    within(
      screen.getByRole("dialog", { name: "Property insurance" }),
    ).getByRole("button", { name: "End on a date" }),
  );
  const end = screen.getByRole("dialog", { name: "End Property insurance" });
  const last = within(end).getByLabelText("Last day") as HTMLInputElement;
  expect(last.max).toBe("2026-11-30");
  fireEvent.change(last, { target: { value: "2026-12-15" } });
  within(end).getByText(text);
  expect(last.getAttribute("aria-invalid")).toBe("true");
  expect(
    (within(end).getByRole("button", { name: "End" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
  fireEvent.change(last, { target: { value: "2026-11-30" } });
  expect(
    (within(end).getByRole("button", { name: "End" }) as HTMLButtonElement)
      .disabled,
  ).toBe(false);
});

test("the server's cost_must_end_by is shown with its day, in English and Russian", async () => {
  for (const [language, name, button, label, sentence] of [
    [
      "en",
      "End Rent",
      "End on a date",
      "Last day",
      "The point is closed: a recurring cost of it must end by its last day, 30 Nov 2026.",
    ],
    [
      "ru",
      "Завершить Rent",
      "Завершить с даты",
      "Последний день",
      /последнего дня, 30 /,
    ],
  ] as const) {
    window.localStorage.setItem("crew.language", language);
    stub({ "/v1/orgs/{org_id}/costs": november }, editor);
    answer("POST", {
      "/v1/orgs/{org_id}/costs/{cost_id}/end": {
        status: 409,
        body: { code: "cost_must_end_by", params: { last_day: "2026-11-30" } },
      },
    });
    renderAt("/orgs/o1/costs?month=2026-11", { costs: true });
    const table = await screen.findByRole("table");
    fireEvent.click(
      within(table).getAllByText("Rent")[0]?.closest("tr") as HTMLElement,
    );
    fireEvent.click(screen.getByRole("button", { name: button }));
    const end = screen.getByRole("dialog", { name });
    fireEvent.change(within(end).getByLabelText(label), {
      target: { value: "2026-12-15" },
    });
    fireEvent.submit(
      within(end).getByLabelText(label).closest("form") as HTMLElement,
    );
    await within(end).findByText(sentence);
    cleanup();
    vi.restoreAllMocks();
  }
});

test("with cost_points_offered Add cost offers every point of the costs read, with its closing date", async () => {
  // point.costs.edit in an organisation role and no points.view: the list of points shows one point.
  stub(
    {
      "/v1/orgs/{org_id}/costs": november,
      "/v1/orgs/{org_id}/points": [
        { id: "pA", name: "Gedimino 12", hours: [] },
      ],
      "/v1/orgs/{org_id}/cost-points": [
        { id: "pA", name: "Gedimino 12" },
        { id: "pB", name: "Pilies 4", closes_on: "2026-12-01" },
      ],
    },
    ["point.costs.view", "point.costs.edit"],
  );
  renderAt("/orgs/o1/costs?month=2026-11", {
    costs: true,
    costPointsOffered: true,
  });

  const [add] = await screen.findAllByRole("button", { name: "Add cost" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Add a cost" });
  const options = () =>
    within(within(dialog).getByLabelText("For"))
      .getAllByRole("option")
      .map((o) => o.textContent);
  fireEvent.change(within(dialog).getByLabelText("Starts"), {
    target: { value: "2026-11-30" },
  });
  await waitFor(() => expect(options()).toContain("Pilies 4"));
  expect(options()).toContain("Gedimino 12");
  // No Shared without org.costs.edit.
  expect(options()).not.toContain("Shared");
  fireEvent.change(within(dialog).getByLabelText("Starts"), {
    target: { value: "2026-12-01" },
  });
  expect(options()).not.toContain("Pilies 4");
  // Dated before, a recurring cost of the closed point ends by its last day, from that read.
  fireEvent.change(within(dialog).getByLabelText("Starts"), {
    target: { value: "2026-11-01" },
  });
  fireEvent.change(within(dialog).getByLabelText("For"), {
    target: { value: "pB" },
  });
  within(dialog).getByText(
    "Pilies 4 is closed: the cost ends by its last day, 30 Nov 2026.",
  );
  expect((within(dialog).getByLabelText("Ends") as HTMLInputElement).max).toBe(
    "2026-11-30",
  );
});

test("with cost_points_offered off the points come from the list of points", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/costs": november,
      "/v1/orgs/{org_id}/points": [
        { id: "pA", name: "Gedimino 12", hours: [] },
      ],
      "/v1/orgs/{org_id}/cost-points": [
        { id: "pA", name: "Gedimino 12" },
        { id: "pB", name: "Pilies 4" },
      ],
    },
    ["point.costs.view", "point.costs.edit"],
  );
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true });

  const [add] = await screen.findAllByRole("button", { name: "Add cost" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Add a cost" });
  expect(
    within(within(dialog).getByLabelText("For"))
      .getAllByRole("option")
      .map((o) => o.textContent),
  ).toEqual(["Choose a point", "Gedimino 12"]);
});

test("with equipment a row names its item, and choosing an item in Add cost sets the point and locks it", async () => {
  const withItem = {
    ...november,
    costs: [
      ...november.costs,
      {
        cost: {
          id: "c5",
          name: "Service contract",
          category_id: "k2",
          category_name: "Repairs",
          point_id: "pA",
          point_name: "Gedimino 12",
          equipment_id: "i1",
          equipment_name: "Grinder",
          kind: "one_off",
          amount: "40.00",
          starts_on: "2026-11-20",
        },
        in_month: "40.00",
      },
    ],
  };
  stub(
    {
      "/v1/orgs/{org_id}/costs": withItem,
      "/v1/orgs/{org_id}/equipment": [
        {
          id: "i1",
          name: "Grinder",
          point_id: "pB",
          point_name: "Pilies 4",
          bought_on: "2026-02-01",
          price: "2400.00",
          useful_life_months: 24,
          month_write_off: "100.00",
          left: "1400.00",
        },
      ],
    },
    editor,
  );
  const post = answer("POST", {
    "/v1/orgs/{org_id}/costs": { status: 201, body: withItem.costs[4]?.cost },
  });
  renderAt("/orgs/o1/costs?month=2026-11", { costs: true, equipment: true });

  const table = await screen.findByRole("table");
  within(table).getByText("Repairs · Grinder");

  const [add] = await screen.findAllByRole("button", { name: "Add cost" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Add a cost" });
  const item = await within(dialog).findByLabelText("Equipment");
  fireEvent.change(item, { target: { value: "i1" } });
  const place = within(dialog).getByLabelText("For") as HTMLSelectElement;
  expect(place.disabled).toBe(true);
  expect(place.value).toBe("pB");
  fireEvent.click(within(dialog).getByRole("radio", { name: "One-off" }));
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Descaling" },
  });
  fireEvent.change(within(dialog).getByLabelText("Category"), {
    target: { value: "k2" },
  });
  fireEvent.change(within(dialog).getByLabelText("Amount"), {
    target: { value: "40" },
  });
  fireEvent.change(within(dialog).getByLabelText("Date"), {
    target: { value: "2026-11-20" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add cost" }));
  await waitFor(() => expect(post).toHaveBeenCalled());
  const body = (post.mock.calls[0]?.[1] as { body: Record<string, unknown> })
    .body;
  expect(body.equipment_id).toBe("i1");
  expect(body.point_id).toBeUndefined();
});
