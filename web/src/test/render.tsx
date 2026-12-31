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
  // A tab of its own: nothing is remembered of the lists of an earlier test.
  window.sessionStorage.clear();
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
      currency: true,
      me: true,
      meEmail: true,
      pointCloseNamesEmployee: true,
      landing: true,
      languages: true,
      myVacationBalance: true,
      absenceClearsShifts: true,
      scheduleDetails: true,
      schedulePinnedDays: false,
      scheduleOneRole: false,
      costs: false,
      equipment: false,
      monthReport: false,
      costPointsOffered: false,
      claude: false,
      payTaxes: false,
      catalogue: false,
      stock: false,
      ordersToStock: false,
      shipments: false,
      ingredientsReport: false,
      packContents: false,
      conversion: false,
      stockLimits: false,
      restocking: false,
      consumables: false,
      discountsAndTags: false,
      sales: false,
      limitsTabAndCard: false,
      selectOwnList: true,
      catalogueListScrolls: false,
      monthEconomics: false,
      vat: false,
      categoryFields: false,
      deleteEmployee: true,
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
