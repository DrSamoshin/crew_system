import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import {
  onPhone,
  pinnedOnPhone,
  pinnedToBottom,
  scrollsInBlock,
} from "../test/block";
import { renderAt, stubGet } from "../test/render";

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
const owner = {
  id: "r0",
  name: "Owner",
  level: "org",
  owner: true,
  archived: false,
  rights: ["org.roles.edit", "org.roles.view"],
  employees: 1,
};
const pointManager = {
  id: "r1",
  name: "Point manager",
  level: "point",
  owner: false,
  archived: false,
  rights: ["point.shifts.edit", "point.shifts.view"],
  default_salary: "1500.00",
  employees: 1,
};
const barista = {
  id: "r2",
  name: "Barista",
  level: "point",
  owner: false,
  archived: false,
  rights: ["point.shifts.view"],
  default_hourly_rate: "8.00",
  employees: 6,
};
const cleaner = {
  id: "r3",
  name: "Cleaner",
  level: "point",
  owner: false,
  archived: true,
  rights: [],
  employees: 0,
};
const catalogue = [
  {
    feature: "roles",
    level: "org",
    rights: ["org.roles.view", "org.roles.edit"],
  },
  {
    feature: "payroll",
    level: "org",
    rights: ["org.payroll.view", "org.payroll.edit"],
  },
  {
    feature: "shifts",
    level: "point",
    rights: ["point.shifts.view", "point.shifts.edit"],
  },
  {
    feature: "staff",
    level: "point",
    rights: ["point.staff.view", "point.staff.edit"],
  },
];

function stub(
  rights: string[],
  roles: unknown[] = [owner, pointManager, barista, cleaner],
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/roles": roles,
    "/v1/orgs/{org_id}/rights": catalogue,
  });
}

