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
  roles: ["Owner"],
};
const settings = {
  name: "Coffee",
  vacation_norm: { id: "n1", days_per_year: 24, starts_on: "2026-01-01" },
  vacation_norms: [
    { id: "n2", days_per_year: 28, starts_on: "2027-01-01" },
    { id: "n1", days_per_year: 24, starts_on: "2026-01-01" },
  ],
};

function stub(rights: string[]) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/settings": settings,
  });
}

test("the name changes freely", async () => {
  stub(["org.settings.view", "org.settings.edit"]);
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: undefined,
    error: undefined,
    response: new Response(null, { status: 204 }),
  })) as never);

  renderAt("/orgs/o1/settings");

  const form = await screen.findByRole("form", { name: "Name" });
  fireEvent.change(within(form).getByLabelText("Organisation name"), {
    target: { value: " Coffee on Mira " },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Save" }));

  await within(form).findByRole("status");
  expect(put).toHaveBeenCalledWith("/v1/orgs/{org_id}/name", {
    params: { path: { org_id: "o1" } },
    body: { name: "Coffee on Mira" },
  });
});

test("the vacation norm: the current one, its history, and a change from a date with its note", async () => {
  stub(["org.settings.view", "org.settings.edit"]);
  const post = vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: { id: "n3", days_per_year: 30, starts_on: "2027-06-01" },
    error: undefined,
    response: new Response(null, { status: 201 }),
  })) as never);

  renderAt("/orgs/o1/settings");

  await screen.findByText("24 days a year, since 2026-01-01");
  screen.getByText("From 2027-01-01: 28 days a year");
  screen.getByText("From 2026-01-01: 24 days a year");

  fireEvent.click(screen.getByRole("button", { name: "Change from a date" }));
  const form = screen.getByRole("form", { name: "Change the vacation norm" });
  within(form).getByText(/counts only from its date/);
  const from = within(form).getByLabelText("From");
  expect(from.getAttribute("min")).toBe(new Date().toISOString().slice(0, 10));
  fireEvent.change(within(form).getByLabelText("Days a year"), {
    target: { value: "30" },
  });
  fireEvent.change(from, { target: { value: "2027-06-01" } });
  fireEvent.click(
    within(form).getByRole("button", { name: "Change the norm" }),
  );

  await waitFor(() => {
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/vacation-norms", {
      params: { path: { org_id: "o1" } },
      body: { days_per_year: 30, starts_on: "2027-06-01" },
    });
  });
});

test("a refused change shows the server's plain message", async () => {
  stub(["org.settings.view", "org.settings.edit"]);
  vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: undefined,
    error: { error: "A norm from today already exists" },
    response: new Response(null, { status: 409 }),
  })) as never);

  renderAt("/orgs/o1/settings");

  fireEvent.click(
    await screen.findByRole("button", { name: "Change from a date" }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Change the norm" }));

  expect((await screen.findByRole("alert")).textContent).toMatch(
    /already exists/,
  );
});

test("with settings.view only nothing changes", async () => {
  stub(["org.settings.view"]);

  renderAt("/orgs/o1/settings");

  const form = await screen.findByRole("form", { name: "Name" });
  expect(within(form).getByLabelText("Organisation name")).toHaveProperty(
    "disabled",
    true,
  );
  expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  expect(
    screen.queryByRole("button", { name: "Change from a date" }),
  ).toBeNull();
});

test("without settings.view the screen shows nothing", async () => {
  const get = stub([]);

  renderAt("/orgs/o1/settings");

  await screen.findByText(/may not see the organisation's settings/);
  expect(get).not.toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/settings",
    expect.anything(),
  );
});
