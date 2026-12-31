import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import {
  keepsPlace,
  onPhone,
  pinnedOnPhone,
  pinnedToBottom,
  scrollsInBlock,
} from "../test/block";
import { renderAt, stubGet } from "../test/render";
import { choices, offers, shown } from "../test/select";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

afterEach(() => {
  vi.restoreAllMocks();
  window.localStorage.clear();
});

const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Manager"],
};
const points = [
  { id: "p1", name: "Centre", hours: {} },
  { id: "p2", name: "Station", hours: {} },
];

const list = [
  {
    id: "e2",
    name: "Anna",
    account: "linked",
    former: false,
    roles: [
      {
        id: "er2",
        role_id: "r1",
        name: "Barista",
        level: "point",
        starts_on: "2026-04-01",
        points: ["p1", "p2"],
      },
    ],
  },
  {
    id: "e3",
    name: "Boris",
    account: "invited",
    former: false,
    roles: [
      {
        id: "er4",
        role_id: "r2",
        name: "Manager",
        level: "org",
        starts_on: "2026-01-01",
        points: [],
      },
    ],
  },
  {
    id: "e4",
    name: "Clara",
    account: "none",
    former: false,
    roles: [
      {
        id: "er5",
        role_id: "r1",
        name: "Barista",
        level: "point",
        starts_on: "2999-01-05",
        points: ["p2"],
      },
    ],
  },
];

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
        ...(withPay && { pay: { hourly_rate: "9.00" } }),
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
    card?: Record<string, unknown>;
    staff?: unknown[];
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
    "/v1/orgs/{org_id}/staff": options.staff ?? list,
    "/v1/orgs/{org_id}/staff/{employee_id}": {
      ...anna(options.pay ?? false),
      ...options.card,
    },
    "/v1/orgs/{org_id}/points": points,
  });
}

function stubSend(
  method: "POST" | "PUT" | "DELETE",
  answer: { data?: unknown; error?: unknown; status?: number } = {},
) {
  return vi.spyOn(client, method).mockImplementation((async () => ({
    data: answer.data ?? (answer.status === undefined ? {} : undefined),
    error: answer.error,
    response: new Response(null, { status: answer.status ?? 200 }),
  })) as never);
}

test("the list is a table with roles, points and the account; former employees alone behind a toggle", async () => {
  const get = stub(["org.staff.view"]);
  renderAt("/orgs/o1/staff");

  const table = await screen.findByRole("table");
  await scrollsInBlock(table);
  // The filters and the toggle stay together at the top of a phone.
  const filters = pinnedOnPhone(screen.getByLabelText("Role"));
  within(filters).getByRole("switch", { name: "Show only former" });
  const rows = within(table).getAllByRole("row").slice(1);
  expect(rows).toHaveLength(3);
  within(rows[0] as HTMLElement).getByText("Anna");
  within(rows[0] as HTMLElement).getByText(/Centre, Station/);
  within(rows[0] as HTMLElement).getByText("Linked");
  within(rows[1] as HTMLElement).getByText(/organisation/);
  within(rows[1] as HTMLElement).getByText("Invitation sent");
  within(rows[2] as HTMLElement).getByText(/from 5 Jan 2999/);
  within(rows[2] as HTMLElement).getByText("No account");
  // Without staff.edit nobody is created.
  expect(screen.queryByRole("button", { name: /New employee/ })).toBeNull();

  fireEvent.click(screen.getByRole("switch", { name: "Show only former" }));
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/staff", {
      params: { path: { org_id: "o1" }, query: { former: true } },
    }),
  );
});

const dan = {
  id: "e8",
  name: "Dan",
  account: "none",
  former: true,
  roles: [
    {
      id: "er8",
      role_id: "r8",
      name: "Baker",
      level: "point",
      starts_on: "2026-01-01",
      ends_on: "2026-06-30",
      points: ["p1"],
    },
  ],
};

/** Answers the list as the server does: former employees alone or the others, by the filters. */
function stubPeople(former: (typeof dan)[]) {
  const get = stub(["org.staff.view"]);
  const others = get.getMockImplementation() as unknown as (
    path: string,
  ) => Promise<unknown>;
  get.mockImplementation((async (
    path: string,
    init?: {
      params?: {
        query?: { point_id?: string; role_id?: string; former?: boolean };
      };
    },
  ) => {
    if (path !== "/v1/orgs/{org_id}/staff") {
      return others(path);
    }
    const query = init?.params?.query;
    return {
      data: (query?.former === true ? former : list).filter(
        (e) =>
          query?.role_id === undefined ||
          e.roles.some((r) => r.role_id === query.role_id),
      ),
      error: undefined,
      response: new Response(),
    };
  }) as never);
}

