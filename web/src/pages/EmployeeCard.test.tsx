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
  vi.restoreAllMocks();
});

const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Manager"],
};

function anna(withPay: boolean) {
  return {
    id: "e2",
    name: "Anna",
    account: "linked",
    user: { name: "Anna K.", email: "anna@example.com" },
    former: false,
    roles: [
      {
        id: "er1",
        role_id: "r1",
        name: "Barista",
        level: "point",
        starts_on: "2026-01-01",
        ends_on: "2026-03-31",
        points: ["p1"],
        salaried: false,
        schedule: [],
        ...(withPay && { pay: { hourly_rate: "8.00" } }),
      },
      {
        id: "er2",
        role_id: "r1",
        name: "Barista",
        level: "point",
        starts_on: "2026-04-01",
        points: ["p1", "p2"],
        salaried: false,
        schedule: [],
        ...(withPay && { pay: { hourly_rate: "9.00" } }),
      },
      {
        id: "er3",
        role_id: "r2",
        name: "Manager",
        level: "org",
        starts_on: "2999-01-01",
        points: [],
        salaried: true,
        schedule: [{ weekday: 1, starts_at: "09:00", ends_at: "17:00" }],
        ...(withPay && { pay: { salary: "1500.00" } }),
      },
    ],
    givable_roles: [
      {
        id: "r3",
        name: "Cook",
        level: "point",
        salaried: false,
        points: ["p1", "p2"],
        ...(withPay && { default_pay: { hourly_rate: "12.50" } }),
      },
    ],
  };
}

function stub(
  rights: string[],
  options: {
    pay?: boolean;
    employeeId?: string;
    account?: Record<string, unknown>;
  } = {},
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: options.employeeId ?? "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/staff/{employee_id}": {
      ...anna(options.pay ?? false),
      ...options.account,
    },
    "/v1/orgs/{org_id}/points": [
      { id: "p1", name: "Centre", hours: {} },
      { id: "p2", name: "Station", hours: {} },
    ],
  });
}

function stubPost() {
  return vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: {},
    error: undefined,
    response: new Response(null, { status: 201 }),
  })) as never);
}

test("the card shows past, current and future rows with the account", async () => {
  stub(["org.staff.view"]);

  renderAt("/orgs/o1/staff/e2");

  expect(await screen.findByRole("heading", { name: "Anna" })).toBeTruthy();
  expect(screen.getByText(/Anna K., anna@example.com/)).toBeTruthy();
  for (const group of ["Current", "To come", "Past"]) {
    expect(screen.getByRole("heading", { name: group })).toBeTruthy();
  }
  const past = screen.getByRole("listitem", {
    name: "Barista from 2026-01-01",
  });
  expect(past.textContent).toMatch(/2026-01-01 – 2026-03-31/);
  const manager = screen.getByRole("listitem", {
    name: "Manager from 2999-01-01",
  });
  expect(manager.textContent).toMatch(/Mon 09:00–17:00/);
  // Without payroll.view the server sends no amounts; without staff.edit nothing changes.
  expect(manager.textContent).not.toMatch(/1500/);
  expect(screen.queryByRole("button", { name: "Give a role" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Dismiss" })).toBeNull();
});

test("amounts show with payroll.view", async () => {
  stub(["org.staff.view", "org.payroll.view"], { pay: true });

  renderAt("/orgs/o1/staff/e2");

  const manager = await screen.findByRole("listitem", {
    name: "Manager from 2999-01-01",
  });
  expect(manager.textContent).toMatch(/salary 1500.00/);
  expect(
    screen.getByRole("listitem", { name: "Barista from 2026-04-01" })
      .textContent,
  ).toMatch(/9.00 an hour/);
});

test("giving a role without payroll.edit takes the role's default pay", async () => {
  stub(["org.staff.view", "org.staff.edit", "org.payroll.view"], {
    pay: true,
  });
  const post = stubPost();

  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: "Give a role" }));
  expect(screen.queryByRole("textbox", { name: "Hourly rate" })).toBeNull();
  expect(
    screen.getByText(/the role's defaults \(12.50 an hour\)/),
  ).toBeTruthy();
  fireEvent.click(screen.getByRole("checkbox", { name: "Station" }));
  fireEvent.change(screen.getByLabelText("Start"), {
    target: { value: "2026-02-01" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Give" }));

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/roles",
      {
        params: { path: { org_id: "o1", employee_id: "e2" } },
        body: { role_id: "r3", starts_on: "2026-02-01", points: ["p2"] },
      },
    ),
  );
});

test("with payroll.edit pay is filled from the defaults and may change", async () => {
  stub(
    [
      "org.staff.view",
      "org.staff.edit",
      "org.payroll.view",
      "org.payroll.edit",
    ],
    { pay: true },
  );
  const post = stubPost();

  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: "Give a role" }));
  fireEvent.click(screen.getByRole("checkbox", { name: "Centre" }));
  const hourly = screen.getByRole("textbox", { name: "Hourly rate" });
  expect((hourly as HTMLInputElement).value).toBe("12.50");
  fireEvent.change(hourly, { target: { value: "13.00" } });
  fireEvent.click(screen.getByRole("button", { name: "Give" }));

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/roles",
      expect.objectContaining({
        body: expect.objectContaining({
          role_id: "r3",
          points: ["p1"],
          pay: { hourly_rate: "13.00" },
        }),
      }),
    ),
  );
});

