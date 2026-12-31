import { expect, test } from "vitest";

import {
  offeredForCorrection,
  offeredOn,
  rateOf,
  rateToFollow,
  vatIn,
} from "./vat";

const changes = [
  { id: "v2", month: "2027-06", pays: false, rate: "0.00" },
  { id: "v1", month: "2027-01", pays: true, rate: "21.00" },
];

test("the rate offered is of the change in force on the date", () => {
  expect(offeredOn(changes, "2026-12-31")).toBeUndefined();
  expect(offeredOn(changes, "2027-01-01")).toBe("21.00");
  expect(offeredOn(changes, "2027-05")).toBe("21.00");
  expect(offeredOn(changes, "2027-06-01")).toBeUndefined();
  expect(offeredOn(changes, "")).toBeUndefined();
  expect(offeredOn([], "2027-01-01")).toBeUndefined();
});

test("a sum entered without a rate for a date with VAT gets none; one moved into VAT does", () => {
  const to = "2027-02-01";
  const offered = (rate: string | undefined, on: string) =>
    offeredForCorrection(changes, { rate, on }, to);
  expect(offered(undefined, "2027-01-10")).toBeUndefined();
  expect(offered(undefined, "2026-11-10")).toBe("21.00");
  expect(offered("9.00", "2027-01-10")).toBe("21.00");
});

test("a rate is from 0 to 100 with two decimals, typed with a comma or a percent sign", () => {
  expect(["21", "9,5", "21%", " 0 ", "100"].map(rateOf)).toEqual([
    "21",
    "9.5",
    "21",
    "0",
    "100",
  ]);
  expect(["", "101", "-1", "5.555", "x"].map(rateOf)).toEqual(
    Array(5).fill(undefined),
  );
});

test("the VAT within a sum is rounded half-up to cents", () => {
  expect(vatIn("960.00", "21")).toBe("166.61");
  expect(vatIn("1210.00", "21.00")).toBe("210.00");
  expect(vatIn("500.00", "21")).toBe("86.78");
  expect(vatIn("109.50", "9.5")).toBe("9.50");
  expect(vatIn("100.00", "0")).toBe("0.00");
  expect(vatIn("0.10", "21")).toBe("0.02");
  expect(vatIn("9999999999.99", "100")).toBe("5000000000.00");
});

test("a product follows the rate in force, or the first to come, and none when VAT is stopped", () => {
  const change = (month: string, pays: boolean, rate: string) => ({
    id: month,
    month,
    pays,
    rate,
  });
  const changes = [
    change("2027-09", true, "10.00"),
    change("2027-06", false, "0.00"),
    change("2027-03", true, "22.00"),
    change("2027-01", true, "21.00"),
  ];
  expect(rateToFollow(changes, "2026-12")).toBe("21.00");
  expect(rateToFollow(changes, "2027-04")).toBe("22.00");
  expect(rateToFollow(changes, "2027-07")).toBe("10.00");
  expect(rateToFollow(changes.slice(1), "2027-07")).toBeUndefined();
  expect(rateToFollow([], "2027-07")).toBeUndefined();
});
