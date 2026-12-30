import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { assignRefusal, costPreview, recordPreview } from "./DesignSchedule";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

beforeEach(() => {
  // Thursday of the week shown.
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-17T12:00:00Z"));
});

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
const open = { open: "08:00", close: "20:00" };
const centre = {
  id: "p1",
  name: "Centre",
  timezone: "UTC",
  hours: { monday: open, thursday: open },
};
const station = { id: "p2", name: "Station", timezone: "UTC", hours: {} };

const days = [
  "2026-12-14",
  "2026-12-15",
  "2026-12-16",
  "2026-12-17",
  "2026-12-18",
  "2026-12-19",
  "2026-12-20",
].map((date, i) => ({
  date,
  // Sunday is closed.
  ...(i < 6 && { hours: open }),
}));

function assignment(over: Record<string, unknown>) {
  return {
    role_id: "r1",
    role_name: "Barista",
    status: "scheduled",
    late: false,
    left_early: false,
    minutes: 450,
    ...over,
  };
}

function week(
  options: { pay?: boolean; empty?: boolean; details?: boolean } = {},
) {
  const pay = options.pay ?? false;
  const details = options.details ?? false;
  return {
    name: "Centre",
    timezone: "UTC",
    days: days.map((d) =>
      d.date === "2026-12-14" && pay ? { ...d, total: "60.00" } : d,
    ),
    employees: [
      {
        id: "e2",
        name: "Anna",
        roles: [
          {
            id: "r1",
            name: "Barista",
            ...(details && { hourly_rate: "8.00" }),
          },
        ],
      },
      {
        id: "e3",
        name: "Boris",
        roles: [
          { id: "r1", name: "Barista" },
          { id: "r2", name: "Baker" },
        ],
      },
    ],
    assignments: options.empty
      ? []
      : [
          assignment({
            id: "a1",
            date: "2026-12-14",
            employee_id: "e2",
            planned_from: "2026-12-14T07:30:00Z",
            planned_to: "2026-12-14T15:00:00Z",
            ...(pay && { cost: "60.00" }),
          }),
          assignment({
            id: "a2",
            date: "2026-12-18",
            employee_id: "e2",
            planned_from: "2026-12-18T07:00:00Z",
            planned_to: "2026-12-18T15:00:00Z",
          }),
          assignment({
            id: "a3",
            date: "2026-12-15",
            employee_id: "e3",
            status: "missed",
            planned_from: "2026-12-15T11:00:00Z",
            planned_to: "2026-12-15T19:00:00Z",
          }),
        ],
    absences: [
      {
        employee_id: "e3",
        starts_on: "2026-12-16",
        ends_on: "2026-12-17",
        ...(details && { kind: "sick_leave" }),
      },
    ],
    ...(details && {
      events: [
        {
          employee_id: "e2",
          name: "Team meeting",
          starts_at: "2026-12-15T16:00:00Z",
          ends_at: "2026-12-15T17:00:00Z",
        },
        // On the second day of Boris's absence.
        {
          employee_id: "e3",
          name: "Training",
          starts_at: "2026-12-17T10:00:00Z",
          ends_at: "2026-12-17T11:00:00Z",
        },
      ],
    }),
  };
}

function stub(
  options: {
    rights?: string[];
    points?: unknown[];
    pay?: boolean;
    empty?: boolean;
    details?: boolean;
  } = {},
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: (options.rights ?? ["org.shifts.view"]).map((right) => ({
        right,
        via_platform_role: false,
      })),
      points: [],
    },
    "/v1/orgs/{org_id}/schedule/points": options.points ?? [centre, station],
    "/v1/orgs/{org_id}/points/{point_id}/schedule": week(options),
  });
}

function stubSend(
  method: "POST" | "PUT" | "DELETE",
  answer: { status?: number; data?: unknown; error?: unknown } = {},
) {
  return vi.spyOn(client, method).mockImplementation((async () => ({
    data: answer.data ?? ((answer.status ?? 200) < 400 ? {} : undefined),
    error: answer.error,
    response: new Response(null, { status: answer.status ?? 200 }),
  })) as never);
}

const edit = ["org.shifts.view", "org.shifts.edit"];

test("with one point the schedule opens straight away", async () => {
  stub({ points: [station] });
  const router = renderAt("/orgs/o1/schedule");

  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/p2/schedule"),
  );
});

test("the week is a grid: hours and shift per day, today in the accent colour, a closed day shaded", async () => {
  stub();
  renderAt("/orgs/o1/points/p1/schedule");

  const thursday = await screen.findByRole("columnheader", {
    name: /Thu 17 · Today/,
  });
  expect(thursday.getAttribute("aria-current")).toBe("date");
  expect(within(thursday).getByText(/Thu 17 · Today/).className).toContain(
    "text-accent-text",
  );
  const sunday = screen.getByRole("columnheader", { name: /Sun 20/ });
  within(sunday).getByText("Hours Closed");
  within(sunday).getByText("No shift");
  expect(sunday.className).toContain("bg-status-closed-bg");
  const table = screen.getByRole("table");
  within(table).getByText("Did not come");
  // Boris's absence on Wed and Thu is one block across its days.
  expect(within(table).getAllByText("Absent")).toHaveLength(1);
  // Without payroll.view the server sends no amounts: no costs, no day total.
  expect(within(table).queryByText("Day total")).toBeNull();
  expect(within(table).queryByText(/\d+\.\d\d/)).toBeNull();
});

test("a week with no shifts shows the empty state", async () => {
  stub({ empty: true });
  renderAt("/orgs/o1/points/p1/schedule");

  expect(await screen.findByText("No shifts this week yet")).toBeTruthy();
  // The phone's day too.
  expect(screen.getByText("No shifts this day yet")).toBeTruthy();
});

test("on a phone the week is a day at a time, today first", async () => {
  stub();
  renderAt("/orgs/o1/points/p1/schedule");

  const days = await screen.findByRole("tablist", { name: "Day" });
  const thursday = within(days).getByRole("tab", { name: "Thu 17 Dec" });
  expect(thursday.getAttribute("aria-selected")).toBe("true");
  fireEvent.click(within(days).getByRole("tab", { name: "Mon 14 Dec" }));
  expect(
    within(days)
      .getByRole("tab", { name: "Mon 14 Dec" })
      .getAttribute("aria-selected"),
  ).toBe("true");
});