test("a salaried role asks for weekdays and hours", async () => {
  stub(
    [
      "org.staff.view",
      "org.staff.edit",
      "org.payroll.view",
      "org.payroll.edit",
    ],
    { pay: true },
  );

  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: "Give a role" }));
  expect(
    screen.queryByRole("group", { name: "Weekdays and hours" }),
  ).toBeNull();
  fireEvent.change(screen.getByRole("textbox", { name: "Salary" }), {
    target: { value: "1000" },
  });
  expect(
    screen.getByRole("group", { name: "Weekdays and hours" }),
  ).toBeTruthy();
});

test("changing from a date sends only what changed; ending sends the last day", async () => {
  stub(["org.staff.view", "org.staff.edit"]);
  const post = stubPost();

  renderAt("/orgs/o1/staff/e2");

  const current = await screen.findByRole("listitem", {
    name: "Barista from 2026-04-01",
  });
  fireEvent.click(
    within(current).getByRole("button", { name: "Change from a date" }),
  );
  fireEvent.change(screen.getByLabelText("From"), {
    target: { value: "2026-06-01" },
  });
  fireEvent.click(screen.getByRole("checkbox", { name: "Station" }));
  fireEvent.click(screen.getByRole("button", { name: "Change" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/roles/{employee_role_id}/changes",
      {
        params: {
          path: { org_id: "o1", employee_id: "e2", employee_role_id: "er2" },
        },
        body: { from: "2026-06-01", points: ["p1"] },
      },
    ),
  );

  fireEvent.click(
    within(
      await screen.findByRole("listitem", { name: "Barista from 2026-04-01" }),
    ).getByRole("button", { name: "End" }),
  );
  fireEvent.change(screen.getByLabelText("Last day"), {
    target: { value: "2026-07-31" },
  });
  fireEvent.click(screen.getByRole("button", { name: "End the role" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/roles/{employee_role_id}/end",
      {
        params: {
          path: { org_id: "o1", employee_id: "e2", employee_role_id: "er2" },
        },
        body: { ends_on: "2026-07-31" },
      },
    ),
  );
});

test("dismissing is confirmed", async () => {
  stub(["org.staff.view", "org.staff.edit"]);
  const post = stubPost();
  vi.spyOn(window, "confirm").mockReturnValue(true);

  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: "Dismiss" }));
  fireEvent.change(screen.getByLabelText("Last day"), {
    target: { value: "2026-12-31" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/dismiss",
      {
        params: { path: { org_id: "o1", employee_id: "e2" } },
        body: { ends_on: "2026-12-31" },
      },
    ),
  );
  expect(window.confirm).toHaveBeenCalled();
});

test("on one's own card only the name changes", async () => {
  stub(["org.staff.view", "org.staff.edit"], { employeeId: "e2" });

  renderAt("/orgs/o1/staff/e2");

  await screen.findByRole("heading", { name: "Anna" });
  expect(screen.queryByRole("button", { name: "Give a role" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Dismiss" })).toBeNull();
  expect(
    screen.queryByRole("button", { name: "Change from a date" }),
  ).toBeNull();
  expect(screen.getByRole("button", { name: "Rename" })).toBeTruthy();
});

test("the start is today by default; renaming sends the trimmed name", async () => {
  stub(["org.staff.view", "org.staff.edit"]);
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: {},
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);

  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: "Give a role" }));
  expect((screen.getByLabelText("Start") as HTMLInputElement).value).toBe(
    new Date().toISOString().slice(0, 10),
  );
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

  fireEvent.click(screen.getByRole("button", { name: "Rename" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Name" }), {
    target: { value: " Anna Karenina " },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith("/v1/orgs/{org_id}/staff/{employee_id}", {
      params: { path: { org_id: "o1", employee_id: "e2" } },
      body: { name: "Anna Karenina" },
    }),
  );
});

test("without payroll.view a role is given at its defaults, even with payroll.edit", async () => {
  stub(["org.staff.view", "org.staff.edit", "org.payroll.edit"]);

  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: "Give a role" }));
  expect(screen.queryByRole("textbox", { name: "Hourly rate" })).toBeNull();
  expect(screen.getByText(/Pay: the role's defaults\./)).toBeTruthy();
});

