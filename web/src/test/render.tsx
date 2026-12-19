import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { vi } from "vitest";

import { client } from "../lib/client";
import { type Flags, routes } from "../routes";

/**
 * Renders the pages at `path` with every released or tested feature turned on, and `flags` over
 * them; returns the router.
 */
export function renderAt(path: string, flags: Partial<Flags> = {}) {
  const router = createMemoryRouter(
    routes({
      signIn: true,
      orgs: true,
      platformAdmin: true,
      points: true,
      settings: true,
      roles: true,
      staff: true,
      shifts: true,
      payroll: true,
      calendar: true,
      absences: true,
      payrollParts: true,
      // Released (#321), but the screens built before the mock-ups keep their tests with it off
      // until #343 removes them; the design tests turn it on themselves.
      design: false,
      currency: true,
      me: true,
      meEmail: true,
      pointCloseNamesEmployee: true,
      landing: true,
      languages: false,
      myVacationBalance: true,
      absenceClearsShifts: true,
      ...flags,
    }),
    {
      initialEntries: [path],
    },
  );
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return router;
}

/** Stubs GET with an answer per API path; a path with no answer fails as a 404. */
export function stubGet(answers: Record<string, unknown>) {
  return vi.spyOn(client, "GET").mockImplementation((async (path: string) => {
    if (path in answers) {
      return {
        data: answers[path],
        error: undefined,
        response: new Response(),
      };
    }
    return {
      data: undefined,
      error: { code: "not_found" },
      response: new Response(null, { status: 404 }),
    };
  }) as never);
}
