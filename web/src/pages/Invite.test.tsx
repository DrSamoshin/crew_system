import { screen, waitFor } from "@testing-library/react";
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

const invitation = "/v1/invitations/{code}";
const valid = {
  status: "valid",
  organisation: "Coffee on Mira",
  employee: "Anna Petrova",
};

function stubAccept(status: number, body: unknown) {
  return vi.spyOn(client, "POST").mockImplementation((async () =>
    status < 300
      ? {
          data: body,
          error: undefined,
          response: new Response(null, { status }),
        }
      : {
          data: undefined,
          error: body,
          response: new Response(null, { status }),
        }) as never);
}

test("before signing in it says where it leads, with the providers that are on", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({ [invitation]: valid, "/v1/auth/providers": ["google", "apple"] });

  renderAt("/invite/K7Q2M9XW4H");

  await screen.findByText("Coffee on Mira invites you as Anna Petrova");
  expect(
    (await screen.findAllByRole("link")).map((l) => l.getAttribute("href")),
  ).toEqual([
    "/v1/auth/google?return_to=%2Finvite%2FK7Q2M9XW4H",
    "/v1/auth/apple?return_to=%2Finvite%2FK7Q2M9XW4H",
  ]);
});

test("before signing in it shows only the providers that are on", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({ [invitation]: valid, "/v1/auth/providers": ["google"] });

  renderAt("/invite/K7Q2M9XW4H");

  expect(
    (await screen.findAllByRole("link")).map((l) => l.textContent),
  ).toEqual(["Sign in with Google"]);
});

test("after signing in the user is linked and lands as after an ordinary sign-in", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    [invitation]: valid,
    "/v1/me/organisations": {
      platform: false,
      organisations: [
        {
          id: "o1",
          name: "Coffee on Mira",
          active: true,
          employee: true,
          roles: ["Barista"],
        },
      ],
    },
  });
  const post = stubAccept(200, { org_id: "o1", employee_id: "e1" });

  const router = renderAt("/invite/K7Q2M9XW4H");

  await waitFor(() => {
    expect(router.state.location.pathname).toBe("/orgs/o1");
  });
  expect(post).toHaveBeenCalledTimes(1);
  expect(post).toHaveBeenCalledWith("/v1/invitations/{code}/accept", {
    params: { path: { code: "K7Q2M9XW4H" } },
  });
});

test.each([
  ["expired", /Ask for a new invitation/],
  ["used", /has been used/],
  ["linked", /already linked/],
])("a %s invitation says so before signing in", async (status, message) => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({ [invitation]: { status } });

  renderAt("/invite/K7Q2M9XW4H");

  await screen.findByText(message);
  expect(screen.queryByRole("link")).toBeNull();
});

test.each([
  ["other_employee", /Sign in with another account or ask the manager/],
  ["expired", /Ask for a new invitation/],
  ["used", /has been used/],
  ["linked", /already linked/],
])("accepting refused as %s says so", async (status, message) => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({ [invitation]: valid });
  stubAccept(409, { status });

  renderAt("/invite/K7Q2M9XW4H");

  await screen.findByText(message);
});
