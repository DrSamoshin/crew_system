import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { expect, test, vi } from "vitest";

import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { DesignOrgFrame, SectionHeader } from "./DesignFrame";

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

function access(rights: string[], employee = true) {
  return {
    employee_id: employee ? "e1" : undefined,
    owner: false,
    rights: rights.map((right) => ({ right, via_platform_role: !employee })),
    points: [],
  };
}

const every = [
  "point.shifts.edit",
  "org.staff.view",
  "org.roles.edit",
  "org.payroll.view",
  "org.points.edit",
  "org.settings.edit",
];

function sideMenu() {
  return screen.getAllByRole("navigation", {
    name: "Sections",
  })[0] as HTMLElement;
}

test("the side menu shows the new sections by rights, with no Organisation section", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": access(every),
  });

  renderAt("/orgs/o1/nowhere");

  const menu = await screen.findAllByRole("navigation", { name: "Sections" });
  const links = await within(menu[0] as HTMLElement).findAllByRole("link");
  expect(links.map((l) => l.textContent)).toEqual([
    "Mine",
    "Schedule",
    "Employees",
    "Economics",
    "Points",
    "Settings",
  ]);
  expect(
    within(sideMenu())
      .getByRole("link", { name: "Economics" })
      .getAttribute("href"),
  ).toBe("/orgs/o1/payroll");
});

test("a page of a section marks the section in the menu", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": access(every),
  });

  renderAt("/orgs/o1/roles");

  await screen.findAllByRole("navigation", { name: "Sections" });
  const employees = await within(sideMenu()).findByRole("link", {
    name: "Employees",
  });
  expect(employees.getAttribute("aria-current")).toBe("page");
  expect(
    within(sideMenu())
      .getByRole("link", { name: "Points" })
      .getAttribute("aria-current"),
  ).toBeNull();
});

test("the top bar names the organisation and switches it when there is more than one", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": {
      platform: false,
      organisations: [coffee, bakery],
    },
    "/v1/orgs/{org_id}/me/access": access([]),
  });

  renderAt("/orgs/o2/nowhere");

  await screen.findAllByText("Bakery");
  const link = await screen.findByRole("link", { name: "Switch organisation" });
  expect(link.getAttribute("href")).toBe("/orgs");
});

test("with one organisation there is no switcher", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": access([]),
  });

  renderAt("/orgs/o1/nowhere");

  await screen.findAllByText("Coffee on Mira");
  expect(
    screen.queryByRole("link", { name: /switch organisation/i }),
  ).toBeNull();
});

test("inside somebody else's organisation the platform bar shows", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: true, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": access(["org.staff.view"], false),
  });

  renderAt("/orgs/o1/nowhere");

  expect(await screen.findByText(/acting as the platform/)).toBeTruthy();
  expect(
    within(sideMenu())
      .getByRole("link", { name: "Platform" })
      .getAttribute("href"),
  ).toBe("/platform");
});

test("on a phone the menu opens over a scrim from the top bar and closes", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": access(every),
  });

  renderAt("/orgs/o1/nowhere");

  fireEvent.click(await screen.findByRole("button", { name: "Open the menu" }));
  const dialog = screen.getByRole("dialog", { name: "Menu" });
  expect(within(dialog).getByRole("link", { name: "Schedule" })).toBeTruthy();
  expect(within(dialog).getByRole("button", { name: "Sign out" })).toBeTruthy();
  fireEvent.click(screen.getByTestId("menu-scrim"));
  expect(screen.queryByRole("dialog", { name: "Menu" })).toBeNull();
});

test("signing out forgets how the lists were looked at", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": access(every),
  });
  renderAt("/orgs/o1/nowhere");
  fireEvent.click(await screen.findByRole("button", { name: "Open the menu" }));
  window.sessionStorage.setItem("list:/orgs/o1/staff", "{}");
  fireEvent.click(
    within(screen.getByRole("dialog", { name: "Menu" })).getByRole("button", {
      name: "Sign out",
    }),
  );
  await waitFor(() =>
    expect(window.sessionStorage.getItem("list:/orgs/o1/staff")).toBeNull(),
  );
});

