import { expect, test } from "vitest";

import { applyDesign } from "./design";

test("the design flag on marks the page for the mock-ups' look", () => {
  const root = document.createElement("html");
  applyDesign(true, root);
  expect(root.classList.contains("design")).toBe(true);
});

test("the design flag off leaves the page as it was", () => {
  const root = document.createElement("html");
  applyDesign(false, root);
  expect(root.classList.contains("design")).toBe(false);
});
