import { fireEvent, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

beforeEach(() => {
  window.localStorage.clear();
  vi.mocked(token).mockResolvedValue(null);
});

afterEach(() => {
  vi.restoreAllMocks();
});

const providers = "/v1/auth/providers";
const on = { design: true, languages: true };

test("a failed sign-in shows its sentence above the buttons, and the buttons stay", async () => {
  stubGet({ [providers]: ["google", "apple"] });
  renderAt("/sign-in?error=sign_in_expired", on);

  const alert = await screen.findByRole("alert");
  within(alert).getByText("That sign-in expired");
  within(alert).getByText("It took longer than 10 minutes. Try again.");
  await screen.findByRole("link", { name: "Continue with Google" });
  screen.getByRole("link", { name: "Continue with Apple" });
});

test("the sentence follows the language", async () => {
  stubGet({ [providers]: ["google"] });
  renderAt("/sign-in?error=sign_in_not_confirmed", on);

  const alert = await screen.findByRole("alert");
  within(alert).getByText(
    "Google or Apple did not confirm the sign-in. Try again.",
  );
  fireEvent.click(screen.getByRole("button", { name: "Русский" }));
  within(await screen.findByRole("alert")).getByText(
    "Google или Apple не подтвердил вход. Попробуйте ещё раз.",
  );
});

test("an unknown code shows Something went wrong", async () => {
  stubGet({ [providers]: ["google"] });
  renderAt("/sign-in?error=no_such_code", on);

  within(await screen.findByRole("alert")).getByText("Something went wrong");
});

test("an invitation's failed sign-in shows on the invitation page", async () => {
  stubGet({
    [providers]: ["google"],
    "/v1/invitations/{code}": {
      status: "valid",
      organisation: "Northside Coffee",
      employee: "Anna Petrova",
    },
  });
  renderAt("/invite/K7Q2M9XW4H?error=sign_in_expired", on);

  within(await screen.findByRole("alert")).getByText("That sign-in expired");
});

test("with the languages feature off no failure is shown", async () => {
  stubGet({ [providers]: ["google"] });
  renderAt("/sign-in?error=sign_in_expired", { design: true });

  await screen.findByRole("link", { name: "Continue with Google" });
  expect(screen.queryByRole("alert")).toBeNull();
});

test("an invitation refused with a code shows its failure", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/invitations/{code}": {
      status: "valid",
      organisation: "Northside Coffee",
      employee: "Anna Petrova",
    },
  });
  vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: undefined,
    error: { code: "invitation_expired" },
    response: new Response(null, { status: 409 }),
  })) as never);
  renderAt("/invite/K7Q2M9XW4H", on);

  await screen.findByRole("heading", { name: "This invitation has expired" });
});
