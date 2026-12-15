import { screen } from "@testing-library/react";
import { expect, test } from "vitest";

import { renderAt, stubGet } from "../test/render";

const providers = "/v1/auth/providers";

test("shows Google and Apple when both are on, and no other way in", async () => {
  stubGet({ [providers]: ["google", "apple"] });
  renderAt("/sign-in");

  const links = await screen.findAllByRole("link");
  expect(links.map((l) => l.textContent)).toEqual([
    "Sign in with Google",
    "Sign in with Apple",
  ]);
  expect(links.map((l) => l.getAttribute("href"))).toEqual([
    "/v1/auth/google?return_to=%2F",
    "/v1/auth/apple?return_to=%2F",
  ]);
  expect(screen.queryByRole("textbox")).toBeNull();
});

test("shows only the providers that are on", async () => {
  stubGet({ [providers]: ["google"] });
  renderAt("/sign-in");

  const links = await screen.findAllByRole("link");
  expect(links.map((l) => l.textContent)).toEqual(["Sign in with Google"]);
});

test("returns to an invitation page after signing in", async () => {
  stubGet({ [providers]: ["google", "apple"] });
  renderAt("/sign-in?return_to=/invite/abc123");

  expect(
    (
      await screen.findByRole("link", { name: "Sign in with Google" })
    ).getAttribute("href"),
  ).toBe("/v1/auth/google?return_to=%2Finvite%2Fabc123");
});

test("ignores a return page outside the allowed list", async () => {
  stubGet({ [providers]: ["google", "apple"] });
  renderAt("/sign-in?return_to=https://evil.example/");

  expect(
    (
      await screen.findByRole("link", { name: "Sign in with Apple" })
    ).getAttribute("href"),
  ).toBe("/v1/auth/apple?return_to=%2F");
});
