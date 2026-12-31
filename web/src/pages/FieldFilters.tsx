import { X } from "lucide-react";
import { useState } from "react";

import { Icon } from "../components/Icon";
import { Button } from "../components/ui/Button";
import { Drawer } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { named, Select } from "../components/ui/Select";
import type { Dictionary } from "../lib/dictionaries/en";
import { formatFieldNumber } from "../lib/format";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { withUnit } from "./CatalogueFields";
import {
  type Choice,
  type Choices,
  fieldsOfChosen,
  type FilterCategory,
  type FilterField,
  type Findable,
  hasAll,
  hasText,
  NO_CHOICE,
  readChoices,
  typedNumber,
  writeChoices,
} from "./findByFields";

// The categories and the filters by their fields over a list (the category_fields feature, #1334), one component
// for the catalogue and the balances of a point: the list of categories with check marks, the button Filters
// with its drawer, and the line of what is chosen. See docs/web/catalogue.md#filters-by-fields.

/** The values of a field shown before Show all. */
const FIRST = 5;

/** What of the address the filters keep: the ids of the categories, and the choices (writeChoices). */
interface Kept {
  category: string;
  fields: string;
}

/**
 * Finds in a list by its search, the categories and the fields; `rest` is what else narrows the list, and
 * the values are counted with it. A category or a value that is not there any more, or at another point,
 * narrows nothing.
 */
export function useFieldFilters<P extends Findable>({
  products,
  categories,
  search,
  kept,
  set,
  rest = () => true,
}: {
  products: readonly P[];
  categories: readonly FilterCategory[];
  search: string;
  kept: Kept;
  set: (next: Partial<Kept>) => void;
  rest?: (p: P) => boolean;
}) {
  const locale = useLocale();
  const [open, setOpen] = useState(false);
  const asked = kept.category.split(",");
  const chosen = categories.filter((c) => asked.includes(c.id));
  const ids = chosen.map((c) => c.id);
  const fields = fieldsOfChosen(categories, ids);
  const choices = readChoices(kept.fields, fields);
  const inCategories = products.filter(
    (p) =>
      ids.length === 0 ||
      (p.category_id !== undefined && ids.includes(p.category_id)),
  );
  // Everything but the fields.
  const found = inCategories.filter(
    (p) => rest(p) && hasText(p, search, locale),
  );
  return {
    categories,
    chosen,
    fields,
    choices,
    inCategories,
    found,
    shown: found.filter((p) => hasAll(p, choices)),
    /** Whether the search, a category or a field narrows the list. */
    narrowed: search.trim() !== "" || ids.length > 0,
    open,
    setOpen,
    /** A category pressed: chosen or taken off, with the filters by the fields that only it had. */
    pressCategory: (id: string) => {
      const next =
        id === ""
          ? []
          : ids.includes(id)
            ? ids.filter((x) => x !== id)
            : [...ids, id];
      set({
        category: next.join(","),
        fields: writeChoices(
          readChoices(kept.fields, fieldsOfChosen(categories, next)),
        ),
      });
    },
    choose: (fieldId: string, choice: Choice) =>
      set({ fields: writeChoices(new Map(choices).set(fieldId, choice)) }),
    clear: () => set({ fields: "" }),
  };
}

type FieldFilters = ReturnType<typeof useFieldFilters>;

/** How many values are chosen; a number from and to is one. */
const countOf = (choices: Choices) =>
  [...choices.values()].reduce((n, c) => n + Math.max(c.options.length, 1), 0);

const without = (choice: Choice, option: string): Choice => ({
  ...choice,
  options: choice.options.filter((id) => id !== option),
});

/** The categories, and beside them the button Filters while a chosen category has fields. */
export function CategoriesAndFilters({ filters }: { filters: FieldFilters }) {
  const t = useT();
  const { language } = useLanguage();
  const f = t.catalogue.find;
  const count = countOf(filters.choices);
  return (
    <div className="flex items-center gap-3 max-md:w-full">
      <Select
        compact
        aria-label={t.catalogue.category}
        className="min-w-0 max-md:flex-1 md:w-50"
        value=""
        several={named(filters.chosen)}
        summary={pluralText(language, filters.chosen.length, f.categories)}
        onChange={filters.pressCategory}
        empty={t.catalogue.allCategories}
        search
        options={named(filters.categories)}
      />
      {filters.fields.length > 0 && (
        <Button
          className={`shrink-0 md:min-w-26 ${count > 0 ? "border-accent-border! bg-accent-subtle! text-accent-text!" : ""}`}
          aria-haspopup="dialog"
          onClick={() => filters.setOpen(true)}
        >
          {count === 0
            ? f.filters
            : fill(f.filtersChosen, { count: String(count) })}
        </Button>
      )}
    </div>
  );
}

