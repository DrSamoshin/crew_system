import { expect, test } from "vitest";

import {
  formatDate,
  formatDay,
  formatFieldNumber,
  formatMoney,
  formatShortDate,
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
  const late = new Date("2026-12-01T23:30:00Z");
  expect(formatShortDate(late, undefined, "UTC")).toBe("1 Dec");
  expect(formatShortDate(late, "ru", "Europe/Vilnius")).toBe("2 дек.");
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

test("the number of a field: its thousands are parted from 10,000 up", () => {
  expect(formatFieldNumber("2025.0000")).toBe("2025");
  expect(formatFieldNumber("1900.5000", "ru-RU")).toBe("1900,5");
  expect(formatFieldNumber("10000.0000")).toBe("10,000");
  expect(formatFieldNumber("9999.9999")).toBe("9999.9999");
});