test("on the desktop grid Assign shows on hover or focus, empty cell or not; on a phone with no shift it always shows", async () => {
  stub({ rights: edit, details: true });
  renderAt("/orgs/o1/points/p1/schedule");

  // jsdom applies no CSS, so hover and focus are checked by the classes that drive them: the
  // button's wrapper is transparent until its cell (the group) is hovered or holds the focus.
  const table = await screen.findByRole("table");
  const wrapper = (button: HTMLElement) => button.closest(".opacity-0");
  const onHoverOrFocus = (button: HTMLElement) => {
    const w = wrapper(button);
    return (
      w !== null &&
      w.className.includes("group-hover:opacity-100") &&
      w.className.includes("group-focus-within:opacity-100") &&
      (button.closest("td")?.className ?? "").split(" ").includes("group")
    );
  };
  // Every cell but an absence's has one, reachable by Tab: Anna's seven days, and Boris's but
  // Wednesday and Thursday, when he is away.
  const buttons = within(table).getAllByRole("button", { name: /^Assign / });
  expect(
    buttons.filter((b) => b.getAttribute("aria-label")?.includes("Anna")),
  ).toHaveLength(7);
  expect(
    buttons.filter((b) => b.getAttribute("aria-label")?.includes("Boris")),
  ).toHaveLength(5);
  for (const button of buttons) {
    expect(onHoverOrFocus(button)).toBe(true);
    expect(button.tagName).toBe("BUTTON");
    expect(button.getAttribute("tabindex")).not.toBe("-1");
    expect((button as HTMLButtonElement).disabled).toBe(false);
  }
  // An empty cell, a cell with a shift, and a cell with only an event (Anna's Tuesday meeting).
  for (const name of [
    "Assign Boris on Fri 18 Dec",
    "Assign Anna on Mon 14 Dec",
    "Assign Anna on Tue 15 Dec",
  ]) {
    expect(onHoverOrFocus(within(table).getByRole("button", { name }))).toBe(
      true,
    );
  }

  // The phone's day, today: Anna has no shift and Assign shows with no hover needed; Boris is
  // absent and has none.
  const phone = screen
    .getAllByRole("button", { name: "Assign Anna on Thu 17 Dec" })
    .filter((b) => !table.contains(b));
  expect(phone).toHaveLength(1);
  expect(wrapper(phone[0] as HTMLElement)).toBeNull();
  expect(
    screen.queryAllByRole("button", { name: "Assign Boris on Thu 17 Dec" }),
  ).toHaveLength(0);
});

test("assigning is a modal with the point's hours; a refusal names what is in the way", async () => {
  stub({ rights: edit });
  const post = stubSend("POST", {
    status: 409,
    error: {
      code: "shift_overlap",
      params: {
        shift: {
          point: "Station",
          date: "2026-12-18",
          from: "11:00",
          to: "19:00",
        },
      },
    },
  });
  renderAt("/orgs/o1/points/p1/schedule");

  fireEvent.click(
    await screen.findByRole("button", { name: "Assign Boris on Fri 18 Dec" }),
  );
  const dialog = screen.getByRole("dialog", { name: "Assign a shift" });
  within(dialog).getByText("Boris · Fri 18 Dec · Centre");
  expect(
    (within(dialog).getByLabelText("From") as HTMLInputElement).value,
  ).toBe("08:00");
  fireEvent.change(within(dialog).getByLabelText("Role"), {
    target: { value: "r2" },
  });
  const assign = within(dialog).getByRole("button", { name: "Assign" });
  fireEvent.click(assign);

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/points/{point_id}/shifts/{date}/assignments",
      {
        params: {
          path: { org_id: "o1", point_id: "p1", date: "2026-12-18" },
        },
        body: { employee_id: "e3", role_id: "r2", from: "08:00", to: "20:00" },
      },
    ),
  );
  expect(
    await within(dialog).findByText("They already work then"),
  ).toBeTruthy();
  within(dialog).getByText(/Overlaps their shift 11:00–19:00 at Station/);
  expect((assign as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(within(dialog).getByLabelText("From"), {
    target: { value: "06:00" },
  });
  expect((assign as HTMLButtonElement).disabled).toBe(false);
});

test("any other refusal is its code's sentence, and words from the server are not shown", () => {
  expect(assignRefusal({ code: "week_monday" })).toEqual({
    title: "A week starts on a Monday.",
  });
  expect(assignRefusal({ error: "Anna is absent that day" })).toEqual({
    title: "Something went wrong",
  });
  expect(assignRefusal({ code: "employee_absent" }).title).toBe(
    "They are absent that day",
  );
});

test("a shift that has not started can be removed", async () => {
  stub({ rights: edit });
  const del = stubSend("DELETE", { status: 204 });
  renderAt("/orgs/o1/points/p1/schedule");

  fireEvent.click(
    await screen.findByRole("button", {
      name: "Anna on Fri 18 Dec, Barista 07:00–15:00",
    }),
  );
  const dialog = screen.getByRole("dialog", { name: "Anna · Fri 18 Dec" });
  within(dialog).getByText(/Possible until 07:00 on Fri 18 Dec/);
  fireEvent.click(within(dialog).getByRole("button", { name: "Remove shift" }));

  await waitFor(() =>
    expect(del).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/points/{point_id}/assignments/{assignment_id}",
      {
        params: {
          path: { org_id: "o1", point_id: "p1", assignment_id: "a2" },
        },
      },
    ),
  );
});

test("what happened is recorded for a past shift: came late", async () => {
  stub({ rights: edit });
  const put = stubSend("PUT");
  renderAt("/orgs/o1/points/p1/schedule");

  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Anna on Mon 14 Dec, Barista 07:30–15:00",
      })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Anna · Mon 14 Dec" });
  fireEvent.click(
    within(dialog).getByRole("radio", { name: "Came late or left early" }),
  );
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /Late/ }));
  fireEvent.change(within(dialog).getByLabelText("Came at"), {
    target: { value: "08:00" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));

  await waitFor(() => expect(put).toHaveBeenCalled());
  const [path, options] = put.mock.calls[0] as unknown as [
    string,
    { body: { actual_from?: string; late?: boolean; actual_to?: string } },
  ];
  expect(path).toBe(
    "/v1/orgs/{org_id}/points/{point_id}/assignments/{assignment_id}/record",
  );
  expect(options.body.late).toBe(true);
  expect(Date.parse(options.body.actual_from ?? "")).toBe(
    Date.parse("2026-12-14T08:00:00Z"),
  );
  expect(options.body.actual_to).toBeUndefined();
});

test("without shifts.edit nothing is assigned or opened", async () => {
  stub();
  renderAt("/orgs/o1/points/p1/schedule");

  await screen.findByRole("table");
  expect(screen.queryByRole("button", { name: /^Assign / })).toBeNull();
  expect(screen.queryByRole("button", { name: /Anna on/ })).toBeNull();
});

test("a future shift's times change in one step", async () => {
  stub({ rights: edit });
  const put = stubSend("PUT", { data: {} });
  renderAt("/orgs/o1/points/p1/schedule");

  fireEvent.click(
    await screen.findByRole("button", {
      name: "Anna on Fri 18 Dec, Barista 07:00–15:00",
    }),
  );
  const dialog = screen.getByRole("dialog", { name: "Anna · Fri 18 Dec" });
  const from = within(dialog).getByLabelText("From") as HTMLInputElement;
  expect(from.value).toBe("07:00");
  expect((within(dialog).getByLabelText("To") as HTMLInputElement).value).toBe(
    "15:00",
  );
  const save = within(dialog).getByRole("button", { name: "Save" });
  // Nothing to save until a time changes.
  expect((save as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(from, { target: { value: "08:00" } });
  fireEvent.click(save);

  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/points/{point_id}/assignments/{assignment_id}/times",
      {
        params: {
          path: { org_id: "o1", point_id: "p1", assignment_id: "a2" },
        },
        body: { from: "08:00", to: "15:00" },
      },
    ),
  );
});

