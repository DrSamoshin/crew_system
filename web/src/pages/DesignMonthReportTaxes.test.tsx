import { screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

afterEach(() => {
  window.localStorage.clear();
  vi.restoreAllMocks();
});

const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};

// November with a list of taxes: each point's labour is with taxes and opens into take-home and
// taxes; the organisation's labour, shared pay included, too.
const november = {
  month: "2026-11",
  with_labour: true,
  points: [
    {
      point_id: "pA",
      point_name: "Gedimino 12",
      labour: "8016.53",
      labour_take_home: "5122.00",
      labour_taxes: "2894.53",
      costs: "2070.00",
      write_off: "250.00",
      before: "10336.53",
      working_days: 30,
      share: "2022.13",
      after: "12358.66",
    },
  ],
  categories: [
    {
      category_id: "k1",
      category_name: "Rent",
      equipment: false,
      points: ["2070.00"],
      shared: "650.00",
      total: "2720.00",
    },
  ],
  totals: {
    total: "12358.66",
    own: "10336.53",
    shared: "2022.13",
    undistributed: "0.00",
    labour_take_home: "6122.00",
    labour_taxes: "3266.66",
  },
};

function stub(report: unknown) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [
        { right: "org.costs.view", via_platform_role: false },
        { right: "org.payroll.view", via_platform_role: false },
      ],
      points: [],
    },
    "/v1/orgs/{org_id}/month-report": report,
  });
}

const flags = { costs: true, monthReport: true };

test("with taxes: labour with taxes, each point's opening into take-home and taxes, and the organisation's", async () => {
  stub(november);
  renderAt("/orgs/o1/costs/report?month=2026-11", { ...flags, payTaxes: true });

  const table = (await screen.findAllByRole("table"))[0] as HTMLElement;
  within(table).getByRole("columnheader", { name: "Labour with taxes" });
  const opened = within(table).getByRole("tooltip");
  within(opened).getByText("Labour of Gedimino 12");
  for (const v of ["5122.00", "2894.53"]) {
    within(opened).getByText(v);
  }
  screen.getByText("Labour with taxes, costs and equipment");
  // The organisation's labour, opened, on a desktop and on a phone.
  expect(
    screen.getAllByText("Labour: take-home 6122.00 · taxes 3266.66"),
  ).toHaveLength(2);
  // A phone card names take-home and taxes under the labour.
  screen.getByText("take-home 5122.00 · taxes 2894.53");
  screen.getByText(/payroll with taxes/);
});

test("a month with no list looks as without taxes", async () => {
  const { total, own, shared, undistributed } = november.totals;
  stub({ ...november, totals: { total, own, shared, undistributed } });
  renderAt("/orgs/o1/costs/report?month=2026-11", { ...flags, payTaxes: true });
  await screen.findAllByRole("table");
  expect(screen.queryByText("Labour with taxes")).toBeNull();
  expect(screen.queryByRole("tooltip")).toBeNull();
  screen.getAllByText("Labour");
});

test("with pay_taxes off the taxes the server answers are not shown", async () => {
  stub(november);
  renderAt("/orgs/o1/costs/report?month=2026-11", flags);
  await screen.findAllByRole("table");
  expect(screen.queryByText("Labour with taxes")).toBeNull();
  expect(screen.queryByRole("tooltip")).toBeNull();
  screen.getAllByText("Labour");
});

test("without payroll.view the report stays without labour", async () => {
  stub({
    ...november,
    with_labour: false,
    points: november.points.map((p) => ({
      point_id: p.point_id,
      point_name: p.point_name,
      costs: p.costs,
      write_off: p.write_off,
      before: "2320.00",
      working_days: p.working_days,
      share: p.share,
      after: "4342.13",
    })),
    totals: {
      total: "4342.13",
      own: "2320.00",
      shared: "2022.13",
      undistributed: "0.00",
    },
  });
  renderAt("/orgs/o1/costs/report?month=2026-11", { ...flags, payTaxes: true });
  await screen.findAllByRole("table");
  expect(screen.queryByText("Labour with taxes")).toBeNull();
  expect(screen.queryByText(/take-home/)).toBeNull();
});
