import { expect, test } from "vitest";

import { landing, type MyAccess, sections } from "./sections";

const ORG = "o1";

function access(
  rights: string[],
  points: { point_id: string; rights: string[] }[] = [],
  employee = true,
): MyAccess {
  return {
    employee_id: employee ? "e1" : undefined,
    rights: rights.map((right) => ({
      right,
      via_platform_role: !employee,
    })),
    points,
  };
}

const keys = (a: MyAccess, platform = false) =>
  sections(ORG, a, platform).map((s) => s.key);

test("an employee with no rights sees only Mine and lands in it", () => {
  const list = sections(ORG, access([]), false);
  expect(list.map((s) => s.key)).toEqual(["mine"]);
  expect(list[0]?.to).toBe("/orgs/o1/me/calendar");
  expect(landing(list)?.key).toBe("mine");
});

test("each section is shown only with a right for it, in the menu's order", () => {
  expect(
    keys(
      access([
        "org.settings.view",
        "org.payroll.view",
        "org.staff.edit",
        "org.staff.view",
        "point.shifts.view",
      ]),
    ),
  ).toEqual(["mine", "schedule", "staff", "payroll", "organisation"]);
  expect(keys(access(["org.absences.view", "org.events.view"]))).toEqual([
    "mine",
  ]);
});

test("an employee with more than Mine lands in the first other section", () => {
  const list = sections(ORG, access(["org.payroll.view"]), false);
  expect(landing(list)?.to).toBe("/orgs/o1/payroll");
});

test("rights of point roles count at their points; Schedule opens the choice of a point", () => {
  const list = sections(
    ORG,
    access([], [{ point_id: "p1", rights: ["point.shifts.view"] }]),
    false,
  );
  expect(list.map((s) => s.key)).toEqual(["mine", "schedule"]);
  expect(list[1]?.to).toBe("/orgs/o1/schedule");

  const two = sections(
    ORG,
    access(
      [],
      [
        { point_id: "p1", rights: ["point.shifts.view"] },
        { point_id: "p2", rights: ["point.shifts.edit", "point.shifts.view"] },
      ],
    ),
    false,
  );
  expect(two[1]?.to).toBe("/orgs/o1/schedule");
});

test("Organisation opens on the first of points, roles and settings the user may see", () => {
  const to = (rights: string[]) =>
    sections(ORG, access(rights), false).find((s) => s.key === "organisation")
      ?.to;
  expect(to(["org.settings.view", "org.points.view"])).toBe("/orgs/o1/points");
  expect(to(["org.settings.view", "org.roles.view"])).toBe("/orgs/o1/roles");
  expect(to(["org.settings.edit", "org.settings.view"])).toBe(
    "/orgs/o1/settings",
  );
});

test("a platform role shows Platform; entering through it alone shows no Mine", () => {
  expect(keys(access(["platform.orgs.view"], [], false))).toEqual(["platform"]);
  expect(keys(access([]), true)).toEqual(["mine", "platform"]);
  expect(keys(access(["org.staff.view"], [], false))).toEqual([
    "staff",
    "platform",
  ]);
});