test("a refused change names what is in the way and keeps the shift", async () => {
  stub({ rights: edit });
  stubSend("PUT", {
    status: 409,
    error: {
      code: "shift_overlap",
      params: {
        shift: {
          point: "Station",
          date: "2026-12-18",
          from: "05:00",
          to: "07:30",
        },
      },
    },
  });
  renderAt("/orgs/o1/points/p1/schedule");

  fireEvent.click(
    await screen.findByRole("button", {
      name: "Anna on Fri 18 Dec, Barista 07:00–15:00",
    }),
  );
  const dialog = screen.getByRole("dialog", { name: "Anna · Fri 18 Dec" });
  fireEvent.change(within(dialog).getByLabelText("From"), {
    target: { value: "06:00" },
  });
  const save = within(dialog).getByRole("button", { name: "Save" });
  fireEvent.click(save);

  expect(
    await within(dialog).findByText("They already work then"),
  ).toBeTruthy();
  within(dialog).getByText(/Overlaps their shift 05:00–07:30 at Station/);
  expect((save as HTMLButtonElement).disabled).toBe(true);
  // The dialog stays open on the shift.
  screen.getByRole("dialog", { name: "Anna · Fri 18 Dec" });
});

test("a start already past is its own refusal", () => {
  expect(assignRefusal({ code: "shift_start_past" }).title).toBe(
    "The new start has passed",
  );
});

test("without the schedule's details a future shift is only removed", async () => {
  stub({ rights: edit });
  renderAt("/orgs/o1/points/p1/schedule", { scheduleDetails: false });

  fireEvent.click(
    await screen.findByRole("button", {
      name: "Anna on Fri 18 Dec, Barista 07:00–15:00",
    }),
  );
  const dialog = screen.getByRole("dialog", { name: "Anna · Fri 18 Dec" });
  expect(within(dialog).queryByLabelText("From")).toBeNull();
  expect(within(dialog).queryByRole("button", { name: "Save" })).toBeNull();
  within(dialog).getByRole("button", { name: "Remove shift" });
});

test("a week with no shifts assigns from its empty state, the employee and the day chosen in the dialog", async () => {
  stub({ rights: edit, empty: true });
  const post = stubSend("POST", { status: 201, data: {} });
  renderAt("/orgs/o1/points/p1/schedule");

  await screen.findByText("No shifts this week yet");
  // The week's empty state and the phone's day each offer it.
  const buttons = screen.getAllByRole("button", { name: "Assign" });
  expect(buttons).toHaveLength(2);
  fireEvent.click(buttons[0] as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Assign a shift" });
  const assign = within(dialog).getByRole("button", { name: "Assign" });
  expect((assign as HTMLButtonElement).disabled).toBe(true);
  // Today, Thursday, is the day it starts on; its hours fill the time.
  expect(
    (within(dialog).getByLabelText("Day") as HTMLSelectElement).value,
  ).toBe("2026-12-17");
  fireEvent.change(within(dialog).getByLabelText("Employee"), {
    target: { value: "e3" },
  });
  fireEvent.change(within(dialog).getByLabelText("Role"), {
    target: { value: "r2" },
  });
  fireEvent.change(within(dialog).getByLabelText("Day"), {
    target: { value: "2026-12-18" },
  });
  fireEvent.click(assign);

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/points/{point_id}/shifts/{date}/assignments",
      {
        params: {
          path: { org_id: "o1", point_id: "p1", date: "2026-12-18" },
        },
        body: { employee_id: "e3", role_id: "r2", from: "08:00", to: "20:00" },
      },
    ),
  );
});

test("without the schedule's details an empty week offers no Assign of its own", async () => {
  stub({ rights: edit, empty: true });
  renderAt("/orgs/o1/points/p1/schedule", { scheduleDetails: false });

  await screen.findByText("No shifts this week yet");
  expect(screen.queryByRole("button", { name: "Assign" })).toBeNull();
});

test("with the week's details: rates under the names, events marked, an absence's kind", async () => {
  stub({ details: true });
  renderAt("/orgs/o1/points/p1/schedule");

  const table = await screen.findByRole("table");
  within(table).getByText("Barista · 8.00/h");
  within(table).getByText("Team meeting 16:00");
  within(table).getByText("Sick leave");
  expect(within(table).queryByText("Absent")).toBeNull();
  // One block across Wednesday and Thursday.
  const block = within(table).getByText("Sick leave").closest("td");
  expect(block?.getAttribute("colspan")).toBe("2");
  // An event on a later day of the block is marked in it too.
  within(block as HTMLElement).getByText("Training 10:00");
});

test("without the schedule's details the week shows no rates, events or kinds", async () => {
  stub({ details: true });
  renderAt("/orgs/o1/points/p1/schedule", { scheduleDetails: false });

  const table = await screen.findByRole("table");
  expect(within(table).queryByText("Barista · 8.00/h")).toBeNull();
  expect(within(table).queryByText("Team meeting 16:00")).toBeNull();
  expect(within(table).getAllByText("Absent")).toHaveLength(2);
});

test("assigning previews the cost at the employee's rate", async () => {
  stub({ rights: edit, details: true });
  renderAt("/orgs/o1/points/p1/schedule");

  // The grid's cell and the phone's day each offer it.
  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Assign Anna on Thu 17 Dec",
      })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Assign a shift" });
  expect(
    (within(dialog).getByLabelText("Role") as HTMLInputElement).value,
  ).toBe("Barista · 8.00 / h");
  within(dialog).getByText("12 h × 8.00 = 96.00");
  fireEvent.change(within(dialog).getByLabelText("To"), {
    target: { value: "15:30" },
  });
  within(dialog).getByText("7.5 h × 8.00 = 60.00");
});

test("the cost preview rounds to cents and runs past midnight", () => {
  const bare = (a: string | undefined) => a ?? "";
  expect(costPreview("22:00", "02:00", "9.50", bare)).toBe(
    "4 h × 9.50 = 38.00",
  );
  expect(costPreview("08:00", "08:20", "10.00", bare)).toBe(
    "0.33 h × 10.00 = 3.33",
  );
  expect(costPreview("08:00", "", "10.00", bare)).toBeUndefined();
  expect(costPreview("08:00", "09:00", undefined, bare)).toBeUndefined();
});

test("changing a future shift previews the new times' cost at the rate", async () => {
  stub({ rights: edit, details: true });
  renderAt("/orgs/o1/points/p1/schedule");

  fireEvent.click(
    await screen.findByRole("button", {
      name: "Anna on Fri 18 Dec, Barista 07:00–15:00",
    }),
  );
  const dialog = screen.getByRole("dialog", { name: "Anna · Fri 18 Dec" });
  within(dialog).getByText("8 h × 8.00 = 64.00");
  fireEvent.change(within(dialog).getByLabelText("To"), {
    target: { value: "11:00" },
  });
  within(dialog).getByText("4 h × 8.00 = 32.00");
});

test("without rates in the week the roles read plain and nothing is previewed", async () => {
  stub({ rights: edit });
  renderAt("/orgs/o1/points/p1/schedule");

  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Assign Anna on Thu 17 Dec",
      })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Assign a shift" });
  expect(
    (within(dialog).getByLabelText("Role") as HTMLInputElement).value,
  ).toBe("Barista");
  expect(within(dialog).queryByText(/ h × /)).toBeNull();
});

