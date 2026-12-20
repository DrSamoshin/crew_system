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
  vi.useRealTimers();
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

const vacation = {
  id: "a2",
  employee_id: "e2",
  kind: "paid_vacation",
  starts_on: "2026-12-28",
  ends_on: "2026-12-29",
};

function month(amounts: boolean, participants = false) {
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
      { ...shift, ...(amounts && { amount: "35.00" }) },
      {
        ...shift,
        id: "s2",
        date: "2026-12-15",
        planned_from: "2026-12-15T14:00:00Z",
        planned_to: "2026-12-15T18:00:00Z",
        status: "missed" as const,
        minutes: 0,
      },
    ],
    absences: [
      {
        id: "a1",
        employee_id: "e2",
        kind: "sick_leave",
        starts_on: "2026-12-14",
        ends_on: "2026-12-14",
        ...(amounts && { waiting: true }),
      },
      {
        ...vacation,
        ...(amounts && { amount: "200.00", calculated_amount: "180.00" }),
      },
    ],
    events: [
      {
        id: "v1",
        name: "Tasting",
        starts_at: "2026-12-21T10:00:00Z",
        ends_at: "2026-12-21T12:00:00Z",
        ...(participants && { participants: ["e2", "e9"] }),
      },
    ],
  };
}

function stub(
  rights: string[],
  options: { amounts?: boolean; participants?: boolean; more?: object } = {},
) {
  vi.mocked(token).mockResolvedValue("t1");
  const calendar = month(
    options.amounts ?? false,
    options.participants ?? false,
  );
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/staff/{employee_id}/calendar": calendar,
    "/v1/orgs/{org_id}/me/calendar": month(true),
    "/v1/orgs/{org_id}/staff/{employee_id}/vacation-balance": {
      on: "2026-12-21",
      accrued: 16,
      used: 15,
      balance: 1,
      left_after: -2,
    },
    "/v1/orgs/{org_id}/staff/{employee_id}/absences/preview": {
      assignments: [],
    },
    "/v1/orgs/{org_id}/staff": [
      { id: "e2", name: "Anna", account: "linked", former: false, roles: [] },
      { id: "e3", name: "Boris", account: "none", former: false, roles: [] },
    ],
    ...options.more,
  });
}

function stubSend(method: "POST" | "PUT" | "DELETE", status = 200) {
  return vi.spyOn(client, method).mockImplementation((async () => ({
    data: status < 400 ? {} : undefined,
    error: undefined,
    response: new Response(null, { status }),
  })) as never);
}

const absencesEdit = [
  "org.staff.view",
  "org.absences.view",
  "org.absences.edit",
];

test("the month shows salary days, shifts, absences and events by their colours; today is marked", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-17T12:00:00"));
  stub(["org.staff.view", "org.payroll.view"], { amounts: true });
  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12", {
    shiftsEveryPay: false,
  });

  const grid = (
    await screen.findAllByRole("listitem", { name: "Thu 10 Dec" })
  )[0] as HTMLElement;
  const chip = within(grid).getByText("Barista · Centre").parentElement;
  expect(chip?.className).toContain("bg-accent-subtle");
  within(grid).getByText(/14:00–18:00 · 35\.00/);
  const missed = screen.getAllByRole("listitem", {
    name: "Tue 15 Dec",
  })[0] as HTMLElement;
  expect(within(missed).getByText(/Did not come/)).toBeTruthy();
  const sick = screen.getAllByRole("listitem", {
    name: "Mon 14 Dec",
  })[0] as HTMLElement;
  within(sick).getByText("Sick leave");
  expect(
    within(missed).getByText(/Did not come/).parentElement?.className,
  ).toContain("bg-status-missed-bg");
  const paid = screen.getAllByRole("listitem", {
    name: "Mon 28 Dec",
  })[0] as HTMLElement;
  within(paid).getByText("200.00");
  within(sick).getByText("Waits for an amount");
  expect(
    within(sick).getByText("Sick leave").parentElement?.className,
  ).toContain("bg-status-absence-bg");
  const salary = screen.getAllByRole("listitem", {
    name: "Mon 7 Dec",
  })[0] as HTMLElement;
  within(salary).getByText("Manager");
  const event = screen.getAllByRole("listitem", {
    name: "Mon 21 Dec",
  })[0] as HTMLElement;
  expect(within(event).getByText("Tasting").parentElement?.className).toContain(
    "bg-status-event-bg",
  );
  expect(
    screen
      .getAllByRole("listitem", { name: "Thu 17 Dec" })[0]
      ?.getAttribute("aria-current"),
  ).toBe("date");
  // The month's calculation with payroll.view.
  expect(
    screen
      .getByRole("link", { name: /December calculation/ })
      .getAttribute("href"),
  ).toBe("/orgs/o1/staff/e2/payroll?month=2026-12");
});