/** A number asked from and to, as the line of what is chosen says it: `Grown at 1900 – 2100 m`. */
function rangeText(
  field: FilterField,
  { from, to }: Choice,
  t: Dictionary,
  locale: string,
): string {
  const f = t.catalogue.find;
  const range =
    from !== "" && to !== ""
      ? fill(t.catalogue.fields.span, {
          least: formatFieldNumber(from, locale),
          greatest: withUnit(to, field.unit, locale),
        })
      : from !== ""
        ? fill(f.rangeFrom, { number: withUnit(from, field.unit, locale) })
        : fill(f.rangeTo, { number: withUnit(to, field.unit, locale) });
  return `${field.name} ${range}`;
}

/** What is chosen, each with a cross, and Clear all; on a phone the line scrolls sideways. */
export function ChosenFilters({ filters }: { filters: FieldFilters }) {
  const t = useT();
  const locale = useLocale();
  const chips = filters.fields.flatMap((field) => {
    const choice = filters.choices.get(field.id);
    if (choice === undefined) {
      return [];
    }
    if (field.kind === "number") {
      return [
        {
          key: field.id,
          name: rangeText(field, choice, t, locale),
          remove: () => filters.choose(field.id, NO_CHOICE),
        },
      ];
    }
    return field.options
      .filter((o) => choice.options.includes(o.id))
      .map((o) => ({
        key: o.id,
        name: o.name,
        remove: () => filters.choose(field.id, without(choice, o.id)),
      }));
  });
  if (chips.length === 0) {
    return null;
  }
  return (
    <div
      role="group"
      aria-label={t.catalogue.find.chosen}
      className="flex w-full items-center gap-2 max-md:overflow-x-auto md:flex-wrap"
    >
      {chips.map((chip) => (
        <span
          key={chip.key}
          className="inline-flex h-7 shrink-0 items-center gap-1 rounded-full border border-accent-border bg-accent-subtle pr-2 pl-4 text-caption font-semibold text-accent-text"
        >
          {chip.name}
          <button
            type="button"
            aria-label={fill(t.common.takeOff, { name: chip.name })}
            onClick={chip.remove}
            className="rounded-full p-0.5 focus-visible:outline-2 focus-visible:outline-accent-default"
          >
            <Icon icon={X} />
          </button>
        </span>
      ))}
      <button
        type="button"
        onClick={filters.clear}
        className="shrink-0 rounded-control px-1 text-caption font-semibold text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-accent-default"
      >
        {t.catalogue.find.clearAll}
      </button>
    </div>
  );
}

const title = "text-body-strong text-text-primary";

/** The values of a field, each with how many products it would show with the rest that is chosen. */
function Values({
  field,
  filters,
}: {
  field: FilterField;
  filters: FieldFilters;
}) {
  const t = useT();
  const locale = useLocale();
  const choice = filters.choices.get(field.id) ?? NO_CHOICE;
  const valuesOf = (p: Findable) =>
    p.fields?.find((f) => f.field_id === field.id)?.values ?? [];
  const there = new Set(
    filters.inCategories.flatMap((p) => valuesOf(p).map((v) => v.id)),
  );
  const options = field.options.filter((o) => there.has(o.id));
  // Opened whole when what is chosen stands further down.
  const [all, setAll] = useState(() =>
    options.slice(FIRST).some((o) => choice.options.includes(o.id)),
  );
  if (options.length === 0) {
    return null;
  }
  const counts = new Map<string, number>();
  for (const p of filters.found) {
    if (hasAll(p, filters.choices, field.id)) {
      for (const v of valuesOf(p)) {
        counts.set(v.id, (counts.get(v.id) ?? 0) + 1);
      }
    }
  }
  return (
    <fieldset className="flex flex-col gap-2 border-b border-border-default pb-5 last:border-b-0">
      <legend className={`mb-2 ${title}`}>{field.name}</legend>
      {(all ? options : options.slice(0, FIRST)).map((o) => {
        const count = counts.get(o.id) ?? 0;
        const checked = choice.options.includes(o.id);
        // One that is chosen can always be taken off.
        const off = count === 0 && !checked;
        return (
          <label
            key={o.id}
            className={`flex items-center gap-2.5 text-body ${off ? "text-text-muted" : "cursor-pointer text-text-primary"}`}
          >
            <input
              type="checkbox"
              className="h-4.5 w-4.5 shrink-0 accent-accent-default"
              checked={checked}
              disabled={off}
              onChange={() =>
                filters.choose(
                  field.id,
                  checked
                    ? without(choice, o.id)
                    : { ...choice, options: [...choice.options, o.id] },
                )
              }
            />
            <span className="min-w-0 flex-1">{o.name}</span>
            <span className="text-small text-text-muted tabular-nums">
              {new Intl.NumberFormat(locale).format(count)}
            </span>
          </label>
        );
      })}
      {!all && options.length > FIRST && (
        <button
          type="button"
          onClick={() => setAll(true)}
          className="self-start rounded-control text-small text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-accent-default"
        >
          {t.catalogue.find.showAll}
        </button>
      )}
    </fieldset>
  );
}

