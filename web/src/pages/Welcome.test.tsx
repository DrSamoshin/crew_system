import { fireEvent, screen, within } from "@testing-library/react";
import { expect, test, vi } from "vitest";

import { consentShown, PLACEHOLDER } from "../lib/legal";
import { blocks } from "../lib/markdown";
import { signOut, token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
}));

const design = { design: true };
const providers = "/v1/auth/providers";

test("sign-in shows a button for each provider that is on, and no other way in", async () => {
  stubGet({ [providers]: ["google", "apple"] });
  renderAt("/sign-in?return_to=/invite/abc123", design);

  screen.getByRole("heading", { name: "Sign in to Crew" });
  const google = await screen.findByRole("link", {
    name: "Continue with Google",
  });
  expect(google.getAttribute("href")).toBe(
    "/v1/auth/google?return_to=%2Finvite%2Fabc123",
  );
  expect(
    screen
      .getByRole("link", { name: "Continue with Apple" })
      .getAttribute("href"),
  ).toBe("/v1/auth/apple?return_to=%2Finvite%2Fabc123");
  expect(screen.queryByRole("textbox")).toBeNull();
  // No line to the contact form in this release.
  expect(screen.queryByText(/Contact us/)).toBeNull();
});

test("sign-in shows only the providers that are on", async () => {
  stubGet({ [providers]: ["google"] });
  renderAt("/sign-in", design);

  await screen.findByRole("link", { name: "Continue with Google" });
  expect(
    screen.queryByRole("link", { name: "Continue with Apple" }),
  ).toBeNull();
});

test("no consent line while either document holds the placeholder", async () => {
  stubGet({ [providers]: ["google", "apple"] });
  renderAt("/sign-in", design);

  await screen.findByRole("link", { name: "Continue with Google" });
  expect(screen.queryByText(/By continuing/)).toBeNull();
  expect(screen.queryByRole("link", { name: "Terms of Service" })).toBeNull();

  expect(consentShown({ terms: PLACEHOLDER, privacy: PLACEHOLDER })).toBe(
    false,
  );
  expect(
    consentShown({ terms: "# Terms\n\nReal.", privacy: PLACEHOLDER + "\n" }),
  ).toBe(false);
  expect(
    consentShown({ terms: "# Terms\n\nReal.", privacy: "# Privacy\n\nReal." }),
  ).toBe(true);
});

test("the Terms of Service and the Privacy Policy are public pages with their text", () => {
  renderAt("/terms", design);
  screen.getByRole("heading", { name: "Terms of Service" });
  screen.getByText(PLACEHOLDER);
  expect(
    screen
      .getByRole("link", { name: "‹ Back to sign-in" })
      .getAttribute("href"),
  ).toBe("/sign-in");
});

test("the Privacy Policy is public", () => {
  renderAt("/privacy", design);
  screen.getByRole("heading", { name: "Privacy Policy" });
  screen.getByText(PLACEHOLDER);
});

test("without the design the documents have no pages yet", () => {
  stubGet({});
  renderAt("/terms");
  expect(
    screen.queryByRole("heading", { name: "Terms of Service" }),
  ).toBeNull();
});

test("Markdown: headings, paragraphs and lists, never HTML", () => {
  expect(
    blocks("# 1. Who we are\n\nOne\nline.\n\n- a\n- b\n\n<b>x</b>"),
  ).toEqual([
    { kind: "heading", level: 1, text: "1. Who we are" },
    { kind: "paragraph", text: "One line." },
    { kind: "list", items: ["a", "b"] },
    { kind: "paragraph", text: "<b>x</b>" },
  ]);
});

const coffee = {
  id: "o1",
  name: "Coffee on Mira",
  active: true,
  employee: true,
  roles: ["Manager", "Barista"],
};
const bakery = {
  id: "o2",
  name: "Bakery",
  active: false,
  employee: false,
  roles: [],
};