test("without payroll.view there are no amounts and no calculation; the balance with absences.view", async () => {
  stub(["org.staff.view", "org.absences.view"]);
  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  expect(
    await screen.findByText("Vacation · 16 days accrued · 15 used · 1 left"),
  ).toBeTruthy();
  expect(screen.queryByText(/35\.00/)).toBeNull();
  expect(screen.queryByRole("link", { name: /calculation/ })).toBeNull();
  // Without absences.edit or events.edit nothing is added.
  expect(screen.queryByRole("button", { name: "Absence" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Event" })).toBeNull();
});

test("adding an absence: the kind as a Segmented control, the balance before saving, and saving", async () => {
  stub(absencesEdit);
  const post = stubSend("POST", 201);
  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  fireEvent.click(await screen.findByRole("button", { name: "Absence" }));
  const dialog = screen.getByRole("dialog", { name: "Add absence" });
  const kind = within(dialog).getByRole("radiogroup", { name: "Kind" });
  expect(
    within(kind)
      .getAllByRole("radio")
      .map((r) => r.textContent),
  ).toEqual(["Paid vacation", "Unpaid vacation", "Sick leave"]);
  fireEvent.change(within(dialog).getByLabelText("From"), {
    target: { value: "2026-12-21" },
  });
  fireEvent.change(within(dialog).getByLabelText("To"), {
    target: { value: "2026-12-23" },
  });
  expect(
    await within(dialog).findByText(
      "By 21 Dec: 16 days accrued, 15 used → -2 left after this vacation",
    ),
  ).toBeTruthy();
  within(dialog).getByText(/balance goes negative/);
  expect(await within(dialog).findByText("No shifts in the way")).toBeTruthy();
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/absences",
      {
        params: { path: { org_id: "o1", employee_id: "e2" } },
        body: {
          kind: "paid_vacation",
          starts_on: "2026-12-21",
          ends_on: "2026-12-23",
        },
      },
    ),
  );
});

test("without absence_clears_shifts, shifts in the way are named and block saving", async () => {
  stub(absencesEdit, {
    more: {
      "/v1/orgs/{org_id}/staff/{employee_id}/absences/preview": {
        assignments: [
          {
            id: "x1",
            date: "2026-12-22",
            point_id: "p2",
            point_name: "Station",
            timezone: "UTC",
            planned_from: "2026-12-22T11:00:00Z",
            planned_to: "2026-12-22T19:00:00Z",
          },
        ],
      },
    },
  });
  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12", {
    absenceClearsShifts: false,
  });

  fireEvent.click(await screen.findByRole("button", { name: "Absence" }));
  const dialog = screen.getByRole("dialog", { name: "Add absence" });
  fireEvent.click(within(dialog).getByRole("radio", { name: "Sick leave" }));
  fireEvent.change(within(dialog).getByLabelText("From"), {
    target: { value: "2026-12-21" },
  });
  fireEvent.change(within(dialog).getByLabelText("To"), {
    target: { value: "2026-12-23" },
  });

  expect(await within(dialog).findByText("1 shift on these days")).toBeTruthy();
  within(dialog).getByText("Tue 22 Dec · Station · 11:00–19:00");
  expect(
    (within(dialog).getByRole("button", { name: "Save" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
});

test("an absence's amount is offered only with payroll.edit", async () => {
  stub([...absencesEdit, "org.payroll.view", "org.payroll.edit"], {
    amounts: true,
  });
  const put = stubSend("PUT");
  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: /Paid vacation/ })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Paid vacation" });
  const amount = within(dialog).getByLabelText("Amount");
  expect((amount as HTMLInputElement).value).toBe("200.00");
  within(dialog).getByText(/Suggested: 180\.00/);
  fireEvent.change(amount, { target: { value: "190.00" } });
  // Only the amount changes: the absence's days are not asked again.
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));

  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/absences/{absence_id}/amount",
      {
        params: {
          path: { org_id: "o1", employee_id: "e2", absence_id: "a2" },
        },
        body: { amount: "190.00" },
      },
    ),
  );
  // The kind and dates did not change, so the absence itself is not sent.
  expect(put).toHaveBeenCalledTimes(1);
});