const roleChoices = () => choices(screen.getByLabelText("Role"));

test("Show only former lists former employees alone, with the roles they held and the choices from those", async () => {
  stubPeople([dan]);
  renderAt("/orgs/o1/staff");
  await screen.findByRole("table");
  await offers(screen.getByLabelText("Role"), [
    "All roles",
    "Barista",
    "Manager",
  ]);

  fireEvent.click(screen.getByRole("switch", { name: "Show only former" }));
  // Nobody of the others is shown for a former employee while the list loads.
  expect(screen.queryByText("Anna")).toBeNull();
  const table = await screen.findByRole("table");
  const rows = within(table).getAllByRole("row").slice(1);
  expect(rows).toHaveLength(1);
  within(rows[0] as HTMLElement).getByText("Dan");
  within(rows[0] as HTMLElement).getByText("Baker");
  within(rows[0] as HTMLElement).getByText(/until 30 Jun 2026 · Centre/);
  // The second line of the card on a phone.
  screen.getByText("Baker · Centre");
  expect(roleChoices()).toEqual(["All roles", "Baker"]);
});

test("with no former employees the list says so, a title alone, whatever is filtered", async () => {
  stubPeople([]);
  renderAt("/orgs/o1/staff?former=true&role=r1");
  const title = await screen.findByText("No former employees");
  expect(title.parentElement?.textContent).toBe("No former employees");
});

test("a role no former employee held has the words for no match and stays chosen", async () => {
  stubPeople([dan]);
  renderAt("/orgs/o1/staff?former=true&role=r1");
  await screen.findByText("Nobody matches");
  await offers(screen.getByLabelText("Role"), [
    "All roles",
    "Baker",
    "Barista",
  ]);
  expect(shown(screen.getByLabelText("Role"))).toBe("Barista");
});

test("a row opens the employee's card", async () => {
  stub(["org.staff.view"]);
  const router = renderAt("/orgs/o1/staff");

  const table = await screen.findByRole("table");
  fireEvent.click(within(table).getByText("Boris"));
  expect(router.state.location.pathname).toBe("/orgs/o1/staff/e3");
});

test("creating an employee asks only for a name and opens the card", async () => {
  stub(["org.staff.view", "org.staff.edit"]);
  const post = stubSend("POST", { data: { id: "e9" } });
  const router = renderAt("/orgs/o1/staff");

  fireEvent.click(
    (await screen.findAllByRole("button", { name: /New/ }))[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "New employee" });
  expect(within(dialog).getAllByRole("textbox")).toHaveLength(1);
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: " Dina " },
  });
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Create and open" }),
  );

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/staff", {
      params: { path: { org_id: "o1" } },
      body: { name: "Dina" },
    }),
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/staff/e9"),
  );
});

test("an empty organisation says how to fill it", async () => {
  stub(["org.staff.view", "org.staff.edit"], { staff: [] });
  renderAt("/orgs/o1/staff");

  expect(await screen.findByText("No employees yet")).toBeTruthy();
});

test("the card shows current and past rows; amounts only with payroll.view", async () => {
  stub(["org.staff.view"]);
  renderAt("/orgs/o1/staff/e2");

  expect(await screen.findByRole("heading", { name: "Anna" })).toBeTruthy();
  const current = screen.getByRole("listitem", {
    name: "Barista from 2026-04-01",
  });
  within(current).getByText("Centre, Station");
  expect(current.textContent).toMatch(/Since 1 Apr 2026/);
  expect(current.textContent).not.toMatch(/9\.00/);
  const past = screen.getByRole("listitem", {
    name: "Barista from 2026-01-01",
  });
  expect(past.textContent).toMatch(/1 Jan 2026 – 31 Mar 2026/);
  // Without staff.edit nothing changes; without payroll.view there is no Payroll link.
  expect(screen.queryByRole("button", { name: /Give a role/ })).toBeNull();
  expect(screen.queryByRole("button", { name: /Dismiss/ })).toBeNull();
  expect(screen.queryByText("Change from a date")).toBeNull();
  expect(screen.getByRole("link", { name: "Calendar" })).toBeTruthy();
  expect(screen.queryByRole("link", { name: "Payroll" })).toBeNull();
});

