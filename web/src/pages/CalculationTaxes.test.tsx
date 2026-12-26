import { screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { byName } from "./CalculationTaxes";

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

// Anna's February: 1368.00 take-home with the list of pay-taxes.md#the-list-of-rates.
const anna = {
  employee_id: "e2",
  name: "Anna",
  month: "2026-02",
  salaries: [
    {
      role_id: "r1",
      role_name: "Manager",
      salary: "1500.00",
      days: 20,
      of: 20,
      amount: "1368.00",
      charges: [{ point_id: "pA", point_name: "A", amount: "1368.00" }],
    },
  ],
  shifts: [],
  absences: [],
  total: "1368.00",
};
const rates = [
  { name: "Income tax", kind: "withheld", percent: "13.00" },
  { name: "Social fund", kind: "withheld", percent: "1.00" },
  { name: "Social fund", kind: "on_top", percent: "34.00" },
  { name: "Accident insurance", kind: "on_top", percent: "0.60" },
] as const;
const withTaxes = {
  ...anna,
  taxes: {
    take_home: "1368.00",
    taxes: [
      { rate: rates[0], amount: "206.79" },
      { rate: rates[1], amount: "15.91" },
      { rate: rates[2], amount: "540.84" },
      { rate: rates[3], amount: "9.54" },
    ],
    total_with_taxes: "2141.08",
  },
};

function stub(answers: Record<string, unknown>, rights: string[] = []) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    ...answers,
  });
}

test("a name on both sides is one tax, its rates and amounts together", () => {
  const named = byName(withTaxes.taxes.taxes as never);
  expect(named.map((n) => [n.name, n.rates, n.amount])).toEqual([
    ["Income tax", ["13.00"], "206.79"],
    ["Social fund", ["1.00", "34.00"], "556.75"],
    ["Accident insurance", ["0.60"], "9.54"],
  ]);
});

test("My pay with taxes: take-home, each tax with its rate and amount, the total with taxes and the note", async () => {
  stub({ "/v1/orgs/{org_id}/me/payroll": withTaxes });
  renderAt("/orgs/o1/me/payroll?month=2026-02", { payTaxes: true });

  await screen.findByText("Take-home for February");
  screen.getByText("Take-home — the sum of the rounded lines");
  const taxes = screen.getAllByRole("table")[1] as HTMLElement;
  const social = within(taxes)
    .getByRole("rowheader", { name: "Social fund" })
    .closest("tr") as HTMLElement;
  within(social).getByText("1% + 34%");
  within(social).getByText("Withheld from pay + paid on top");
  within(social).getByText("556.75");
  const income = within(taxes)
    .getByRole("rowheader", { name: "Income tax" })
    .closest("tr") as HTMLElement;
  within(income).getByText("13%");
  within(income).getByText("Withheld from pay");
  within(taxes).getByText("0.6%");
  within(taxes).getByText("2141.08");
  screen.getByText(
    "Calculated at the organisation's average rates — a payslip may differ",
  );
  // The figures: taxes 773.08 in one sum, and the total with taxes.
  screen.getByText("773.08");
  // A phone shows each tax with its rate and side in one line.
  screen.getByText("1% withheld + 34% on top");
  screen.getByText("0.6%, on top");
  screen.getByText("Average rates — a payslip may differ");
});

test("a point-level reader sees their points' part of each tax and the rates", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/staff/{employee_id}/payroll": {
        ...anna,
        total: "1290.00",
        charged_elsewhere: true,
        taxes: {
          take_home: "1290.00",
          taxes: [
            { rate: rates[0], amount: "195.00" },
            { rate: rates[1], amount: "15.00" },
            { rate: rates[2], amount: "510.00" },
            { rate: rates[3], amount: "9.00" },
          ],
          total_with_taxes: "2019.00",
        },
      },
    },
    ["point.payroll.view"],
  );
  renderAt("/orgs/o1/staff/e2/payroll?month=2026-02", { payTaxes: true });

  const taxes = (await screen.findAllByRole("table"))[1] as HTMLElement;
  const social = within(taxes)
    .getByRole("rowheader", { name: "Social fund" })
    .closest("tr") as HTMLElement;
  within(social).getByText("1% + 34%");
  within(social).getByText("525.00");
  within(taxes).getByText("2019.00");
  screen.getByText(
    "Calculated at the organisation's average rates — a payslip may differ",
  );
  // The note on pay charged elsewhere stays, on every width.
  expect(
    screen.getByText(/charged to other points/).closest(".max-md\\:hidden"),
  ).toBeNull();
});

test("the manager's view of the whole calculation carries the taxes", async () => {
  stub({ "/v1/orgs/{org_id}/staff/{employee_id}/payroll": withTaxes }, [
    "org.payroll.view",
  ]);
  renderAt("/orgs/o1/staff/e2/payroll?month=2026-02", { payTaxes: true });

  const taxes = (await screen.findAllByRole("table"))[1] as HTMLElement;
  within(taxes).getByText("1% + 34%");
  within(taxes).getByText("2141.08");
  screen.getByText("Take-home — the sum of the rounded lines");
  screen.getByText("773.08");
});

test("a month with no list looks as without taxes", async () => {
  stub({ "/v1/orgs/{org_id}/me/payroll": anna });
  renderAt("/orgs/o1/me/payroll?month=2026-02", { payTaxes: true });
  await screen.findByText("Your pay for February");
  expect(screen.queryByText("Taxes on it")).toBeNull();
});

test("with pay_taxes off the taxes the server answers are not shown", async () => {
  stub({ "/v1/orgs/{org_id}/me/payroll": withTaxes });
  renderAt("/orgs/o1/me/payroll?month=2026-02");
  await screen.findByText("Your pay for February");
  expect(screen.queryByText("Taxes on it")).toBeNull();
  expect(screen.queryByText(/average rates/)).toBeNull();
});
