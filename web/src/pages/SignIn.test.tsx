import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { expect, test } from "vitest";

import { SignIn } from "./SignIn";

function renderAt(url: string) {
  render(
    <MemoryRouter initialEntries={[url]}>
      <SignIn />
    </MemoryRouter>,
  );
}

test("shows Google and Apple and no other way in", () => {
  renderAt("/sign-in");

  const links = screen.getAllByRole("link");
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

test("returns to an invitation page after signing in", () => {
  renderAt("/sign-in?return_to=/invite/abc123");

  expect(
    screen
      .getByRole("link", { name: "Sign in with Google" })
      .getAttribute("href"),
  ).toBe("/v1/auth/google?return_to=%2Finvite%2Fabc123");
});

test("ignores a return page outside the allowed list", () => {
  renderAt("/sign-in?return_to=https://evil.example/");

  expect(
    screen
      .getByRole("link", { name: "Sign in with Apple" })
      .getAttribute("href"),
  ).toBe("/v1/auth/apple?return_to=%2F");
});
