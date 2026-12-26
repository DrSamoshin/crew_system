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
  name: "Northside Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};
const connections = [
  {
    id: "c1",
    application: "Claude",
    since: "2026-12-14T09:00:00Z",
    last_used_at: "2026-12-16T10:42:00Z",
    organisations: [{ id: "o1", name: "Northside Coffee" }],
  },
  {
    id: "c2",
    application: "Claude Code",
    since: "2026-12-16T09:00:00Z",
    organisations: [{ id: "o1", name: "Northside Coffee" }],
  },
];

/** The API paths a stubbed GET was called with. */
function paths(get: ReturnType<typeof stubGet>): string[] {
  return get.mock.calls.map((call) => String(call[0]));
}

function stub(mine: unknown = connections) {
  // null: /v1/me/claude answers 404, claude held in no organisation.
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [{ right: "org.claude.view", via_platform_role: false }],
      points: [],
    },
    ...(mine === null ? {} : { "/v1/me/claude": mine }),
  });
}

test("My Claude says how to connect: three steps and the address with Copy", async () => {
  stub();
  renderAt("/me/claude", { claude: true });

  await screen.findByRole("heading", { name: "Claude" });
  screen.getByText("How to connect");
  screen.getAllByText(
    "In Claude open Settings, Connectors and add a custom connector",
  );
  screen.getAllByText("Sign in here and press Allow");
  const address = screen.getByLabelText<HTMLInputElement>("Address");
  expect(address.value).toBe(`${window.location.origin}/mcp`);
  const write = vi.fn().mockResolvedValue(undefined);
  Object.defineProperty(navigator, "clipboard", {
    value: { writeText: write },
    configurable: true,
  });
  fireEvent.click(
    screen.getAllByRole("button", {
      name: "Copy the address",
    })[0] as HTMLElement,
  );
  await waitFor(() =>
    expect(write).toHaveBeenCalledWith(`${window.location.origin}/mcp`),
  );
  screen.getByText("A connection not used for 30 days ends by itself");
});

test("My Claude lists each connection: application, since, last used and what it reads", async () => {
  stub();
  renderAt("/me/claude", { claude: true });

  await screen.findByText("Claude Code");
  screen.getByText("Since 14 Dec 2026 · last used 16 Dec 2026");
  screen.getByText("Since 16 Dec 2026 · not used yet");
  expect(screen.getAllByText("Reads Northside Coffee")).toHaveLength(2);
});

test("Disconnect is confirmed, then the connection is revoked and the list read again", async () => {
  const get = stub();
  const remove = vi.spyOn(client, "DELETE").mockImplementation((async () => ({
    data: undefined,
    error: undefined,
    response: new Response(null, { status: 204 }),
  })) as never);
  renderAt("/me/claude", { claude: true });

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Disconnect Claude Code" })
    )[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog");
  within(dialog).getByText("Disconnect Claude Code?");
  expect(remove).not.toHaveBeenCalled();
  const reads = paths(get).filter((p) => p === "/v1/me/claude").length;
  fireEvent.click(within(dialog).getByRole("button", { name: "Disconnect" }));
  await waitFor(() =>
    expect(remove).toHaveBeenCalledWith("/v1/me/claude/{connection_id}", {
      params: { path: { connection_id: "c2" } },
    }),
  );
  await waitFor(() =>
    expect(
      paths(get).filter((p) => p === "/v1/me/claude").length,
    ).toBeGreaterThan(reads),
  );
});

test("the user's menu shows Claude to whoever holds it and opens My Claude in this organisation's frame", async () => {
  stub();
  const router = renderAt("/orgs/o1", { claude: true });

  fireEvent.click(await screen.findByRole("button", { name: "Your menu" }));
  fireEvent.click(await screen.findByRole("link", { name: "Claude" }));
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/me/claude"),
  );
  expect(router.state.location.state).toEqual({ orgId: "o1" });
  await screen.findByText("How to connect");
  screen.getAllByText("Northside Coffee");
});

test("without claude in any organisation the menu has no Claude", async () => {
  stub(null);
  renderAt("/orgs/o1", { claude: true });

  fireEvent.click(await screen.findByRole("button", { name: "Your menu" }));
  await screen.findByText("Sign out");
  expect(screen.queryByRole("link", { name: "Claude" })).toBeNull();
});

test("/me/claude opened directly is drawn in the frame of the user's organisation", async () => {
  const get = stub();
  renderAt("/me/claude", { claude: true });

  await screen.findByText("How to connect");
  screen.getAllByText("Northside Coffee");
  expect(
    (get.mock.calls as unknown as [string, unknown][]).some(
      ([p, init]) =>
        p === "/v1/orgs/{org_id}/me/access" &&
        (init as { params: { path: { org_id: string } } }).params.path
          .org_id === "o1",
    ),
  ).toBe(true);
});

test("a connection used today says so with its time", async () => {
  const now = new Date();
  now.setHours(10, 42, 0, 0);
  stub([{ ...connections[0], last_used_at: now.toISOString() }]);
  renderAt("/me/claude", { claude: true });

  await screen.findByText("Since 14 Dec 2026 · last used today, 10:42");
});

test("while the claude flag is off there is no My Claude and no Claude in the menu", async () => {
  const get = stub();
  renderAt("/orgs/o1", { claude: false });

  fireEvent.click(await screen.findByRole("button", { name: "Your menu" }));
  await screen.findByText("Sign out");
  expect(screen.queryByRole("link", { name: "Claude" })).toBeNull();
  expect(paths(get)).not.toContain("/v1/me/claude");
});
