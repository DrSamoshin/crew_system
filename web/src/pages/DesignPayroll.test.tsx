import {
  act,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { token } from "../lib/session";
import {
  keepsPlace,
  pinnedOnPhone,
  pinsTotal,
  scrollsInBlock,
} from "../test/block";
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

const organisation = {
  month: "2026-02",
  totals: { payroll: "1070.00", labour: "170.00", shared: "900.00" },
  points: [
    {
      point_id: "pA",
      name: "Centre",
      shifts: "60.00",
      salaries: "0.00",
      absences: "67.50",
      labour: "127.50",
      working_days: 28,
      share: "450.00",
      after_distribution: "577.50",
    },
    {
      point_id: "pB",
      name: "Station",
      shifts: "42.50",
      salaries: "0.00",
      absences: "0.00",
      labour: "42.50",
      working_days: 28,
      share: "450.00",
      after_distribution: "492.50",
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
    },
    {
      employee_id: "e3",
      name: "Ivan",
      salaries: "900.00",
      shifts: "0.00",
      absences: "0.00",
      total: "900.00",
    },
  ],
  warnings: [
    {
      kind: "sick_leave_waiting",
      employee_id: "e3",
      name: "Ivan",
      absence_id: "a1",
      starts_on: "2026-02-16",
      ends_on: "2026-02-17",
    },
    {
      kind: "vacation_differs",
      employee_id: "e2",
      name: "Vera",
      absence_id: "a2",
      starts_on: "2026-02-20",
      ends_on: "2026-02-21",
      amount: "50.00",
      calculated_amount: "45.00",
    },
  ],
};

const pointView = {
  month: "2026-02",
  points: [
    {
      point_id: "pA",
      name: "Centre",
      shifts: "60.00",
      salaries: "0.00",
      absences: "67.50",
      labour: "127.50",
    },
  ],
  employees: [
    {
      employee_id: "e2",
      name: "Vera",
      salaries: "0.00",
      shifts: "60.00",
      absences: "67.50",
      total: "127.50",
    },
  ],
};

const anna = {
  employee_id: "e2",
  name: "Anna",
  month: "2026-02",
  salaries: [
    {
      role_id: "r1",
      role_name: "Manager",
      salary: "1500.00",
      days: 16,
      of: 20,
      amount: "1200.00",
      charges: [{ point_id: "pA", point_name: "A", amount: "1200.00" }],
    },
  ],
  shifts: [
    {
      point_id: "pB",
      point_name: "B",
      hours: "6.00",
      amount: "48.00",
      parts: [
        { role_id: "r2", role_name: "Barista", rate: "8.00", hours: "6.00" },
      ],
    },
  ],
  absences: [
    {
      absence_id: "a1",
      kind: "sick_leave",
      starts_on: "2026-02-09",
      ends_on: "2026-02-12",
      absence_amount: "120.00",
      days: 4,
      of: 4,
      amount: "120.00",
      charges: [
        { point_id: "pA", point_name: "A", amount: "90.00" },
        { point_id: "pB", point_name: "B", amount: "30.00" },
      ],
    },
  ],
  total: "1368.00",
};

const annaAtA = {
  ...anna,
  salaries: [anna.salaries[0]],
  shifts: [],
  absences: [
    {
      absence_id: "a1",
      kind: "sick_leave",
      starts_on: "2026-02-09",
      ends_on: "2026-02-12",
      days: 4,
      of: 4,
      amount: "90.00",
      charges: [{ point_id: "pA", point_name: "A", amount: "90.00" }],
      divided: true,
    },
  ],
  total: "1290.00",
  charged_elsewhere: true,
};

function stub(answers: Record<string, unknown>, rights = ["org.payroll.view"]) {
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

test("the organisation's view: totals, warnings, points with their total and rule, employees", async () => {
  stub({ "/v1/orgs/{org_id}/payroll": organisation });
  const router = renderAt("/orgs/o1/payroll?month=2026-02");

  const payroll = (await screen.findAllByText("Organisation payroll"))[0]
    ?.parentElement as HTMLElement;
  const figure = within(payroll).getByText("1070.00");
  expect(figure.className).toContain("text-display");
  expect(figure.className).toContain("tabular-nums");
  within(screen.getByRole("list", { name: "Warnings" })).getByText(
    "Sick leave waits for an amount — Ivan, 16 Feb – 17 Feb",
  );
  screen.getByText(
    "Vacation amount differs from its calculation — Vera, 50.00 entered, 45.00 calculated",
  );
  const tables = screen.getAllByRole("table");
  const byPoint = tables[0] as HTMLElement;
  const centre = within(byPoint)
    .getByRole("rowheader", { name: "Centre" })
    .closest("tr") as HTMLElement;
  for (const v of ["127.50", "28", "450.00", "577.50"]) {
    within(centre).getByText(v);
  }
  const total = within(byPoint)
    .getByRole("rowheader", { name: "Total" })
    .closest("tr") as HTMLElement;
  await scrollsInBlock(byPoint);
  pinsTotal(total);
  await scrollsInBlock(tables[1] as HTMLElement);
  for (const v of ["102.50", "170.00", "56", "900.00", "1070.00"]) {
    within(total).getByText(v);
  }
  expect(within(total).getByText("102.50").className).toContain("text-right");
  screen.getByText(/distributed by working days/);
  const byEmployee = tables[1] as HTMLElement;
  const vera = within(byEmployee)
    .getByText("Vera")
    .closest("tr") as HTMLElement;
  within(vera).getByText("Differs");
  within(
    within(byEmployee).getByText("Ivan").closest("tr") as HTMLElement,
  ).getByText("No amount");
  fireEvent.click(vera);
  expect(router.state.location.pathname + router.state.location.search).toBe(
    "/orgs/o1/staff/e2/payroll?month=2026-02",
  );
});

test("on a phone the payroll is by employee or by point", async () => {
  stub({ "/v1/orgs/{org_id}/payroll": organisation });
  renderAt("/orgs/o1/payroll?month=2026-02");

  const view = await screen.findByRole("radiogroup", { name: "View" });
  pinnedOnPhone(view);
  expect(
    within(view)
      .getByRole("radio", { name: "By employee" })
      .getAttribute("aria-checked"),
  ).toBe("true");
  fireEvent.click(within(view).getByRole("radio", { name: "By point" }));
  const station = screen.getByRole("listitem", { name: "Station" });
  within(station).getByText("492.50");
  within(station).getByText("after distribution");
  within(station).getByText("Shared costs · 28 working days");
  screen.getByText("2 things need attention");
});

test("the export asks for the month's CSV", async () => {
  const get = stub({ "/v1/orgs/{org_id}/payroll": organisation });
  renderAt("/orgs/o1/payroll?month=2026-02");

  fireEvent.click(
    (await screen.findAllByRole("button", { name: /CSV/ }))[0] as HTMLElement,
  );
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/payroll/export", {
      params: { path: { org_id: "o1" }, query: { month: "2026-02" } },
      parseAs: "blob",
    }),
  );
});

