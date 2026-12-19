import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import {
  addDays,
  assignmentText,
  clock,
  instant,
  mondayOf,
  shiftRecord,
} from "./Schedule";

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

const centre = {
  id: "p1",
  name: "Centre",
  timezone: "UTC",
  hours: {},
};
const station = {
  id: "p2",
  name: "Station",
  timezone: "UTC",
  hours: {},
};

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
  ...(i < 6 && { hours: { open: "08:00", close: "20:00" } }),
}));

function week(pay: boolean) {
  return {
    name: "Centre",
    timezone: "UTC",
    days: days.map((d) =>
      d.date === "2026-12-14"
        ? {
            ...d,
            shift: {
              id: "s1",
              starts_at: "2026-12-14T07:30:00Z",
              ends_at: "2026-12-14T15:00:00Z",
            },
            ...(pay && { total: "60.00" }),
          }
        : d,
    ),
    employees: [
      { id: "e2", name: "Anna", roles: [{ id: "r1", name: "Barista" }] },
      {
        id: "e3",
        name: "Boris",
        roles: [
          { id: "r1", name: "Barista" },
          { id: "r2", name: "Baker" },
        ],
      },
    ],
    assignments: [
      {
        id: "a1",
        date: "2026-12-14",
        employee_id: "e2",
        role_id: "r1",
        role_name: "Barista",
        planned_from: "2026-12-14T07:30:00Z",
        planned_to: "2026-12-14T15:00:00Z",
        status: "scheduled",
        late: false,
        left_early: false,
        minutes: 450,
        ...(pay && { cost: "60.00" }),
      },
    ],
    absences: [] as {
      employee_id: string;
      starts_on: string;
      ends_on: string;
    }[],
  };
}

function stub(
  options: {
    orgRights?: string[];
    pointRights?: { point_id: string; rights: string[] }[];
    pay?: boolean;
  } = {},
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: (options.orgRights ?? []).map((right) => ({
        right,
        via_platform_role: false,
      })),
      points: options.pointRights ?? [],
    },
    // The server lists the points where the user holds shifts.
    "/v1/orgs/{org_id}/schedule/points": [centre, station].filter(
      (p) =>
        (options.orgRights ?? []).some((r) => r.split(".")[1] === "shifts") ||
        (options.pointRights ?? []).some(
          (x) =>
            x.point_id === p.id &&
            x.rights.some((r) => r.split(".")[1] === "shifts"),
        ),
    ),
    "/v1/orgs/{org_id}/points/{point_id}/schedule": week(options.pay ?? false),
  });
}

function stubPost(answer: { status: number; body: unknown }) {
  return vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: answer.status < 400 ? answer.body : undefined,
    error: answer.status < 400 ? undefined : answer.body,
    response: new Response(null, { status: answer.status }),
  })) as never);
}

const edit = ["org.shifts.view", "org.shifts.edit"];

test("the week's dates: Mondays and days", () => {
  expect(mondayOf("2026-12-20")).toBe("2026-12-14");
  expect(mondayOf("2026-12-14")).toBe("2026-12-14");
  expect(addDays("2026-12-28", 7)).toBe("2027-01-04");
  expect(clock("2026-12-14T07:30:00Z", "Europe/Berlin")).toBe("08:30");
});

test("with one point holding shifts the schedule goes straight to it", async () => {
  stub({ pointRights: [{ point_id: "p2", rights: ["point.shifts.view"] }] });

  const router = renderAt("/orgs/o1/schedule");

  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/p2/schedule"),
  );
});

test("with several points the schedule asks for one", async () => {
  stub({ orgRights: ["org.shifts.view"] });

  renderAt("/orgs/o1/schedule");

  expect(await screen.findByRole("link", { name: "Centre" })).toBeTruthy();
  expect(screen.getByRole("link", { name: "Station" })).toBeTruthy();
});