test("with payroll.view the rows show their pay and the Payroll link", async () => {
  stub(["org.staff.view", "org.payroll.view"], { pay: true });
  renderAt("/orgs/o1/staff/e2");

  const current = await screen.findByRole("listitem", {
    name: "Barista from 2026-04-01",
  });
  expect(current.textContent).toMatch(/9\.00/);
  expect(screen.getByRole("link", { name: "Payroll" })).toBeTruthy();
});

test("giving a role shows pay as one choice and sends one way of pay with payroll.edit", async () => {
  stub(
    [
      "org.staff.view",
      "org.staff.edit",
      "org.payroll.view",
      "org.payroll.edit",
    ],
    { pay: true },
  );
  const post = stubSend("POST");
  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: /Give a role/ }));
  const dialog = screen.getByRole("dialog", { name: "Give a role" });
  const pay = within(dialog).getByRole("radiogroup", { name: "Pay" });
  expect(
    within(pay)
      .getByRole("radio", { name: "Hourly" })
      .getAttribute("aria-checked"),
  ).toBe("true");
  expect(
    (within(dialog).getByLabelText("Hourly rate") as HTMLInputElement).value,
  ).toBe("12.50");
  fireEvent.click(within(dialog).getByRole("button", { name: "Station" }));
  fireEvent.change(within(dialog).getByLabelText("Starts on"), {
    target: { value: "2026-02-01" },
  });
  fireEvent.click(within(pay).getByRole("radio", { name: "No pay" }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Give role" }));

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/roles",
      {
        params: { path: { org_id: "o1", employee_id: "e2" } },
        body: {
          role_id: "r3",
          starts_on: "2026-02-01",
          points: ["p2"],
          pay: {},
        },
      },
    ),
  );
});

test("without payroll.edit a role is given at its default pay", async () => {
  stub(["org.staff.view", "org.staff.edit", "org.payroll.view"], {
    pay: true,
  });
  const post = stubSend("POST");
  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: /Give a role/ }));
  const dialog = screen.getByRole("dialog", { name: "Give a role" });
  expect(within(dialog).queryByRole("radiogroup", { name: "Pay" })).toBeNull();
  within(dialog).getByText(/The role’s default: 12\.50\/h/);
  fireEvent.click(within(dialog).getByRole("button", { name: "Centre" }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Give role" }));

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/roles",
      expect.objectContaining({
        body: expect.not.objectContaining({ pay: expect.anything() }),
      }),
    ),
  );
});

