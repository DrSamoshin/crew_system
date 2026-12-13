import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { test, vi } from "vitest";

import { App } from "./App";
import { client } from "./lib/client";

// The example test: it renders a component against a stubbed API, so the test job fails
// on a broken setup instead of passing with no tests.
test("shows the version the API reports", async () => {
  vi.spyOn(client, "GET").mockResolvedValue({
    data: { sha: "abc1234" },
    error: undefined,
    response: new Response(),
  } as never);

  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <App />
    </QueryClientProvider>,
  );

  // getBy and findBy fail the test when the element is missing.
  screen.getByRole("heading", { name: "Crew System" });
  await screen.findByText("Version: abc1234");
});