test("the grid shows the days with their hours and the shift's span; a closed day is shaded", async () => {
  const get = stub({ orgRights: ["org.shifts.view"] });

  renderAt("/orgs/o1/points/p1/schedule?week=2026-12-14");

  const monday = await screen.findByRole("columnheader", {
    name: /Mon 14 Dec/,
  });
  expect(within(monday).getByText("08:00–20:00")).toBeTruthy();
  expect(within(monday).getByText(/Shift 07:30–\s*15:00/)).toBeTruthy();
  const sunday = screen.getByRole("columnheader", { name: /Sun 20 Dec/ });
  expect(within(sunday).getByText("closed")).toBeTruthy();
  expect(sunday.className).toContain("bg-gray-100");
  expect(screen.getByText("07:30–15:00 Barista")).toBeTruthy();
  expect(get).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/points/{point_id}/schedule",
    {
      params: {
        path: { org_id: "o1", point_id: "p1" },
        query: { week: "2026-12-14" },
      },
    },
  );
  // Without shifts.edit nothing is assigned; without payroll.view no amounts come.
  expect(screen.queryByRole("button", { name: /^Assign/ })).toBeNull();
  expect(screen.queryByText("Total")).toBeNull();
});

test("amounts and the day's total show when the server sends them", async () => {
  stub({ orgRights: ["org.shifts.view", "org.payroll.view"], pay: true });

  renderAt("/orgs/o1/points/p1/schedule?week=2026-12-14");

  expect(await screen.findByText("07:30–15:00 Barista · 60.00")).toBeTruthy();
  const total = screen.getByRole("rowheader", { name: "Total" });
  expect(
    within(total.closest("tr") as HTMLElement).getByText("60.00"),
  ).toBeTruthy();
});

test("tapping a cell fills in the only role and the day's hours, and assigns", async () => {
  stub({ orgRights: edit });
  const post = stubPost({ status: 201, body: { id: "a2" } });

  renderAt("/orgs/o1/points/p1/schedule?week=2026-12-14");

  fireEvent.click(
    await screen.findByRole("button", { name: "Assign Anna on Tue 15 Dec" }),
  );
  const form = screen.getByRole("form", { name: "Assign" });
  expect(within(form).getByText("Role: Barista")).toBeTruthy();
  expect((within(form).getByLabelText("From") as HTMLInputElement).value).toBe(
    "08:00",
  );
  fireEvent.change(within(form).getByLabelText("To"), {
    target: { value: "14:00" },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Assign" }));

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/points/{point_id}/shifts/{date}/assignments",
      {
        params: { path: { org_id: "o1", point_id: "p1", date: "2026-12-15" } },
        body: { employee_id: "e2", role_id: "r1", from: "08:00", to: "14:00" },
      },
    ),
  );
});

test("several roles are chosen; a closed day can be assigned with a typed time", async () => {
  stub({ orgRights: edit });
  const post = stubPost({ status: 201, body: { id: "a2" } });

  renderAt("/orgs/o1/points/p1/schedule?week=2026-12-14");

  fireEvent.click(
    await screen.findByRole("button", { name: "Assign Boris on Sun 20 Dec" }),
  );
  const form = screen.getByRole("form", { name: "Assign" });
  expect((within(form).getByLabelText("From") as HTMLInputElement).value).toBe(
    "",
  );
  fireEvent.change(within(form).getByLabelText("Role"), {
    target: { value: "r2" },
  });
  fireEvent.change(within(form).getByLabelText("From"), {
    target: { value: "22:00" },
  });
  fireEvent.change(within(form).getByLabelText("To"), {
    target: { value: "06:00" },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Assign" }));

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/points/{point_id}/shifts/{date}/assignments",
      {
        params: { path: { org_id: "o1", point_id: "p1", date: "2026-12-20" } },
        body: { employee_id: "e3", role_id: "r2", from: "22:00", to: "06:00" },
      },
    ),
  );
});

test("a refusal shows its reason", async () => {
  stub({
    pointRights: [
      { point_id: "p1", rights: ["point.shifts.view", "point.shifts.edit"] },
    ],
  });
  stubPost({
    status: 409,
    body: { error: "Anna is on vacation that day." },
  });

  renderAt("/orgs/o1/points/p1/schedule?week=2026-12-14");

  fireEvent.click(
    await screen.findByRole("button", { name: "Assign Anna on Wed 16 Dec" }),
  );
  fireEvent.click(
    within(screen.getByRole("form", { name: "Assign" })).getByRole("button", {
      name: "Assign",
    }),
  );
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Anna is on vacation that day.",
  );
});

