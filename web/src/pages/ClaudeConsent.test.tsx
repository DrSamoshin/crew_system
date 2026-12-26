import { fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { STORAGE_KEY } from "../lib/language";
import { signOut, token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { browser } from "./ClaudeConsent";
import { returnTo } from "./SignIn";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

afterEach(() => {
  vi.restoreAllMocks();
  window.localStorage.clear();
});

const query =
  "client_id=https%3A%2F%2Fclaude.ai%2Foauth%2Fclaude-client-metadata" +
  "&redirect_uri=https%3A%2F%2Fclaude.ai%2Fapi%2Fmcp%2Fauth_callback&response_type=code" +
  "&code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM&code_challenge_method=S256&state=st-1";
const page = `/oauth/authorize?${query}`;
const request = {
  client_id: "https://claude.ai/oauth/claude-client-metadata",
  redirect_uri: "https://claude.ai/api/mcp/auth_callback",
  response_type: "code",
  code_challenge: "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
  code_challenge_method: "S256",
  state: "st-1",
};
const consent = {
  application: "Claude",
  return_host: "claude.ai",
  user_name: "Tomas Paulauskas",
  organisations: [{ id: "o1", name: "Northside Coffee" }],
};

function stubPost(redirect: string) {
  return vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: { redirect },
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);
}

test("a user not signed in signs in first and comes back to the page", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({ "/v1/auth/providers": ["google"] });
  const router = renderAt(page, { claude: true });

  const google = await screen.findByRole("link", {
    name: "Continue with Google",
  });
  expect(router.state.location.pathname).toBe("/sign-in");
  expect(google.getAttribute("href")).toBe(
    `/v1/auth/google?return_to=${encodeURIComponent(page)}`,
  );
});

test("a sign-in that failed is shown on sign-in, which comes back to the page without it", async () => {
  vi.mocked(token).mockResolvedValue(null);
  stubGet({ "/v1/auth/providers": ["google"] });
  renderAt(`${page}&error=sign_in_not_confirmed`, { claude: true });

  const google = await screen.findByRole("link", {
    name: "Continue with Google",
  });
  expect(google.getAttribute("href")).toBe(
    `/v1/auth/google?return_to=${encodeURIComponent(page)}`,
  );
  expect(screen.getAllByRole("alert").length).toBeGreaterThan(0);
});

test("the page names the application, where it returns, the user and what it will read", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({ "/v1/claude/consent": consent });
  renderAt(page, { claude: true });

  await screen.findByRole("heading", { name: "Let Claude read your data?" });
  screen.getByText("Claude asks to connect and returns to claude.ai");
  screen.getByText("Tomas Paulauskas");
  screen.getByText("TP");
  screen.getByRole("button", { name: "Not you?" });
  screen.getByText("It will read");
  screen.getByText("Northside Coffee");
  screen.getByText(
    "Everything you see there: schedule, employees, calendars and pay",
  );
  screen.getByText("It cannot change anything");
  screen.getByRole("button", { name: "Allow" });
  screen.getByRole("button", { name: "Cancel" });
  screen.getByText("Disconnect at any time in your menu, Claude");
  expect(get).toHaveBeenCalledWith("/v1/claude/consent", {
    params: {
      query: {
        client_id: request.client_id,
        redirect_uri: request.redirect_uri,
        response_type: request.response_type,
        code_challenge: request.code_challenge,
        code_challenge_method: request.code_challenge_method,
      },
    },
  });
});

test("Allow returns to the application with the server's address", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({ "/v1/claude/consent": consent });
  const back = "https://claude.ai/api/mcp/auth_callback?code=c1&state=st-1";
  const post = stubPost(back);
  const go = vi.spyOn(browser, "go").mockImplementation(() => {});
  renderAt(page, { claude: true });

  fireEvent.click(await screen.findByRole("button", { name: "Allow" }));
  await vi.waitFor(() => expect(go).toHaveBeenCalledWith(back));
  expect(post).toHaveBeenCalledWith("/v1/claude/consent/allow", {
    body: request,
  });
});