// A week with every role's pay, and the suggested role.
function stubEveryPay() {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [...edit, "org.payroll.view"].map((right) => ({
        right,
        via_platform_role: false,
      })),
      points: [],
    },
    "/v1/orgs/{org_id}/schedule/points": [centre, station],
    "/v1/orgs/{org_id}/points/{point_id}/schedule": {
      name: "Centre",
      timezone: "UTC",
      days,
      employees: [
        {
          id: "e4",
          name: "Tomas",
          roles: [
            { id: "r5", name: "Manager", pay: { salary: "1500.00" } },
            {
              id: "r1",
              name: "Barista",
              hourly_rate: "8.00",
              pay: { hourly_rate: "8.00" },
            },
          ],
          suggested_roles: [{ date: "2026-12-17", role_id: "r1" }],
        },
        {
          id: "e5",
          name: "Vera",
          roles: [{ id: "r6", name: "Runner", pay: { shift_rate: "45.00" } }],
          suggested_roles: [],
        },
        {
          id: "e6",
          name: "Ola",
          roles: [{ id: "r7", name: "Trainee", pay: {} }],
          suggested_roles: [],
        },
      ],
      assignments: [
        assignment({
          id: "a5",
          date: "2026-12-14",
          employee_id: "e4",
          role_id: "r5",
          role_name: "Manager",
          planned_from: "2026-12-14T08:00:00Z",
          planned_to: "2026-12-14T16:00:00Z",
          pay_form: "salary",
        }),
        assignment({
          id: "a6",
          date: "2026-12-15",
          employee_id: "e5",
          role_id: "r6",
          role_name: "Runner",
          planned_from: "2026-12-15T08:00:00Z",
          planned_to: "2026-12-15T12:00:00Z",
          pay_form: "shift_rate",
          cost: "45.00",
        }),
        assignment({
          id: "a7",
          date: "2026-12-16",
          employee_id: "e6",
          role_id: "r7",
          role_name: "Trainee",
          planned_from: "2026-12-16T08:00:00Z",
          planned_to: "2026-12-16T12:00:00Z",
          pay_form: "none",
        }),
      ],
      absences: [],
    },
  });
}

test("every role shows its pay, the suggested role is filled in and the shift's worth previewed", async () => {
  stubEveryPay();
  renderAt("/orgs/o1/points/p1/schedule", { scheduleDetails: true });

  await screen.findByRole("table");
  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Assign Tomas on Thu 17 Dec",
      })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Assign a shift" });
  const role = within(dialog).getByLabelText("Role") as HTMLSelectElement;
  expect(role.value).toBe("r1");
  expect([...role.options].map((o) => o.textContent)).toContain(
    "Manager · salary",
  );
  within(dialog).getByText("12 h × 8.00 = 96.00");
  fireEvent.change(role, { target: { value: "r5" } });
  within(dialog).getByText("In the salary");
  fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));

  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Assign Vera on Thu 17 Dec",
      })
    )[0] as HTMLElement,
  );
  const runner = screen.getByRole("dialog", { name: "Assign a shift" });
  expect(
    (within(runner).getByLabelText("Role") as HTMLInputElement).value,
  ).toBe("Runner · 45.00 per shift");
  within(runner).getByText("45.00 per shift");
  fireEvent.click(within(runner).getByRole("button", { name: "Cancel" }));

  // An unpaid role: its label and its preview say No pay.
  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Assign Ola on Thu 17 Dec",
      })
    )[0] as HTMLElement,
  );
  const trainee = screen.getByRole("dialog", { name: "Assign a shift" });
  expect(
    (within(trainee).getByLabelText("Role") as HTMLInputElement).value,
  ).toBe("Trainee · no pay");
  within(trainee).getByText("No pay");
});

// The schedule shows no cost of shifts. See docs/web/schedule.md#actions.

test("neither a shift nor a day shows an amount, on the grid or a phone", async () => {
  stub({ pay: true });
  renderAt("/orgs/o1/points/p1/schedule");

  const table = await screen.findByRole("table");
  within(table).getByText("Did not come");
  expect(within(table).queryByText("Day total")).toBeNull();
  // Neither the shift's cost nor the day's total, on the grid or in the phone's day.
  expect(screen.queryAllByText("60.00")).toHaveLength(0);
});

test("no card shows a form of pay; the pay under the name stays", async () => {
  stubEveryPay();
  renderAt("/orgs/o1/points/p1/schedule");

  const table = await screen.findByRole("table");
  within(table).getByText("Manager · salary · Barista · 8.00/h");
  expect(screen.queryAllByText("In the salary")).toHaveLength(0);
  expect(screen.queryAllByText("No pay")).toHaveLength(0);
  expect(screen.queryAllByText("45.00")).toHaveLength(0);

  // The assigning dialog still previews what the shift is worth.
  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Assign Tomas on Thu 17 Dec",
      })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Assign a shift" });
  within(dialog).getByText("12 h × 8.00 = 96.00");
});

test("recording previews the worth from the times recorded", async () => {
  stub({ rights: [...edit, "org.payroll.view"], details: true });
  renderAt("/orgs/o1/points/p1/schedule");

  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Anna on Mon 14 Dec, Barista 07:30–15:00",
      })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Anna · Mon 14 Dec" });
  within(dialog).getByText("7 h 30 min × 8.00 = 60.00");
  fireEvent.click(
    within(dialog).getByRole("radio", { name: "Came late or left early" }),
  );
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /Late/ }));
  fireEvent.change(within(dialog).getByLabelText("Came at"), {
    target: { value: "07:55" },
  });
  within(dialog).getByText("7 h 5 min × 8.00 = 56.67");
  fireEvent.click(within(dialog).getByRole("radio", { name: "Did not come" }));
  within(dialog).getByText("No pay");
});

test("recording a shift previews no worth without pay in the week", async () => {
  stub({ rights: edit });
  renderAt("/orgs/o1/points/p1/schedule");

  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Anna on Mon 14 Dec, Barista 07:30–15:00",
      })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Anna · Mon 14 Dec" });
  expect(within(dialog).queryByText(/ × /)).toBeNull();
});

test("a recorded shift's worth goes by the rules of pay", () => {
  const bare = (a: string | undefined) => a ?? "";
  const role = (pay: {
    salary?: string;
    hourly_rate?: string;
    shift_rate?: string;
  }) => ({ id: "r", name: "R", pay });
  expect(
    recordPreview(role({ hourly_rate: "8.00" }), false, "08:00", "16:00", bare),
  ).toBe("8 h × 8.00 = 64.00");
  expect(
    recordPreview(role({ hourly_rate: "6.00" }), false, "08:00", "08:45", bare),
  ).toBe("45 min × 6.00 = 4.50");
  expect(
    recordPreview(role({ shift_rate: "45.00" }), false, "08:00", "12:00", bare),
  ).toBe("45.00 per shift");
  expect(
    recordPreview(role({ shift_rate: "45.00" }), true, "08:00", "12:00", bare),
  ).toBe("No pay");
  // A missed shift does not reduce a salary.
  expect(
    recordPreview(role({ salary: "1500.00" }), true, "08:00", "16:00", bare),
  ).toBe("In the salary");
  expect(recordPreview(role({}), false, "08:00", "16:00", bare)).toBe("No pay");
  expect(
    recordPreview({ id: "r", name: "R" }, false, "08:00", "16:00", bare),
  ).toBeUndefined();
});

