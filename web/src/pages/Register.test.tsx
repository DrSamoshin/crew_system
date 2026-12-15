import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
}));

afterEach(() => {
  vi.restoreAllMocks();
});

const invitation = "/v1/registration-invitations/{code}";

function stubPost(status: number, body: unknown) {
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

test("before signing in the page invites to create an organisation, with the sign-in buttons", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({
    [invitation]: { status: "valid" },
    "/v1/auth/providers": ["google", "apple"],
  });

  renderAt("/register/K7Q2M9XW4H");

  await screen.findByText(/invited to create your organisation/);
  const links = await screen.findAllByRole("link");
  expect(links.map((l) => l.getAttribute("href"))).toEqual([
    "/v1/auth/google?return_to=%2Fregister%2FK7Q2M9XW4H",
    "/v1/auth/apple?return_to=%2Fregister%2FK7Q2M9XW4H",
  ]);
  expect(screen.queryByRole("textbox")).toBeNull();
});

test("after signing in one field and Create; the owner lands in the Organisation section", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({ [invitation]: { status: "valid" } });
  const post = stubPost(201, { id: "o9", name: "Coffee on Mira" });

  const router = renderAt("/register/K7Q2M9XW4H");

  const name = await screen.findByRole("textbox", {
    name: "Organisation name",
  });
  expect(screen.getAllByRole("textbox")).toHaveLength(1);
  fireEvent.change(name, { target: { value: " Coffee on Mira " } });
  fireEvent.click(screen.getByRole("button", { name: "Create" }));

  await waitFor(() => {
    expect(router.state.location.pathname).toBe("/orgs/o9/points");
  });
  expect(post).toHaveBeenCalledWith(
    "/v1/registration-invitations/{code}/accept",
    {
      params: { path: { code: "K7Q2M9XW4H" } },
      body: { name: "Coffee on Mira" },
    },
  );
});

test.each([
  ["expired", /Ask for a new invitation/],
  ["used", /has been used/],
  ["revoked", /withdrawn/],
])("a %s invitation has its own plain message", async (status, message) => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({ [invitation]: { status } });

  renderAt("/register/K7Q2M9XW4H");

  await screen.findByText(message);
  expect(screen.queryByRole("link")).toBeNull();
});

test("an invitation used up while the name is typed says so", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({ [invitation]: { status: "valid" } });
  stubPost(409, { status: "used" });

  renderAt("/register/K7Q2M9XW4H");

  fireEvent.change(
    await screen.findByRole("textbox", { name: "Organisation name" }),
    { target: { value: "Coffee" } },
  );
  fireEvent.click(screen.getByRole("button", { name: "Create" }));

  await screen.findByText(/has been used/);
  expect(screen.queryByRole("textbox")).toBeNull();
});

test("an unknown code says the link is not valid", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({});

  renderAt("/register/NOPE");

  await screen.findByText(/link is not valid/);
});