test("Cancel returns to the application with the refusal", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({ "/v1/claude/consent": consent });
  const back =
    "https://claude.ai/api/mcp/auth_callback?error=access_denied&state=st-1";
  const post = stubPost(back);
  const go = vi.spyOn(browser, "go").mockImplementation(() => {});
  renderAt(page, { claude: true });

  fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));
  await vi.waitFor(() => expect(go).toHaveBeenCalledWith(back));
  expect(post).toHaveBeenCalledWith("/v1/claude/consent/cancel", {
    body: {
      client_id: request.client_id,
      redirect_uri: request.redirect_uri,
      state: "st-1",
    },
  });
});

test("with claude in no organisation the page says to ask the owner and offers no Allow", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({ "/v1/claude/consent": { ...consent, organisations: [] } });
  renderAt(page, { claude: true });

  await screen.findByText(
    "You do not hold the Claude right in any organisation. Ask the owner for it.",
  );
  expect(screen.queryByRole("button", { name: "Allow" })).toBeNull();
  expect(screen.queryByText("It will read")).toBeNull();
  screen.getByRole("button", { name: "Cancel" });
});

test.each([
  [
    "claude_unknown_application",
    "This application is not known to Crew System, so it cannot connect.",
  ],
  [
    "claude_unknown_return_address",
    "This application asked to return to an address it has not declared, so it cannot connect.",
  ],
  [
    "claude_authorisation_request",
    "The connection request is not complete. Start connecting again in Claude.",
  ],
])(
  "a request refused with %s is shown on the page and never goes back",
  async (code, text) => {
    vi.mocked(token).mockResolvedValue("t1");
    vi.spyOn(client, "GET").mockImplementation((async () => ({
      data: undefined,
      error: { code },
      response: new Response(null, { status: 422 }),
    })) as never);
    const post = vi.spyOn(client, "POST");
    const go = vi.spyOn(browser, "go").mockImplementation(() => {});
    renderAt(page, { claude: true });

    await screen.findByRole("heading", { name: "Claude cannot connect" });
    screen.getByText(text);
    expect(screen.queryByRole("button", { name: "Allow" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Cancel" })).toBeNull();
    expect(post).not.toHaveBeenCalled();
    expect(go).not.toHaveBeenCalled();
  },
);

test("Not you? signs out and asks again: sign-in comes back to the page", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  vi.mocked(signOut).mockResolvedValue();
  stubGet({ "/v1/claude/consent": consent });
  const router = renderAt(page, { claude: true });

  fireEvent.click(await screen.findByRole("button", { name: "Not you?" }));
  await vi.waitFor(() =>
    expect(router.state.location.pathname).toBe("/sign-in"),
  );
  expect(signOut).toHaveBeenCalled();
  expect(router.state.location.search).toBe(
    `?return_to=${encodeURIComponent(page)}`,
  );
});

test("the page speaks Russian", async () => {
  window.localStorage.setItem(STORAGE_KEY, "ru");
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({ "/v1/claude/consent": consent });
  renderAt(page, { claude: true });

  await screen.findByRole("heading", {
    name: "Разрешить Claude читать ваши данные?",
  });
  screen.getByRole("button", { name: "Разрешить" });
  screen.getByRole("button", { name: "Отмена" });
  screen.getByText("Ничего не может изменить");
});

test("without the claude feature there is no consent page", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({ "/v1/claude/consent": consent });
  renderAt(page, { claude: false });

  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(screen.queryByText("Let Claude read your data?")).toBeNull();
  expect(get).not.toHaveBeenCalledWith("/v1/claude/consent", expect.anything());
});

test("sign-in comes back only to the consent page with a plain query", () => {
  expect(returnTo(page)).toBe(page);
  expect(returnTo("/oauth/authorize")).toBe("/");
  expect(returnTo("/oauth/authorize?a=1#x")).toBe("/");
  expect(returnTo("/oauth/authorize?a=1 b")).toBe("/");
  expect(returnTo("/oauth/authorize?a=\\x")).toBe("/");
  expect(returnTo("//evil.example/oauth/authorize?a=1")).toBe("/");
  expect(returnTo(`/oauth/authorize?a=${"x".repeat(2048)}`)).toBe("/");
});