// The days pinned while the employees scroll (schedule_pinned_days). See
// docs/web/schedule.md#a-week-as-a-grid.

test("with the days pinned the employees scroll inside the grid under the row of days", async () => {
  stub({ rights: edit });
  renderAt("/orgs/o1/points/p1/schedule", { schedulePinnedDays: true });

  const table = await screen.findByRole("table");
  // The grid scrolls on its own, so the title, the point and the week stay above it.
  const grid = table.parentElement as HTMLElement;
  expect(grid.className).toContain("overflow-y-auto");
  // As tall as the window from where the grid starts.
  await waitFor(() => expect(grid.style.maxHeight).not.toBe(""));
  for (const head of within(table).getAllByRole("columnheader")) {
    expect(head.className.split(" ")).toContain("sticky");
    expect(head.className).toContain("top-0");
  }
  // The employee column stays readable when the week scrolls sideways.
  const anna = within(table).getByRole("rowheader", { name: /Anna/ });
  expect(anna.className).toContain("left-0");
  // A closed day keeps its shade.
  expect(
    within(table).getByRole("columnheader", { name: /Sun 20/ }).className,
  ).toContain("bg-status-closed-bg");
  // Assign still shows on hover or focus inside the scrolling list.
  const assign = within(table).getAllByRole("button", { name: /^Assign / });
  expect(assign.length).toBeGreaterThan(0);
  // On a phone the strip of days stays pinned at the top.
  const strip = screen.getByRole("tablist", { name: "Day" });
  expect(strip.className.split(" ")).toContain("sticky");
  expect(strip.className).toContain("top-0");
});

test("without the days pinned the grid and the strip scroll with the page, as before", async () => {
  stub({ rights: edit });
  renderAt("/orgs/o1/points/p1/schedule", { schedulePinnedDays: false });

  const table = await screen.findByRole("table");
  const grid = table.parentElement as HTMLElement;
  expect(grid.className).not.toContain("overflow-y-auto");
  expect(grid.style.maxHeight).toBe("");
  // The days scroll with the page; only the column of employees stays in place sideways.
  for (const head of within(table).getAllByRole("columnheader").slice(1)) {
    expect(head.className.split(" ")).not.toContain("sticky");
  }
  expect(
    screen.getByRole("tablist", { name: "Day" }).className.split(" "),
  ).not.toContain("sticky");
});

function stubWeek(over: Record<string, unknown>) {
  vi.mocked(token).mockResolvedValue("t1");
  const base = week();
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [{ right: "org.shifts.view", via_platform_role: false }],
      points: [],
    },
    "/v1/orgs/{org_id}/schedule/points": [centre, station],
    "/v1/orgs/{org_id}/points/{point_id}/schedule": { ...base, ...over },
  });
}

test("the names and today stand out quietly: the names' column and today's tint, its shifts on the canvas", async () => {
  const base = week();
  stubWeek({
    assignments: [
      ...base.assignments,
      assignment({
        id: "a4",
        date: "2026-12-17",
        employee_id: "e2",
        planned_from: "2026-12-17T11:00:00Z",
        planned_to: "2026-12-17T19:00:00Z",
      }),
      assignment({
        id: "a5",
        date: "2026-12-17",
        employee_id: "e2",
        status: "missed",
        planned_from: "2026-12-17T07:00:00Z",
        planned_to: "2026-12-17T10:00:00Z",
      }),
    ],
  });
  renderAt("/orgs/o1/points/p1/schedule");

  const table = await screen.findByRole("table");
  // The column of employees: bg/subtle, a 2 px border/control line, in place sideways.
  const corner = within(table).getByRole("columnheader", { name: "Employee" });
  const anna = within(table).getByRole("rowheader", { name: /Anna/ });
  for (const cell of [corner, anna]) {
    expect(cell.className.split(" ")).toContain("sticky");
    expect(cell.className).toContain("left-0");
    expect(cell.className).toContain("bg-bg-subtle");
    expect(cell.className).toContain(
      "inset_-2px_0_0_var(--color-border-control)",
    );
  }
  // Today: accent/subtle in the row of days, accent/today below it.
  const thursday = within(table).getByRole("columnheader", {
    name: /Thu 17 · Today/,
  });
  expect(thursday.className).toContain("bg-accent-subtle");
  const row = anna.closest("tr") as HTMLElement;
  const cells = within(row).getAllByRole("cell");
  expect(cells[3]?.className).toContain("bg-accent-today");
  expect(cells[2]?.className).not.toContain("bg-accent-today");
  // Today's shift is on bg/canvas; another day's keeps its colour.
  const shift = within(cells[3] as HTMLElement).getByText("11:00–19:00");
  expect(shift.parentElement?.className).toContain("bg-bg-canvas");
  // A missed shift on today keeps its colour.
  const missed = within(cells[3] as HTMLElement).getByText("07:00–10:00");
  expect(missed.parentElement?.className).toContain("bg-status-missed-bg");
  expect(missed.parentElement?.className).not.toContain("bg-bg-canvas");
  const friday = within(cells[4] as HTMLElement).getByText("07:00–15:00");
  expect(friday.parentElement?.className).toContain("bg-accent-subtle");
});

test("today on a closed day stays shaded below; only its cell in the row of days is tinted", async () => {
  stubWeek({
    days: days.map((d) => (d.date === "2026-12-17" ? { date: d.date } : d)),
  });
  renderAt("/orgs/o1/points/p1/schedule");

  const table = await screen.findByRole("table");
  const thursday = within(table).getByRole("columnheader", {
    name: /Thu 17 · Today/,
  });
  expect(thursday.className).toContain("bg-accent-subtle");
  expect(thursday.className).not.toContain("bg-status-closed-bg");
  const anna = within(table).getByRole("rowheader", { name: /Anna/ });
  const cell = within(anna.closest("tr") as HTMLElement).getAllByRole(
    "cell",
  )[3];
  expect(cell?.className).toContain("bg-status-closed-bg");
  expect(cell?.className).not.toContain("bg-accent-today");
  // On a phone today's name and number stay in the accent colour while another day is chosen.
  const strip = screen.getByRole("tablist", { name: "Day" });
  fireEvent.click(within(strip).getAllByRole("tab")[0] as HTMLElement);
  const today = within(strip).getAllByRole("tab")[3] as HTMLElement;
  expect(today.className).toContain("text-accent-text");
});

// The schedule of all points (schedule_all_points). See docs/web/schedule.md#all-points.