const noAccount = { account: "none", user: undefined, invitation: undefined };

test("with no account, Invite creates an invitation", async () => {
  stub(["org.staff.view", "org.staff.edit"], { account: noAccount });
  const post = stubPost();

  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: "Invite" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/invitations",
      { params: { path: { org_id: "o1", employee_id: "e2" } } },
    ),
  );
});

test("a sent invitation shows its link, code and expiry, and is revoked", async () => {
  stub(["org.staff.view", "org.staff.edit"], {
    account: {
      account: "invited",
      user: undefined,
      invitation: {
        id: "i1",
        code: "K7Q2M9XW4H",
        link: "https://crew.example/invite/K7Q2M9XW4H",
        expires_at: "2026-12-22T10:00:00Z",
      },
    },
  });
  const post = stubPost();

  renderAt("/orgs/o1/staff/e2");

  expect(
    await screen.findByText("https://crew.example/invite/K7Q2M9XW4H"),
  ).toBeTruthy();
  expect(screen.getByText("K7Q2M9XW4H")).toBeTruthy();
  expect(
    screen.getByText(
      `Invitation sent, valid until ${new Date("2026-12-22T10:00:00Z").toLocaleString()}.`,
    ),
  ).toBeTruthy();
  const writeText = vi.fn().mockResolvedValue(undefined);
  Object.defineProperty(navigator, "clipboard", {
    value: { writeText },
    configurable: true,
  });
  fireEvent.click(screen.getByRole("button", { name: "Copy the link" }));
  fireEvent.click(screen.getByRole("button", { name: "Copy the code" }));
  expect(writeText).toHaveBeenCalledWith(
    "https://crew.example/invite/K7Q2M9XW4H",
  );
  expect(writeText).toHaveBeenCalledWith("K7Q2M9XW4H");
  fireEvent.click(screen.getByRole("button", { name: "Revoke" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/invitations/{invitation_id}/revoke",
      {
        params: {
          path: { org_id: "o1", employee_id: "e2", invitation_id: "i1" },
        },
      },
    ),
  );
});

test("unlinking is confirmed", async () => {
  stub(["org.staff.view", "org.staff.edit"]);
  const del = vi.spyOn(client, "DELETE").mockImplementation((async () => ({
    data: undefined,
    error: undefined,
    response: new Response(null, { status: 204 }),
  })) as never);
  vi.spyOn(window, "confirm").mockReturnValue(true);

  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: "Unlink" }));
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/user",
      { params: { path: { org_id: "o1", employee_id: "e2" } } },
    ),
  );
  expect(window.confirm).toHaveBeenCalled();
});

test("no invitation on one's own card", async () => {
  stub(["org.staff.view", "org.staff.edit"], {
    employeeId: "e2",
    account: noAccount,
  });

  renderAt("/orgs/o1/staff/e2");

  expect(await screen.findByText("No account.")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Invite" })).toBeNull();
});

test("declining the confirmation unlinks nothing", async () => {
  stub(["org.staff.view", "org.staff.edit"]);
  const del = vi.spyOn(client, "DELETE");
  vi.spyOn(window, "confirm").mockReturnValue(false);

  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: "Unlink" }));
  expect(window.confirm).toHaveBeenCalled();
  expect(del).not.toHaveBeenCalled();
});

test("copying without a clipboard says so", async () => {
  stub(["org.staff.view", "org.staff.edit"], {
    account: {
      account: "invited",
      user: undefined,
      invitation: {
        id: "i1",
        code: "K7Q2M9XW4H",
        link: "https://crew.example/invite/K7Q2M9XW4H",
        expires_at: "2026-12-22T10:00:00Z",
      },
    },
  });
  Object.defineProperty(navigator, "clipboard", {
    value: undefined,
    configurable: true,
  });

  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: "Copy the code" }));
  expect(
    await screen.findByRole("button", {
      name: "Could not copy — select and copy it by hand",
    }),
  ).toBeTruthy();
});
