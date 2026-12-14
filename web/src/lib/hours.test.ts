import { expect, test } from "vitest";

import { hoursInShort, todayIn } from "./hours";

test("the hours in short group consecutive weekdays with the same hours", () => {
  const day = { open: "08:00", close: "20:00" };
  expect(
    hoursInShort({
      monday: day,
      tuesday: day,
      wednesday: day,
      thursday: day,
      friday: day,
      saturday: { open: "09:00", close: "18:00" },
    }),
  ).toBe("Mon–Fri 08:00–20:00, Sat 09:00–18:00, Sun closed");
  expect(hoursInShort({})).toBe("Mon–Sun closed");
});

test("today is the point's own day in its timezone", () => {
  const now = new Date("2026-12-14T23:30:00Z");
  expect(todayIn("Europe/Vilnius", now)).toBe("2026-12-15");
  expect(todayIn("America/New_York", now)).toBe("2026-12-14");
});
