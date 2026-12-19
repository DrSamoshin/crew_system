import { expect, test } from "vitest";

import { localInput, moment } from "./EventDialog";

// Unit tests of the helpers the screens built from the mock-ups use.

test("a moment and a datetime-local value turn into each other on the browser's clock", () => {
  expect(moment(localInput("2026-12-20T10:00:00Z"))).toBe(
    "2026-12-20T10:00:00.000Z",
  );
});
