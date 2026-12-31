import { expect, test } from "vitest";

import { moved, placeAt } from "./reorder";

test("a row is moved to a place in the list", () => {
  expect(moved(["a", "b", "c"], "a", 2)).toEqual(["b", "c", "a"]);
  expect(moved(["a", "b", "c"], "c", 0)).toEqual(["c", "a", "b"]);
  expect(moved(["a", "b", "c"], "b", 1)).toEqual(["a", "b", "c"]);
});

test("a dragged row passes another once it is over its middle", () => {
  const rows = [
    { top: 0, bottom: 40 },
    { top: 40, bottom: 80 },
    { top: 80, bottom: 180 },
  ];
  expect(placeAt(55, 0, rows)).toBe(0);
  expect(placeAt(65, 0, rows)).toBe(1);
  expect(placeAt(125, 0, rows)).toBe(1);
  expect(placeAt(500, 0, rows)).toBe(2);
  expect(placeAt(25, 2, rows)).toBe(1);
  expect(placeAt(-10, 2, rows)).toBe(0);
});
