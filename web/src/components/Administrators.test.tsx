import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token, userId } from "../lib/session";
import { renderAt, stubGet } from "../test/render";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

afterEach(() => {
  vi.restoreAllMocks();
});

const me = { id: "u1", name: "Olga", email: "olga@example.com" };
const ivan = { id: "u2", name: "Ivan" };
const petr = { id: "u3", name: "Petr", email: "petr@example.com" };

function signedInAs(id: string) {
  vi.mocked(token).mockResolvedValue("t1");
  vi.mocked(userId).mockResolvedValue(id);
}

test("the list of administrators; Remove is offered for others, never for oneself", async () => {
  signedInAs("u1");
  stubGet({
    "/v1/platform/organisations": [],
    "/v1/platform/administrators": [ivan, me],
  });
  const del = vi.spyOn(client, "DELETE").mockImplementation((async () => ({
    data: undefined,
    error: undefined,
    response: new Response(null, { status: 204 }),
  })) as never);

  renderAt("/platform");

  const mine = await screen.findByRole("listitem", { name: "Olga" });
  expect(mine.textContent).toMatch(/olga@example\.com/);
  const other = screen.getByRole("listitem", { name: "Ivan" });
  await within(other).findByRole("button", { name: "Remove" });
  expect(within(mine).queryByRole("button", { name: "Remove" })).toBeNull();

  fireEvent.click(within(other).getByRole("button", { name: "Remove" }));
  await waitFor(() => {
    expect(del).toHaveBeenCalledWith("/v1/platform/administrators/{user_id}", {
      params: { path: { user_id: "u2" } },
    });
  });
});

test("Remove is not offered for the last administrator", async () => {
  signedInAs("u9");
  stubGet({
    "/v1/platform/organisations": [],
    "/v1/platform/administrators": [me],
  });

  renderAt("/platform");

  const only = await screen.findByRole("listitem", { name: "Olga" });
  await waitFor(() => {
    expect(userId).toHaveBeenCalled();
  });
  expect(within(only).queryByRole("button", { name: "Remove" })).toBeNull();
});

test("Appoint searches users by name or email", async () => {
  signedInAs("u1");
  const get = stubGet({
    "/v1/platform/organisations": [],
    "/v1/platform/administrators": [me],
    "/v1/platform/users": [me, petr],
  });
  const post = vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: petr,
    error: undefined,
    response: new Response(null, { status: 201 }),
  })) as never);

  renderAt("/platform");

  fireEvent.change(
    await screen.findByRole("searchbox", {
      name: "Search users by name or email",
    }),
    { target: { value: "petr@" } },
  );
  const found = await screen.findByRole("listitem", { name: "Petr" });
  expect(get).toHaveBeenCalledWith("/v1/platform/users", {
    params: { query: { search: "petr@" } },
  });
  // An administrator already is not offered again.
  expect(screen.getAllByRole("listitem", { name: "Olga" }).length).toBe(1);

  fireEvent.click(within(found).getByRole("button", { name: "Appoint" }));
  await waitFor(() => {
    expect(post).toHaveBeenCalledWith("/v1/platform/administrators", {
      body: { user_id: "u3" },
    });
  });
});

test("without admins.view the section is not shown", async () => {
  signedInAs("u1");
  const get = stubGet({ "/v1/platform/organisations": [] });

  renderAt("/platform");

  await waitFor(() => {
    expect(get).toHaveBeenCalledWith("/v1/platform/administrators");
  });
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(screen.queryByText("Administrators")).toBeNull();
});
