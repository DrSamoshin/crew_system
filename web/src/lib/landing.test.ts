import { expect, test } from "vitest";

import { landingIn, type MyAccess } from "./sections";

function access(rights: string[], owner = false, employee = true): MyAccess {
  return {
    employee_id: employee ? "e1" : undefined,
    owner,
    rights: rights.map((right) => ({ right, via_platform_role: !employee })),
    points: [],
  };
}

test("an owner lands in Points", () => {
  for (const design of [false, true]) {
    expect(
      landingIn(
        "o1",
        access(["org.staff.view", "org.points.edit"], true),
        false,
        design,
      ),
    ).toBe("/orgs/o1/points");
  }
});

test("anybody else lands in the first section they may see", () => {
  expect(
    landingIn(
      "o1",
      access(["org.staff.view", "org.payroll.view"]),
      false,
      true,
    ),
  ).toBe("/orgs/o1/staff");
  expect(landingIn("o1", access(["org.payroll.view"]), false, true)).toBe(
    "/orgs/o1/payroll",
  );
});

test("in Mine when that is all they have", () => {
  expect(landingIn("o1", access([]), false, true)).toBe("/orgs/o1/me/calendar");
  expect(landingIn("o1", access([]), false, false)).toBe(
    "/orgs/o1/me/calendar",
  );
});

test("an administrator entering an organisation lands in a section of it, not in Platform", () => {
  expect(
    landingIn("o1", access(["org.settings.view"], false, false), true, true),
  ).toBe("/orgs/o1/settings");
});
