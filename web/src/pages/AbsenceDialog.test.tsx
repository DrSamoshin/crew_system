import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { leftAfter } from "./AbsenceDialog";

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

const vacation = {
  id: "a1",
  employee_id: "e2",
  kind: "paid_vacation",
  starts_on: "2026-12-28",
  ends_on: "2026-12-29",
  amount: "200.00",
  calculated_amount: "180.00",
};

function stub(rights: string[], more: Record<string, unknown> = {}) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/staff/{employee_id}/calendar": {
      employee_id: "e2",
      name: "Anna",
      month: "2026-12",
      salary_days: [],
      shifts: [],
      absences: [vacation],
      events: [],
    },
    "/v1/orgs/{org_id}/staff/{employee_id}/vacation-balance": {
      on: "2026-12-21",
      accrued: 16,
      used: 15,
      balance: 1,
      left_after: -2,
    },
    ...more,
  });
}

function answer(status: number, body: unknown) {
  return (async () => ({
    data: status < 400 ? body : undefined,
    error: status < 400 ? undefined : body,
    response: new Response(null, { status }),
  })) as never;
}

const edit = ["org.staff.view", "org.absences.view", "org.absences.edit"];

test("a vacation moved later is not counted twice", () => {
  const own = {
    kind: "paid_vacation",
    starts_on: "2026-12-28",
    ends_on: "2026-12-29",
  };
  // Moved to start on 4 January: the server counts its own two days as used before it.
  expect(leftAfter(-3, "2027-01-04", own)).toBe(-1);
  // Moved earlier, or a new one: the server's figure stands.
  expect(leftAfter(-3, "2026-12-21", own)).toBe(-3);
  expect(leftAfter(-3, "2027-01-04")).toBe(-3);
  expect(leftAfter(-3, "2027-01-04", { ...own, kind: "sick_leave" })).toBe(-3);
});

test("adding a paid vacation shows the balance on its first day, warns when negative, and saves", async () => {
  const get = stub(edit);
  const post = vi
    .spyOn(client, "POST")
    .mockImplementation(answer(201, { ...vacation, id: "a2" }));

  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  fireEvent.click(
    await screen.findByRole("button", { name: "Add an absence" }),
  );
  const form = screen.getByRole("form", { name: "Add an absence" });
  fireEvent.change(within(form).getByLabelText("First day"), {
    target: { value: "2026-12-21" },
  });
  fireEvent.change(within(form).getByLabelText("Last day"), {
    target: { value: "2026-12-23" },
  });
  expect(
    await within(form).findByText(
      "by 21 December 16 days accrued; -2 left after this vacation",
    ),
  ).toBeTruthy();
  expect(within(form).getByRole("status").textContent).toContain("negative");
  expect(get).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/staff/{employee_id}/vacation-balance",
    {
      params: {
        path: { org_id: "o1", employee_id: "e2" },
        query: { on: "2026-12-21", days: 3 },
      },
    },
  );
  fireEvent.click(within(form).getByRole("button", { name: "Save" }));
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

test("before saving, the suggested amount and the shifts in the way are shown, and saving waits", async () => {
  const get = stub([...edit, "org.payroll.view"], {
    "/v1/orgs/{org_id}/staff/{employee_id}/absences/preview": {
      calculated_amount: "300.00",
      assignments: [
        {
          id: "s1",
          date: "2026-12-22",
          point_id: "p1",
          point_name: "Centre",
          timezone: "Europe/Berlin",
          planned_from: "2026-12-22T07:00:00Z",
          planned_to: "2026-12-22T11:00:00Z",
        },
      ],
    },
  });
  const post = vi.spyOn(client, "POST");

  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  fireEvent.click(
    await screen.findByRole("button", { name: "Add an absence" }),
  );
  const form = screen.getByRole("form", { name: "Add an absence" });
  fireEvent.change(within(form).getByLabelText("First day"), {
    target: { value: "2026-12-21" },
  });
  fireEvent.change(within(form).getByLabelText("Last day"), {
    target: { value: "2026-12-23" },
  });
  expect(await within(form).findByText("Suggested amount 300.00")).toBeTruthy();
  const shifts = within(form).getByRole("group", { name: "Shifts in the way" });
  // In the point's time.
  expect(
    within(shifts).getByText("Centre on 2026-12-22, 08:00–12:00"),
  ).toBeTruthy();
  expect(get).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/staff/{employee_id}/absences/preview",
    {
      params: {
        path: { org_id: "o1", employee_id: "e2" },
        query: {
          kind: "paid_vacation",
          starts_on: "2026-12-21",
          ends_on: "2026-12-23",
        },
      },
    },
  );
  const save = within(form).getByRole("button", { name: "Save" });
  expect((save as HTMLButtonElement).disabled).toBe(true);
  fireEvent.click(save);
  expect(post).not.toHaveBeenCalled();
});