test("a point-level reader sees only their points' labour and parts", async () => {
  stub({ "/v1/orgs/{org_id}/payroll": pointView }, ["point.payroll.view"]);
  renderAt("/orgs/o1/payroll?month=2026-02");

  await screen.findByText("Labour of your points");
  expect(screen.queryByText("Organisation payroll")).toBeNull();
  expect(screen.queryByText("Shared costs")).toBeNull();
  expect(
    screen.queryByRole("columnheader", { name: "Working days" }),
  ).toBeNull();
  expect(screen.queryByRole("button", { name: /CSV/ })).toBeNull();
  expect(screen.queryByRole("rowheader", { name: "Total" })).toBeNull();
  screen.getByText(/The part of each employee’s pay charged to your points/);
  expect(screen.queryByRole("list", { name: "Warnings" })).toBeNull();
});

test("an employee's calculation for an organisation reader: every line, where it goes, and the total", async () => {
  stub({ "/v1/orgs/{org_id}/staff/{employee_id}/payroll": anna });
  renderAt("/orgs/o1/staff/e2/payroll?month=2026-02");

  expect(await screen.findByRole("heading", { name: "Anna" })).toBeTruthy();
  const table = screen.getByRole("table");
  const salary = within(table)
    .getByRole("rowheader", { name: "Manager, salary" })
    .closest("tr") as HTMLElement;
  within(salary).getByText("1500.00 × 16/20 days");
  within(salary).getByText("A");
  within(salary).getByText("1200.00");
  const sick = within(table)
    .getByRole("rowheader", { name: /Sick leave/ })
    .closest("tr") as HTMLElement;
  within(sick).getByText("A 90.00 · B 30.00");
  within(table).getByText("Total — the sum of the rounded lines");
  // What is charged where, summed: A 1290.00, B 78.00.
  screen.getByText("Charged to A");
  screen.getByText("1290.00");
  screen.getByText("Charged to B");
  screen.getByText("78.00");
  expect(
    screen
      .getByRole("link", { name: /Payroll · February 2026/ })
      .getAttribute("href"),
  ).toBe("/orgs/o1/payroll?month=2026-02");
});

