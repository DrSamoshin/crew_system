import { useId } from "react";

import { Input } from "../components/ui/Input";
import { fill, useLocale, useT } from "../lib/language";
import { useMoney } from "../lib/money";
import { rateOf, vatIn } from "../lib/vat";
import { amountOf } from "./CostDialogs";
import { percentText } from "./SettingsTaxes";

/** A rate as the field holds it: `21%`. */
export function rateText(rate: string, locale: string): string {
  return percentText(Number(rate), locale);
}

/**
 * A sum with the field VAT beside it (the vat feature, #1319): the field stands only while a rate is offered, holds that
 * rate until another is typed over it, and under the two stands the VAT within the sum. With `bare` neither field has a
 * label over it, as the price of a supply (#1320), and the hint keeps a line of its own. See
 * docs/operations/economics/point-economics.md#vat.
 */
export function SumWithVat({
  label,
  value,
  error,
  hint,
  required = false,
  onChange,
  offered,
  rate,
  onRate,
  none,
  bare = false,
}: {
  label: string;
  value: string;
  error?: string | undefined;
  hint?: string | undefined;
  required?: boolean;
  onChange: (value: string) => void;
  // The rate offered on the date of the entry; undefined when the sum takes none.
  offered: string | undefined;
  // The rate as typed; null while it is the one offered.
  rate: string | null;
  onRate: (value: string) => void;
  // What 0% means.
  none: string;
  bare?: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const money = useMoney();
  const noteId = useId();
  const amount = amountOf(value);
  const typed = rate ?? rateText(offered ?? "0", locale);
  const valid = rateOf(typed);
  const taken = offered !== undefined;
  const note = [
    ...(hint === undefined || bare ? [] : [hint.replace(/\.$/, "")]),
    ...(amount === undefined || valid === undefined
      ? []
      : [fill(t.vat.inIt, { amount: money(vatIn(amount, valid)) })]),
    none,
  ].join(". ");
  // The same elements with and without the field, so the sum keeps the focus as it comes and goes.
  return (
    <div className="flex flex-col gap-1">
      <div
        className={
          taken ? "grid grid-cols-[minmax(0,2fr)_minmax(0,1fr)] gap-3" : ""
        }
      >
        <Input
          {...(bare ? { "aria-label": label } : { label })}
          inputMode="decimal"
          maxLength={20}
          required={required}
          value={value}
          hint={taken ? undefined : hint}
          error={error}
          aria-describedby={taken ? noteId : undefined}
          onChange={(e) => onChange(e.target.value)}
        />
        {taken && (
          <Input
            {...(bare
              ? { "aria-label": t.vat.vat, lead: t.vat.vat }
              : { label: t.vat.vat })}
            inputMode="decimal"
            required
            value={typed}
            error={valid === undefined ? t.vat.rateFormat : undefined}
            aria-describedby={noteId}
            onChange={(e) => onRate(e.target.value)}
          />
        )}
      </div>
      {taken && (
        <p id={noteId} className="text-caption text-text-muted">
          {bare && hint !== undefined && <span className="block">{hint}</span>}
          {note}
        </p>
      )}
    </div>
  );
}
