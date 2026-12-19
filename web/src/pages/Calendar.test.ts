import { expect, test } from "vitest";

import { eventOn, monthDays, leadingDays } from "./Calendar";

// Unit tests of the helpers the screens built from the mock-ups use.

test("a month's days, Monday first", () => {
  expect(monthDays("2026-02")).toHaveLength(28);
  expect(monthDays("2028-02").at(-1)).toBe("2028-02-29");
  // 1 December 2026 is a Tuesday.
  expect(leadingDays("2026-12")).toBe(1);
  expect(leadingDays("2026-06")).toBe(0);
});

test("an event lies on the days it meets", () => {
  const e = {
    id: "v1",
    name: "Tasting",
    starts_at: "2026-12-20T10:00:00Z",
    ends_at: "2026-12-20T12:00:00Z",
  };
  expect(eventOn(e, "2026-12-20")).toBe(true);
  expect(eventOn(e, "2026-12-21")).toBe(false);
});
