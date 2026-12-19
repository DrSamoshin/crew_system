import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { chargedTo } from "./Pay";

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
  roles: ["Barista"],
};

// The calculation of docs/web/payroll.md#an-employees-calculation.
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
      point_id: "pA",
      point_name: "A",
      hours: "10.00",
      amount: "80.00",
      parts: [
        { role_id: "r2", role_name: "Barista", rate: "8.00", hours: "10.00" },
      ],
    },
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
    {
      absence_id: "a2",
      kind: "paid_vacation",
      starts_on: "2026-02-27",
      ends_on: "2026-03-02",
      absence_amount: "100.00",
      calculated_amount: "90.00",
      days: 2,
      of: 4,
      amount: "50.00",
      charges: [{ amount: "50.00" }],
    },
  ],
  total: "1498.00",
};

function stub(answer: unknown, path: string) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e2",
      rights: [],
      points: [],
    },
    [path]: answer,
  });
}

test("where a line goes", () => {
  expect(chargedTo([{ point_name: "A", amount: "1.00" }])).toBe("→ A");
  expect(chargedTo([{ amount: "1.00" }])).toBe("→ shared costs");
  expect(
    chargedTo([
      { point_name: "A", amount: "0.75" },
      { point_name: "B", amount: "0.25" },
    ]),
  ).toBe("→ A 0.75, B 0.25");
});

test("My pay shows every line with its formula and point, and the total", async () => {
  const get = stub(anna, "/v1/orgs/{org_id}/me/payroll");

  renderAt("/orgs/o1/me/payroll?month=2026-02");

  expect(await screen.findByText("1500.00 × 16/20 → A")).toBeTruthy();
  expect(screen.getByText("Manager, salary")).toBeTruthy();
  expect(screen.getByText("10.00 h × 8.00 → A")).toBeTruthy();
  expect(screen.getByText("6.00 h × 8.00 → B")).toBeTruthy();
  expect(screen.getByText("120.00 → A 90.00, B 30.00")).toBeTruthy();
  // A vacation across two months: its share, a shared cost, and its calculation beside it.
  expect(screen.getByText("100.00 × 2/4 → shared costs")).toBeTruthy();
  expect(screen.getByText("Calculated 90.00, set to 100.00.")).toBeTruthy();
  expect(screen.getByText("1498.00")).toBeTruthy();
  expect(screen.getByRole("navigation", { name: "Mine" })).toBeTruthy();
  expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/me/payroll", {
    params: { path: { org_id: "o1" }, query: { month: "2026-02" } },
  });
});

test("another month is asked for when chosen", async () => {
  const get = stub(anna, "/v1/orgs/{org_id}/me/payroll");

  renderAt("/orgs/o1/me/payroll?month=2026-02");

  fireEvent.change(await screen.findByLabelText("Month"), {
    target: { value: "2026-01" },
  });
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/me/payroll", {
      params: { path: { org_id: "o1" }, query: { month: "2026-01" } },
    }),
  );
});

test("a sick leave waiting for an amount says so", async () => {
  stub(
    {
      ...anna,
      salaries: [],
      shifts: [],
      absences: [
        {
          absence_id: "a3",
          kind: "sick_leave",
          starts_on: "2026-02-16",
          ends_on: "2026-02-17",
          waiting: true,
          days: 2,
          of: 2,
          amount: "0.00",
          charges: [{ point_id: "pA", point_name: "A", amount: "0.00" }],
        },
      ],
      total: "0.00",
    },
    "/v1/orgs/{org_id}/me/payroll",
  );

  renderAt("/orgs/o1/me/payroll?month=2026-02");

  expect(await screen.findByText("waiting for an amount → A")).toBeTruthy();
});

test("an employee's calculation opens with their name", async () => {
  const get = stub(anna, "/v1/orgs/{org_id}/staff/{employee_id}/payroll");

  renderAt("/orgs/o1/staff/e2/payroll?month=2026-02");

  expect(await screen.findByRole("heading", { name: "Anna" })).toBeTruthy();
  expect(screen.getByText("1200.00")).toBeTruthy();
  expect(get).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/staff/{employee_id}/payroll",
    {
      params: {
        path: { org_id: "o1", employee_id: "e2" },
        query: { month: "2026-02" },
      },
    },
  );
});

test("a calculation the server refuses shows why", async () => {
  stub(undefined, "/nothing");

  renderAt("/orgs/o1/staff/e9/payroll?month=2026-02");

  expect((await screen.findByRole("alert")).textContent).toBe(
    "It was not found. It may have been removed.",
  );
});