function orgWeek(options: { offers?: boolean; empty?: boolean } = {}) {
  const week = {
    points: [
      { id: "p1", name: "Centre", timezone: "UTC", days },
      { id: "p2", name: "Station", timezone: "Asia/Tokyo", days },
    ],
    employees: [
      {
        id: "e2",
        name: "Anna",
        points: [
          {
            point_id: "p1",
            roles: [{ id: "r1", name: "Barista", hourly_rate: "8.00" }],
          },
          {
            point_id: "p2",
            roles: [{ id: "r1", name: "Barista", hourly_rate: "8.00" }],
          },
        ],
        days: [],
      },
      { id: "e3", name: "Boris", points: [], days: [] },
    ],
    assignments: [
      assignment({
        id: "a1",
        point_id: "p1",
        date: "2026-12-14",
        employee_id: "e2",
        planned_from: "2026-12-14T07:30:00Z",
        planned_to: "2026-12-14T15:00:00Z",
      }),
      // 09:00–13:00 in Tokyo, on the Tuesday it has there.
      assignment({
        id: "a2",
        point_id: "p2",
        date: "2026-12-15",
        employee_id: "e2",
        planned_from: "2026-12-15T00:00:00Z",
        planned_to: "2026-12-15T04:00:00Z",
      }),
    ],
    absences: [
      { employee_id: "e3", starts_on: "2026-12-16", ends_on: "2026-12-17" },
    ],
    // Tuesday on the browser's clock; already Wednesday at Station's.
    events: [
      {
        employee_id: "e2",
        name: "Tasting",
        starts_at: "2026-12-15T16:00:00Z",
        ends_at: "2026-12-15T17:00:00Z",
      },
    ],
  };
  if (options.offers === true) {
    // Station opens later on Thursday.
    week.points[1] = {
      ...week.points[1],
      days: days.map((d) =>
        d.date === "2026-12-17"
          ? { ...d, hours: { open: "10:00", close: "18:00" } }
          : d,
      ),
    } as never;
    // Boris may be assigned on Friday at Centre only, as its Baker.
    week.employees[1] = {
      id: "e3",
      name: "Boris",
      points: [
        { point_id: "p1", roles: [{ id: "r2", name: "Baker" } as never] },
      ],
      days: [
        {
          date: "2026-12-18",
          point_id: "p1",
          points: [{ point_id: "p1", role_id: "r2" }],
        } as never,
      ],
    };
    // Anna may be assigned on Thursday at both points, Station filled in, where she holds two roles
    // and the reader no pay; at Centre her Barista is filled in, with its pay.
    week.employees[0] = {
      id: "e2",
      name: "Anna",
      points: [
        {
          point_id: "p1",
          roles: [
            {
              id: "r1",
              name: "Barista",
              hourly_rate: "8.00",
              pay: { hourly_rate: "8.00" },
            } as never,
          ],
        },
        {
          point_id: "p2",
          roles: [
            { id: "r1", name: "Barista" } as never,
            { id: "r2", name: "Baker", dates: ["2026-12-17"] } as never,
          ],
        },
      ],
      days: [
        {
          date: "2026-12-17",
          point_id: "p2",
          points: [{ point_id: "p2" }, { point_id: "p1", role_id: "r1" }],
        } as never,
      ],
    };
  }
  if (options.empty === true) {
    week.assignments = [];
  }
  return week;
}

function stubAll(
  options: {
    rights?: string[];
    pointRights?: { point_id: string; rights: string[] }[];
    points?: unknown[];
    offers?: boolean;
    empty?: boolean;
  } = {},
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: (options.rights ?? ["org.shifts.view"]).map((right) => ({
        right,
        via_platform_role: false,
      })),
      points: options.pointRights ?? [],
    },
    "/v1/orgs/{org_id}/schedule/points": options.points ?? [centre, station],
    "/v1/orgs/{org_id}/schedule": orgWeek(options),
    "/v1/orgs/{org_id}/points/{point_id}/schedule": week(),
  });
}

test("with all points the menu's schedule is the week of every point in one list", async () => {
  stubAll();
  renderAt("/orgs/o1/schedule");

  const table = await screen.findByRole("table");
  expect(
    (screen.getByRole("combobox", { name: "Point" }) as HTMLSelectElement)
      .value,
  ).toBe("");
  expect(
    [
      ...(screen.getByRole("combobox", { name: "Point" }) as HTMLSelectElement)
        .options,
    ].map((o) => o.textContent),
  ).toEqual(["All points", "Centre", "Station"]);
  screen.getAllByText("Times on each point’s clock");
  // One row for Anna, though she works at both points; each shift names its point, on its clock.
  expect(within(table).getAllByRole("rowheader")).toHaveLength(2);
  const tuesday = within(table)
    .getAllByRole("cell")
    .filter((c) => within(c).queryByText("Station") !== null);
  expect(tuesday).toHaveLength(1);
  within(tuesday[0] as HTMLElement).getByText("09:00–13:00");
  within(table).getByText("Centre");
  // The days carry no hours and no span, and none is shaded as closed.
  expect(within(table).queryByText(/^Hours /)).toBeNull();
  expect(within(table).queryByText("No shift")).toBeNull();
  const sunday = screen.getByRole("columnheader", { name: /Sun 20/ });
  expect(sunday.className).not.toContain("bg-status-closed-bg");
  screen.getByText(
    "The points where you hold shifts. Choose one at the top to see its hours.",
  );
  // The names and today stand out as on one point.
  const anna = within(table).getAllByRole("rowheader")[0] as HTMLElement;
  expect(anna.className.split(" ")).toContain("sticky");
  expect(anna.className).toContain("bg-bg-subtle");
  expect(anna.className).toContain("left-0");
  expect(anna.className).toContain(
    "inset_-2px_0_0_var(--color-border-control)",
  );
  const thursday = within(table).getByRole("columnheader", {
    name: /Thu 17 · Today/,
  });
  expect(thursday.className).toContain("bg-accent-subtle");
  expect(
    within(anna.closest("tr") as HTMLElement).getAllByRole("cell")[3]
      ?.className,
  ).toContain("bg-accent-today");
});

test("with all points a shift opens only with shifts.edit at its point", async () => {
  stubAll({
    rights: ["org.shifts.view"],
    pointRights: [{ point_id: "p1", rights: ["point.shifts.edit"] }],
  });
  renderAt("/orgs/o1/schedule");

  await screen.findByRole("table");
  expect(
    screen.getAllByRole("button", {
      name: "Anna on Mon 14 Dec, Barista 07:30–15:00",
    }).length,
  ).toBeGreaterThan(0);
  expect(
    screen.queryByRole("button", {
      name: "Anna on Tue 15 Dec, Barista 09:00–13:00",
    }),
  ).toBeNull();
});

test("with all points and one point the point's schedule opens", async () => {
  stubAll({ points: [station] });
  const router = renderAt("/orgs/o1/schedule");

  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/p2/schedule"),
  );
});

test("a point's schedule offers all points first in its choice", async () => {
  stubAll();
  const router = renderAt("/orgs/o1/points/p1/schedule");

  const choice = (await screen.findByRole("combobox", {
    name: "Point",
  })) as HTMLSelectElement;
  expect([...choice.options].map((o) => o.textContent)).toEqual([
    "All points",
    "Centre",
    "Station",
  ]);
  fireEvent.change(choice, { target: { value: "" } });
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/schedule"),
  );
});

