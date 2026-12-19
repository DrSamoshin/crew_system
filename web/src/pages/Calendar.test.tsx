import { screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import {
  absenceText,
  eventOn,
  eventText,
  leadingDays,
  monthDays,
  shiftText,
} from "./Calendar";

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
  roles: ["Manager"],
};

const shift = {
  id: "s1",
  date: "2026-12-10",
  point_id: "p1",
  point_name: "Centre",
  timezone: "UTC",
  role_id: "r2",
  role_name: "Barista",
  planned_from: "2026-12-10T14:00:00Z",
  planned_to: "2026-12-10T18:00:00Z",
  status: "scheduled" as const,
  late: false,
  left_early: false,
  minutes: 240,
};

function month(amounts: boolean) {
  return {
    employee_id: "e2",
    name: "Anna",
    month: "2026-12",
    salary_days: [
      {
        date: "2026-12-07",
        role_id: "r1",
        role_name: "Manager",
        starts_at: "09:00",
        ends_at: "13:00",
      },
    ],
    shifts: [
      {
        ...shift,
        actual_from: "2026-12-10T14:30:00Z",
        late: true,
        ...(amounts && { amount: "35.00" }),
      },
      {
        ...shift,
        id: "s2",
        date: "2026-12-15",
        planned_from: "2026-12-15T14:00:00Z",
        planned_to: "2026-12-15T18:00:00Z",
        status: "missed" as const,
        minutes: 0,
        ...(amounts && { amount: "0.00" }),
      },
    ],
    absences: [
      {
        id: "a1",
        employee_id: "e2",
        kind: "sick_leave",
        starts_on: "2026-12-14",
        ends_on: "2026-12-15",
        ...(amounts && { waiting: true }),
      },
      {
        id: "a2",
        employee_id: "e2",
        kind: "paid_vacation",
        starts_on: "2026-12-28",
        ends_on: "2026-12-29",
        ...(amounts && { amount: "200.00", calculated_amount: "180.00" }),
      },
    ],
    events: [
      {
        id: "v1",
        name: "Tasting",
        starts_at: "2026-12-20T10:00:00Z",
        ends_at: "2026-12-20T12:00:00Z",
        address: "Supplier",
      },
    ],
  };
}

function stub(rights: string[], calendar: unknown) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/staff/{employee_id}/calendar": calendar,
    "/v1/orgs/{org_id}/me/calendar": calendar,
    "/v1/orgs/{org_id}/staff/{employee_id}/vacation-balance": {
      on: "2026-12-15",
      accrued: 20.5,
      used: 5,
      balance: 15.5,
    },
  });
}

test("a month's days, Monday first", () => {
  expect(monthDays("2026-02")).toHaveLength(28);
  expect(monthDays("2028-02").at(-1)).toBe("2028-02-29");
  // 1 December 2026 is a Tuesday.
  expect(leadingDays("2026-12")).toBe(1);
  expect(leadingDays("2026-06")).toBe(0);
});

test("a shift shows point, role, time, marks and amount", () => {
  expect(
    shiftText({
      ...shift,
      actual_from: "2026-12-10T14:30:00Z",
      late: true,
      amount: "35.00",
    }),
  ).toBe("Centre: Barista 14:00–18:00 · actual 14:30–18:00 · late · 35.00");
  expect(shiftText({ ...shift, status: "missed", minutes: 0 })).toBe(
    "Centre: Barista 14:00–18:00 · did not come",
  );
});

test("an absence shows its kind, and its amount or that it waits for one", () => {
  const a = {
    id: "a1",
    employee_id: "e2",
    kind: "paid_vacation" as const,
    starts_on: "2026-12-28",
    ends_on: "2026-12-29",
  };
  expect(absenceText(a)).toBe("Paid vacation");
  expect(absenceText({ ...a, amount: "200.00" })).toBe(
    "Paid vacation · 200.00",
  );
  expect(absenceText({ ...a, kind: "sick_leave", waiting: true })).toBe(
    "Sick leave · waiting for an amount",
  );
});