test("changing from a date sends only what changed", async () => {
  stub(
    [
      "org.staff.view",
      "org.staff.edit",
      "org.payroll.view",
      "org.payroll.edit",
    ],
    { pay: true },
  );
  const post = stubSend("POST");
  renderAt("/orgs/o1/staff/e2");

  const current = await screen.findByRole("listitem", {
    name: "Barista from 2026-04-01",
  });
  fireEvent.click(within(current).getByText("Change from a date"));
  const dialog = screen.getByRole("dialog", { name: "Change from a date" });
  fireEvent.change(within(dialog).getByLabelText("From"), {
    target: { value: "2027-02-01" },
  });
  within(dialog).getByText(/Until 31 Jan 2027/);
  const pay = within(dialog).getByRole("radiogroup", { name: "Pay" });
  expect(
    within(pay)
      .getAllByRole("radio")
      .map((r) => r.textContent),
  ).toEqual(["Salary", "Hourly", "Per shift", "No pay"]);
  expect(
    within(pay)
      .getByRole("radio", { name: "Hourly" })
      .getAttribute("aria-checked"),
  ).toBe("true");
  fireEvent.change(within(dialog).getByLabelText("Hourly rate"), {
    target: { value: "10.00" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/roles/{employee_role_id}/changes",
      {
        params: {
          path: { org_id: "o1", employee_id: "e2", employee_role_id: "er2" },
        },
        body: { from: "2027-02-01", pay: { hourly_rate: "10.00" } },
      },
    ),
  );
});

test("a linked account shows the user with Unlink, confirmed", async () => {
  stub(["org.staff.view", "org.staff.edit"]);
  const del = stubSend("DELETE", { status: 204 });
  renderAt("/orgs/o1/staff/e2");

  expect(await screen.findByText("anna@example.com")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Unlink account" }));
  const dialog = screen.getByRole("dialog", {
    name: "Unlink Anna K.’s account?",
  });
  within(dialog).getByText(/no longer sign in to Coffee/);
  fireEvent.click(within(dialog).getByRole("button", { name: "Unlink" }));

  await waitFor(() =>
    expect(del).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/user",
      { params: { path: { org_id: "o1", employee_id: "e2" } } },
    ),
  );
});

test("an invitation shows its link and code to copy, its expiry and Revoke", async () => {
  stub(["org.staff.view", "org.staff.edit"], {
    card: {
      account: "invited",
      user: undefined,
      invitation: {
        id: "i1",
        code: "K7Q2M9XW4H",
        link: "https://crew.example/invite/K7Q2M9XW4H",
        expires_at: "2026-12-24T12:00:00Z",
      },
    },
  });
  const post = stubSend("POST", { status: 204 });
  renderAt("/orgs/o1/staff/e2");

  const link = await screen.findByLabelText("Link");
  expect((link as HTMLInputElement).value).toBe(
    "https://crew.example/invite/K7Q2M9XW4H",
  );
  expect((screen.getByLabelText("Code") as HTMLInputElement).value).toBe(
    "K7Q2M9XW4H",
  );
  expect(screen.getByText("Expires 24 Dec 2026")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Revoke invitation" }));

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

test("on one's own card no role is given and no invitation sent", async () => {
  stub(["org.staff.view", "org.staff.edit"], {
    employeeId: "e2",
    card: { account: "none", user: undefined },
  });
  renderAt("/orgs/o1/staff/e2");

  expect(await screen.findByRole("heading", { name: "Anna" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Give a role/ })).toBeNull();
  expect(screen.queryByRole("button", { name: "Invite" })).toBeNull();
  expect(screen.queryByText("Change from a date")).toBeNull();
  // The name still changes.
  expect(screen.getByRole("button", { name: "Save" })).toBeTruthy();
});

test("dismissing is confirmed; a refusal names the shifts in the way and keeps Dismiss disabled", async () => {
  stub(["org.staff.view", "org.staff.edit"]);
  const post = stubSend("POST", {
    status: 409,
    error: {
      code: "shifts_after_end",
      params: {
        shifts: [
          { point: "Centre", date: "2027-01-02", from: "07:30", to: "15:00" },
        ],
        more: 1,
      },
    },
  });
  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Dismiss…" })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Dismiss Anna?" });
  within(dialog).getByText(/history, shifts and pay stay/);
  fireEvent.change(within(dialog).getByLabelText("Last day"), {
    target: { value: "2026-12-31" },
  });
  const dismiss = within(dialog).getByRole("button", { name: "Dismiss" });
  fireEvent.click(dismiss);

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/dismiss",
      {
        params: { path: { org_id: "o1", employee_id: "e2" } },
        body: { ends_on: "2026-12-31" },
      },
    ),
  );
  expect(
    await within(dialog).findByText(
      "Not possible yet: they have shifts after 31 Dec 2026",
    ),
  ).toBeTruthy();
  within(dialog).getByText("2 Jan 2027 · Centre · 07:30–15:00");
  within(dialog).getByText("and 1 more");
  expect((dismiss as HTMLButtonElement).disabled).toBe(true);

  // A new day is asked again.
  fireEvent.change(within(dialog).getByLabelText("Last day"), {
    target: { value: "2027-01-31" },
  });
  expect((dismiss as HTMLButtonElement).disabled).toBe(false);
});

test("on a phone the list is cards with the same fields, each opening the card", async () => {
  stub(["org.staff.view"]);
  renderAt("/orgs/o1/staff");

  await screen.findByRole("table");
  const cards = screen.getAllByRole("link", { name: /Anna|Boris|Clara/ });
  expect(cards).toHaveLength(3);
  const anna = cards[0] as HTMLElement;
  expect(anna.getAttribute("href")).toBe("/orgs/o1/staff/e2");
  within(anna).getByText("Barista · Centre, Station");
  within(anna).getByText("Linked");
  within(cards[1] as HTMLElement).getByText("Invited");
  within(cards[2] as HTMLElement).getByText("Barista · from 5 Jan 2999");
});

