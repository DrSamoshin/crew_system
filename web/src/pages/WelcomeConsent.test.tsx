import { screen } from "@testing-library/react";
import { expect, test, vi } from "vitest";

import { renderAt, stubGet } from "../test/render";

// Both documents written: the consent line shows under the buttons, linking both pages.
vi.mock("../lib/legal", async (original) => ({
  ...(await original<typeof import("../lib/legal")>()),
  consentShown: () => true,
}));

test("once both documents have real text the consent line links both", async () => {
  stubGet({ "/v1/auth/providers": ["google"] });
  renderAt("/sign-in", { design: true });

  await screen.findByRole("link", { name: "Continue with Google" });
  screen.getByText(/By continuing, you agree to the/);
  expect(
    screen.getByRole("link", { name: "Terms of Service" }).getAttribute("href"),
  ).toBe("/terms");
  expect(
    screen.getByRole("link", { name: "Privacy Policy" }).getAttribute("href"),
  ).toBe("/privacy");
});
