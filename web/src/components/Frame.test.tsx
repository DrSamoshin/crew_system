import { screen, waitFor } from "@testing-library/react";
import { expect, test, vi } from "vitest";

import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
}));

const coffee = {
  id: "o1",
  name: "Coffee on Mira",
  active: true,
  employee: true,
  roles: ["Owner"],
};
const bakery = { ...coffee, id: "o2", name: "Bakery", roles: ["Barista"] };

function employeeAccess(rights: string[]) {
  return {
    employee_id: "e1",
    rights: rights.map((right) => ({ right, via_platform_role: false })),
    points: [],
  };
}

test("the top bar names the organisation and has no switcher when there is only one", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": employeeAccess([]),
  });

  renderAt("/orgs/o1/me/calendar");

  await screen.findByText("Coffee on Mira");
  screen.getByRole("button", { name: "Sign out" });
  expect(
    screen.queryByRole("link", { name: "Switch organisation" }),
  ).toBeNull();
});

test("the top bar has a switcher to /orgs when there is more than one organisation", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": {
      platform: false,
      organisations: [coffee, bakery],
    },
    "/v1/orgs/{org_id}/me/access": employeeAccess([]),
  });

  renderAt("/orgs/o2/me/calendar");

  await screen.findByText("Bakery");
  const link = await screen.findByRole("link", { name: "Switch organisation" });
  expect(link.getAttribute("href")).toBe("/orgs");
});

test("the side menu shows only the sections the user holds a right for", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": employeeAccess([
      "org.staff.view",
      "org.settings.view",
    ]),
  });

  renderAt("/orgs/o1/staff");

  const nav = await screen.findByRole("navigation", { name: "Sections" });
  await waitFor(() =>
    expect(
      Array.from(nav.querySelectorAll("a")).map((a) => [
        a.textContent,
        a.getAttribute("href"),
      ]),
    ).toEqual([
      ["Mine", "/orgs/o1/me/calendar"],
      ["Employees", "/orgs/o1/staff"],
      ["Organisation", "/orgs/o1/settings"],
    ]),
  );
});

test("entering an organisation lands in its first section", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": employeeAccess(["org.points.view"]),
  });

  const router = renderAt("/orgs/o1");

  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points"),
  );
});

test("inside somebody else's organisation a permanent bar says the actions are recorded", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: true, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      rights: [{ right: "platform.orgs.view", via_platform_role: true }],
      points: [],
    },
  });

  renderAt("/orgs/o1/staff");

  const bar = await screen.findByRole("status");
  expect(bar.textContent).toMatch(/acting as the platform/);
  expect(bar.textContent).toMatch(/recorded/);
});

test("an employee of the organisation sees no platform bar", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: true, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": employeeAccess([]),
  });

  renderAt("/orgs/o1/me/calendar");

  await screen.findByRole("link", { name: "Mine" });
  expect(screen.queryByRole("status")).toBeNull();
});

test("without a session the organisation pages send the person to sign in", async () => {
  vi.mocked(token).mockResolvedValue(null);
  const get = stubGet({});

  const router = renderAt("/orgs/o1/staff");

  await waitFor(() => expect(router.state.location.pathname).toBe("/sign-in"));
  expect(get).not.toHaveBeenCalled();
});