test("on a phone the chosen day of all points holds each shift with its point", async () => {
  stubAll();
  renderAt("/orgs/o1/schedule");

  const days = await screen.findByRole("tablist", { name: "Day" });
  fireEvent.click(within(days).getByRole("tab", { name: "Tue 15 Dec" }));
  const list = days.parentElement as HTMLElement;
  within(list).getByText("09:00–13:00");
  expect(within(list).getAllByText("Station").length).toBeGreaterThan(0);
});

test("with all points events and today are on the browser's clock; the days stay pinned", async () => {
  stubAll();
  renderAt("/orgs/o1/schedule", {
    schedulePinnedDays: true,
  });

  const table = await screen.findByRole("table");
  const thursday = within(table).getByRole("columnheader", {
    name: /Thu 17 · Today/,
  });
  expect(thursday.getAttribute("aria-current")).toBe("date");
  // The event is in Anna's Tuesday cell, the day it has on the browser's clock.
  const anna = within(table).getByRole("rowheader", { name: /Anna/ })
    .parentElement as HTMLElement;
  const cells = within(anna).getAllByRole("cell");
  within(cells[1] as HTMLElement).getByText(/Tasting/);
  expect(within(cells[2] as HTMLElement).queryByText(/Tasting/)).toBeNull();
  for (const head of within(table).getAllByRole("columnheader")) {
    expect(head.className.split(" ")).toContain("sticky");
  }
  expect(
    screen.getByRole("tablist", { name: "Day" }).className.split(" "),
  ).toContain("sticky");
});

// Assigning from the schedule of all points (#562).

test("assigning from all points chooses the point first; the role and the time follow it", async () => {
  stubAll({ rights: edit, offers: true });
  const post = stubSend("POST", { status: 201 });
  renderAt("/orgs/o1/schedule");

  await screen.findByRole("table");
  // Only where a point is left to offer.
  expect(
    screen.queryAllByRole("button", { name: "Assign Boris on Thu 17 Dec" }),
  ).toHaveLength(0);
  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Assign Anna on Thu 17 Dec",
      })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Assign a shift" });
  const point = within(dialog).getByLabelText("Point") as HTMLSelectElement;
  expect(point.value).toBe("p2");
  expect([...point.options].map((o) => o.textContent)).toEqual([
    "Choose a point",
    "Station",
    "Centre",
  ]);
  const role = within(dialog).getByLabelText("Role") as HTMLSelectElement;
  expect(role.value).toBe("");
  // No pay at Station: the roles read plain and nothing is previewed.
  expect([...role.options].map((o) => o.textContent)).toContain("Baker");
  expect(within(dialog).queryByText(/ × /)).toBeNull();
  expect(
    (within(dialog).getByLabelText("From") as HTMLInputElement).value,
  ).toBe("10:00");

  // Centre: its hours, its only role with its pay, and the worth previewed.
  fireEvent.change(point, { target: { value: "p1" } });
  expect(
    (within(dialog).getByLabelText("From") as HTMLInputElement).value,
  ).toBe("08:00");
  expect(
    (within(dialog).getByLabelText("Role") as HTMLInputElement).value,
  ).toBe("Barista · 8.00 / h");
  within(dialog).getByText("12 h × 8.00 = 96.00");
  fireEvent.click(within(dialog).getByRole("button", { name: "Assign" }));

  await waitFor(() => expect(post).toHaveBeenCalled());
  const [path, options] = post.mock.calls[0] as unknown as [
    string,
    {
      params: { path: { point_id: string; date: string } };
      body: { employee_id: string; role_id?: string; from: string };
    },
  ];
  expect(path).toBe(
    "/v1/orgs/{org_id}/points/{point_id}/shifts/{date}/assignments",
  );
  expect(options.params.path).toMatchObject({
    point_id: "p1",
    date: "2026-12-17",
  });
  expect(options.body).toMatchObject({
    employee_id: "e2",
    role_id: "r1",
    from: "08:00",
  });
});

test("a refusal from all points names what is in the way, a point the reader does not see included", async () => {
  stubAll({ rights: edit, offers: true });
  stubSend("POST", {
    status: 409,
    error: {
      code: "shift_overlap",
      params: {
        shift: {
          from: "09:00",
          to: "12:00",
          point: "Airport",
          date: "2026-12-17",
        },
      },
    },
  });
  renderAt("/orgs/o1/schedule");

  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Assign Anna on Thu 17 Dec",
      })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Assign a shift" });
  fireEvent.change(within(dialog).getByLabelText("Point"), {
    target: { value: "p1" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Assign" }));
  expect(await within(dialog).findByText(/Airport/)).toBeTruthy();
  expect(
    (
      within(dialog).getByRole("button", {
        name: "Assign",
      }) as HTMLButtonElement
    ).disabled,
  ).toBe(true);
});

test("a week of all points with no shifts assigns from its empty state, among those with a point to offer", async () => {
  stubAll({ rights: edit, offers: true, empty: true });
  renderAt("/orgs/o1/schedule");

  await screen.findByRole("table");
  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Assign" })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Assign a shift" });
  const employee = within(dialog).getByLabelText(
    "Employee",
  ) as HTMLSelectElement;
  expect([...employee.options].map((o) => o.textContent)).toEqual([
    "Choose an employee",
    "Anna",
    "Boris",
  ]);
  fireEvent.change(employee, { target: { value: "e2" } });
  expect(
    (within(dialog).getByLabelText("Day") as HTMLSelectElement).value,
  ).toBe("2026-12-17");
  expect(
    (within(dialog).getByLabelText("Point") as HTMLSelectElement).value,
  ).toBe("p2");
});

test("assigning from all points fills in the only point offered", async () => {
  stubAll({ rights: edit, offers: true });
  renderAt("/orgs/o1/schedule");

  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Assign Boris on Fri 18 Dec",
      })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Assign a shift" });
  const point = within(dialog).getByLabelText("Point") as HTMLSelectElement;
  expect(point.value).toBe("p1");
  expect([...point.options].map((o) => o.textContent)).toEqual(["Centre"]);
  expect(
    (within(dialog).getByLabelText("Role") as HTMLInputElement).value,
  ).toBe("Baker");
});

// The schedule filtered by one role (schedule_one_role). See docs/web/schedule.md#one-role.

test("with one role chosen only those holding it stay, a shift under another role paler", async () => {
  stub({ rights: edit });
  const router = renderAt("/orgs/o1/points/p1/schedule", {
    scheduleOneRole: true,
  });

  const table = await screen.findByRole("table");
  const choice = screen.getByRole("combobox", {
    name: "Role",
  }) as HTMLSelectElement;
  expect([...choice.options].map((o) => o.textContent)).toEqual([
    "All roles",
    "Baker",
    "Barista",
  ]);
  expect(within(table).getAllByRole("rowheader")).toHaveLength(2);

  fireEvent.change(choice, { target: { value: "r2" } });
  await waitFor(() => expect(router.state.location.search).toBe("?role=r2"));
  // Only Boris holds Baker; his Barista shift stays, paler.
  const rows = within(table).getAllByRole("rowheader");
  expect(rows).toHaveLength(1);
  within(rows[0] as HTMLElement).getByText("Boris");
  const missed = within(table).getAllByText("Did not come")[0] as HTMLElement;
  expect(
    missed.closest("button,div[class*='rounded-control']")?.className,
  ).toContain("opacity-50");
  screen.getByText(
    "Only employees with this role. Their shifts under another role are paler",
  );

  // The choice stays when the week changes.
  fireEvent.click(screen.getByRole("button", { name: "Next week" }));
  await waitFor(() =>
    expect(router.state.location.search).toBe("?week=2026-12-21&role=r2"),
  );
});