test("an employee chooses among their organisations, each with their roles", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": {
      platform: false,
      organisations: [
        coffee,
        { ...bakery, active: true, employee: true, roles: ["Baker"] },
      ],
    },
  });
  renderAt("/orgs", design);

  const link = await screen.findByRole("link", { name: /Coffee on Mira/ });
  expect(link.getAttribute("href")).toBe("/orgs/o1");
  expect(link.textContent).toMatch(/Manager, Barista/);
  screen.getByRole("link", { name: /Bakery.*Baker/ });
  screen.getByText("You can switch later from the top bar");
  expect(screen.queryByRole("searchbox")).toBeNull();
});

test("an administrator sees every organisation with a search, theirs first", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: true, organisations: [coffee, bakery] },
  });
  renderAt("/orgs", design);

  const yours = (await screen.findByRole("heading", { name: "Yours" }))
    .parentElement as HTMLElement;
  within(yours).getByRole("link", { name: /Coffee on Mira.*Manager, Barista/ });
  const others = screen.getByRole("heading", { name: "Other organisations" })
    .parentElement as HTMLElement;
  within(others).getByRole("link", {
    name: /Bakery.*You enter as the platform/,
  });
  screen.getByText("Every organisation of the platform");
  screen.getByRole("searchbox", { name: "Search organisations" });
});

test("a user with no organisation is told to ask their manager for an invitation", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  vi.mocked(signOut).mockResolvedValue(undefined);
  stubGet({ "/v1/me/organisations": { platform: false, organisations: [] } });
  const router = renderAt("/", design);

  await screen.findByRole("heading", { name: "No organisation yet" });
  screen.getByText(/Ask your manager for an invitation/);
  fireEvent.click(
    screen.getByRole("button", { name: "Sign in with another account" }),
  );
  await vi.waitFor(() =>
    expect(router.state.location.pathname).toBe("/sign-in"),
  );
  expect(signOut).toHaveBeenCalled();
});

test("with me_email the no-access page names the account by its email, without the provider", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [] },
    "/v1/me": {
      id: "u1",
      display_name: "Anna Petraite",
      email: "anna.petraite@example.com",
    },
  });
  renderAt("/", { ...design, meEmail: true });

  await screen.findByText("anna.petraite@example.com");
  screen.getByText("Signed in as");
  expect(screen.queryByText(/Google|Apple/)).toBeNull();
});

test("with me_email and no email in the answer the no-access page has no account line", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/me/organisations": { platform: false, organisations: [] },
    "/v1/me": { id: "u1", display_name: "Anna Petraite" },
  });
  renderAt("/", { ...design, meEmail: true });

  await screen.findByRole("heading", { name: "No organisation yet" });
  await vi.waitFor(() => expect(get).toHaveBeenCalledWith("/v1/me"));
  // Let the answer arrive and render before checking the line stays away.
  await Promise.all(get.mock.results.map((r) => r.value));
  await screen.findByRole("heading", { name: "No organisation yet" });
  expect(screen.queryByText("Signed in as")).toBeNull();
});

test("without me_email the no-access page is as before and does not ask for the email", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/me/organisations": { platform: false, organisations: [] },
    "/v1/me": {
      id: "u1",
      display_name: "Anna Petraite",
      email: "anna.petraite@example.com",
    },
  });
  renderAt("/", { ...design, meEmail: false });

  await screen.findByRole("heading", { name: "No organisation yet" });
  expect(screen.queryByText("Signed in as")).toBeNull();
  expect(screen.queryByText("anna.petraite@example.com")).toBeNull();
  expect(get).not.toHaveBeenCalledWith("/v1/me");
});

test("an administrator's search that finds nothing says so", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  vi.spyOn(
    await import("../lib/client").then((m) => m.client),
    "GET",
  ).mockImplementation((async (
    _path: string,
    init?: { params?: { query?: { search?: string } } },
  ) => ({
    data: {
      platform: true,
      organisations: init?.params?.query?.search ? [] : [coffee, bakery],
    },
    error: undefined,
    response: new Response(),
  })) as never);
  renderAt("/orgs", design);

  fireEvent.change(
    await screen.findByRole("searchbox", { name: "Search organisations" }),
    { target: { value: "zzz" } },
  );
  await screen.findByText("No organisation found");
});