test("the payroll's tab is kept when its month changes, and by the link over a calculation", async () => {
  stub({
    "/v1/orgs/{org_id}/payroll": organisation,
    "/v1/orgs/{org_id}/staff/{employee_id}/payroll": anna,
  });
  const router = renderAt("/orgs/o1/payroll?month=2026-02&view=points");
  // The switcher stands twice, for a desktop and for a phone.
  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Previous month" })
    )[0] as HTMLElement,
  );
  await waitFor(() =>
    expect(router.state.location.search).toBe("?month=2026-01&view=points"),
  );
  await waitFor(() =>
    expect(screen.getAllByRole("table").length).toBeGreaterThan(0),
  );
  await act(() => router.navigate("/orgs/o1/staff/e2/payroll?month=2026-03"));
  const back = await screen.findByRole("link", { name: /March 2026/ });
  // The month is the calculation's, the rest as the payroll was looked at.
  expect(back.getAttribute("href")).toBe(
    "/orgs/o1/payroll?month=2026-03&view=points",
  );
});

test("a point reader sees their points' part, with pay charged elsewhere noted", async () => {
  stub({ "/v1/orgs/{org_id}/staff/{employee_id}/payroll": annaAtA }, [
    "point.payroll.view",
  ]);
  renderAt("/orgs/o1/staff/e2/payroll?month=2026-02", {
    payrollParts: true,
  });

  expect(await screen.findByText("Pay charged to your points")).toBeTruthy();
  screen.getByText(/charged to other points or as shared costs — not shown/);
  expect(screen.getAllByText("Your points’ part").length).toBeGreaterThan(0);
  expect(screen.queryByText(/Charged to A/)).toBeNull();
});

test("My pay is in Mine, its total first, with a way to the month's shifts", async () => {
  stub({ "/v1/orgs/{org_id}/me/payroll": anna }, []);
  renderAt("/orgs/o1/me/payroll?month=2026-02");

  const mine = await screen.findByRole("navigation", { name: "Mine" });
  within(mine).getByRole("link", { name: "My pay" });
  const label = await screen.findByText("Your pay for February");
  expect(
    within(label.parentElement as HTMLElement).getByText("1368.00").className,
  ).toContain("text-display");
  expect(
    screen
      .getByRole("link", { name: /Shifts of the month in my calendar/ })
      .getAttribute("href"),
  ).toBe("/orgs/o1/me/calendar?month=2026-02");
});

test("shared costs of a month with no working day are kept on the organisation", async () => {
  stub({
    "/v1/orgs/{org_id}/payroll": {
      ...organisation,
      totals: { ...organisation.totals, undistributed: "900.00" },
    },
  });
  renderAt("/orgs/o1/payroll?month=2026-02", { payrollParts: true });

  expect(
    await screen.findByText("Kept on the organisation, undistributed: 900.00"),
  ).toBeTruthy();
});

test("shifts that pay nothing are named on the calculation", async () => {
  stub({ "/v1/orgs/{org_id}/me/payroll": { ...anna, unpaid_shifts: 2 } }, []);
  renderAt("/orgs/o1/me/payroll?month=2026-02");

  expect(await screen.findByText(/2 shifts pay nothing/)).toBeTruthy();
});

