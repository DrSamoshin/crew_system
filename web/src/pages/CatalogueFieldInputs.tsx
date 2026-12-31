import { useQuery } from "@tanstack/react-query";
import { useState } from "react";

import type { components } from "../api/schema";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Input } from "../components/ui/Input";
import { Select } from "../components/ui/Select";
import { client } from "../lib/client";
import { refused } from "../lib/errors";
import { useT } from "../lib/language";

// The fields of a category in the form of a card (the category_fields feature, #1333): one value and several
// values are the list with typing, where a new value is added and stored with the card; a number is typed.
// See docs/web/catalogue.md#a-similar-card and docs/operations/catalog/product-fields.md.

export type CardField = components["schemas"]["CardField"];
type FieldToFill = components["schemas"]["FieldToFill"];
type FieldEntry = components["schemas"]["FieldEntry"];

/** A value in the form; a new one, not stored yet, has no id. */
type Value = { id?: string; name: string };
type Held = { values: Value[]; number: string };

const NOTHING: Held = { values: [], number: "" };

const keyOf = (value: Value) => value.id ?? `new:${value.name}`;
const plain = (number: string) => number.trim().replace(",", ".");

/** Whether a number may be saved: empty, or from 0 with up to ten digits and four decimals. */
function numberFits(number: string): boolean {
  const n = plain(number);
  return n === "" || /^(\d{1,10}(\.\d{0,4})?|\.\d{1,4})$/.test(n);
}

/** What tells one content of a field from another. */
const contentOf = (held: Held) =>
  JSON.stringify([
    held.values.map(keyOf).sort(),
    plain(held.number) === "" ? null : Number(plain(held.number)),
  ]);

/**
 * What the form holds in the fields, by field and whatever the category: the values of a field the chosen
 * category has not are kept unseen, and are back with their category. `from` is what the card, or the one it
 * is filled in from, has.
 */
export function useFieldValues(from: readonly CardField[] | undefined) {
  const [start] = useState<ReadonlyMap<string, Held>>(
    () =>
      new Map(
        (from ?? []).map((f) => [
          f.id,
          {
            values: f.values,
            number: f.number === undefined ? "" : String(Number(f.number)),
          },
        ]),
      ),
  );
  const [held, setHeld] = useState(start);
  const of = (fieldId: string) => held.get(fieldId) ?? NOTHING;
  return {
    of,
    set: (fieldId: string, next: Held) =>
      setHeld((now) => new Map(now).set(fieldId, next)),
    /**
     * The fields to send with the card: every one filled in for a new card, the changed ones for a card that
     * is there. A number that does not fit is in a field not seen any more, and is left out.
     */
    entries: (isNew: boolean): FieldEntry[] =>
      [...held].flatMap(([fieldId, now]) => {
        const before = isNew ? NOTHING : (start.get(fieldId) ?? NOTHING);
        if (contentOf(now) === contentOf(before) || !numberFits(now.number)) {
          return [];
        }
        const chosen = now.values.flatMap((v) => v.id ?? []);
        const entered = now.values.flatMap((v) =>
          v.id === undefined ? [v.name] : [],
        );
        const number = plain(now.number);
        return [
          {
            field_id: fieldId,
            ...(chosen.length > 0 && { option_ids: chosen }),
            ...(entered.length > 0 && { new_values: entered }),
            ...(number !== "" && { number }),
          },
        ];
      }),
  };
}

export type FieldValues = ReturnType<typeof useFieldValues>;

/** The fields of the chosen category with their values to choose from; none asked for without a category. */
export function useCategoryFields(
  orgId: string,
  categoryId: string,
  on: boolean,
) {
  return useQuery({
    queryKey: ["orgs", orgId, "product-categories", categoryId, "fields"],
    enabled: on && categoryId !== "",
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/product-categories/{product_category_id}/fields",
        {
          params: {
            path: { org_id: orgId, product_category_id: categoryId },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
}

/** Whether every number of the fields shown may be saved. */
export const fieldsFit = (fields: readonly FieldToFill[], held: FieldValues) =>
  fields.every((f) => f.kind !== "number" || numberFits(held.of(f.id).number));

function FieldInput({
  field,
  held,
  onChange,
}: {
  field: FieldToFill;
  held: Held;
  onChange: (next: Held) => void;
}) {
  const t = useT();
  if (field.kind === "number") {
    return (
      <Input
        label={
          field.unit === undefined ? field.name : `${field.name}, ${field.unit}`
        }
        inputMode="decimal"
        value={held.number}
        error={numberFits(held.number) ? undefined : t.catalogue.numberInvalid}
        onChange={(e) => onChange({ values: [], number: e.target.value })}
      />
    );
  }
  const choose = (values: Value[]) => onChange({ values, number: "" });
  // A new value stands among the others until it is stored.
  const known: Value[] = [
    ...field.options,
    ...held.values.filter((v) => !field.options.some((o) => o.id === v.id)),
  ];
  const options = known.map((v) => ({ value: keyOf(v), label: v.name }));
  const pick = (key: string) => known.filter((v) => keyOf(v) === key);
  if (field.kind === "one") {
    const [value] = held.values;
    return (
      <Select
        label={field.name}
        search
        empty={t.catalogue.notChosen}
        options={options}
        value={value === undefined ? "" : keyOf(value)}
        onChange={(key) => choose(pick(key))}
        onAdd={(name) => choose([{ name }])}
      />
    );
  }
  return (
    <Select
      label={field.name}
      search
      options={options}
      value=""
      several={held.values.map((v) => ({ value: keyOf(v), label: v.name }))}
      onChange={(key) =>
        choose(
          held.values.some((v) => keyOf(v) === key)
            ? held.values.filter((v) => keyOf(v) !== key)
            : [...held.values, ...pick(key)],
        )
      }
      onAdd={(name) => choose([...held.values, { name }])}
    />
  );
}

/** The block of the form: the fields under the name of the category, two in a row on a desktop. */
export function CategoryFieldInputs({
  title,
  fields,
  held,
  onChange,
}: {
  title: string;
  fields: ReturnType<typeof useCategoryFields>;
  held: FieldValues;
  /** Something was changed: a refusal shown is of the past. */
  onChange: () => void;
}) {
  const t = useT();
  if (fields.isError && fields.data === undefined) {
    return (
      <Banner tone="error" title={t.catalogue.fieldsFailed}>
        <Button onClick={() => void fields.refetch()}>
          {t.common.tryAgain}
        </Button>
      </Banner>
    );
  }
  if (fields.data === undefined || fields.data.length === 0) {
    return null;
  }
  return (
    <section aria-label={title} className="flex flex-col gap-3">
      <h3 className="text-h3 text-text-primary">{title}</h3>
      <div className="grid items-start gap-x-5 gap-y-4 md:grid-cols-2">
        {fields.data.map((field) => (
          <FieldInput
            key={field.id}
            field={field}
            held={held.of(field.id)}
            onChange={(next) => {
              held.set(field.id, next);
              onChange();
            }}
          />
        ))}
      </div>
    </section>
  );
}
