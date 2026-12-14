import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router";
import { expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { signOut, token } from "../lib/session";
import { Home } from "./Home";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
}));

function renderHome() {
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <MemoryRouter initialEntries={["/"]}>
        <Routes>
          <Route path="/" element={<Home />} />
          <Route path="/sign-in" element={<p>Sign-in page</p>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function organisations(platform: boolean) {
  return vi.spyOn(client, "GET").mockResolvedValue({
    data: { platform, organisations: [] },
    error: undefined,
    response: new Response(),
  } as never);
}

test("without a session it sends the person to sign in", async () => {
  vi.mocked(token).mockResolvedValue(null);
  const get = organisations(false);

  renderHome();

  await screen.findByText("Sign-in page");
  expect(get).not.toHaveBeenCalled();
});

test("a user with no organisation and no platform role is told to ask for an invitation", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  organisations(false);

  renderHome();

  await screen.findByText(
    "You have access to no organisation yet. Ask your manager for an invitation.",
  );
});

test("a user with a platform role is not told to ask for an invitation", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  organisations(true);

  renderHome();

  await screen.findByRole("button", { name: "Sign out" });
  expect(screen.queryByText(/Ask your manager for an invitation/)).toBeNull();
});

test("the user's menu signs out and returns to the sign-in page", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  vi.mocked(signOut).mockResolvedValue();
  organisations(false);

  renderHome();
  fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));

  await screen.findByText("Sign-in page");
  await waitFor(() => expect(signOut).toHaveBeenCalledTimes(1));
});

test("the user's menu stays when the organisations request fails", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  vi.spyOn(client, "GET").mockResolvedValue({
    data: undefined,
    error: { code: "not_found" },
    response: new Response(null, { status: 404 }),
  } as never);

  renderHome();

  await screen.findByText("Something went wrong.");
  screen.getByRole("button", { name: "Sign out" });
});
