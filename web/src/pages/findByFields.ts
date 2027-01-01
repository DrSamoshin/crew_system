import type { components } from "../api/schema";
import { formatFieldNumber } from "../lib/format";
import { withUnit } from "./CatalogueFields";

// Finding by the fields of a category (the category_fields feature, #1334), the same in the catalogue and in the
// balances of a point: the search looks into the values, values of one field add up and fields narrow each
// other. See docs/operations/catalog/product-fields.md#finding-by-a-field.

export type FilledField = components["schemas"]["FilledField"];
export type FilterField = components["schemas"]["FieldToFill"];

/** A category of the list with the fields it gives its products. */
export interface FilterCategory {
  id: string;
  name: string;
  fields?: FilterField[];
}

/** What is found: a card of the catalogue or a product at a point. */
export interface Findable {
  name: string;
  category_id?: string;
  category_name: string;
  fields?: FilledField[];
}

/** What is chosen in one field: some of its values, or a number from and to, each empty when not asked. */
export interface Choice {
  options: readonly string[];
  from: string;
  to: string;
}

/** What is chosen, by field; a field with nothing chosen is absent. */
export type Choices = ReadonlyMap<string, Choice>;

export const NO_CHOICE: Choice = { options: [], from: "", to: "" };

const isEmpty = (c: Choice) =>
  c.options.length === 0 && c.from === "" && c.to === "";

/** A number as it is typed, with a point or a comma; undefined when it is no number from 0 with up to four decimals. */
export function typedNumber(typed: string): string | undefined {
  const n = typed.trim().replace(",", ".");
  if (n === "") {
    return "";
  }
  return /^(\d{1,10}(\.\d{0,4})?|\.\d{1,4})$/.test(n)
    ? String(Number(n))
    : undefined;
}

const RANGE = "..";

/** The choices as they stand in the address: `field:value,value;field:1900..2100`. */
export function writeChoices(choices: Choices): string {
  return [...choices]
    .filter(([, c]) => !isEmpty(c))
    .map(
      ([field, c]) =>
        `${field}:${c.options.length > 0 ? c.options.join(",") : c.from + RANGE + c.to}`,
    )
    .join(";");
}

/** The choices an address asks for, of the fields shown; what these have not is left out. */
export function readChoices(
  text: string,
  fields: readonly FilterField[],
): Choices {
  const asked = new Map(
    text.split(";").map((part): [string, string] => {
      const at = part.indexOf(":");
      return [part.slice(0, at), part.slice(at + 1)];
    }),
  );
  const out = new Map<string, Choice>();
  for (const field of fields) {
    const value = asked.get(field.id);
    if (value === undefined) {
      continue;
    }
    let choice: Choice;
    if (field.kind === "number") {
      const [from = "", to = ""] = value.split(RANGE);
      choice = {
        options: [],
        from: typedNumber(from) ?? "",
        to: typedNumber(to) ?? "",
      };
    } else {
      const ids = value.split(",");
      choice = {
        ...NO_CHOICE,
        options: field.options
          .map((o) => o.id)
          .filter((id) => ids.includes(id)),
      };
    }
    if (!isEmpty(choice)) {
      out.set(field.id, choice);
    }
  }
  return out;
}

/** The fields of the chosen categories, each once, in the order of the first category that has it. */
export function fieldsOfChosen(
  categories: readonly FilterCategory[],
  chosen: readonly string[],
): FilterField[] {
  const out = new Map<string, FilterField>();
  for (const category of categories) {
    if (chosen.includes(category.id)) {
      for (const field of category.fields ?? []) {
        if (!out.has(field.id)) {
          out.set(field.id, field);
        }
      }
    }
  }
  return [...out.values()];
}

/** Whether a product has what is chosen in a field: any of the values, or a number within. */
function has(p: Findable, fieldId: string, choice: Choice): boolean {
  const field = p.fields?.find((f) => f.field_id === fieldId);
  if (field === undefined) {
    return false;
  }
  if (choice.options.length > 0) {
    return field.values.some((v) => choice.options.includes(v.id));
  }
  if (field.number === undefined) {
    return false;
  }
  const n = Number(field.number);
  return (
    (choice.from === "" || n >= Number(choice.from)) &&
    (choice.to === "" || n <= Number(choice.to))
  );
}

/** Whether a product has what is chosen in every field, but for one that is left aside. */
export const hasAll = (p: Findable, choices: Choices, aside?: string) =>
  [...choices].every(
    ([fieldId, choice]) => fieldId === aside || has(p, fieldId, choice),
  );

/** How many of the products have each value of a field, by value; one that none has is absent. */
export function countValues(
  products: readonly Findable[],
  fieldId: string,
): ReadonlyMap<string, number> {
  const counts = new Map<string, number>();
  for (const p of products) {
    for (const v of p.fields?.find((f) => f.field_id === fieldId)?.values ??
      []) {
      counts.set(v.id, (counts.get(v.id) ?? 0) + 1);
    }
  }
  return counts;
}

/**
 * The values of a field that any of the products has, by how many have it, the most first; equal ones stay in
 * the order of the field, which is by name.
 */
export function mostCommonFirst(
  field: FilterField,
  products: readonly Findable[],
): FilterField["options"] {
  const counts = countValues(products, field.id);
  const of = (id: string) => counts.get(id) ?? 0;
  return field.options
    .filter((o) => counts.has(o.id))
    .sort((a, b) => of(b.id) - of(a.id));
}

/** Whether the text stands in the name of a product or in one of its values, in any letter case. */
export function hasText(p: Findable, text: string, locale: string): boolean {
  const term = text.trim().toLocaleLowerCase(locale);
  const within = (s: string) => s.toLocaleLowerCase(locale).includes(term);
  return (
    term === "" ||
    within(p.name) ||
    (p.fields ?? []).some(
      (f) =>
        f.values.some((v) => within(v.name)) ||
        (f.number !== undefined &&
          (within(String(Number(f.number))) ||
            within(formatFieldNumber(f.number, locale)))),
    )
  );
}

/** How many fields stand under a name. */
const IN_LINE = 3;

/** What stands under a name: the first three fields that are filled in; the category when none is. */
export function lineUnder(
  fields: readonly FilledField[] | undefined,
  categoryName: string,
  locale: string,
): string {
  return fields === undefined || fields.length === 0
    ? categoryName
    : fields
        .slice(0, IN_LINE)
        .map((f) =>
          f.number === undefined
            ? f.values.map((v) => v.name).join(", ")
            : withUnit(f.number, f.unit, locale),
        )
        .join(" · ");
}
