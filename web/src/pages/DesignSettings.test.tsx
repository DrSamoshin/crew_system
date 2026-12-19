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

const design = { design: true };
const coffee = {
  id: "o1",
  name: "Northside Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};
const settings = {
  name: "Northside Coffee",
  vacation_norm: { id: "n2", days_per_year: 28, starts_on: "2026-01-01" },
  vacation_norms: [
    { id: "n3", days_per_year: 30, starts_on: "2099-01-01" },
    { id: "n2", days_per_year: 28, starts_on: "2026-01-01" },
    { id: "n1", days_per_year: 24, starts_on: "2025-03-01" },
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

const edit = ["org.settings.view", "org.settings.edit"];

test("Settings shows the name and the vacation norm with the planned one and the history", async () => {
  stub(edit);
  renderAt("/orgs/o1/settings", design);

  const name = await screen.findByLabelText("Organisation name");
  expect((name as HTMLInputElement).value).toBe("Northside Coffee");
  screen.getByText("28 days a year");
  screen.getByText(/In force since 1 Jan 2026/);
  screen.getByText("Planned: from 1 Jan 2099 · 30 days a year");
  screen.getByText("1 Jan 2026 – now · 28 days a year");
  screen.getByText("1 Mar 2025 – 31 Dec 2025 · 24 days a year");
  screen.getByText("An organisation is deactivated by the Crew team, not here");
});

test("the name is saved", async () => {
  stub(edit);
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: undefined,
    error: undefined,
    response: new Response(null, { status: 204 }),
  })) as never);
  renderAt("/orgs/o1/settings", design);

  fireEvent.change(await screen.findByLabelText("Organisation name"), {
    target: { value: " Coffee on Mira " },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith("/v1/orgs/{org_id}/name", {
      params: { path: { org_id: "o1" } },
      body: { name: "Coffee on Mira" },
    }),
  );
});

test("changing the vacation norm asks for the date it applies from, in a modal", async () => {
  stub(edit);
  const post = vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: { id: "n4", days_per_year: 30, starts_on: "2099-02-01" },
    error: undefined,
    response: new Response(null, { status: 201 }),
  })) as never);
  renderAt("/orgs/o1/settings", design);

  fireEvent.click(
    await screen.findByRole("button", { name: "Change from a date" }),
  );
  const dialog = screen.getByRole("dialog", {
    name: "Change the vacation norm",
  });
  fireEvent.change(within(dialog).getByLabelText("From"), {
    target: { value: "2099-02-01" },
  });
  fireEvent.change(within(dialog).getByLabelText("Days a year"), {
    target: { value: "30" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/vacation-norms", {
      params: { path: { org_id: "o1" } },
      body: { days_per_year: 30, starts_on: "2099-02-01" },
    }),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("without settings.edit the values are read-only and no action is shown", async () => {
  stub(["org.settings.view"]);
  renderAt("/orgs/o1/settings", design);

  const name = await screen.findByLabelText("Organisation name");
  expect((name as HTMLInputElement).readOnly).toBe(true);
  screen.getByRole("img", { name: "Locked" });
  screen.getByText("Changing it needs the right to edit settings");
  expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  expect(
    screen.queryByRole("button", { name: "Change from a date" }),
  ).toBeNull();
  screen.getByText("28 days a year");
});

test("without design Settings is as before", async () => {
  stub(edit);
  renderAt("/orgs/o1/settings");

  await screen.findByRole("form", { name: "Name" });
  expect(screen.queryByText("28 days a year")).toBeNull();
});
