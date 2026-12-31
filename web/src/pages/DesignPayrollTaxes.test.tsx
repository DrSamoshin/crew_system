import { screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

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

// February 2026 with a list of two taxes: Income tax withheld and Social fund on both sides, read as
// one. Vera's 170.00 has 64.31 of taxes; Ivan's 900.00 is shared, with 340.47 of taxes.
const taxed = {
  month: "2026-02",
  totals: {
    payroll: "1070.00",
    labour: "234.31",
    shared: "1240.47",
    taxes: "404.78",
    total_with_taxes: "1474.78",
  },
  points: [
    {
      point_id: "pA",
      name: "Centre",
      shifts: "60.00",
      salaries: "0.00",
      absences: "67.50",
      taxes: "48.23",
      labour: "175.73",
      opening_hours: "336.00",
      share: "620.24",
      after_distribution: "795.97",
    },
    {
      point_id: "pB",
      name: "Station",
      shifts: "42.50",
      salaries: "0.00",
      absences: "0.00",
      taxes: "16.08",
      labour: "58.58",
      opening_hours: "336.00",
      share: "620.23",
      after_distribution: "678.81",
    },
  ],
  employees: [
    {
      employee_id: "e2",
      name: "Vera",
      salaries: "0.00",
      shifts: "80.00",
      absences: "90.00",
      total: "170.00",
      taxes: [
        { name: "Income tax", amount: "25.70" },
        { name: "Social fund", amount: "38.61" },
      ],
      total_with_taxes: "234.31",
    },
    {
      employee_id: "e3",
      name: "Ivan",
      salaries: "900.00",
      shifts: "0.00",
      absences: "0.00",
      total: "900.00",
      taxes: [
        { name: "Income tax", amount: "136.05" },
        { name: "Social fund", amount: "204.42" },
      ],
      total_with_taxes: "1240.47",
    },
  ],
  warnings: [],
};

const untaxed = {
  month: "2026-02",
  totals: { payroll: "1070.00", labour: "170.00", shared: "900.00" },
  points: taxed.points.map(
    ({
      point_id,
      name,
      shifts,
      salaries,
      absences,
      labour,
      opening_hours,
      share,
      after_distribution,
    }) => ({
      point_id,
      name,
      shifts,
      salaries,
      absences,
      labour,
      opening_hours,
      share,
      after_distribution,
    }),
  ),
  employees: taxed.employees.map(
    ({ employee_id, name, salaries, shifts, absences, total }) => ({
      employee_id,
      name,
      salaries,
      shifts,
      absences,
      total,
    }),
  ),
  warnings: [],
};

function stub(payroll: unknown) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [{ right: "org.payroll.view", via_platform_role: false }],
      points: [],
    },
    "/v1/orgs/{org_id}/payroll": payroll,
  });
}

test("with taxes: take-home, taxes and the total first, Taxes by point, each tax by employee", async () => {
  stub(taxed);
  renderAt("/orgs/o1/payroll?month=2026-02", { payTaxes: true });

  const takeHome = (await screen.findAllByText("Take-home"))[0]
    ?.parentElement as HTMLElement;
  within(takeHome).getByText("1070.00");
  within(takeHome).getByText("What the employees receive");
  screen.getByText("Income tax, Social fund");
  screen.getByText("Points 234.31 + shared costs 1240.47");
  expect(screen.getAllByText("1474.78").length).toBeGreaterThan(0);

  const [byPoint, byEmployee] = screen.getAllByRole("table") as HTMLElement[];
  const heads = within(byPoint as HTMLElement)
    .getAllByRole("columnheader")
    .map((h) => h.textContent);
  expect(heads.slice(0, 6)).toEqual([
    "Point",
    "Shifts",
    "Salaries",
    "Absences",
    "Taxes",
    "Labour of the point",
  ]);
  const total = within(byPoint as HTMLElement)
    .getByRole("rowheader", { name: "Total" })
    .closest("tr") as HTMLElement;
  within(total).getByText("64.31");

  const employeeHeads = within(byEmployee as HTMLElement)
    .getAllByRole("columnheader")
    .map((h) => h.textContent);
  expect(employeeHeads.slice(2, 9)).toEqual([
    "Salaries",
    "Shifts",
    "Absences",
    "Take-home",
    "Income tax",
    "Social fund",
    "Total with taxes",
  ]);
  const vera = within(byEmployee as HTMLElement)
    .getByText("Vera")
    .closest("tr") as HTMLElement;
  for (const v of ["170.00", "25.70", "38.61", "234.31"]) {
    within(vera).getByText(v);
  }
  // A phone card: the total with taxes, and take-home with taxes in one sum.
  screen.getByText("Take-home 170.00 · taxes 64.31");
  screen.getByText(
    "Taxes are calculated at the organisation's average rates — a payslip may differ.",
  );
});

test("a month with no list looks as without taxes", async () => {
  stub(untaxed);
  renderAt("/orgs/o1/payroll?month=2026-02", { payTaxes: true });

  await screen.findAllByText("Organisation payroll");
  expect(screen.queryByText("Take-home")).toBeNull();
  expect(screen.queryByText("Taxes")).toBeNull();
  expect(screen.queryByText(/average rates/)).toBeNull();
});

test("with pay_taxes off the page looks as without taxes", async () => {
  stub(taxed);
  renderAt("/orgs/o1/payroll?month=2026-02");

  await screen.findAllByText("Organisation payroll");
  expect(screen.queryByText("Total with taxes")).toBeNull();
  expect(screen.queryByText(/average rates/)).toBeNull();
});
