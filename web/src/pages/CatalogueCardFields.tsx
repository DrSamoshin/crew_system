import type { ReactNode } from "react";

import { useLocale, useT } from "../lib/language";
import { Detail, DetailRow } from "./CatalogueCard";
import type { CardField } from "./CatalogueFieldInputs";
import { withUnit } from "./CatalogueFields";

/** How many fields stand in a row on a desktop. */
const IN_A_ROW = 6;

/**
 * The fields of a card under its details, titled by its category (the category_fields feature, #1333): only
 * those filled in. With none, Add beside the title for whoever changes the card, and nothing for a reader; a
 * category without fields has no block. See docs/web/catalogue.md#a-category.
 */
export function CardFields({
  title,
  fields,
  onAdd,
}: {
  title: string;
  fields: readonly CardField[];
  onAdd?: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const own = fields.filter((f) => f.in_category);
  const filled = own.filter(
    (f) => f.values.length > 0 || f.number !== undefined,
  );
  if (own.length === 0 || (filled.length === 0 && onAdd === undefined)) {
    return null;
  }
  const valueOf = (f: CardField): ReactNode =>
    f.number === undefined
      ? f.values.map((v) => v.name).join(", ")
      : withUnit(f.number, f.unit, locale);
  return (
    <section aria-label={title} className="flex flex-col gap-3">
      <div className="flex items-center gap-3 max-md:justify-between">
        <h2 className="text-h3 text-text-primary">{title}</h2>
        {filled.length === 0 && (
          <button
            type="button"
            className="rounded-control text-small text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-accent-default"
            onClick={onAdd}
          >
            {t.catalogue.card.addFields}
          </button>
        )}
      </div>
      {filled.length > 0 && (
        <>
          <dl
            className="grid gap-4 rounded-card border border-border-default p-5 max-md:hidden"
            style={{
              gridTemplateColumns: `repeat(${Math.min(filled.length, IN_A_ROW)}, minmax(0, 1fr))`,
            }}
          >
            {filled.map((f) => (
              <Detail key={f.id} label={f.name} value={valueOf(f)} />
            ))}
          </dl>
          <dl className="flex flex-col rounded-card border border-border-default px-4 md:hidden">
            {filled.map((f) => (
              <DetailRow key={f.id} label={f.name} value={valueOf(f)} />
            ))}
          </dl>
        </>
      )}
    </section>
  );
}