test("without payroll.edit the amount cannot change", async () => {
  stub([...absencesEdit, "org.payroll.view"], { amounts: true });
  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: /Paid vacation/ })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Paid vacation" });
  expect(within(dialog).queryByLabelText("Amount")).toBeNull();
  within(dialog).getByText(/Suggested 180\.00 · paid 200\.00/);
});

test("an absence is deleted after a confirmation", async () => {
  stub(absencesEdit);
  const del = stubSend("DELETE", 204);
  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: /Paid vacation/ })
    )[0] as HTMLElement,
  );
  fireEvent.click(screen.getByRole("button", { name: "Delete absence" }));
  const confirm = screen.getByRole("dialog", { name: "Delete this absence?" });
  fireEvent.click(
    within(confirm).getByRole("button", { name: "Delete absence" }),
  );

  await waitFor(() =>
    expect(del).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/absences/{absence_id}",
      {
        params: {
          path: { org_id: "o1", employee_id: "e2", absence_id: "a2" },
        },
      },
    ),
  );
});

test("adding an event: this employee by default, others chosen, then saved", async () => {
  stub(["org.staff.view", "org.events.edit"]);
  const post = stubSend("POST", 201);
  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  fireEvent.click(await screen.findByRole("button", { name: "Event" }));
  const dialog = screen.getByRole("dialog", { name: "Add event" });
  const participants = within(dialog).getByRole("list", {
    name: "Participants",
  });
  expect(await within(participants).findByText("Anna")).toBeTruthy();
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Tasting" },
  });
  fireEvent.change(within(dialog).getByLabelText("Starts"), {
    target: { value: "2026-12-21T10:00" },
  });
  fireEvent.change(within(dialog).getByLabelText("Ends"), {
    target: { value: "2026-12-21T12:00" },
  });
  fireEvent.click(within(participants).getByRole("button", { name: "Add" }));
  const picker = screen.getByRole("dialog", { name: "Add participants" });
  fireEvent.change(within(picker).getByLabelText("Search by name"), {
    target: { value: "bor" },
  });
  fireEvent.click(
    within(picker).getByRole("button", { name: "Select everyone shown" }),
  );
  within(picker).getByText("2 selected");
  fireEvent.click(within(picker).getByRole("button", { name: "Done" }));
  within(participants).getByText("Boris");
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/events", {
      params: { path: { org_id: "o1" } },
      body: expect.objectContaining({
        name: "Tasting",
        participants: ["e2", "e3"],
      }),
    }),
  );
});