test("a section's header shows its tabs, each at the API's address", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": access(["org.staff.view", "org.roles.view"]),
  });
  const router = createMemoryRouter(
    [
      {
        path: "/orgs/:orgId",
        element: <DesignOrgFrame />,
        children: [{ path: "roles", element: <SectionHeader /> }],
      },
    ],
    { initialEntries: ["/orgs/o1/roles"] },
  );
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );

  expect(
    await screen.findByRole("heading", { name: "Employees" }),
  ).toBeTruthy();
  const tabs = within(
    screen.getByRole("navigation", { name: "Employees" }),
  ).getAllByRole("link");
  expect(tabs.map((t) => [t.textContent, t.getAttribute("href")])).toEqual([
    ["Employees", "/orgs/o1/staff"],
    ["Roles", "/orgs/o1/roles"],
  ]);
});

test("initials are the first letters of the first and last words", async () => {
  const { initials } = await import("./DesignFrame");
  expect(initials("Tomas Paulauskas")).toBe("TP");
  expect(initials("  anna  ")).toBe("A");
  expect(initials("Eglė Marija Stankevičiūtė")).toBe("ES");
  expect(initials("")).toBe("");
});

test("with the me feature the user menu shows the name and its initials from /v1/me", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me": { id: "u1", display_name: "Tomas Paulauskas" },
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": access(every),
  });

  renderAt("/orgs/o1/nowhere", { me: true });

  const button = await screen.findByRole("button", { name: "Your menu" });
  expect(await within(button).findByText("TP")).toBeTruthy();
  fireEvent.click(button);
  const menu = button.parentElement as HTMLElement;
  expect(within(menu).getByText("Tomas Paulauskas")).toBeTruthy();
  expect(within(menu).getByText("Owner · Coffee on Mira")).toBeTruthy();
  // The phone's menu shows the same name.
  fireEvent.click(screen.getByRole("button", { name: "Open the menu" }));
  const phone = screen.getByRole("dialog", { name: "Menu" });
  expect(within(phone).getByText("Tomas Paulauskas")).toBeTruthy();
  expect(within(phone).getByText("TP")).toBeTruthy();
});

test("without the me feature the menu asks nobody's name", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": access(every),
  });

  renderAt("/orgs/o1/nowhere", { me: false });

  await screen.findByRole("button", { name: "Your menu" });
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/me/access",
      expect.anything(),
    ),
  );
  await screen.findAllByRole("navigation", { name: "Sections" });
  expect(get).not.toHaveBeenCalledWith("/v1/me");
});

test("the name is the user's own, the same inside somebody else's organisation", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/me": { id: "u1", display_name: "Darius Vilkas" },
    "/v1/me/organisations": { platform: true, organisations: [bakery] },
    "/v1/orgs/{org_id}/me/access": access(["org.staff.view"], false),
  });

  renderAt("/orgs/o2/nowhere", { me: true });

  // An administrator with no employee here: the name comes from /v1/me, not from an employee.
  const button = await screen.findByRole("button", { name: "Your menu" });
  expect(await within(button).findByText("DV")).toBeTruthy();
  expect(get).toHaveBeenCalledWith("/v1/me");
});

test("with the month report, Economics has its tab, the month is kept between the tabs, and Costs is not active on it", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": access([
      "org.payroll.view",
      "org.costs.view",
    ]),
  });
  const router = createMemoryRouter(
    [
      {
        path: "/orgs/:orgId",
        element: <DesignOrgFrame costs report />,
        children: [
          { path: "costs/report", element: <SectionHeader /> },
          { path: "costs", element: <SectionHeader /> },
        ],
      },
    ],
    { initialEntries: ["/orgs/o1/costs/report?month=2026-11"] },
  );
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );

  const nav = await screen.findByRole("navigation", { name: "Economics" });
  const tabs = within(nav).getAllByRole("link");
  expect(tabs.map((t) => [t.textContent, t.getAttribute("href")])).toEqual([
    ["Month report", "/orgs/o1/costs/report?month=2026-11"],
    ["Payroll", "/orgs/o1/payroll?month=2026-11"],
    ["Costs", "/orgs/o1/costs?month=2026-11"],
  ]);
  expect(tabs[0]?.getAttribute("aria-current")).toBe("page");
  expect(tabs[2]?.getAttribute("aria-current")).toBeNull();
  fireEvent.click(tabs[2] as HTMLElement);
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/costs"),
  );
  expect(router.state.location.search).toBe("?month=2026-11");
  const back = within(
    screen.getByRole("navigation", { name: "Economics" }),
  ).getByRole("link", { name: "Month report" });
  expect(back.getAttribute("href")).toBe("/orgs/o1/costs/report?month=2026-11");
});