/** One end of a number: what is typed is kept, and narrows the list while it is a number. */
function Bound({
  label,
  placeholder,
  value,
  onChange,
}: {
  label: string;
  placeholder: string;
  value: string;
  onChange: (next: string) => void;
}) {
  const t = useT();
  const [typed, setTyped] = useState(value);
  const bad = typedNumber(typed) === undefined;
  return (
    <Input
      aria-label={label}
      placeholder={placeholder}
      inputMode="decimal"
      className="min-w-0 flex-1"
      value={typed}
      {...(bad && { error: t.catalogue.numberInvalid })}
      onChange={(e) => {
        setTyped(e.target.value);
        onChange(typedNumber(e.target.value) ?? "");
      }}
    />
  );
}

/** A number, asked from and to; the least and the greatest there are stand in the empty fields. */
function Range({
  field,
  filters,
}: {
  field: FilterField;
  filters: FieldFilters;
}) {
  const t = useT();
  const locale = useLocale();
  const f = t.catalogue.find;
  const numbers = filters.inCategories.flatMap((p) => {
    const n = p.fields?.find((x) => x.field_id === field.id)?.number;
    return n === undefined ? [] : [Number(n)];
  });
  if (numbers.length === 0) {
    return null;
  }
  const choice = filters.choices.get(field.id) ?? NO_CHOICE;
  const name =
    field.unit === undefined ? field.name : `${field.name}, ${field.unit}`;
  const end = (text: string, n: number) =>
    fill(text, { number: formatFieldNumber(String(n), locale) });
  return (
    <fieldset className="border-b border-border-default pb-5 last:border-b-0">
      <legend className={`mb-2 ${title}`}>{name}</legend>
      <div className="flex items-start gap-3">
        <Bound
          label={`${field.name}, ${f.from}`}
          placeholder={end(f.fromLeast, Math.min(...numbers))}
          value={choice.from}
          onChange={(from) => filters.choose(field.id, { ...choice, from })}
        />
        <Bound
          label={`${field.name}, ${f.to}`}
          placeholder={end(f.toGreatest, Math.max(...numbers))}
          value={choice.to}
          onChange={(to) => filters.choose(field.id, { ...choice, to })}
        />
      </div>
    </fieldset>
  );
}

/**
 * The drawer Filters, a full page on a phone: a block for each field, and at the bottom Clear and how many
 * products are shown. A choice narrows the list at once. It stands outside the block of the filters, which on a
 * phone is a layer of its own under the main action.
 */
export function FiltersDrawer({ filters }: { filters: FieldFilters }) {
  const t = useT();
  const { language } = useLanguage();
  // What is typed in the numbers goes away with Clear.
  const [cleared, setCleared] = useState(0);
  const f = t.catalogue.find;
  if (!filters.open || filters.fields.length === 0) {
    return null;
  }
  const close = () => filters.setOpen(false);
  const filled = filters.inCategories.some((p) =>
    p.fields?.some((x) => filters.fields.some((y) => y.id === x.field_id)),
  );
  return (
    <Drawer
      title={f.filters}
      onClose={close}
      footer={
        <div className="flex gap-3 md:flex-1">
          <Button
            large
            className="min-w-25"
            onClick={() => {
              filters.clear();
              setCleared((n) => n + 1);
            }}
          >
            {f.clear}
          </Button>
          <Button variant="primary" large className="flex-1" onClick={close}>
            {pluralText(language, filters.shown.length, f.show)}
          </Button>
        </div>
      }
    >
      <div key={cleared} className="flex flex-col gap-5">
        {filled ? (
          filters.fields.map((field) =>
            field.kind === "number" ? (
              <Range key={field.id} field={field} filters={filters} />
            ) : (
              <Values key={field.id} field={field} filters={filters} />
            ),
          )
        ) : (
          <p className="text-body text-text-muted">{f.nothingFilled}</p>
        )}
      </div>
    </Drawer>
  );
}