test("another refusal shows its sentence and disables Dismiss until the day changes", async () => {
  stub(["org.staff.view", "org.staff.edit"]);
  stubSend("POST", {
    status: 409,
    error: { code: "end_date" },
  });
  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Dismiss…" })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Dismiss Anna?" });
  const dismiss = within(dialog).getByRole("button", { name: "Dismiss" });
  fireEvent.click(dismiss);

  expect(
    await within(dialog).findByText("A role ends on or after its first day."),
  ).toBeTruthy();
  expect((dismiss as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(within(dialog).getByLabelText("Last day"), {
    target: { value: "2027-01-31" },
  });
  expect((dismiss as HTMLButtonElement).disabled).toBe(false);
});

test("the last Owner is named as what is in the way", async () => {
  stub(["org.staff.view", "org.staff.edit"]);
  stubSend("POST", { status: 409, error: { code: "last_owner" } });
  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Dismiss…" })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Dismiss Anna?" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Dismiss" }));

  expect(await within(dialog).findByText(/nobody holding Owner/)).toBeTruthy();
});

test("ending a role is confirmed with its last day", async () => {
  stub(["org.staff.view", "org.staff.edit"]);
  const post = stubSend("POST", { status: 204 });
  renderAt("/orgs/o1/staff/e2");

  const current = await screen.findByRole("listitem", {
    name: "Barista from 2026-04-01",
  });
  fireEvent.click(within(current).getByText("End"));
  const dialog = screen.getByRole("dialog", { name: "End Barista?" });
  within(dialog).getByText(/history, shifts and pay stay/);
  fireEvent.change(within(dialog).getByLabelText("Last day"), {
    target: { value: "2027-03-31" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "End role" }));

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/roles/{employee_role_id}/end",
      {
        params: {
          path: { org_id: "o1", employee_id: "e2", employee_role_id: "er2" },
        },
        body: { ends_on: "2027-03-31" },
      },
    ),
  );
});

// An employee created by mistake: never held a role, an invitation sent.
const tomas = {
  id: "e5",
  name: "Tomas",
  account: "invited",
  former: false,
  roles: [],
  givable_roles: [],
};

test.each([
  { account: "invited" },
  { account: "none" },
  {
    account: "linked",
    user: { name: "Tomas J.", email: "tomas@example.com" },
  },
])(
  "with delete_employee an employee who has never held a role ($account) shows Delete… in place of Dismiss",
  async (account) => {
    stub(["org.staff.view", "org.staff.edit"], {
      card: { ...tomas, ...account },
    });
    renderAt("/orgs/o1/staff/e5", { deleteEmployee: true });

    expect(
      (await screen.findAllByRole("button", { name: "Delete…" })).length,
    ).toBeGreaterThan(0);
    expect(screen.queryByRole("button", { name: "Dismiss…" })).toBeNull();
    screen.getByText(
      "No role yet. Give the first role — or delete the employee if they were created by mistake.",
    );
  },
);

test("an employee who has ever held a role shows Dismiss as before with delete_employee", async () => {
  stub(["org.staff.view", "org.staff.edit"]);
  renderAt("/orgs/o1/staff/e2", { deleteEmployee: true });

  expect(
    (await screen.findAllByRole("button", { name: "Dismiss…" })).length,
  ).toBeGreaterThan(0);
  expect(screen.queryByRole("button", { name: "Delete…" })).toBeNull();
});

test("Delete… needs staff.edit", async () => {
  stub(["org.staff.view"], { card: tomas });
  renderAt("/orgs/o1/staff/e5", { deleteEmployee: true });

  await screen.findByRole("heading", { name: "Tomas" });
  expect(screen.queryByRole("button", { name: "Delete…" })).toBeNull();
});

test("without delete_employee the card is unchanged", async () => {
  stub(["org.staff.view", "org.staff.edit"], { card: tomas });
  renderAt("/orgs/o1/staff/e5", { deleteEmployee: false });

  await screen.findByRole("heading", { name: "Tomas" });
  expect(screen.queryByRole("button", { name: "Delete…" })).toBeNull();
  screen.getByText(
    "No roles yet. A role gives the employee their rights, points and pay.",
  );
});

