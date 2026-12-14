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
const owner = {
  id: "r0",
  name: "Owner",
  level: "org",
  owner: true,
  archived: false,
  rights: ["org.roles.edit", "org.roles.view"],
  employees: 1,
};
const barista = {
  id: "r1",
  name: "Barista",
  level: "point",
  owner: false,
  archived: false,
  rights: ["point.shifts.view"],
  default_hourly_rate: "12.50",
  employees: 3,
};
const catalogue = [
  {
    feature: "roles",
    level: "org",
    rights: ["org.roles.view", "org.roles.edit"],
  },
  {
    feature: "staff",
    level: "org",
    rights: ["org.staff.view", "org.staff.edit"],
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

function stub(rights: string[]) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/roles": [owner, barista],
    "/v1/orgs/{org_id}/rights": catalogue,
  });
}

const manager = [
  "org.roles.view",
  "org.roles.edit",
  "point.shifts.view",
  "point.shifts.edit",
  "point.staff.view",
];

test("the list: name, level, holders now and default pay; Owner first, marked as fixed", async () => {
  stub(["org.roles.view"]);

  renderAt("/orgs/o1/roles");

  const items = await screen.findAllByRole("listitem", {
    name: /^(Owner|Barista)$/,
  });
  expect(items.map((i) => i.getAttribute("aria-label"))).toEqual([
    "Owner",
    "Barista",
  ]);
  expect(items[0]?.textContent).toMatch(
    /Organisation · 1 holding now · no default pay/,
  );
  expect(items[0]?.textContent).toMatch(/rights do not change/);
  expect(items[1]?.textContent).toMatch(
    /Point · 3 holding now · 12.50 an hour/,
  );
  expect(screen.queryByRole("button", { name: "New role" })).toBeNull();
});

test("the editor: level chosen at creation, rights by feature for the level, those not held disabled", async () => {
  stub(manager);
  const post = vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: { ...barista, id: "r9", name: "Lead" },
    error: undefined,
    response: new Response(null, { status: 201 }),
  })) as never);

  renderAt("/orgs/o1/roles");

  fireEvent.click(await screen.findByRole("button", { name: "New role" }));
  const form = screen.getByRole("form", { name: "New role" });
  fireEvent.change(within(form).getByLabelText("Name"), {
    target: { value: "Lead" },
  });
  // A point role is offered point features only.
  expect(
    within(form).queryByRole("radiogroup", { name: "Organisation staff" }),
  ).toBeNull();
  const staff = within(form).getByRole("radiogroup", { name: "Point staff" });
  expect(within(staff).getByRole("radio", { name: /edit/ })).toHaveProperty(
    "disabled",
    true,
  );
  within(staff).getByText(/you do not hold it/);
  fireEvent.click(within(staff).getByRole("radio", { name: /^view/ }));
  const shifts = within(form).getByRole("radiogroup", { name: "Point shifts" });
  fireEvent.click(within(shifts).getByRole("radio", { name: /^edit/ }));
  within(form).getByText(/assembled only from rights its author holds/);
  within(form).getByText(/changes nobody's current pay/);
  fireEvent.change(within(form).getByLabelText("Salary"), {
    target: { value: "1500.00" },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Create" }));

  await waitFor(() => {
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/roles", {
      params: { path: { org_id: "o1" } },
      body: {
        name: "Lead",
        rights: ["point.shifts.edit", "point.shifts.view", "point.staff.view"],
        default_salary: "1500.00",
        level: "point",
      },
    });
  });
});

test("an organisation role is offered organisation and point features", async () => {
  stub(manager);

  renderAt("/orgs/o1/roles");

  fireEvent.click(await screen.findByRole("button", { name: "New role" }));
  const form = screen.getByRole("form", { name: "New role" });
  fireEvent.click(within(form).getByRole("radio", { name: "Organisation" }));
  within(form).getByRole("radiogroup", { name: "Organisation staff" });
  within(form).getByRole("radiogroup", { name: "Point shifts" });
});

