import { expect, test } from "vitest";

import { day, difference, presetPeriod, query } from "./AuditLog";

// Unit tests of the helpers the screens built from the mock-ups use.

const renamed = {
  id: "r2",
  occurred_at: "2026-12-14T10:00:00Z",
  org_id: "o1",
  user_id: "u1",
  action: "renameEmployee",
  target_type: "employees",
  target_id: "e1",
  actor: { kind: "user" },
  request: { name: "Anna K." },
  before: { "employees/e1": { display_name: "Anna", org_id: "o1" } },
  after: { "employees/e1": { display_name: "Anna K.", org_id: "o1" } },
};
const created = {
  id: "r1",
  occurred_at: "2026-12-13T10:00:00Z",
  action: "createRegistrationInvitation",
  actor: { kind: "user" },
  before: {},
  after: { "registration_invitations/i1": { code: "K7Q2M9XW4H" } },
};

test("the difference of fields keeps only what changed, a created row from nothing", () => {
  expect(difference(renamed.before, renamed.after)).toEqual([
    {
      row: "employees/e1",
      field: "display_name",
      before: "Anna",
      after: "Anna K.",
    },
  ]);
  expect(difference(created.before, created.after)).toEqual([
    {
      row: "registration_invitations/i1",
      field: "code",
      before: undefined,
      after: "K7Q2M9XW4H",
    },
  ]);
});

test("the query sends only the filters given; the period's end day is included", () => {
  const q = query({
    org_id: "o1",
    user_id: " ",
    action: "renameEmployee",
    target_type: "",
    target_id: "",
    from: "2026-12-01",
    to: "2026-12-14",
  });
  expect(Object.keys(q).sort()).toEqual(["action", "from", "org_id", "to"]);
  expect(
    new Date(q.to ?? "").getTime() - new Date(q.from ?? "").getTime(),
  ).toBe(new Date(2026, 11, 15).getTime() - new Date(2026, 11, 1).getTime());
});

test("the presets end today, both ends included", () => {
  const today = new Date(2026, 11, 20, 15, 30);
  expect(presetPeriod("today", today)).toEqual({
    from: "2026-12-20",
    to: "2026-12-20",
  });
  expect(presetPeriod("last7", today)).toEqual({
    from: "2026-12-14",
    to: "2026-12-20",
  });
  expect(presetPeriod("last30", today)).toEqual({
    from: "2026-11-21",
    to: "2026-12-20",
  });
  expect(presetPeriod("thisMonth", today)).toEqual({
    from: "2026-12-01",
    to: "2026-12-20",
  });
  expect(day(new Date(2027, 0, 5))).toBe("2027-01-05");
});