function stubSend(method: "POST" | "PUT" | "DELETE", body: unknown) {
  return vi.spyOn(client, method).mockImplementation((async () => ({
    data: body,
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);
}

const manager = [
  "org.roles.view",
  "org.roles.edit",
  "point.shifts.view",
  "point.shifts.edit",
  "point.staff.view",
];

test("the Roles tab lists level, holders and default pay; Owner fixed; archived roles alone behind a toggle", async () => {
  stub(["org.roles.view"]);
  renderAt("/orgs/o1/roles");

  const table = await screen.findByRole("table");
  await scrollsInBlock(table);
  pinnedOnPhone(screen.getByRole("switch", { name: "Show only archived" }));
  const rows = within(table).getAllByRole("row").slice(1);
  expect(rows.map((r) => within(r).getAllByText(/./)[0]?.textContent)).toEqual([
    "Owner",
    "Point manager",
    "Barista",
  ]);
  within(rows[0] as HTMLElement).getByText("Organisation · rights fixed");
  within(rows[1] as HTMLElement).getByText("1500.00 / month");
  within(rows[2] as HTMLElement).getByText("8.00 / h");
  within(rows[2] as HTMLElement).getByText("6");
  // Without roles.edit nothing opens and no role is created.
  expect(screen.queryByRole("button", { name: "New role" })).toBeNull();

  fireEvent.click(screen.getByRole("switch", { name: "Show only archived" }));
  const cleanerRow = within(table).getByText("Cleaner").closest("tr");
  within(cleanerRow as HTMLElement).getByText("Archived");
  // The header and the archived role alone.
  expect(within(table).getAllByRole("row")).toHaveLength(2);
});

test("with no archived roles Show only archived says so, a title alone", async () => {
  stub(["org.roles.view"], [owner, barista]);
  renderAt("/orgs/o1/roles?archived=true");

  const title = await screen.findByText("No archived roles");
  expect(title.parentElement?.textContent).toBe("No archived roles");
  expect(screen.queryByRole("table")).toBeNull();
});

test("the editor of a point role offers point features; a right the editor does not hold is disabled", async () => {
  stub(manager);
  renderAt("/orgs/o1/roles");

  fireEvent.click(
    within(await screen.findByRole("table")).getByText("Point manager"),
  );
  const drawer = await screen.findByRole("dialog", { name: "Point manager" });
  within(drawer).getByText(
    "1 employee holds this role — new rights apply to them at once",
  );
  // The level is fixed after creation.
  within(drawer).getByText("Fixed after the role is created");
  // Point features only.
  within(drawer).getByRole("radiogroup", { name: "Point Shifts" });
  expect(
    within(drawer).queryByRole("radiogroup", { name: "Organisation Roles" }),
  ).toBeNull();
  // point.staff.edit is not held: Edit is disabled; View is offered.
  const staff = within(drawer).getByRole("radiogroup", {
    name: "Point Employees",
  });
  expect(
    (within(staff).getByRole("radio", { name: "Edit" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
  expect(
    (within(staff).getByRole("radio", { name: "View" }) as HTMLButtonElement)
      .disabled,
  ).toBe(false);
  within(drawer).getByText(
    /A right you do not hold yourself is shown disabled/,
  );
});

test("the editor offers costs on the organisation and at a point, as the other features", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: manager.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/roles": [owner, pointManager, barista, cleaner],
    "/v1/orgs/{org_id}/rights": [
      ...catalogue,
      {
        feature: "costs",
        level: "org",
        rights: ["org.costs.view", "org.costs.edit"],
      },
      {
        feature: "costs",
        level: "point",
        rights: ["point.costs.view", "point.costs.edit"],
      },
    ],
  });
  renderAt("/orgs/o1/roles");

  fireEvent.click(
    within(await screen.findByRole("table")).getByText("Point manager"),
  );
  const drawer = await screen.findByRole("dialog", { name: "Point manager" });
  const costs = within(drawer).getByRole("radiogroup", { name: "Point Costs" });
  for (const name of ["None", "View", "Edit"]) {
    within(costs).getByRole("radio", { name });
  }
  within(drawer).getByText("Costs and equipment of the point");
  expect(
    within(drawer).queryByRole("radiogroup", { name: "Organisation Costs" }),
  ).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

  // An organisation role gets costs on the organisation and at every point.
  fireEvent.click(await screen.findByRole("button", { name: "New role" }));
  const created = await screen.findByRole("dialog", { name: "New role" });
  fireEvent.click(
    within(
      within(created).getByRole("radiogroup", { name: "Level" }),
    ).getByRole("radio", { name: "Organisation" }),
  );
  for (const group of ["Organisation Costs", "Point Costs"]) {
    const costsGroup = within(created).getByRole("radiogroup", {
      name: group,
    });
    for (const name of ["None", "View", "Edit"]) {
      within(costsGroup).getByRole("radio", { name });
    }
  }
});

test("default pay is one of Salary, Hourly, Per shift or No pay", async () => {
  stub(manager);
  const put = stubSend("PUT", pointManager);
  renderAt("/orgs/o1/roles");

  fireEvent.click(
    within(await screen.findByRole("table")).getByText("Point manager"),
  );
  const drawer = await screen.findByRole("dialog", { name: "Point manager" });
  within(drawer).getByText(
    "For new assignments only — changes nobody’s current pay",
  );
  const pay = within(drawer).getByRole("radiogroup", { name: "Default pay" });
  expect(
    within(pay)
      .getByRole("radio", { name: "Salary" })
      .getAttribute("aria-checked"),
  ).toBe("true");
  fireEvent.click(within(pay).getByRole("radio", { name: "Hourly" }));
  fireEvent.change(within(drawer).getByLabelText("Hourly rate"), {
    target: { value: "9.50" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalled());
  const [, init] = put.mock.calls[0] as unknown as [
    string,
    { body: Record<string, unknown> },
  ];
  expect(init.body.default_hourly_rate).toBe("9.50");
  expect(init.body).not.toHaveProperty("default_salary");
});

test("No pay sends neither amount", async () => {
  stub(manager);
  const put = stubSend("PUT", pointManager);
  renderAt("/orgs/o1/roles");

  fireEvent.click(
    within(await screen.findByRole("table")).getByText("Point manager"),
  );
  const drawer = await screen.findByRole("dialog", { name: "Point manager" });
  fireEvent.click(within(drawer).getByRole("radio", { name: "No pay" }));
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalled());
  const [, init] = put.mock.calls[0] as unknown as [
    string,
    { body: Record<string, unknown> },
  ];
  expect(init.body).not.toHaveProperty("default_salary");
  expect(init.body).not.toHaveProperty("default_hourly_rate");
});

test("a new organisation role offers organisation features and every point's", async () => {
  stub(manager);
  const post = stubSend("POST", { ...owner, id: "r9", owner: false });
  renderAt("/orgs/o1/roles");

  fireEvent.click(await screen.findByRole("button", { name: "New role" }));
  const drawer = await screen.findByRole("dialog", { name: "New role" });
  fireEvent.change(within(drawer).getByLabelText("Name"), {
    target: { value: "Area manager" },
  });
  fireEvent.click(
    within(within(drawer).getByRole("radiogroup", { name: "Level" })).getByRole(
      "radio",
      { name: "Organisation" },
    ),
  );
  within(drawer).getByText("Organisation", { selector: "h4" });
  within(drawer).getByText("At every point", { selector: "h4" });
  // Payroll is not held: its View is disabled.
  const payroll = within(drawer).getByRole("radiogroup", {
    name: "Organisation Payroll",
  });
  expect(
    (within(payroll).getByRole("radio", { name: "View" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
  fireEvent.click(
    within(
      within(drawer).getByRole("radiogroup", { name: "Organisation Roles" }),
    ).getByRole("radio", { name: "View" }),
  );
  fireEvent.change(within(drawer).getByLabelText("Salary"), {
    target: { value: "2200.00" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Create" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/roles", {
      params: { path: { org_id: "o1" } },
      body: {
        name: "Area manager",
        level: "org",
        rights: ["org.roles.view"],
        default_salary: "2200.00",
      },
    }),
  );
});

test("removing a role with a history archives it and says so", async () => {
  stub(manager);
  const del = stubSend("DELETE", { outcome: "archived" });
  renderAt("/orgs/o1/roles");

  fireEvent.click(
    within(await screen.findByRole("table")).getByText("Barista"),
  );
  const drawer = await screen.findByRole("dialog", { name: "Barista" });
  fireEvent.click(within(drawer).getByRole("button", { name: "Remove role" }));
  const confirm = await screen.findByRole("dialog", {
    name: "Remove Barista?",
  });
  fireEvent.click(within(confirm).getByRole("button", { name: "Remove role" }));
  await waitFor(() => expect(del).toHaveBeenCalled());
  await screen.findByText(/Barista is archived/);
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("removing a role nobody ever held deletes it and says so", async () => {
  stub(manager);
  stubSend("DELETE", { outcome: "deleted" });
  renderAt("/orgs/o1/roles");

  fireEvent.click(
    within(await screen.findByRole("table")).getByText("Barista"),
  );
  const drawer = await screen.findByRole("dialog", { name: "Barista" });
  fireEvent.click(within(drawer).getByRole("button", { name: "Remove role" }));
  const confirm = await screen.findByRole("dialog", {
    name: "Remove Barista?",
  });
  fireEvent.click(within(confirm).getByRole("button", { name: "Remove role" }));
  await screen.findByText("Barista is deleted: nobody ever held it.");
});

test("Owner's rights do not change", async () => {
  stub(manager);
  renderAt("/orgs/o1/roles");

  fireEvent.click(within(await screen.findByRole("table")).getByText("Owner"));
  const drawer = await screen.findByRole("dialog", { name: "Owner" });
  within(drawer).getByText("Owner’s rights do not change");
  const roles = within(drawer).getByRole("radiogroup", {
    name: "Organisation Roles",
  });
  for (const radio of within(roles).getAllByRole("radio")) {
    expect((radio as HTMLButtonElement).disabled).toBe(true);
  }
  expect(within(drawer).queryByRole("button", { name: /role$/ })).toBeNull();
});

test("the default pay offers Per shift and saves it", async () => {
  stub(manager);
  const put = stubSend("PUT", pointManager);
  renderAt("/orgs/o1/roles");

  fireEvent.click(
    within(await screen.findByRole("table")).getByText("Point manager"),
  );
  const drawer = await screen.findByRole("dialog", { name: "Point manager" });
  const pay = within(drawer).getByRole("radiogroup", { name: "Default pay" });
  fireEvent.click(within(pay).getByRole("radio", { name: "Per shift" }));
  fireEvent.change(within(drawer).getByLabelText("Rate per shift"), {
    target: { value: "45" },
  });
  within(drawer).getByText("per shift");
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalled());
  const [, init] = put.mock.calls[0] as unknown as [
    string,
    { body: Record<string, unknown> },
  ];
  expect(init.body.default_shift_rate).toBe("45");
  expect(init.body).not.toHaveProperty("default_salary");
  expect(init.body).not.toHaveProperty("default_hourly_rate");
});

test("in Russian the pay choice shows the short labels; the amount keeps the full term", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub(manager);
  renderAt("/orgs/o1/roles", { languages: true });

  fireEvent.click(
    within(await screen.findByRole("table")).getByText("Point manager"),
  );
  const drawer = await screen.findByRole("dialog", { name: "Point manager" });
  const pay = within(drawer).getByRole("radiogroup", {
    name: "Оплата по умолчанию",
  });
  expect(
    within(pay)
      .getAllByRole("radio")
      .map((r) => r.textContent),
  ).toEqual(["Оклад", "Почасовая", "За смену", "Без оплаты"]);
  fireEvent.click(within(pay).getByRole("radio", { name: "За смену" }));
  within(drawer).getByLabelText("Ставка за смену");
});

test("a role's rate per shift is listed and opens chosen", async () => {
  const runner = {
    id: "r4",
    name: "Runner",
    level: "point",
    owner: false,
    archived: false,
    rights: [],
    default_shift_rate: "45.00",
    employees: 2,
  };
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: manager.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/roles": [owner, runner],
    "/v1/orgs/{org_id}/rights": catalogue,
  });
  renderAt("/orgs/o1/roles");

  const table = await screen.findByRole("table");
  within(table).getByText(/45\.00 per shift/);
  fireEvent.click(within(table).getByText("Runner"));
  const drawer = await screen.findByRole("dialog", { name: "Runner" });
  const pay = within(drawer).getByRole("radiogroup", { name: "Default pay" });
  expect(
    within(pay)
      .getByRole("radio", { name: "Per shift" })
      .getAttribute("aria-checked"),
  ).toBe("true");
  expect(
    (within(drawer).getByLabelText("Rate per shift") as HTMLInputElement).value,
  ).toBe("45.00");
});

test("the editor offers claude on the organisation and at a point as None or View", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [...manager, "org.claude.view"].map((right) => ({
        right,
        via_platform_role: false,
      })),
      points: [],
    },
    "/v1/orgs/{org_id}/roles": [owner, pointManager, barista, cleaner],
    "/v1/orgs/{org_id}/rights": [
      ...catalogue,
      { feature: "claude", level: "org", rights: ["org.claude.view"] },
      { feature: "claude", level: "point", rights: ["point.claude.view"] },
    ],
  });
  renderAt("/orgs/o1/roles");

  fireEvent.click(await screen.findByRole("button", { name: "New role" }));
  const created = await screen.findByRole("dialog", { name: "New role" });
  fireEvent.click(
    within(
      within(created).getByRole("radiogroup", { name: "Level" }),
    ).getByRole("radio", { name: "Organisation" }),
  );
  for (const group of ["Organisation Claude", "Point Claude"]) {
    const claude = within(created).getByRole("radiogroup", { name: group });
    for (const name of ["None", "View"]) {
      within(claude).getByRole("radio", { name });
    }
    expect(within(claude).queryByRole("radio", { name: "Edit" })).toBeNull();
  }
});

// The purchasing feature has its name and what it covers (#1018). See
// docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
test("the editor names purchasing and says what it covers at a point", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [...manager, "point.purchasing.edit"].map((right) => ({
        right,
        via_platform_role: false,
      })),
      points: [],
    },
    "/v1/orgs/{org_id}/roles": [owner, pointManager, barista, cleaner],
    "/v1/orgs/{org_id}/rights": [
      ...catalogue,
      {
        feature: "purchasing",
        level: "point",
        rights: ["point.purchasing.view", "point.purchasing.edit"],
      },
    ],
  });
  renderAt("/orgs/o1/roles");

  fireEvent.click(await screen.findByRole("button", { name: "New role" }));
  const created = await screen.findByRole("dialog", { name: "New role" });
  const purchasing = within(created).getByRole("radiogroup", {
    name: "Point Purchasing",
  });
  for (const name of ["None", "View", "Edit"]) {
    within(purchasing).getByRole("radio", { name });
  }
  within(created).getByText("Purchasing");
  within(created).getByText(
    "Restock requests of the point, deciding them and setting limits",
  );
});

test("on a phone New role stays at the bottom", async () => {
  onPhone();
  stub(manager);
  renderAt("/orgs/o1/roles");

  pinnedToBottom(await screen.findByRole("button", { name: "New role" }));
});
