import { expect, test } from "vitest";

import catalogue from "../../../../backend/internal/access/catalogue.go?raw";
import { rolesEn, rolesRu } from "./sections/roles";

// The rights the role editor offers are the org.* and point.* ones of the server's catalogue, read
// from its source, so a right added there without its texts fails here.
// See docs/web/organisation.md#roles.
function featuresOf(level: "org" | "point"): string[] {
  const rights = catalogue.matchAll(
    new RegExp(`"${level}\\.([^".]+)\\.(?:view|edit)"`, "g"),
  );
  return [...new Set([...rights].map((m) => m[1] ?? ""))];
}

const dictionaries = { en: rolesEn, ru: rolesRu };

test("every right of the role editor has a name, and a right of a point an explanation, in both languages", () => {
  const org = featuresOf("org");
  const point = featuresOf("point");
  // The source is read as expected: a right only of the organisation, one only of a point.
  expect(org).toContain("roles");
  expect(point).toContain("shifts");

  const missing: string[] = [];
  for (const [language, t] of Object.entries(dictionaries)) {
    const names: Record<string, string> = t.features;
    const explanations: Record<string, string> = t.pointFeatures;
    for (const feature of new Set([...org, ...point])) {
      if (!names[feature]?.trim()) {
        missing.push(`${language} features.${feature}`);
      }
    }
    for (const feature of point) {
      if (!explanations[feature]?.trim()) {
        missing.push(`${language} pointFeatures.${feature}`);
      }
    }
  }
  expect(missing).toEqual([]);
});
