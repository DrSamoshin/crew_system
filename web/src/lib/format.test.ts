import { expect, test } from "vitest";

import {
  formatDate,
  formatDay,
  formatMoney,
  formatTime,
  formatTimeRange,
  isDay,
} from "./format";

test("money formats as the mock-ups show it", () => {
  expect(formatMoney("1260", "EUR")).toBe("€1,260.00");
  expect(formatMoney("9.5", "EUR")).toBe("€9.50");
});

test("a date formats as 18 Dec 2026 and a day as Thu 17 Dec", () => {
  expect(formatDate(new Date("2026-12-18T12:00:00Z"), undefined, "UTC")).toBe(
    "18 Dec 2026",
  );
  expect(formatDay(new Date("2026-12-17T12:00:00Z"), undefined, "UTC")).toBe(
    "Thu 17 Dec",
  );
});

test("time is 24-hour, on the given clock, and a span uses an en dash", () => {
  const start = new Date("2026-12-17T05:30:00Z");
  const end = new Date("2026-12-17T13:00:00Z");
  expect(formatTime(start, undefined, "UTC")).toBe("05:30");
  expect(formatTimeRange(start, end, undefined, "Europe/Vilnius")).toBe(
    "07:30–15:00",
  );
});

test("a day of an address is one that exists", () => {
  expect(isDay("2026-12-18")).toBe(true);
  for (const text of ["", "2026-12", "2026-02-31", "2026-13-01", "today"]) {
    expect(isDay(text)).toBe(false);
  }
});
