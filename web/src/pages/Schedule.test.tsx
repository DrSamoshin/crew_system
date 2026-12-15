import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { addDays, clock, mondayOf } from "./Schedule";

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
    "/v1/orgs/{org_id}/points": [centre, station],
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
