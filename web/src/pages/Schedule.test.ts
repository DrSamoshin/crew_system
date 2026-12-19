import { expect, test } from "vitest";

import { addDays, clock, instant, shiftRecord, mondayOf } from "./Schedule";

// Unit tests of the helpers the screens built from the mock-ups use.

const planned = {
  id: "a1",
  date: "2026-12-14",
  employee_id: "e2",
  role_id: "r1",
  role_name: "Barista",
  planned_from: "2026-12-14T07:30:00Z",
  planned_to: "2026-12-14T15:00:00Z",
  status: "scheduled",
  late: false,
  left_early: false,
  minutes: 450,
} as unknown as Parameters<typeof shiftRecord>[0];

test("the week's dates: Mondays and days", () => {
  expect(mondayOf("2026-12-20")).toBe("2026-12-14");
  expect(mondayOf("2026-12-14")).toBe("2026-12-14");
  expect(addDays("2026-12-28", 7)).toBe("2027-01-04");
  expect(clock("2026-12-14T07:30:00Z", "Europe/Berlin")).toBe("08:30");
});

test("a time on the point's clock is a moment of that day", () => {
  expect(instant("2026-12-14", "08:30", "Europe/Berlin")).toBe(
    "2026-12-14T07:30:00.000Z",
  );
  expect(instant("2026-07-14", "08:30", "Europe/Berlin")).toBe(
    "2026-07-14T06:30:00.000Z",
  );
  expect(instant("2026-12-14", "08:30", "UTC")).toBe(
    "2026-12-14T08:30:00.000Z",
  );
});

test("the record leaves out times as planned and takes nothing else when missed", () => {
  const form = {
    missed: false,
    from: "07:30",
    to: "15:00",
    late: false,
    leftEarly: false,
  };
  expect(shiftRecord(planned, "UTC", form)).toEqual({});
  expect(
    shiftRecord(planned, "UTC", {
      ...form,
      from: "08:00",
      to: "14:00",
      late: true,
      leftEarly: true,
    }),
  ).toEqual({
    actual_from: "2026-12-14T08:00:00.000Z",
    actual_to: "2026-12-14T14:00:00.000Z",
    late: true,
    left_early: true,
  });
  expect(
    shiftRecord(planned, "UTC", { ...form, missed: true, late: true }),
  ).toEqual({ missed: true });
  // An end at or before the start runs past midnight.
  expect(shiftRecord(planned, "UTC", { ...form, to: "01:00" })).toEqual({
    actual_to: "2026-12-15T01:00:00.000Z",
  });
});

test("on a shift past midnight a late start after midnight lands on the next day", () => {
  const night = {
    ...planned,
    planned_from: "2026-12-14T22:00:00Z",
    planned_to: "2026-12-15T06:00:00Z",
  };
  expect(
    shiftRecord(night, "UTC", {
      missed: false,
      from: "00:30",
      to: "06:00",
      late: true,
      leftEarly: false,
    }),
  ).toEqual({ actual_from: "2026-12-15T00:30:00.000Z", late: true });
  expect(
    shiftRecord(night, "UTC", {
      missed: false,
      from: "22:00",
      to: "23:00",
      late: false,
      leftEarly: true,
    }),
  ).toEqual({ actual_to: "2026-12-14T23:00:00.000Z", left_early: true });
});
