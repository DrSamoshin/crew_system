import type { components } from "../api/schema";
import { fill, useLocale, useT } from "../lib/language";
import type { Money } from "../lib/money";
import { percentText } from "./SettingsTaxes";

// The taxes under the total of an employee's calculation (the pay_taxes feature): each tax with its
// rate and amount — a name on both sides read as one tax, "1% + 34%" — and the total with taxes,
// with the note on average rates. In a point-level reader's part the amounts are the share charged to
// their points. See docs/web/payroll.md#an-employees-calculation.

type EmployeePayTaxes = components["schemas"]["EmployeePayTaxes"];
type PayTaxAmount = components["schemas"]["PayTaxAmount"];

/** Amounts added in cents: `12.75`. */
export function sumAmounts(amounts: string[]): string {
  const cents = amounts.reduce((n, a) => n + Math.round(Number(a) * 100), 0);
  return (cents / 100).toFixed(2);
}

/** A tax by name: its lines on each side, in the order entered, and their amount together. */
export interface NamedTax {
  name: string;
  withheld?: string;
  onTop?: string;
  // The rates in the order entered.
  rates: string[];
  amount: string;
}

/** The taxes by name, in the order first entered: a name on both sides is one tax. */
export function byName(taxes: PayTaxAmount[]): NamedTax[] {
  const out: NamedTax[] = [];
  const amounts = new Map<NamedTax, string[]>();
  for (const x of taxes) {
    const key = x.rate.name.toLowerCase();
    let tax = out.find((n) => n.name.toLowerCase() === key);
    if (tax === undefined) {
      tax = { name: x.rate.name, rates: [], amount: "0.00" };
      out.push(tax);
      amounts.set(tax, []);
    }
    // The withheld rate first, as Who pays reads: "1% + 34%".
    if (x.rate.kind === "withheld") {
      tax.rates.unshift(x.rate.percent);
    } else {
      tax.rates.push(x.rate.percent);
    }
    if (x.rate.kind === "withheld") {
      tax.withheld = x.rate.percent;
    } else {
      tax.onTop = x.rate.percent;
    }
    amounts.get(tax)?.push(x.amount);
    tax.amount = sumAmounts(amounts.get(tax) ?? []);
  }
  return out;
}

const th =
  "h-10 border-b border-border-default px-4 text-caption font-semibold text-text-muted";

export function CalculationTaxes({
  taxes,
  money,
}: {
  taxes: EmployeePayTaxes;
  money: Money;
}) {
  const t = useT();
  const locale = useLocale();
  const pct = (p: string) => percentText(Number(p), locale);
  const named = byName(taxes.taxes);
  const whoPays = (n: NamedTax) =>
    n.withheld !== undefined && n.onTop !== undefined
      ? t.taxes.bothSides
      : n.withheld !== undefined
        ? t.taxes.withheld
        : t.taxes.onTop;
  const short = (n: NamedTax) =>
    n.withheld !== undefined && n.onTop !== undefined
      ? fill(t.taxes.bothShort, {
          withheld: pct(n.withheld),
          onTop: pct(n.onTop),
        })
      : n.withheld !== undefined
        ? fill(t.taxes.withheldShort, { rate: pct(n.withheld) })
        : fill(t.taxes.onTopShort, { rate: pct(n.onTop ?? "0") });
  return (
    <section className="flex flex-col gap-3">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 className="text-h3 text-text-primary max-md:text-micro max-md:text-text-muted max-md:uppercase">
          {t.taxes.taxesOnIt}
        </h2>
        <span className="text-caption text-text-muted max-md:hidden">
          {t.taxes.averageRatesNote}
        </span>
      </div>
      <div className="max-md:hidden">
        <div className="overflow-x-auto rounded-card border border-border-default">
          <table className="w-full border-collapse text-small text-text-primary">
            <thead className="bg-bg-subtle">
              <tr>
                <th scope="col" className={`${th} text-left`}>
                  {t.taxes.tax}
                </th>
                <th scope="col" className={`${th} text-left`}>
                  {t.taxes.rate}
                </th>
                <th scope="col" className={`${th} text-left`}>
                  {t.taxes.whoPays}
                </th>
                <th scope="col" className={`${th} text-right`}>
                  {t.taxes.amount}
                </th>
              </tr>
            </thead>
            <tbody>
              {named.map((n) => (
                <tr key={n.name} className="border-b border-border-default">
                  <th
                    scope="row"
                    className="px-4 py-3 text-left text-body-strong"
                  >
                    {n.name}
                  </th>
                  <td className="px-4 py-3 text-text-secondary tabular-nums">
                    {n.rates.map(pct).join(" + ")}
                  </td>
                  <td className="px-4 py-3 text-text-secondary">
                    {whoPays(n)}
                  </td>
                  <td className="px-4 py-3 text-right text-body-strong tabular-nums">
                    {money(n.amount)}
                  </td>
                </tr>
              ))}
            </tbody>
            <tfoot className="bg-bg-subtle">
              <tr>
                <th
                  scope="row"
                  colSpan={3}
                  className="px-4 py-3 text-left font-normal"
                >
                  {t.taxes.totalWithTaxes}
                </th>
                <td className="px-4 py-3 text-right text-h3 tabular-nums">
                  {money(taxes.total_with_taxes)}
                </td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>
      <div className="flex flex-col gap-3 md:hidden">
        <ul className="flex flex-col gap-3 rounded-card border border-border-default px-4 py-3">
          {named.map((n) => (
            <li key={n.name} className="flex flex-col gap-0.5">
              <span className="flex items-start justify-between gap-3">
                <span className="text-body-strong text-text-primary">
                  {n.name}
                </span>
                <span className="text-body-strong text-text-primary tabular-nums">
                  {money(n.amount)}
                </span>
              </span>
              <span className="text-caption text-text-muted">{short(n)}</span>
            </li>
          ))}
        </ul>
        <div className="flex flex-col gap-1 border-t border-border-default pt-3">
          <span className="flex justify-between gap-3">
            <span className="text-body text-text-secondary">
              {t.taxes.totalWithTaxes}
            </span>
            <span className="text-body-strong text-text-primary tabular-nums">
              {money(taxes.total_with_taxes)}
            </span>
          </span>
          <span className="text-caption text-text-muted">
            {t.taxes.averageRatesShort}
          </span>
        </div>
      </div>
    </section>
  );
}
