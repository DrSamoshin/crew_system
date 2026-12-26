import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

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

const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};

// The mock-up's November: two points and shared costs of payroll 2,880.00, costs 650.00 and
// equipment 100.00.
const november = {
  month: "2026-11",
  with_labour: true,
  points: [
    {
      point_id: "pA",
      point_name: "Gedimino 12",
      labour: "5122.00",
      costs: "2070.00",
      write_off: "250.00",
      before: "7442.00",
      working_days: 30,
      share: "1396.15",
      after: "8838.15",
    },
    {
      point_id: "pB",
      point_name: "Pilies 4",
      labour: "4080.50",
      costs: "1190.00",
      write_off: "170.00",
      before: "5440.50",
      working_days: 26,
      share: "2233.85",
      after: "7674.35",
    },
  ],
  categories: [
    {
      category_id: "k1",
      category_name: "Rent",
      equipment: false,
      points: ["1200.00", "950.00"],
      shared: "0.00",
      total: "2150.00",
    },
    {
      category_id: "k2",
      category_name: "Marketing",
      equipment: false,
      points: ["0.00", "0.00"],
      shared: "650.00",
      total: "650.00",
    },
    {
      equipment: true,
      points: ["250.00", "170.00"],
      shared: "100.00",
      total: "520.00",
    },
  ],
  totals: {
    total: "16512.50",
    own: "12882.50",
    shared: "3630.00",
    undistributed: "0.00",
  },
};

function stub(report: unknown) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [
        { right: "org.costs.view", via_platform_role: false },
        { right: "org.payroll.view", via_platform_role: false },
      ],
      points: [],
    },
    "/v1/orgs/{org_id}/month-report": report,
  });
}

test("the month report: totals, the table by point with its rule, and the table by category", async () => {
  stub(november);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
  });

  await screen.findAllByText("The month cost");
  screen.getAllByText("16512.50");
  screen.getByText("2 points, before distribution");
  const [byPoint, byCategory] = screen.getAllByRole("table");
  const row = within(byPoint as HTMLElement)
    .getByRole("rowheader", { name: "Gedimino 12" })
    .closest("tr") as HTMLElement;
  for (const figure of [
    "5122.00",
    "2070.00",
    "250.00",
    "7442.00",
    "30",
    "1396.15",
    "8838.15",
  ]) {
    within(row).getByText(figure);
  }
  // A figure opens what it is made of.
  expect(
    within(row).getByRole("link", { name: "5122.00" }).getAttribute("href"),
  ).toBe("/orgs/o1/payroll?month=2026-11");
  expect(
    within(row).getByRole("link", { name: "2070.00" }).getAttribute("href"),
  ).toBe("/orgs/o1/costs?month=2026-11&point=pA");
  expect(
    within(row).getByRole("link", { name: "250.00" }).getAttribute("href"),
  ).toBe("/orgs/o1/equipment");
  screen.getByText(
    "Shared costs: payroll 2880.00, costs 650.00, equipment 100.00 — distributed by working days",
  );

  const rent = within(byCategory as HTMLElement)
    .getByRole("rowheader", { name: "Rent" })
    .closest("tr") as HTMLElement;
  expect(
    within(rent).getByRole("link", { name: "950.00" }).getAttribute("href"),
  ).toBe("/orgs/o1/costs?month=2026-11&point=pB&category=k1");
  const marketing = within(byCategory as HTMLElement)
    .getByRole("rowheader", { name: "Marketing" })
    .closest("tr") as HTMLElement;
  expect(
    within(marketing)
      .getByRole("link", { name: "650.00" })
      .getAttribute("href"),
  ).toBe("/orgs/o1/costs?month=2026-11&point=shared&category=k2");
  within(byCategory as HTMLElement).getByRole("rowheader", {
    name: "Equipment write-off",
  });
  within(byCategory as HTMLElement).getByRole("columnheader", {
    name: "Shared",
  });
  screen.getByText("Without labour");
});

test("a phone shows the points or the categories", async () => {
  stub(november);
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
  });

  const points = await screen.findByRole("listitem", { name: "Gedimino 12" });
  within(points).getByText("Shared costs · 30 working days");
  fireEvent.click(screen.getByRole("radio", { name: "By category" }));
  // Its total and its shared part.
  expect(
    within(screen.getByRole("listitem", { name: "Marketing" })).getAllByText(
      "650.00",
    ),
  ).toHaveLength(2);
});

test("a reader of one point without payroll.view: that point, no labour, no shared costs", async () => {
  stub({
    month: "2026-11",
    with_labour: false,
    points: [
      {
        point_id: "pB",
        point_name: "Pilies 4",
        costs: "1190.00",
        write_off: "170.00",
        before: "1360.00",
      },
    ],
    categories: [
      {
        category_id: "k1",
        category_name: "Rent",
        equipment: false,
        points: ["950.00"],
        total: "950.00",
      },
      { equipment: true, points: ["170.00"], total: "170.00" },
    ],
    totals: { total: "1360.00", own: "1360.00" },
  });
  renderAt("/orgs/o1/costs/report?month=2026-11", {
    costs: true,
    monthReport: true,
  });

  await screen.findAllByText("The month cost without labour");
  const [byPoint, byCategory] = screen.getAllByRole("table");
  expect(
    within(byPoint as HTMLElement)
      .getAllByRole("columnheader")
      .map((h) => h.textContent),
  ).toEqual(["Point", "Costs", "Equipment", "Point's total"]);
  expect(
    within(byCategory as HTMLElement)
      .getAllByRole("columnheader")
      .map((h) => h.textContent),
  ).toEqual(["Category", "Pilies 4", "Total"]);
  expect(screen.queryByText("Shared costs")).toBeNull();
});

test("without the month_report flag there is no report", async () => {
  const get = stub(november);
  renderAt("/orgs/o1/costs/report?month=2026-11", { costs: true });
  await screen.findAllByText("Economics");
  expect(get.mock.calls.map((call) => String(call[0]))).not.toContain(
    "/v1/orgs/{org_id}/month-report",
  );
});