test("a point reader comes back to the employee", async () => {
  stub({ "/v1/orgs/{org_id}/staff/{employee_id}/payroll": annaAtA }, [
    "point.payroll.view",
  ]);
  renderAt("/orgs/o1/staff/e2/payroll?month=2026-02");

  const back = await screen.findByRole("link", { name: "Anna" });
  expect(back.getAttribute("href")).toBe("/orgs/o1/staff/e2");
});

test("in Russian My pay follows the glossary and the language's plurals", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub({ "/v1/orgs/{org_id}/me/payroll": { ...anna, unpaid_shifts: 5 } }, []);
  renderAt("/orgs/o1/me/payroll?month=2026-02", { languages: true });

  await screen.findByRole("navigation", { name: "Моё" });
  await screen.findByText("Ваша зарплата за февраль");
  screen.getByText(/^5 смен не оплачиваются/);
});

// pay.md's example: the manager's salary by calendar days, divided by shifts,
// and a runner's shifts at a rate per shift.
const annaEveryPay = {
  ...anna,
  month: "2026-11",
  salaries: [
    {
      role_id: "r1",
      role_name: "Manager",
      salary: "1500.00",
      days: 24,
      of: 30,
      amount: "1200.00",
      charges: [
        { point_id: "pA", point_name: "A", amount: "800.00", shifts: 12 },
        { point_id: "pB", point_name: "B", amount: "400.00", shifts: 6 },
      ],
    },
    {
      role_id: "r4",
      role_name: "Buyer",
      salary: "300.00",
      days: 30,
      of: 30,
      amount: "300.00",
      charges: [
        { point_id: "pA", point_name: "A", amount: "150.00" },
        { point_id: "pB", point_name: "B", amount: "150.00" },
      ],
    },
  ],
  shifts: [
    {
      point_id: "pB",
      point_name: "B",
      hours: "6.00",
      amount: "88.00",
      parts: [
        { role_id: "r2", role_name: "Barista", rate: "8.00", hours: "6.00" },
        {
          role_id: "r3",
          role_name: "Runner",
          rate: "20.00",
          hours: "0.00",
          shifts: 2,
        },
      ],
    },
  ],
  absences: [],
  total: "1588.00",
};

test("a salary is by calendar days and says how it was divided; shifts per shift are count × rate", async () => {
  stub({ "/v1/orgs/{org_id}/staff/{employee_id}/payroll": annaEveryPay });
  renderAt("/orgs/o1/staff/e2/payroll?month=2026-11");

  expect(await screen.findByRole("heading", { name: "Anna" })).toBeTruthy();
  const table = screen.getByRole("table");
  const manager = within(table)
    .getByRole("rowheader", { name: "Manager, salary" })
    .closest("tr") as HTMLElement;
  within(manager).getByText("1500.00 × 24/30 days");
  within(manager).getByText(/by shifts 12 : 6, A 800\.00 · B 400\.00/);
  const buyer = within(table)
    .getByRole("rowheader", { name: "Buyer, salary" })
    .closest("tr") as HTMLElement;
  within(buyer).getByText(/equally, A 150\.00 · B 150\.00/);
  // Shifts at a rate per shift are a line of their own; the hourly line keeps the rest.
  const runner = within(table)
    .getByRole("rowheader", { name: "Runner, shifts" })
    .closest("tr") as HTMLElement;
  within(runner).getByText("2 × 20.00");
  within(runner).getByText("40.00");
  const barista = within(table)
    .getByRole("rowheader", { name: "Barista, shifts" })
    .closest("tr") as HTMLElement;
  within(barista).getByText("6.00 h × 8.00");
  within(barista).getByText("48.00");
});

test("a point reader sees only the point's share, with no division", async () => {
  stub(
    {
      "/v1/orgs/{org_id}/staff/{employee_id}/payroll": {
        ...annaAtA,
        salaries: [
          {
            role_id: "r1",
            role_name: "Manager",
            days: 24,
            of: 30,
            amount: "800.00",
            charges: [
              { point_id: "pA", point_name: "A", amount: "800.00", shifts: 12 },
            ],
            divided: true,
          },
        ],
      },
    },
    ["org.staff.view", "point.payroll.view"],
  );
  renderAt("/orgs/o1/staff/e2/payroll?month=2026-11");
  const table = await screen.findByRole("table");
  const manager = within(table)
    .getByRole("rowheader", { name: "Manager, salary" })
    .closest("tr") as HTMLElement;
  expect(within(manager).queryByText(/by shifts/)).toBeNull();
  within(manager).getByText("800.00");
});

