import { expect, test } from "vitest";

import {
  fieldsOfChosen,
  type FilterField,
  type Findable,
  hasAll,
  hasText,
  lineUnder,
  mostCommonFirst,
  readChoices,
  typedNumber,
  writeChoices,
} from "./findByFields";

// The rules of docs/operations/catalog/product-fields.md#finding-by-a-field (#1334).

const country: FilterField = {
  id: "country",
  name: "Country",
  kind: "many",
  options: [
    { id: "br", name: "Brazil" },
    { id: "et", name: "Ethiopia" },
  ],
};
const height: FilterField = {
  id: "height",
  name: "Grown at",
  kind: "number",
  unit: "m",
  options: [],
};
const roast: FilterField = {
  id: "roast",
  name: "Roast",
  kind: "one",
  options: [{ id: "fi", name: "Filter" }],
};
const blend: Findable = {
  name: "House blend",
  category_id: "beans",
  category_name: "Beans",
  fields: [
    { field_id: "country", values: country.options },
    { field_id: "height", values: [], number: "12500.5000", unit: "m" },
    { field_id: "roast", values: roast.options },
    { field_id: "x", values: [{ id: "y", name: "Fourth" }] },
  ],
};

test("the fields of the chosen categories come once each, in the order of the first that has it", () => {
  const categories = [
    { id: "beans", name: "Beans", fields: [height, country] },
    { id: "drip", name: "Drip bags", fields: [country, roast] },
    { id: "milk", name: "Milk", fields: [] },
  ];
  const of = (...ids: string[]) =>
    fieldsOfChosen(categories, ids).map((f) => f.id);
  expect(of("drip", "beans")).toEqual(["height", "country", "roast"]);
  expect(of("drip")).toEqual(["country", "roast"]);
  expect(of("milk")).toEqual([]);
  expect(of()).toEqual([]);
});

test("choices are written to the address and read back, without what the fields have not", () => {
  const text = writeChoices(
    new Map([
      ["country", { options: ["et", "br"], from: "", to: "" }],
      ["roast", { options: [], from: "", to: "" }],
      ["height", { options: [], from: "1900", to: "" }],
    ]),
  );
  expect(text).toBe("country:et,br;height:1900..");
  expect([...readChoices(text, [country, height, roast]).keys()]).toEqual([
    "country",
    "height",
  ]);
  expect(writeChoices(readChoices(text, [height]))).toBe("height:1900..");
  // A value deleted since, a number that is none, and text that is no choice.
  for (const broken of ["country:gone", "height:a..b", "country", "", ";:"]) {
    expect(readChoices(broken, [country, height]).size).toBe(0);
  }
});

test("values of one field add up, fields narrow each other, a number is within", () => {
  const passes = (text: string, aside?: string) =>
    hasAll(blend, readChoices(text, [country, height, roast]), aside);
  expect(passes("country:br")).toBe(true);
  expect(passes("country:br;height:..12500")).toBe(false);
  expect(passes("country:br;height:..12500", "height")).toBe(true);
  expect(passes("height:12500.5..12500.5")).toBe(true);
  expect(passes("height:13000..")).toBe(false);
  expect(
    hasAll(
      { name: "Bare", category_name: "Beans" },
      readChoices("roast:fi", [roast]),
    ),
  ).toBe(false);
});

test("the values stand by how many products have them, then by name, without those nobody has", () => {
  const [br, et] = country.options as [
    FilterField["options"][number],
    FilterField["options"][number],
  ];
  const from = (...values: FilterField["options"]): Findable => ({
    name: "Beans",
    category_name: "Beans",
    fields: [{ field_id: "country", values }],
  });
  const bare: Findable = { name: "Bare", category_name: "Beans" };
  expect(mostCommonFirst(country, [blend, from(et), bare])).toEqual([et, br]);
  expect(mostCommonFirst(country, [from(et), from(br)])).toEqual([br, et]);
  expect(mostCommonFirst(country, [from(et)])).toEqual([et]);
  // The field itself keeps its order.
  expect(country.options).toEqual([br, et]);
});

test("the search finds a name, a value and a number, in any letter case", () => {
  for (const term of ["BLEND", " ethiop", "fourth", "12500", "12,500", ""]) {
    expect(hasText(blend, term, "en-GB")).toBe(true);
  }
  // The category is not a value.
  expect(hasText(blend, "beans", "en-GB")).toBe(false);
});

test("the first three filled in stand under a name, the category when none is", () => {
  expect(lineUnder(blend.fields, "Beans", "en-GB")).toBe(
    "Brazil, Ethiopia · 12,500.5 m · Filter",
  );
  expect(lineUnder([], "Beans", "en-GB")).toBe("Beans");
  expect(lineUnder(undefined, "Beans", "en-GB")).toBe("Beans");
});

test("a number is typed with a point or a comma, from 0 and with up to four decimals", () => {
  expect(["", " 1900 ", "1,5", "0"].map(typedNumber)).toEqual([
    "",
    "1900",
    "1.5",
    "0",
  ]);
  expect(["-1", "a", "1.00001"].map(typedNumber)).toEqual([
    undefined,
    undefined,
    undefined,
  ]);
});