test("past weeks are shown and editable", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-23T12:00:00Z"));
  const get = stub({ orgRights: edit });
  const post = stubPost({ status: 201, body: { id: "a2" } });

  try {
    renderAt("/orgs/o1/points/p1/schedule");

    // This week is the one of 21 Dec; the previous one is the past week of 14 Dec.
    await waitFor(() =>
      expect(get).toHaveBeenCalledWith(
        "/v1/orgs/{org_id}/points/{point_id}/schedule",
        {
          params: {
            path: { org_id: "o1", point_id: "p1" },
            query: { week: "2026-12-21" },
          },
        },
      ),
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Previous week" }),
    );
    await waitFor(() =>
      expect(get).toHaveBeenCalledWith(
        "/v1/orgs/{org_id}/points/{point_id}/schedule",
        {
          params: {
            path: { org_id: "o1", point_id: "p1" },
            query: { week: "2026-12-14" },
          },
        },
      ),
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Assign Anna on Mon 14 Dec" }),
    );
    fireEvent.click(
      within(screen.getByRole("form", { name: "Assign" })).getByRole("button", {
        name: "Assign",
      }),
    );
    await waitFor(() =>
      expect(post).toHaveBeenCalledWith(
        "/v1/orgs/{org_id}/points/{point_id}/shifts/{date}/assignments",
        {
          params: {
            path: { org_id: "o1", point_id: "p1", date: "2026-12-14" },
          },
          body: {
            employee_id: "e2",
            role_id: "r1",
            from: "08:00",
            to: "20:00",
          },
        },
      ),
    );
  } finally {
    vi.useRealTimers();
  }
});

function stubPut(answer: { status: number; body: unknown }) {
  return vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: answer.status < 400 ? answer.body : undefined,
    error: answer.status < 400 ? undefined : answer.body,
    response: new Response(null, { status: answer.status }),
  })) as never);
}

const planned = week(false).assignments[0] as Parameters<typeof shiftRecord>[0];

test("a time on the point's clock is a moment of that day", () => {
  expect(instant("2026-12-14", "08:30", "Europe/Berlin")).toBe(
    "2026-12-14T07:30:00.000Z",
  );
  expect(instant("2026-07-14", "08:30", "Europe/Berlin")).toBe(
    "2026-07-14T06:30:00.000Z",
  );
  expect(instant("2026-12-14", "08:30", "UTC")).toBe(
    "2026-12-14T08:30:00.000Z",
  );
});

test("the record leaves out times as planned and takes nothing else when missed", () => {
  const form = {
    missed: false,
    from: "07:30",
    to: "15:00",
    late: false,
    leftEarly: false,
  };
  expect(shiftRecord(planned, "UTC", form)).toEqual({});
  expect(
    shiftRecord(planned, "UTC", {
      ...form,
      from: "08:00",
      to: "14:00",
      late: true,
      leftEarly: true,
    }),
  ).toEqual({
    actual_from: "2026-12-14T08:00:00.000Z",
    actual_to: "2026-12-14T14:00:00.000Z",
    late: true,
    left_early: true,
  });
  expect(
    shiftRecord(planned, "UTC", { ...form, missed: true, late: true }),
  ).toEqual({ missed: true });
  // An end at or before the start runs past midnight.
  expect(shiftRecord(planned, "UTC", { ...form, to: "01:00" })).toEqual({
    actual_to: "2026-12-15T01:00:00.000Z",
  });
});

test("on a shift past midnight a late start after midnight lands on the next day", () => {
  const night = {
    ...planned,
    planned_from: "2026-12-14T22:00:00Z",
    planned_to: "2026-12-15T06:00:00Z",
  };
  expect(
    shiftRecord(night, "UTC", {
      missed: false,
      from: "00:30",
      to: "06:00",
      late: true,
      leftEarly: false,
    }),
  ).toEqual({ actual_from: "2026-12-15T00:30:00.000Z", late: true });
  expect(
    shiftRecord(night, "UTC", {
      missed: false,
      from: "22:00",
      to: "23:00",
      late: false,
      leftEarly: true,
    }),
  ).toEqual({ actual_to: "2026-12-14T23:00:00.000Z", left_early: true });
});

