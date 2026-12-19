import { fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { signOut, token } from "../lib/session";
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
const invitation = "/v1/invitations/{code}";
const registration = "/v1/registration-invitations/{code}";
const providers = "/v1/auth/providers";
const valid = {
  status: "valid",
  organisation: "Northside Coffee",
  employee: "Anna Petrova",
};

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

test("an invitation before signing in says where it leads, with the sign-in buttons coming back", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({ [invitation]: valid, [providers]: ["google", "apple"] });
  renderAt("/invite/K7Q2M9XW4H", design);

  await screen.findByRole("heading", { name: "Join Northside Coffee" });
  screen.getByText(/Northside Coffee invites you as Anna Petrova\./);
  const google = await screen.findByRole("link", {
    name: "Continue with Google",
  });
  expect(google.getAttribute("href")).toBe(
    "/v1/auth/google?return_to=%2Finvite%2FK7Q2M9XW4H",
  );
  screen.getByRole("link", { name: "Continue with Apple" });
});

test("after signing in the account is linked, then the user lands as after an ordinary sign-in", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    [invitation]: valid,
    "/v1/me/organisations": { platform: false, organisations: [] },
  });
  let answer: (v: unknown) => void = () => {};
  const post = vi.spyOn(client, "POST").mockImplementation(
    (() =>
      new Promise((resolve) => {
        answer = resolve;
      })) as never,
  );
  const router = renderAt("/invite/K7Q2M9XW4H", design);

  await screen.findByText("Linking your account…");
  screen.getByText("Northside Coffee will open in a moment");
  expect(post).toHaveBeenCalledTimes(1);
  answer({
    data: { id: "o1" },
    error: undefined,
    response: new Response(null, { status: 200 }),
  });
  await vi.waitFor(() => expect(router.state.location.pathname).toBe("/"));
});

test.each([
  ["expired", "This invitation has expired", /Invitations work for 7 days/],
  ["used", "This invitation has been used", /If it was you, just sign in/],
  ["revoked", "This invitation was withdrawn", /Your manager cancelled it/],
  [
    "deactivated",
    "This organisation is not available",
    /It can’t be joined at the moment/,
  ],
  ["linked", "Already linked to an account", /already has an account/],
])(
  "an invitation that is %s says so plainly, with Go to sign-in",
  async (status, title, body) => {
    vi.mocked(token).mockResolvedValue(null);
    stubGet({ [invitation]: { ...valid, status } });
    renderAt("/invite/K7Q2M9XW4H", design);

    await screen.findByRole("heading", { name: title });
    screen.getByText(body);
    expect(screen.queryByText(/Northside Coffee/)).toBeNull();
    expect(
      screen.getByRole("link", { name: "Go to sign-in" }).getAttribute("href"),
    ).toBe("/sign-in");
  },
);

test("an unknown invitation code says the link doesn't work", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({});
  renderAt("/invite/NOPE", design);

  await screen.findByRole("heading", { name: "This link doesn’t work" });
  screen.getByText(/ask your manager for a new one/);
});

test("an account that is another employee is offered to sign in with another account", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  vi.mocked(signOut).mockResolvedValue(undefined);
  stubGet({ [invitation]: valid });
  stubPost(409, { status: "other_employee" });
  const router = renderAt("/invite/K7Q2M9XW4H", design);

  await screen.findByRole("heading", {
    name: "This account is already in the organisation",
  });
  fireEvent.click(
    screen.getByRole("button", { name: "Sign in with another account" }),
  );
  await vi.waitFor(() =>
    expect(router.state.location.pathname).toBe("/invite/K7Q2M9XW4H"),
  );
  expect(signOut).toHaveBeenCalled();
});

test("a registration invitation before signing in invites to create the organisation", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({ [registration]: { status: "valid" }, [providers]: ["google"] });
  renderAt("/register/VALIDCODE", design);

  await screen.findByRole("heading", { name: "Create your organisation" });
  screen.getByText(/you will be its owner/);
  expect(
    (
      await screen.findByRole("link", { name: "Continue with Google" })
    ).getAttribute("href"),
  ).toBe("/v1/auth/google?return_to=%2Fregister%2FVALIDCODE");
});

test("after signing in, one field and Create organisation; the owner lands in Points", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({ [registration]: { status: "valid" } });
  const post = stubPost(201, { id: "o9", name: "Northside Coffee" });
  const router = renderAt("/register/VALIDCODE", design);

  await screen.findByRole("heading", { name: "Name your organisation" });
  screen.getByText("Up to 100 characters. Employees see this name.");
  const create = screen.getByRole("button", { name: "Create organisation" });
  expect((create as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(screen.getByLabelText("Organisation name"), {
    target: { value: " Northside Coffee " },
  });
  fireEvent.click(create);
  await vi.waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o9/points"),
  );
  expect(post).toHaveBeenCalledWith(
    "/v1/registration-invitations/{code}/accept",
    {
      params: { path: { code: "VALIDCODE" } },
      body: { name: "Northside Coffee" },
    },
  );
});

test("a rejected name is told under the field", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({ [registration]: { status: "valid" } });
  stubPost(400, { code: "invalid" });
  renderAt("/register/VALIDCODE", design);

  fireEvent.change(await screen.findByLabelText("Organisation name"), {
    target: { value: "Northside Coffee" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Create organisation" }));
  await screen.findByText("Enter a name of up to 100 characters.");
});

test.each([
  ["expired", "This invitation has expired", /work for 14 days/],
  ["used", "This invitation has been used", /already been created with it/],
  ["revoked", "This invitation was withdrawn", /Ask the Crew team/],
])(
  "a registration invitation that is %s sends the person to the Crew team",
  async (status, title, body) => {
    vi.mocked(token).mockResolvedValue(null);
    stubGet({ [registration]: { status } });
    renderAt("/register/OLDCODE", design);

    await screen.findByRole("heading", { name: title });
    screen.getByText(body);
    expect(
      screen.getByRole("link", { name: "Go to sign-in" }).getAttribute("href"),
    ).toBe("/sign-in");
  },
);

test("an unknown registration code says the link doesn't work", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({});
  renderAt("/register/NOPE", design);

  await screen.findByRole("heading", { name: "This link doesn’t work" });
  screen.getByText(/ask the Crew team for a new one/);
});

test("a registration that fails as it is created shows that failure", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({ [registration]: { status: "valid" } });
  stubPost(409, { status: "used" });
  renderAt("/register/VALIDCODE", design);

  fireEvent.change(await screen.findByLabelText("Organisation name"), {
    target: { value: "Northside Coffee" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Create organisation" }));
  await screen.findByRole("heading", { name: "This invitation has been used" });
});

test("without design the invitation page is as before", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({ [invitation]: valid });
  renderAt("/invite/K7Q2M9XW4H");

  await screen.findByText("Northside Coffee invites you as Anna Petrova");
  expect(screen.queryByRole("heading", { name: /Join/ })).toBeNull();
});

test("without design the registration page is as before", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({ [registration]: { status: "valid" } });
  renderAt("/register/VALIDCODE");

  await screen.findByRole("heading", { name: "Create an organisation" });
  expect(
    screen.queryByRole("heading", { name: "Create your organisation" }),
  ).toBeNull();
});
