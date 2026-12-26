import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import { renderAt } from "../test/render";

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
  name: "Northside Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};
const marta = {
  id: "e2",
  name: "Marta Vaitkutė",
  account: "linked",
  user: { name: "Marta Vaitkutė", email: "marta.v@example.com" },
  former: false,
  roles: [],
  givable_roles: [],
};
const connected = {
  connected: true,
  since: "2026-12-14T09:00:00Z",
  last_used_at: "2026-12-16T10:42:00Z",
};

/** The card's reads, with the employee's Claude as `claude` says while it is not changed. */
function stub(rights: string[], claude: { current: unknown }) {
  vi.mocked(token).mockResolvedValue("t1");
  const answers: Record<string, () => unknown> = {
    "/v1/me/organisations": () => ({
      platform: false,
      organisations: [coffee],
    }),
    "/v1/orgs/{org_id}/me/access": () => ({
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    }),
    "/v1/orgs/{org_id}/staff": () => [],
    "/v1/orgs/{org_id}/staff/{employee_id}": () => marta,
    "/v1/orgs/{org_id}/points": () => [],
    "/v1/orgs/{org_id}/employees/{employee_id}/claude": () => claude.current,
  };
  return vi.spyOn(client, "GET").mockImplementation((async (path: string) => {
    const answer = answers[path];
    if (answer !== undefined) {
      return { data: answer(), error: undefined, response: new Response() };
    }
    return {
      data: undefined,
      error: { code: "not_found" },
      response: new Response(null, { status: 404 }),
    };
  }) as never);
}

const view = ["org.staff.view"];
const edit = ["org.staff.view", "org.staff.edit"];

test("the card shows the employee's Claude beside the account: since and last used", async () => {
  stub(view, { current: connected });
  renderAt("/orgs/o1/staff/e2", { claude: true });

  await screen.findByText("Connected since 14 Dec 2026");
  screen.getByText("Last used 16 Dec 2026");
  // Disconnect needs staff.edit.
  expect(screen.queryByRole("button", { name: /Disconnect/ })).toBeNull();
});

test("no block while the employee's Claude does not read this organisation", async () => {
  stub(edit, { current: { connected: false } });
  renderAt("/orgs/o1/staff/e2", { claude: true });

  await screen.findByText("marta.v@example.com");
  expect(screen.queryByText(/Connected since/)).toBeNull();
});

test("with staff.edit Disconnect is confirmed, says the employee can connect again, and the block goes", async () => {
  const claude = { current: connected as unknown };
  stub(edit, claude);
  const remove = vi.spyOn(client, "DELETE").mockImplementation((async () => {
    claude.current = { connected: false };
    return {
      data: undefined,
      error: undefined,
      response: new Response(null, { status: 204 }),
    };
  }) as never);
  renderAt("/orgs/o1/staff/e2", { claude: true });

  fireEvent.click(
    await screen.findByRole("button", { name: "Disconnect Claude" }),
  );
  const dialog = await screen.findByRole("dialog");
  within(dialog).getByText("Disconnect Marta Vaitkutė’s Claude?");
  within(dialog).getByText(/can connect again while a role of theirs holds/);
  expect(remove).not.toHaveBeenCalled();
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Disconnect Claude" }),
  );
  await waitFor(() =>
    expect(remove).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/employees/{employee_id}/claude",
      { params: { path: { org_id: "o1", employee_id: "e2" } } },
    ),
  );
  await waitFor(() =>
    expect(screen.queryByText("Connected since 14 Dec 2026")).toBeNull(),
  );
});

test("while the claude flag is off the card does not ask for Claude", async () => {
  const get = stub(edit, { current: connected });
  renderAt("/orgs/o1/staff/e2", { claude: false });

  await screen.findByText("marta.v@example.com");
  expect(screen.queryByText(/Connected since/)).toBeNull();
  expect(get.mock.calls.map((call) => String(call[0]))).not.toContain(
    "/v1/orgs/{org_id}/employees/{employee_id}/claude",
  );
});

test("a Claude used today says so with its time", async () => {
  const now = new Date();
  now.setHours(10, 42, 0, 0);
  const claude = {
    current: { ...connected, last_used_at: now.toISOString() } as unknown,
  };
  stub(view, claude);
  renderAt("/orgs/o1/staff/e2", { claude: true });

  await screen.findByText("Last used today, 10:42");
});

test("a Claude never used says so", async () => {
  stub(view, { current: { connected: true, since: connected.since } });
  renderAt("/orgs/o1/staff/e2", { claude: true });

  await screen.findByText("Not used yet");
});