test("a refusal over shifts in the way is shown and nothing is saved", async () => {
  stub(edit);
  vi.spyOn(client, "POST").mockImplementation(
    answer(409, {
      error:
        "absences: scheduled assignments of the employee lie on these days; remove them, or mark them missed once their day has come: Centre on 2026-12-22, 08:00–12:00",
    }),
  );

  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  fireEvent.click(
    await screen.findByRole("button", { name: "Add an absence" }),
  );
  const form = screen.getByRole("form", { name: "Add an absence" });
  fireEvent.change(within(form).getByLabelText("Kind"), {
    target: { value: "sick_leave" },
  });
  fireEvent.change(within(form).getByLabelText("First day"), {
    target: { value: "2026-12-22" },
  });
  fireEvent.change(within(form).getByLabelText("Last day"), {
    target: { value: "2026-12-22" },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Save" }));

  expect((await screen.findByRole("alert")).textContent).toContain(
    "Centre on 2026-12-22, 08:00–12:00",
  );
  // The dialog stays open until the shifts are removed.
  expect(screen.getByRole("form", { name: "Add an absence" })).toBeTruthy();
});

test("an absence is changed and deleted from the calendar; its amount only with payroll.edit", async () => {
  stub(edit);
  const put = vi.spyOn(client, "PUT").mockImplementation(answer(200, vacation));
  const del = vi
    .spyOn(client, "DELETE")
    .mockImplementation(answer(204, undefined));
  vi.spyOn(window, "confirm").mockReturnValue(true);

  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  const monday = await screen.findByRole("listitem", { name: "Mon 28" });
  fireEvent.click(
    within(monday).getByRole("button", { name: /^Paid vacation/ }),
  );
  const form = screen.getByRole("form", { name: "Change the absence" });
  expect(
    (within(form).getByLabelText("First day") as HTMLInputElement).value,
  ).toBe("2026-12-28");
  expect(screen.queryByRole("form", { name: "The amount" })).toBeNull();
  fireEvent.change(within(form).getByLabelText("Last day"), {
    target: { value: "2026-12-30" },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/absences/{absence_id}",
      {
        params: { path: { org_id: "o1", employee_id: "e2", absence_id: "a1" } },
        body: {
          kind: "paid_vacation",
          starts_on: "2026-12-28",
          ends_on: "2026-12-30",
        },
      },
    ),
  );

  fireEvent.click(
    within(await screen.findByRole("listitem", { name: "Mon 28" })).getByRole(
      "button",
      { name: /^Paid vacation/ },
    ),
  );
  fireEvent.click(
    within(screen.getByRole("form", { name: "Change the absence" })).getByRole(
      "button",
      { name: "Delete" },
    ),
  );
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/absences/{absence_id}",
      {
        params: { path: { org_id: "o1", employee_id: "e2", absence_id: "a1" } },
      },
    ),
  );
});

test("payroll.edit sets the amount beside the suggestion", async () => {
  stub([...edit, "org.payroll.view", "org.payroll.edit"]);
  const put = vi.spyOn(client, "PUT").mockImplementation(answer(200, vacation));

  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  const monday = await screen.findByRole("listitem", { name: "Mon 28" });
  fireEvent.click(
    within(monday).getByRole("button", { name: /^Paid vacation/ }),
  );
  expect(screen.getByText("Suggested 180.00, paid 200.00")).toBeTruthy();
  const form = screen.getByRole("form", { name: "The amount" });
  fireEvent.change(within(form).getByLabelText("Amount"), {
    target: { value: "210" },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Set the amount" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/absences/{absence_id}/amount",
      {
        params: { path: { org_id: "o1", employee_id: "e2", absence_id: "a1" } },
        body: { amount: "210" },
      },
    ),
  );
});

test("payroll.view alone sees the suggestion beside the amount but cannot change it", async () => {
  stub([...edit, "org.payroll.view"]);

  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  const monday = await screen.findByRole("listitem", { name: "Mon 28" });
  fireEvent.click(
    within(monday).getByRole("button", { name: /^Paid vacation/ }),
  );
  expect(screen.getByText("Suggested 180.00, paid 200.00")).toBeTruthy();
  expect(screen.queryByRole("form", { name: "The amount" })).toBeNull();
});

test("without absences.edit nothing is added or opened", async () => {
  stub(["org.staff.view"]);

  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  const monday = await screen.findByRole("listitem", { name: "Mon 28" });
  expect(within(monday).getByText(/^Paid vacation/)).toBeTruthy();
  expect(within(monday).queryByRole("button")).toBeNull();
  expect(screen.queryByRole("button", { name: "Add an absence" })).toBeNull();
});
