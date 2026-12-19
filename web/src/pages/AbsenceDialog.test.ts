import { expect, test } from "vitest";

import { leftAfter } from "./AbsenceDialog";

// Unit tests of the helpers the screens built from the mock-ups use.

test("a vacation moved later is not counted twice", () => {
  const own = {
    kind: "paid_vacation",
    starts_on: "2026-12-28",
    ends_on: "2026-12-29",
  };
  // Moved to start on 4 January: the server counts its own two days as used before it.
  expect(leftAfter(-3, "2027-01-04", own)).toBe(-1);
  // Moved earlier, or a new one: the server's figure stands.
  expect(leftAfter(-3, "2026-12-21", own)).toBe(-3);
  expect(leftAfter(-3, "2027-01-04")).toBe(-3);
  expect(leftAfter(-3, "2027-01-04", { ...own, kind: "sick_leave" })).toBe(-3);
});