test("Mine's tabs lead from My calendar to My pay", async () => {
  stub(anna, "/v1/orgs/{org_id}/me/payroll");

  const router = renderAt("/orgs/o1/me/calendar");

  fireEvent.click(await screen.findByRole("link", { name: "My pay" }));
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/me/payroll"),
  );
  expect(await screen.findByText("1498.00")).toBeTruthy();
});

test("shifts with no hourly rate are named", async () => {
  stub({ ...anna, unpaid_shifts: 2 }, "/v1/orgs/{org_id}/me/payroll");

  renderAt("/orgs/o1/me/payroll?month=2026-02");

  expect((await screen.findByRole("status")).textContent).toContain(
    "2 shift(s) pay nothing",
  );
});

// Anna's part at A, as a reader with point.payroll.view at A alone gets it with payroll_parts.
const annaAtA = {
  ...anna,
  salaries: [
    ...anna.salaries,
    {
      role_id: "r3",
      role_name: "Buyer",
      days: 3,
      of: 4,
      amount: "187.50",
      charges: [{ point_id: "pA", point_name: "A", amount: "187.50" }],
      divided: true,
    },
  ],
  shifts: [anna.shifts[0]],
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
  total: "1557.50",
  charged_elsewhere: true,
};
const staffPath = "/v1/orgs/{org_id}/staff/{employee_id}/payroll";

test("with payroll_parts, a point-level reader sees their points' part only", async () => {
  stub(annaAtA, staffPath);

  renderAt("/orgs/o1/staff/e2/payroll?month=2026-02", { payrollParts: true });

  expect(await screen.findByText("1500.00 × 16/20 → A")).toBeTruthy();
  expect(screen.getByText("10.00 h × 8.00 → A")).toBeTruthy();
  // Divided lines: only A's share, as in "Sick leave → A 90.00".
  expect(screen.getByText("→ A 90.00")).toBeTruthy();
  expect(screen.getByText("Buyer, salary")).toBeTruthy();
  expect(screen.getByText("→ A 187.50")).toBeTruthy();
  expect(screen.queryByText(/120\.00|undefined|— ×/)).toBeNull();
  expect(screen.getByText("Total charged to your points")).toBeTruthy();
  expect(screen.getByText("1557.50")).toBeTruthy();
  const note = screen.getByText(/also has pay charged elsewhere/);
  expect(note.textContent).not.toMatch(/\d/);
});

test("with payroll_parts, nothing charged elsewhere needs no note", async () => {
  stub({ ...annaAtA, charged_elsewhere: false }, staffPath);

  renderAt("/orgs/o1/staff/e2/payroll?month=2026-02", { payrollParts: true });

  expect(await screen.findByText("Total charged to your points")).toBeTruthy();
  expect(screen.queryByText(/also has pay charged elsewhere/)).toBeNull();
});

test("with payroll_parts, the whole calculation is as before", async () => {
  stub(anna, staffPath);

  renderAt("/orgs/o1/staff/e2/payroll?month=2026-02", { payrollParts: true });

  expect(await screen.findByText("120.00 → A 90.00, B 30.00")).toBeTruthy();
  expect(screen.getByText("Total")).toBeTruthy();
  expect(screen.queryByText("Total charged to your points")).toBeNull();
  expect(screen.queryByText(/also has pay charged elsewhere/)).toBeNull();
});

test("with payroll_parts, My pay is as before", async () => {
  stub(anna, "/v1/orgs/{org_id}/me/payroll");

  renderAt("/orgs/o1/me/payroll?month=2026-02", { payrollParts: true });

  expect(await screen.findByText("120.00 → A 90.00, B 30.00")).toBeTruthy();
  expect(screen.getByText("Total")).toBeTruthy();
});

test("with payroll_parts, an employee not found at point level shows why", async () => {
  stub(undefined, "/nothing");

  renderAt("/orgs/o1/staff/e9/payroll?month=2026-02", { payrollParts: true });

  expect((await screen.findByRole("alert")).textContent).toBe(
    "It was not found. It may have been removed.",
  );
});

test("without payroll_parts, a part is not labelled as one", async () => {
  stub(annaAtA, staffPath);

  renderAt("/orgs/o1/staff/e2/payroll?month=2026-02", {
    payrollParts: false,
  });

  expect(await screen.findByText("Total")).toBeTruthy();
  expect(screen.queryByText("Total charged to your points")).toBeNull();
  expect(screen.queryByText(/also has pay charged elsewhere/)).toBeNull();
  expect(screen.queryByText("→ A 90.00")).toBeNull();
});

test("with the currency feature a divided line's parts are in the currency", () => {
  const euro = (v: string | undefined) => (v === undefined ? "" : `€${v}`);
  expect(
    chargedTo([{ point_name: "A", amount: "1.00" }, { amount: "2.00" }], euro),
  ).toBe("→ A €1.00, shared costs €2.00");
});