test("what happened is shown in the grid", () => {
  expect(
    assignmentText(
      {
        ...planned,
        actual_from: "2026-12-14T08:00:00Z",
        late: true,
        left_early: false,
      },
      "UTC",
    ),
  ).toBe("07:30–15:00 Barista · actual 08:00–15:00 · late");
  expect(
    assignmentText(
      { ...planned, actual_to: "2026-12-14T14:00:00Z", left_early: true },
      "UTC",
    ),
  ).toBe("07:30–15:00 Barista · actual 07:30–14:00 · left early");
  expect(
    assignmentText({ ...planned, status: "missed", minutes: 0 }, "UTC"),
  ).toBe("07:30–15:00 Barista · did not come");
});

test("recording is offered on the day of the shift or later, and marks late and left early", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-14T16:00:00Z"));
  stub({ orgRights: edit });
  const put = stubPut({ status: 200, body: { id: "a1" } });

  try {
    renderAt("/orgs/o1/points/p1/schedule?week=2026-12-14");

    fireEvent.click(
      await screen.findByRole("button", {
        name: "Record Anna on Mon 14 Dec, Barista 07:30",
      }),
    );
    const form = screen.getByRole("form", { name: "Record what happened" });
    expect(
      (within(form).getByLabelText("Actual start") as HTMLInputElement).value,
    ).toBe("07:30");
    fireEvent.change(within(form).getByLabelText("Actual start"), {
      target: { value: "08:00" },
    });
    fireEvent.change(within(form).getByLabelText("Actual end"), {
      target: { value: "14:00" },
    });
    fireEvent.click(within(form).getByLabelText(/^Late/));
    fireEvent.click(within(form).getByLabelText(/^Left early/));
    fireEvent.click(within(form).getByRole("button", { name: "Record" }));

    await waitFor(() =>
      expect(put).toHaveBeenCalledWith(
        "/v1/orgs/{org_id}/points/{point_id}/assignments/{assignment_id}/record",
        {
          params: {
            path: { org_id: "o1", point_id: "p1", assignment_id: "a1" },
          },
          body: {
            actual_from: "2026-12-14T08:00:00.000Z",
            actual_to: "2026-12-14T14:00:00.000Z",
            late: true,
            left_early: true,
          },
        },
      ),
    );
  } finally {
    vi.useRealTimers();
  }
});

test("did not come sends the assignment as missed; a refusal shows its reason", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-20T10:00:00Z"));
  stub({ orgRights: edit });
  const put = stubPut({
    status: 400,
    body: { error: "The shift's day has not come yet." },
  });

  try {
    renderAt("/orgs/o1/points/p1/schedule?week=2026-12-14");

    fireEvent.click(
      await screen.findByRole("button", {
        name: "Record Anna on Mon 14 Dec, Barista 07:30",
      }),
    );
    const form = screen.getByRole("form", { name: "Record what happened" });
    fireEvent.click(within(form).getByLabelText("Did not come"));
    expect(within(form).queryByLabelText("Actual start")).toBeNull();
    fireEvent.click(within(form).getByRole("button", { name: "Record" }));

    await waitFor(() =>
      expect(put).toHaveBeenCalledWith(
        "/v1/orgs/{org_id}/points/{point_id}/assignments/{assignment_id}/record",
        {
          params: {
            path: { org_id: "o1", point_id: "p1", assignment_id: "a1" },
          },
          body: { missed: true },
        },
      ),
    );
    expect((await screen.findByRole("alert")).textContent).toBe(
      "The shift's day has not come yet.",
    );
  } finally {
    vi.useRealTimers();
  }
});

test("recording is not offered before the shift's day", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-13T12:00:00Z"));
  stub({ orgRights: edit });

  try {
    renderAt("/orgs/o1/points/p1/schedule?week=2026-12-14");

    expect(await screen.findByText("07:30–15:00 Barista")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^Record/ })).toBeNull();
  } finally {
    vi.useRealTimers();
  }
});