// month_economics (#1312): opening hours in place of working days.
const byHours = {
  ...organisation,
  points: organisation.points.map((p, i) => ({
    ...p,
    working_days: undefined,
    opening_hours: i === 0 ? "390.00" : "312.50",
  })),
};

test("with the economics of a month the table by point has opening hours and names their rule", async () => {
  stub({ "/v1/orgs/{org_id}/payroll": byHours });
  renderAt("/orgs/o1/payroll?month=2026-02", { monthEconomics: true });

  await screen.findByRole("columnheader", { name: "Opening hours" });
  expect(
    screen.queryByRole("columnheader", { name: "Working days" }),
  ).toBeNull();
  const row = (name: string) =>
    within(
      screen.getByRole("rowheader", { name }).closest("tr") as HTMLElement,
    );
  row("Centre").getByText("390");
  row("Station").getByText("312.5");
  row("Total").getByText("702.5");
  screen.getByText(
    "Shared costs are distributed by opening hours: each point’s share = shared costs × its hours ÷ all hours.",
  );
  // A phone: the cards by point, and the rule in short.
  within(screen.getByRole("listitem", { name: "Centre" })).getByText(
    "Shared costs · 390 opening hours",
  );
  screen.getByText("Shared costs are distributed by opening hours");
  expect(screen.queryByText(/working days/)).toBeNull();
});

test("in Russian the table by point has the hours of work", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub({ "/v1/orgs/{org_id}/payroll": byHours });
  renderAt("/orgs/o1/payroll?month=2026-02", { monthEconomics: true });

  await screen.findByRole("columnheader", { name: "Часы работы" });
  screen.getByText("Общие расходы распределяются по часам работы");
  within(screen.getByRole("listitem", { name: "Centre" })).getByText(
    "Общие расходы · 390 часов работы",
  );
});

test("a salary with no shifts says it was divided by the opening hours of its points", async () => {
  const [manager, buyer] = annaEveryPay.salaries;
  stub({
    "/v1/orgs/{org_id}/staff/{employee_id}/payroll": {
      ...annaEveryPay,
      salaries: [
        manager,
        {
          ...buyer,
          charges: [
            {
              point_id: "pA",
              point_name: "A",
              amount: "180.00",
              opening_hours: "360.00",
            },
            {
              point_id: "pB",
              point_name: "B",
              amount: "120.00",
              opening_hours: "240.00",
            },
          ],
        },
        // None of its points was open in the month.
        { ...buyer, role_name: "Helper" },
      ],
    },
  });
  renderAt("/orgs/o1/staff/e2/payroll?month=2026-11", { monthEconomics: true });

  const table = await screen.findByRole("table");
  const line = (name: string) =>
    within(
      within(table)
        .getByRole("rowheader", { name })
        .closest("tr") as HTMLElement,
    );
  line("Manager, salary").getByText(/by shifts 12 : 6/);
  line("Buyer, salary").getByText(
    /by opening hours 360 : 240, A 180\.00 · B 120\.00/,
  );
  line("Helper, salary").getByText(/equally, A 150\.00 · B 150\.00/);
});

test("coming back from a calculation brings the same place among the employees", async () => {
  stub({
    "/v1/orgs/{org_id}/payroll": organisation,
    "/v1/orgs/{org_id}/staff/{employee_id}/payroll": anna,
  });
  const router = renderAt("/orgs/o1/payroll?month=2026-02");
  await keepsPlace(
    router,
    async () =>
      (await screen.findAllByRole("table")).find(
        (table) => within(table).queryByText("Vera") !== null,
      ) as HTMLElement,
    async (table) => {
      fireEvent.click(within(table).getByText("Vera"));
      await screen.findByRole("heading", { name: "Anna" });
    },
  );
});
