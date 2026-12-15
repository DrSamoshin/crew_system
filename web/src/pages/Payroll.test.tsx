import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

afterEach(() => {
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

const point = {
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

function stub(answer: unknown) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [{ right: "org.payroll.view", via_platform_role: false }],
      points: [],
    },
    "/v1/orgs/{org_id}/payroll": answer,
  });
}

test("the organisation's view: totals, points with the rule, employees, warnings", async () => {
  const get = stub(organisation);

  renderAt("/orgs/o1/payroll?month=2026-02");

  expect(await screen.findByText("1070.00")).toBeTruthy();
  expect(screen.getByText("900.00")).toBeTruthy();
  const labour = screen.getByText("Labour of the points").closest("div");
  expect(within(labour as HTMLElement).getByText("170.00")).toBeTruthy();
  const centre = screen
    .getByRole("rowheader", { name: "Centre" })
    .closest("tr");
  for (const v of ["127.50", "28", "450.00", "577.50"]) {
    expect(within(centre as HTMLElement).getByText(v)).toBeTruthy();
  }
  expect(screen.getByText(/distributed by working days/)).toBeTruthy();
  expect(screen.getByRole("link", { name: "Vera" }).getAttribute("href")).toBe(
    "/orgs/o1/staff/e2/payroll?month=2026-02",
  );
  expect(
    screen.getByText(/Ivan: sick leave 2026-02-16 – 2026-02-17 is waiting/),
  ).toBeTruthy();
  expect(
    screen.getByText(/Vera: paid vacation .* is 50.00, calculated 45.00/),
  ).toBeTruthy();
  expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/payroll", {
    params: { path: { org_id: "o1" }, query: { month: "2026-02" } },
  });
});

test("a month is chosen at the top", async () => {
  const get = stub(organisation);

  renderAt("/orgs/o1/payroll?month=2026-02");

  fireEvent.change(await screen.findByLabelText("Month"), {
    target: { value: "2026-01" },
  });
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/payroll", {
      params: { path: { org_id: "o1" }, query: { month: "2026-01" } },
    }),
  );
});

test("the export asks for the month's CSV", async () => {
  const get = stub(organisation);

  renderAt("/orgs/o1/payroll?month=2026-02");

  fireEvent.click(await screen.findByRole("button", { name: "Export to CSV" }));
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/payroll/export", {
      params: { path: { org_id: "o1" }, query: { month: "2026-02" } },
      parseAs: "blob",
    }),
  );
});

test("a point's view: its labour and the employees' charged parts only", async () => {
  stub(point);

  renderAt("/orgs/o1/payroll?month=2026-02");

  const centre = (
    await screen.findByRole("rowheader", { name: "Centre" })
  ).closest("tr") as HTMLElement;
  expect(within(centre).getAllByText("127.50")).toHaveLength(1);
  expect(screen.queryByText("Shared costs")).toBeNull();
  expect(
    screen.queryByRole("columnheader", { name: "Working days" }),
  ).toBeNull();
  expect(screen.queryByRole("button", { name: "Export to CSV" })).toBeNull();
  expect(screen.getByText(/charged to your points/)).toBeTruthy();
  const vera = screen.getByRole("rowheader", { name: "Vera" }).closest("tr");
  expect(within(vera as HTMLElement).getByText("127.50")).toBeTruthy();
  expect(screen.queryByText("Warnings")).toBeNull();
});

test("a refused payroll says so", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [],
    },
  });

  renderAt("/orgs/o1/payroll?month=2026-02");

  expect((await screen.findByRole("alert")).textContent).toContain("404");
});