test("changing the time with no mark sends only the time", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-15T09:00:00Z"));
  stub({ orgRights: edit });
  const put = stubPut({ status: 200, body: { id: "a1" } });

  try {
    renderAt("/orgs/o1/points/p1/schedule?week=2026-12-14");

    fireEvent.click(
      await screen.findByRole("button", {
        name: "Record Anna on Mon 14 Dec, Barista 07:30",
      }),
    );
    const form = screen.getByRole("form", { name: "Record what happened" });
    fireEvent.change(within(form).getByLabelText("Actual end"), {
      target: { value: "13:00" },
    });
    fireEvent.click(within(form).getByRole("button", { name: "Record" }));

    await waitFor(() =>
      expect(put).toHaveBeenCalledWith(
        "/v1/orgs/{org_id}/points/{point_id}/assignments/{assignment_id}/record",
        {
          params: {
            path: { org_id: "o1", point_id: "p1", assignment_id: "a1" },
          },
          body: { actual_to: "2026-12-14T13:00:00.000Z" },
        },
      ),
    );
  } finally {
    vi.useRealTimers();
  }
});

test("marked assignments are visible in the grid", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const marked = week(false);
  marked.assignments = [
    {
      ...marked.assignments[0],
      actual_from: "2026-12-14T08:00:00Z",
      late: true,
    } as (typeof marked.assignments)[number],
  ];
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [{ right: "org.shifts.view", via_platform_role: false }],
      points: [],
    },
    "/v1/orgs/{org_id}/schedule/points": [centre, station],
    "/v1/orgs/{org_id}/points/{point_id}/schedule": marked,
  });

  renderAt("/orgs/o1/points/p1/schedule?week=2026-12-14");

  const item = await screen.findByText(
    "07:30–15:00 Barista · actual 08:00–15:00 · late",
  );
  expect(item.className).toContain("text-red-700");
});

test("an absence fills the employee's cell and blocks assigning there", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const away = week(false);
  away.absences = [
    { employee_id: "e2", starts_on: "2026-12-10", ends_on: "2026-12-15" },
  ];
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: edit.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/schedule/points": [centre, station],
    "/v1/orgs/{org_id}/points/{point_id}/schedule": away,
  });

  renderAt("/orgs/o1/points/p1/schedule?week=2026-12-14");

  expect(
    await screen.findByRole("button", { name: "Assign Anna on Wed 16 Dec" }),
  ).toBeTruthy();
  expect(screen.getAllByText("Absent")).toHaveLength(2);
  expect(
    screen.queryByRole("button", { name: "Assign Anna on Mon 14 Dec" }),
  ).toBeNull();
  expect(
    screen.queryByRole("button", { name: "Assign Anna on Tue 15 Dec" }),
  ).toBeNull();
  // Somebody else is not absent.
  expect(
    screen.getByRole("button", { name: "Assign Boris on Tue 15 Dec" }),
  ).toBeTruthy();
});

test("an organisation's scheduler without points.view gets every point on its own clock", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  vi.useFakeTimers({ toFake: ["Date"] });
  // Sunday 20 December, 23:30 UTC: already Monday 21 December in Vilnius.
  vi.setSystemTime(new Date("2026-12-20T23:30:00Z"));
  const vilnius = { ...centre, timezone: "Europe/Vilnius" };
  const get = stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [{ right: "org.shifts.view", via_platform_role: false }],
      points: [],
    },
    "/v1/orgs/{org_id}/schedule/points": [vilnius, station],
    "/v1/orgs/{org_id}/points/{point_id}/schedule": {
      ...week(false),
      timezone: "Europe/Vilnius",
    },
  });

  try {
    renderAt("/orgs/o1/points/p1/schedule");

    // "This week" is the point's: the week of Monday 21 December, not the browser's.
    await waitFor(() =>
      expect(get).toHaveBeenCalledWith(
        "/v1/orgs/{org_id}/points/{point_id}/schedule",
        {
          params: {
            path: { org_id: "o1", point_id: "p1" },
            query: { week: "2026-12-21" },
          },
        },
      ),
    );
    expect(
      await screen.findByRole("heading", { name: "Schedule — Centre" }),
    ).toBeTruthy();
    // Times on the point's clock: 07:30 UTC is 09:30 in Vilnius.
    expect(await screen.findByText("09:30–17:00 Barista")).toBeTruthy();
    expect(screen.getByRole("option", { name: "Station" })).toBeTruthy();
  } finally {
    vi.useRealTimers();
  }
});

test("with the currency feature an assignment's cost is in the currency", () => {
  const euro = (v: string | undefined) => (v === undefined ? "" : `€${v}`);
  expect(assignmentText({ ...planned, cost: "60.00" }, "UTC", euro)).toBe(
    "07:30–15:00 Barista · €60.00",
  );
});
