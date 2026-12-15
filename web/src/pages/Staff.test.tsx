import { fireEvent, screen, waitFor } from "@testing-library/react";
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
const anna = {
  id: "e2",
  name: "Anna",
  account: "linked",
  former: false,
  roles: [
    {
      id: "er1",
      role_id: "r1",
      name: "Barista",
      level: "point",
      starts_on: "2026-01-01",
      points: ["p1", "p2"],
    },
  ],
};
const dan = {
  id: "e3",
  name: "Dan",
  account: "invited",
  former: false,
  roles: [
    {
      id: "er2",
      role_id: "r2",
      name: "Manager",
      level: "org",
      starts_on: "2999-01-01",
      points: [],
    },
  ],
};
const eve = {
  id: "e4",
  name: "Eve",
  account: "none",
  former: false,
  roles: [],
};

function stub(
  rights: string[],
  points: { point_id: string; rights: string[] }[] = [],
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points,
    },
    "/v1/orgs/{org_id}/staff": [anna, dan, eve],
    "/v1/orgs/{org_id}/points": [
      { id: "p1", name: "Centre", hours: {} },
      { id: "p2", name: "Station", hours: {} },
    ],
  });
}

test("the list: name, roles with their points, account", async () => {
  stub(["org.staff.view"]);

  renderAt("/orgs/o1/staff");

  const annaItem = await screen.findByRole("listitem", { name: "Anna" });
  expect(annaItem.textContent).toMatch(/linked/);
  expect(annaItem.textContent).toMatch(/Barista at Centre, Station/);
  const danItem = screen.getByRole("listitem", { name: "Dan" });
  expect(danItem.textContent).toMatch(/invitation sent/);
  expect(danItem.textContent).toMatch(/Manager from 2999-01-01/);
  const eveItem = screen.getByRole("listitem", { name: "Eve" });
  expect(eveItem.textContent).toMatch(/no account/);
  expect(eveItem.textContent).toMatch(/No roles/);
  expect(screen.queryByRole("button", { name: "New employee" })).toBeNull();
});

test("filters by point and role; former employees hidden unless asked for", async () => {
  const get = stub([], [{ point_id: "p1", rights: ["point.staff.view"] }]);

  renderAt("/orgs/o1/staff");

  await screen.findByRole("listitem", { name: "Anna" });
  const staffQueries = () =>
    (get.mock.calls as unknown as [string, unknown][])
      .filter(([path]) => path === "/v1/orgs/{org_id}/staff")
      .map(
        ([, init]) =>
          (init as { params: { query: Record<string, unknown> } }).params.query,
      );
  // The list asks for current employees only; the role options come from everyone.
  expect(staffQueries()).toContainEqual({});

  fireEvent.change(screen.getByRole("combobox", { name: "Point" }), {
    target: { value: "p1" },
  });
  await waitFor(() =>
    expect(staffQueries()).toContainEqual({ point_id: "p1" }),
  );

  fireEvent.change(screen.getByRole("combobox", { name: "Role" }), {
    target: { value: "r2" },
  });
  await waitFor(() =>
    expect(staffQueries()).toContainEqual({ point_id: "p1", role_id: "r2" }),
  );

  fireEvent.click(
    screen.getByRole("checkbox", { name: "Show former employees" }),
  );
  await waitFor(() =>
    expect(staffQueries()).toContainEqual({
      point_id: "p1",
      role_id: "r2",
      former: true,
    }),
  );
});

test("creating an employee takes only a name", async () => {
  stub(["org.staff.view", "org.staff.edit"]);
  const post = vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: { id: "e9", name: "Fay", account: "none", former: false, roles: [] },
    error: undefined,
    response: new Response(null, { status: 201 }),
  })) as never);

  renderAt("/orgs/o1/staff");

  fireEvent.click(await screen.findByRole("button", { name: "New employee" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Name" }), {
    target: { value: "  Fay " },
  });
  fireEvent.click(screen.getByRole("button", { name: "Create" }));

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/staff", {
      params: { path: { org_id: "o1" } },
      body: { name: "Fay" },
    }),
  );
});

test("without staff.view the list is not shown", async () => {
  stub(["org.roles.view"]);

  renderAt("/orgs/o1/staff");

  expect(
    await screen.findByText("You may not see the organisation's employees."),
  ).toBeTruthy();
});