test("Delete is confirmed; Cancel changes nothing", async () => {
  stub(["org.staff.view", "org.staff.edit"], { card: tomas });
  const remove = stubSend("DELETE", { status: 204 });
  renderAt("/orgs/o1/staff/e5", { deleteEmployee: true });

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Delete…" })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Delete Tomas?" });
  within(dialog).getByText(/invitation they were sent stops working/);
  fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));

  expect(screen.queryByRole("dialog")).toBeNull();
  expect(remove).not.toHaveBeenCalled();
});

test("confirming deletes the employee and goes back to the Employees list", async () => {
  const get = stub(["org.staff.view", "org.staff.edit"], { card: tomas });
  const remove = stubSend("DELETE", { status: 204 });
  const router = renderAt("/orgs/o1/staff/e5", { deleteEmployee: true });

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Delete…" })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Delete Tomas?" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));

  await waitFor(() =>
    expect(remove).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}",
      {
        params: { path: { org_id: "o1", employee_id: "e5" } },
      },
    ),
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/staff"),
  );
  // The list is read again; the server answers it without the deleted employee.
  const table = await screen.findByRole("table");
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff",
      expect.anything(),
    ),
  );
  expect(within(table).queryByText("Tomas")).toBeNull();
});

test("a refusal is shown in the dialog", async () => {
  stub(["org.staff.view", "org.staff.edit"], { card: tomas });
  stubSend("DELETE", { status: 409, error: { code: "employee_held_role" } });
  const router = renderAt("/orgs/o1/staff/e5", { deleteEmployee: true });

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Delete…" })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Delete Tomas?" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));

  expect(
    await within(dialog).findByText(
      "This employee has held a role, so they are dismissed, not deleted.",
    ),
  ).toBeTruthy();
  expect(router.state.location.pathname).toBe("/orgs/o1/staff/e5");
});

const payrollEditor = [
  "org.staff.view",
  "org.staff.edit",
  "org.payroll.view",
  "org.payroll.edit",
];

test("giving a role offers four forms of pay and no weekdays for a salary", async () => {
  stub(payrollEditor, { pay: true });
  const post = stubSend("POST");
  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: /Give a role/ }));
  const dialog = screen.getByRole("dialog", { name: "Give a role" });
  const pay = within(dialog).getByRole("radiogroup", { name: "Pay" });
  expect(
    within(pay)
      .getAllByRole("radio")
      .map((r) => r.textContent),
  ).toEqual(["Salary", "Hourly", "Per shift", "No pay"]);
  fireEvent.click(within(dialog).getByRole("button", { name: "Centre" }));
  fireEvent.click(within(pay).getByRole("radio", { name: "Salary" }));
  fireEvent.change(within(dialog).getByLabelText("Salary"), {
    target: { value: "1500" },
  });
  expect(within(dialog).queryByRole("switch", { name: "Mon" })).toBeNull();
  within(dialog).getByText(/Its days are its shifts in the schedule/);
  fireEvent.click(within(dialog).getByRole("button", { name: "Give role" }));

  await waitFor(() => expect(post).toHaveBeenCalled());
  const [, init] = post.mock.calls[0] as unknown as [
    string,
    { body: Record<string, unknown> },
  ];
  expect(init.body.pay).toEqual({ salary: "1500" });
  expect(init.body).not.toHaveProperty("schedule");
});

test("in Russian giving a role shows the short labels on the pay choice; the amount keeps the full term", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub(payrollEditor, { pay: true });
  renderAt("/orgs/o1/staff/e2", { languages: true });

  fireEvent.click(
    await screen.findByRole("button", { name: /Назначить роль/ }),
  );
  const dialog = screen.getByRole("dialog", { name: "Назначить роль" });
  const pay = within(dialog).getByRole("radiogroup", { name: "Оплата" });
  expect(
    within(pay)
      .getAllByRole("radio")
      .map((r) => r.textContent),
  ).toEqual(["Оклад", "Почасовая", "За смену", "Без оплаты"]);
  fireEvent.click(within(pay).getByRole("radio", { name: "Почасовая" }));
  within(dialog).getByLabelText("Почасовая ставка");
});