test("an event is changed with the participants the reader cannot see kept, or deleted", async () => {
  stub(["org.staff.view", "org.events.edit"], { participants: true });
  const put = stubSend("PUT");
  const del = stubSend("DELETE", 204);
  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: /Tasting/ })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Tasting" });
  expect(
    await within(dialog).findByText(
      /and 1 participant you cannot see — they stay on the event/,
    ),
  ).toBeTruthy();
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith("/v1/orgs/{org_id}/events/{event_id}", {
      params: { path: { org_id: "o1", event_id: "v1" } },
      body: expect.objectContaining({ participants: ["e2", "e9"] }),
    }),
  );

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: /Tasting/ })
    )[0] as HTMLElement,
  );
  fireEvent.click(screen.getByRole("button", { name: "Delete event" }));
  const confirm = screen.getByRole("dialog", { name: "Delete this event?" });
  fireEvent.click(
    within(confirm).getByRole("button", { name: "Delete event" }),
  );
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith("/v1/orgs/{org_id}/events/{event_id}", {
      params: { path: { org_id: "o1", event_id: "v1" } },
    }),
  );
});

test("My calendar is in Mine, always with amounts and with no actions", async () => {
  stub([]);
  renderAt("/orgs/o1/me/calendar?month=2026-12");

  const mine = await screen.findByRole("navigation", { name: "Mine" });
  within(mine).getByRole("link", { name: "My calendar" });
  within(mine).getByRole("link", { name: "My pay" });
  expect((await screen.findAllByText(/35\.00/)).length).toBeGreaterThan(0);
  expect(screen.queryByRole("button", { name: "Absence" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Event" })).toBeNull();
  expect(screen.queryByRole("button", { name: /Paid vacation/ })).toBeNull();
});

test("on a phone the month lists the days that hold something, an absence once for its range", async () => {
  stub([]);
  renderAt("/orgs/o1/me/calendar?month=2026-12");

  const range = await screen.findByRole("listitem", {
    name: "Mon 28 Dec – Tue 29 Dec",
  });
  within(range).getByText("Paid vacation");
  within(range).getByText("2 days");
  within(range).getByText("200.00");
  // A day with a shift is listed, its amount on the right of its title.
  const days = screen.getAllByRole("listitem", { name: "Thu 10 Dec" });
  const listed = days.find((li) => !li.className.includes("min-h-28"));
  expect(listed).toBeTruthy();
  within(listed as HTMLElement).getByText("35.00");
  // Days with nothing are not listed, and the legend names the dots.
  expect(
    screen
      .getAllByRole("listitem", { name: "Wed 2 Dec" })
      .every((li) => li.className.includes("min-h-28")),
  ).toBe(true);
  screen.getByText("Shift");
  screen.getByText("Absence");
});

test("with my_vacation_balance, My calendar shows the vacation balance with no right", async () => {
  stub([], {
    more: {
      "/v1/orgs/{org_id}/me/vacation-balance": {
        on: "2026-12-19",
        accrued: 20,
        used: 8,
        balance: 12,
      },
    },
  });
  renderAt("/orgs/o1/me/calendar?month=2026-12", {
    myVacationBalance: true,
  });

  const vacation = await screen.findByLabelText("Vacation");
  within(vacation).getByText("20 days accrued · 8 used · 12 left");
});

test("without my_vacation_balance My calendar has no balance", async () => {
  stub([]);
  renderAt("/orgs/o1/me/calendar?month=2026-12", {
    myVacationBalance: false,
  });

  await screen.findByRole("navigation", { name: "Mine" });
  expect(screen.queryByLabelText("Vacation")).toBeNull();
});

function shiftsInTheWay(mayClear: boolean) {
  return {
    "/v1/orgs/{org_id}/staff/{employee_id}/absences/preview": {
      assignments: [
        {
          id: "x1",
          date: "2026-12-18",
          point_id: "p1",
          point_name: "Centre",
          timezone: "UTC",
          planned_from: "2026-12-18T07:00:00Z",
          planned_to: "2026-12-18T15:00:00Z",
          clears: "missed",
          may_clear: true,
        },
        {
          id: "x2",
          date: "2026-12-22",
          point_id: "p2",
          point_name: "Station",
          timezone: "UTC",
          planned_from: "2026-12-22T11:00:00Z",
          planned_to: "2026-12-22T19:00:00Z",
          clears: "removed",
          may_clear: mayClear,
        },
      ],
    },
  };
}

async function addSickLeave() {
  fireEvent.click(await screen.findByRole("button", { name: "Absence" }));
  const dialog = screen.getByRole("dialog", { name: "Add absence" });
  fireEvent.click(within(dialog).getByRole("radio", { name: "Sick leave" }));
  fireEvent.change(within(dialog).getByLabelText("From"), {
    target: { value: "2026-12-18" },
  });
  fireEvent.change(within(dialog).getByLabelText("To"), {
    target: { value: "2026-12-22" },
  });
  return dialog;
}

test("with absence_clears_shifts, each shift shows what saving does, and one button clears them and saves", async () => {
  // The first shift is in progress.
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-18T09:00:00Z"));
  stub(absencesEdit, { more: shiftsInTheWay(true) });
  const post = stubSend("POST", 201);
  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12", {
    absenceClearsShifts: true,
  });

  const dialog = await addSickLeave();
  const list = await within(dialog).findByRole("list", {
    name: "Shifts on these days",
  });
  const [started, later] = within(list).getAllByRole("listitem");
  within(started as HTMLElement).getByText("Fri 18 Dec · now");
  within(started as HTMLElement).getByText("Did not come");
  within(later as HTMLElement).getByText("Removed");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Clear 2 shifts and save" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/absences",
      {
        params: { path: { org_id: "o1", employee_id: "e2" } },
        body: {
          kind: "sick_leave",
          starts_on: "2026-12-18",
          ends_on: "2026-12-22",
          clear_assignments: true,
        },
      },
    ),
  );
});