test("an event lies on the days it meets", () => {
  const e = {
    id: "v1",
    name: "Tasting",
    starts_at: "2026-12-20T10:00:00Z",
    ends_at: "2026-12-20T12:00:00Z",
  };
  expect(eventOn(e, "2026-12-20")).toBe(true);
  expect(eventOn(e, "2026-12-21")).toBe(false);
  expect(eventText({ ...e, address: "Supplier" })).toMatch(
    /^Tasting · \d\d:\d\d–\d\d:\d\d · Supplier$/,
  );
  // Over several days, the dates come with the times.
  expect(eventText({ ...e, ends_at: "2026-12-23T12:00:00Z" })).toMatch(
    /^Tasting · 2026-12-2\d \d\d:\d\d–2026-12-2\d \d\d:\d\d$/,
  );
});

test("an employee's calendar shows the month with amounts, the balance and the calculation", async () => {
  const get = stub(
    ["org.staff.view", "org.absences.view", "org.payroll.view"],
    month(true),
  );

  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  expect(await screen.findByRole("heading", { name: "Anna" })).toBeTruthy();
  expect(
    within(screen.getByRole("listitem", { name: "Mon 7" })).getByText(
      "Manager 09:00–13:00",
    ),
  ).toBeTruthy();
  expect(
    within(screen.getByRole("listitem", { name: "Thu 10" })).getByText(
      "Centre: Barista 14:00–18:00 · actual 14:30–18:00 · late · 35.00",
    ),
  ).toBeTruthy();
  const tuesday = screen.getByRole("listitem", { name: "Tue 15" });
  expect(
    within(tuesday).getByText("Sick leave · waiting for an amount"),
  ).toBeTruthy();
  expect(
    within(tuesday).getByText(
      "Centre: Barista 14:00–18:00 · did not come · 0.00",
    ),
  ).toBeTruthy();
  expect(screen.getByText(/^Tasting · /)).toBeTruthy();
  expect(
    within(screen.getByRole("listitem", { name: "Mon 28" })).getByText(
      "Paid vacation · 200.00",
    ),
  ).toBeTruthy();
  expect(
    await screen.findByText("Vacation: 20.5 accrued, 5 used, 15.5 left"),
  ).toBeTruthy();
  expect(
    screen
      .getByRole("link", { name: "Calculation for 2026-12" })
      .getAttribute("href"),
  ).toBe("/orgs/o1/staff/e2/payroll?month=2026-12");
  expect(get).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/staff/{employee_id}/calendar",
    {
      params: {
        path: { org_id: "o1", employee_id: "e2" },
        query: { month: "2026-12" },
      },
    },
  );
});

test("without payroll.view and absences.view there are no amounts, balance or calculation", async () => {
  const get = stub(["org.staff.view"], month(false));

  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  expect(
    await screen.findByText(
      "Centre: Barista 14:00–18:00 · actual 14:30–18:00 · late",
    ),
  ).toBeTruthy();
  expect(screen.getAllByText("Sick leave")).toHaveLength(2);
  expect(screen.getAllByText("Paid vacation")).toHaveLength(2);
  expect(screen.queryByText(/^Vacation:/)).toBeNull();
  expect(screen.queryByRole("link", { name: /^Calculation/ })).toBeNull();
  expect(get).not.toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/staff/{employee_id}/vacation-balance",
    expect.anything(),
  );
});

test("My calendar is in Mine, with no actions and the amounts the server sends", async () => {
  const get = stub([], month(true));

  renderAt("/orgs/o1/me/calendar?month=2026-12");

  expect(
    await screen.findByRole("heading", { name: "My calendar" }),
  ).toBeTruthy();
  expect(await screen.findByText(/· late · 35\.00$/)).toBeTruthy();
  expect(screen.getByRole("navigation", { name: "Mine" })).toBeTruthy();
  expect(
    screen.queryByRole("button", { name: /^(Add|Change|Delete)/ }),
  ).toBeNull();
  expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/me/calendar", {
    params: { path: { org_id: "o1" }, query: { month: "2026-12" } },
  });
});

test("with the currency feature a shift's and an absence's amounts are in the currency", () => {
  const euro = (v: string | undefined) => (v === undefined ? "" : `€${v}`);
  expect(shiftText({ ...shift, amount: "35.00" }, euro)).toBe(
    "Centre: Barista 14:00–18:00 · €35.00",
  );
  expect(
    absenceText(
      {
        id: "a1",
        employee_id: "e2",
        kind: "paid_vacation",
        starts_on: "2026-12-28",
        ends_on: "2026-12-29",
        amount: "200.00",
      },
      euro,
    ),
  ).toBe("Paid vacation · €200.00");
});