test("a role is given at a rate per shift", async () => {
  stub(payrollEditor, { pay: true });
  const post = stubSend("POST");
  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: /Give a role/ }));
  const dialog = screen.getByRole("dialog", { name: "Give a role" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Centre" }));
  fireEvent.click(within(dialog).getByRole("radio", { name: "Per shift" }));
  fireEvent.change(within(dialog).getByLabelText("Rate per shift"), {
    target: { value: "45" },
  });
  within(dialog).getByText("per shift");
  fireEvent.click(within(dialog).getByRole("button", { name: "Give role" }));

  await waitFor(() => expect(post).toHaveBeenCalled());
  const [, init] = post.mock.calls[0] as unknown as [
    string,
    { body: Record<string, unknown> },
  ];
  expect(init.body.pay).toEqual({ shift_rate: "45" });
});

test("changing from a date changes the form of pay", async () => {
  stub(payrollEditor, { pay: true });
  const post = stubSend("POST");
  renderAt("/orgs/o1/staff/e2");

  const current = await screen.findByRole("listitem", {
    name: "Barista from 2026-04-01",
  });
  fireEvent.click(within(current).getByText("Change from a date"));
  const dialog = screen.getByRole("dialog", { name: "Change from a date" });
  fireEvent.change(within(dialog).getByLabelText("From"), {
    target: { value: "2027-02-01" },
  });
  fireEvent.click(within(dialog).getByRole("radio", { name: "Salary" }));
  fireEvent.change(within(dialog).getByLabelText("Salary"), {
    target: { value: "1500" },
  });
  expect(within(dialog).queryByRole("switch", { name: "Mon" })).toBeNull();
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/staff/{employee_id}/roles/{employee_role_id}/changes",
      {
        params: {
          path: { org_id: "o1", employee_id: "e2", employee_role_id: "er2" },
        },
        body: { from: "2027-02-01", pay: { salary: "1500" } },
      },
    ),
  );
});

test("the card shows a role paid per shift with its rate", async () => {
  const base = anna(true);
  const card = {
    ...base,
    roles: [base.roles[0], { ...base.roles[1], pay: { shift_rate: "45.00" } }],
  };
  stub(payrollEditor, { pay: true, card });
  renderAt("/orgs/o1/staff/e2");

  const current = await screen.findByRole("listitem", {
    name: "Barista from 2026-04-01",
  });
  within(current).getByText(/45\.00 per shift/);
});

test("a role's default rate per shift is filled in", async () => {
  const base = anna(true);
  stub(payrollEditor, {
    pay: true,
    card: {
      givable_roles: [
        { ...base.givable_roles[0], default_pay: { shift_rate: "45.00" } },
      ],
    },
  });
  renderAt("/orgs/o1/staff/e2");

  fireEvent.click(await screen.findByRole("button", { name: /Give a role/ }));
  const dialog = screen.getByRole("dialog", { name: "Give a role" });
  expect(
    within(dialog)
      .getByRole("radio", { name: "Per shift" })
      .getAttribute("aria-checked"),
  ).toBe("true");
  expect(
    (within(dialog).getByLabelText("Rate per shift") as HTMLInputElement).value,
  ).toBe("45.00");
});

test("the filters stand in the address, and the link over a card comes back to them", async () => {
  const get = stub(["org.staff.view"]);
  const router = renderAt("/orgs/o1/staff?point=p1&role=r1&former=true");
  const table = await screen.findByRole("table");
  expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/staff", {
    params: {
      path: { org_id: "o1" },
      query: { point_id: "p1", role_id: "r1", former: true },
    },
  });
  fireEvent.click(within(table).getByText("Boris"));
  fireEvent.click(
    await within(screen.getByRole("main")).findByRole("link", {
      name: "Employees",
    }),
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/staff"),
  );
  expect(router.state.location.search).toBe("?point=p1&role=r1&former=true");
});

test("on a phone New employee stays at the bottom", async () => {
  onPhone();
  stub(["org.staff.view", "org.staff.edit"]);
  renderAt("/orgs/o1/staff");

  pinnedToBottom(await screen.findByRole("button", { name: "New employee" }));
});

test("coming back from a card brings the same place in the list", async () => {
  stub(["org.staff.view"]);
  const router = renderAt("/orgs/o1/staff");
  await keepsPlace(
    router,
    () => screen.findByRole("table"),
    async (table) => {
      fireEvent.click(within(table).getByText("Anna"));
      await waitFor(() =>
        expect(router.state.location.pathname).toBe("/orgs/o1/staff/e2"),
      );
    },
  );
});