test("a shift at a point without shifts.edit names the point to ask, and the absence cannot be saved", async () => {
  stub(absencesEdit, { more: shiftsInTheWay(false) });
  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12", {
    absenceClearsShifts: true,
  });

  const dialog = await addSickLeave();
  expect(
    await within(dialog).findByText("Ask who arranges shifts at Station"),
  ).toBeTruthy();
  // No names: only the point is named.
  const list = within(dialog).getByRole("list", {
    name: "Shifts on these days",
  });
  expect(within(list).queryByText(/Anna|Boris/)).toBeNull();
  expect(
    (within(dialog).getByRole("button", { name: "Save" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
});

test("with shifts_every_pay there are no salary days and each shift says what it is worth", async () => {
  const base = month(true);
  // Salary days sent anyway are not shown.
  const worth = {
    ...base,
    shifts: [
      { ...shift, amount: "35.00", pay_form: "hourly_rate" as const },
      {
        ...shift,
        id: "s3",
        date: "2026-12-11",
        pay_form: "shift_rate" as const,
        amount: "45.00",
      },
      { ...shift, id: "s4", date: "2026-12-16", pay_form: "salary" as const },
      { ...shift, id: "s5", date: "2026-12-17", pay_form: "none" as const },
    ],
  };
  stub(["org.staff.view", "org.payroll.view"], {
    more: { "/v1/orgs/{org_id}/staff/{employee_id}/calendar": worth },
  });
  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12", {
    shiftsEveryPay: true,
  });

  const day = async (name: string) =>
    (await screen.findAllByRole("listitem", { name }))[0] as HTMLElement;
  within(await day("Thu 10 Dec")).getByText(/14:00–18:00 · 35\.00/);
  within(await day("Fri 11 Dec")).getByText(/45\.00 per shift/);
  within(await day("Wed 16 Dec")).getByText(/In the salary/);
  within(await day("Thu 17 Dec")).getByText(/No pay/);
  expect(within(await day("Mon 7 Dec")).queryByText("Manager")).toBeNull();
});

test("without shifts_every_pay the salary days stay", async () => {
  stub(["org.staff.view", "org.payroll.view"], { amounts: true });
  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12", {
    shiftsEveryPay: false,
  });
  const salary = (
    await screen.findAllByRole("listitem", { name: "Mon 7 Dec" })
  )[0] as HTMLElement;
  within(salary).getByText("Manager");
});