test("changing rights warns how many employees hold the role; the level is fixed", async () => {
  stub(manager);
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: barista,
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);

  renderAt("/orgs/o1/roles");

  const row = await screen.findByRole("listitem", { name: "Barista" });
  fireEvent.click(within(row).getByRole("button", { name: "Edit" }));
  const form = within(row).getByRole("form", { name: "Edit Barista" });
  expect(within(form).getByRole("radio", { name: "Point" })).toHaveProperty(
    "disabled",
    true,
  );
  expect(within(form).queryByRole("status")).toBeNull();
  const shifts = within(form).getByRole("radiogroup", { name: "Point shifts" });
  fireEvent.click(within(shifts).getByRole("radio", { name: /^edit/ }));
  expect(within(form).getByRole("status").textContent).toMatch(
    /3 employees hold this role; the new rights apply to them at once/,
  );
  fireEvent.click(within(form).getByRole("button", { name: "Save" }));

  await waitFor(() => {
    expect(put).toHaveBeenCalledWith("/v1/orgs/{org_id}/roles/{role_id}", {
      params: { path: { org_id: "o1", role_id: "r1" } },
      body: {
        name: "Barista",
        rights: ["point.shifts.edit", "point.shifts.view"],
        default_hourly_rate: "12.50",
      },
    });
  });
});

test("Owner's rights do not change and Owner is not removed", async () => {
  stub(manager);

  renderAt("/orgs/o1/roles");

  const row = await screen.findByRole("listitem", { name: "Owner" });
  expect(within(row).queryByRole("button", { name: "Remove" })).toBeNull();
  fireEvent.click(within(row).getByRole("button", { name: "Edit" }));
  const form = within(row).getByRole("form", { name: "Edit Owner" });
  for (const radio of within(form).getAllByRole("radio")) {
    if (radio.getAttribute("name") !== "level") {
      expect(radio).toHaveProperty("disabled", true);
    }
  }
});

test.each([
  ["deleted", /Barista is deleted: nobody ever held it/],
  ["archived", /Barista is archived: it has a history/],
])("removing a role: %s", async (outcome, said) => {
  stub(manager);
  const del = vi.spyOn(client, "DELETE").mockImplementation((async () => ({
    data: { outcome },
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);

  renderAt("/orgs/o1/roles");

  const row = await screen.findByRole("listitem", { name: "Barista" });
  fireEvent.click(within(row).getByRole("button", { name: "Remove" }));
  fireEvent.click(within(row).getByRole("button", { name: "Remove Barista" }));

  expect((await screen.findByRole("status")).textContent).toMatch(said);
  expect(del).toHaveBeenCalledWith("/v1/orgs/{org_id}/roles/{role_id}", {
    params: { path: { org_id: "o1", role_id: "r1" } },
  });
});

test("an archived role is marked and offers nothing to change", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: manager.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/roles": [owner, { ...barista, archived: true }],
    "/v1/orgs/{org_id}/rights": catalogue,
  });

  renderAt("/orgs/o1/roles");

  const row = await screen.findByRole("listitem", { name: "Barista" });
  within(row).getByText("archived");
  expect(within(row).queryByRole("button")).toBeNull();
});

test("a role holding a right its author lacks cannot be saved, said before saving", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: manager.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/roles": [
      owner,
      { ...barista, rights: ["point.staff.edit", "point.staff.view"] },
    ],
    "/v1/orgs/{org_id}/rights": catalogue,
  });

  renderAt("/orgs/o1/roles");

  const row = await screen.findByRole("listitem", { name: "Barista" });
  fireEvent.click(within(row).getByRole("button", { name: "Edit" }));
  expect(within(row).getByRole("alert").textContent).toMatch(
    /do not hold every right of this role \(point.staff.edit\)/,
  );
  expect(within(row).getByRole("button", { name: "Save" })).toHaveProperty(
    "disabled",
    true,
  );
});

test("without roles.view the screen shows nothing", async () => {
  stub([]);

  renderAt("/orgs/o1/roles");

  await screen.findByText(/may not see the organisation's roles/);
});