test("a role nobody holds this week says so and offers all roles", async () => {
  stub({ rights: edit });
  const router = renderAt("/orgs/o1/points/p1/schedule?role=r9", {
    scheduleOneRole: true,
  });

  expect(
    await screen.findByText("Nobody holds this role here this week"),
  ).toBeTruthy();
  fireEvent.click(
    screen.getAllByRole("button", { name: "All roles" })[0] as HTMLElement,
  );
  await waitFor(() => expect(router.state.location.search).toBe(""));
  await screen.findByRole("table");
});

test("assigning with one role chosen fills it in where the employee holds it that day", async () => {
  const w = week({ details: true });
  w.employees[1] = {
    id: "e3",
    name: "Boris",
    roles: [
      { id: "r1", name: "Barista", dates: days.map((d) => d.date) },
      { id: "r2", name: "Baker", dates: ["2026-12-18"] },
    ],
  } as never;
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: edit.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/schedule/points": [centre, station],
    "/v1/orgs/{org_id}/points/{point_id}/schedule": w,
  });
  renderAt("/orgs/o1/points/p1/schedule?role=r2", { scheduleOneRole: true });

  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Assign Boris on Fri 18 Dec",
      })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Assign a shift" });
  expect(
    (within(dialog).getByLabelText("Role") as HTMLSelectElement).value,
  ).toBe("r2");
  fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
  // On a day Boris does not hold Baker, the role is filled in as usual: none of two.
  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Assign Boris on Sat 19 Dec",
      })
    )[0] as HTMLElement,
  );
  const other = screen.getByRole("dialog", { name: "Assign a shift" });
  expect(
    (within(other).getByLabelText("Role") as HTMLSelectElement).value,
  ).toBe("");
});

test("without schedule_one_role there is no choice of role", async () => {
  stub({ rights: edit });
  renderAt("/orgs/o1/points/p1/schedule?role=r2");

  const table = await screen.findByRole("table");
  expect(screen.queryByRole("combobox", { name: "Role" })).toBeNull();
  expect(within(table).getAllByRole("rowheader")).toHaveLength(2);
});

test("in the schedule of all points one role keeps only those holding it at some point", async () => {
  stubAll({ rights: edit });
  const router = renderAt("/orgs/o1/schedule?role=r1", {
    scheduleOneRole: true,
  });

  const table = await screen.findByRole("table");
  const rows = within(table).getAllByRole("rowheader");
  expect(rows).toHaveLength(1);
  within(rows[0] as HTMLElement).getByText("Anna");
  // The choice stays when a point is chosen.
  fireEvent.change(screen.getByRole("combobox", { name: "Point" }), {
    target: { value: "p2" },
  });
  await waitFor(() =>
    expect(
      `${router.state.location.pathname}${router.state.location.search}`,
    ).toBe("/orgs/o1/points/p2/schedule?role=r1"),
  );
});

test("assigning from all points with one role chosen fills it in where the employee holds it", async () => {
  stubAll({ rights: edit, offers: true });
  renderAt("/orgs/o1/schedule?role=r2", { scheduleOneRole: true });

  fireEvent.click(
    (
      await screen.findAllByRole("button", {
        name: "Assign Anna on Thu 17 Dec",
      })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Assign a shift" });
  expect(
    (within(dialog).getByLabelText("Point") as HTMLSelectElement).value,
  ).toBe("p2");
  expect(
    (within(dialog).getByLabelText("Role") as HTMLSelectElement).value,
  ).toBe("r2");
});

// Choosing a week from a calendar (#1088). See docs/web/design.md#choosing-a-period.

test("the week between the arrows opens a calendar: a day opens its week, the role stays, Today comes back", async () => {
  stub({ rights: edit });
  const router = renderAt("/orgs/o1/points/p1/schedule?role=r2", {
    scheduleOneRole: true,
  });
  await screen.findByRole("table");
  const opener = () =>
    screen
      .getAllByRole("button")
      .find((b) => b.getAttribute("aria-haspopup") === "dialog");
  fireEvent.click(screen.getByRole("button", { name: "14 – 20 Dec 2026" }));
  const dialog = screen.getByRole("dialog", { name: "Choose a week" });
  // The week shown is filled; today is marked.
  expect(
    within(dialog)
      .getByRole("button", { name: "Monday, 14 December 2026" })
      .getAttribute("aria-pressed"),
  ).toBe("true");
  expect(
    within(dialog)
      .getByRole("button", { name: "Thursday, 17 December 2026" })
      .getAttribute("aria-current"),
  ).toBe("date");
  // The arrows turn the months and change nothing on the page.
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Previous month" }),
  );
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Previous month" }),
  );
  expect(router.state.location.search).toBe("?role=r2");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Wednesday, 14 October 2026" }),
  );
  await waitFor(() =>
    expect(router.state.location.search).toBe("?week=2026-10-12&role=r2"),
  );
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(document.activeElement).toBe(opener());

  // Today goes to the current week; the role stays.
  fireEvent.click(opener() as HTMLElement);
  fireEvent.click(screen.getByRole("button", { name: "Today" }));
  await waitFor(() => expect(router.state.location.search).toBe("?role=r2"));
});

test("a day chosen in the calendar is chosen in the phone's strip too", async () => {
  stub();
  renderAt("/orgs/o1/points/p1/schedule");
  const days = await screen.findByRole("tablist", { name: "Day" });
  fireEvent.click(screen.getByRole("button", { name: "14 – 20 Dec 2026" }));
  fireEvent.click(
    within(screen.getByRole("dialog")).getByRole("button", {
      name: "Tuesday, 15 December 2026",
    }),
  );
  expect(
    within(days)
      .getByRole("tab", { name: "Tue 15 Dec" })
      .getAttribute("aria-selected"),
  ).toBe("true");
  // Today chooses today again.
  fireEvent.click(screen.getByRole("button", { name: "14 – 20 Dec 2026" }));
  fireEvent.click(screen.getByRole("button", { name: "Today" }));
  expect(
    within(days)
      .getByRole("tab", { name: "Thu 17 Dec" })
      .getAttribute("aria-selected"),
  ).toBe("true");
});

test("with all points the week opens the calendar too, and all points stay", async () => {
  stubAll();
  const router = renderAt("/orgs/o1/schedule");
  await screen.findByRole("table");
  fireEvent.click(screen.getByRole("button", { name: "14 – 20 Dec 2026" }));
  const dialog = screen.getByRole("dialog", { name: "Choose a week" });
  expect(
    within(dialog)
      .getByRole("button", { name: "Thursday, 17 December 2026" })
      .getAttribute("aria-current"),
  ).toBe("date");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Monday, 7 December 2026" }),
  );
  await waitFor(() =>
    expect(router.state.location.search).toBe("?week=2026-12-07"),
  );
  expect(router.state.location.pathname).toBe("/orgs/o1/schedule");
});
