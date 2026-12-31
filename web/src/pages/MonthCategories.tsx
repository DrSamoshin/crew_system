import { Link } from "react-router";

import type { components } from "../api/schema";
import { useT } from "../lib/language";
import { type Money, useMoney } from "../lib/money";
import { SHARED } from "./DesignCosts";
import { sum } from "./DesignPayroll";

// Costs by category of a month: a view of the month report, and of Profit with the month_economics feature.
// See docs/web/costs.md#month-report.

type Category = components["schemas"]["MonthReportCategory"];

export const th =
  "h-10 border-b border-border-default px-4 text-caption font-semibold text-text-muted";

export const linkClass =
  "rounded-control hover:text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-accent-default";

/** An amount that opens what it is made of; a dash for nothing. */
export function Opens({
  to,
  amount,
  money,
}: {
  to: string;
  amount: string;
  money: Money;
}) {
  if (Number(amount) === 0) {
    return <span className="text-text-muted">—</span>;
  }
  return (
    <Link to={to} className={linkClass}>
      {money(amount)}
    </Link>
  );
}

/** What tells a row from the others: its category, the card fee or the equipment. */
function categoryKey(c: Category): string {
  if (c.card_fee === true) {
    return "card_fee";
  }
  return c.equipment ? "equipment" : (c.category_id ?? "");
}

/** The Costs tab in a month, filtered by a point or Shared and by a category. */
export function costsAddress(
  orgId: string,
  month: string,
  filter: { point?: string | undefined; category?: string | undefined } = {},
): string {
  const query = new URLSearchParams({ month });
  if (filter.point !== undefined) {
    query.set("point", filter.point);
  }
  if (filter.category !== undefined) {
    query.set("category", filter.category);
  }
  return `/orgs/${orgId}/costs?${query.toString()}`;
}

/**
 * A row for each category with a cost in the month, one for the card fee while one is in force (the month_economics
 * feature, #1315) and one for the write-off of equipment: a table on a
 * desktop, cards on a phone. `points` are the columns, in the order of the categories' amounts; `shared` says
 * whether the reader sees shared costs.
 */
export function CostsByCategory({
  orgId,
  month,
  categories,
  points,
  shared,
}: {
  orgId: string;
  month: string;
  categories: readonly Category[];
  points: readonly { point_id: string; point_name: string }[];
  shared: boolean;
}) {
  const t = useT();
  const money = useMoney();
  const equipmentOf = `/orgs/${orgId}/equipment`;
  // The table by category: a category opens the Costs tab filtered by it and the point, the
  // write-off the Equipment tab. Labour is not in it.
  const categoryName = (c: Category) => {
    if (c.card_fee === true) {
      return t.profit.cardFee;
    }
    return c.equipment ? t.report.writeOff : (c.category_name ?? "");
  };
  const cellOf = (c: Category, amount: string, point?: string) => {
    // The card fee is counted and not entered: it opens nothing.
    if (c.card_fee === true && Number(amount) !== 0) {
      return money(amount);
    }
    return (
      <Opens
        to={
          c.equipment
            ? equipmentOf
            : costsAddress(orgId, month, { point, category: c.category_id })
        }
        amount={amount}
        money={money}
      />
    );
  };
  const byCategoryTable = (
    <div className="overflow-x-auto rounded-card border border-border-default">
      <table className="w-full border-collapse text-small text-text-primary">
        <thead className="bg-bg-subtle">
          <tr>
            <th scope="col" className={`${th} text-left`}>
              {t.report.category}
            </th>
            {points.map((p) => (
              <th key={p.point_id} scope="col" className={`${th} text-right`}>
                {p.point_name}
              </th>
            ))}
            {shared && (
              <th scope="col" className={`${th} text-right`}>
                {t.report.shared}
              </th>
            )}
            <th scope="col" className={`${th} text-right`}>
              {t.report.total}
            </th>
          </tr>
        </thead>
        <tbody>
          {categories.map((c) => (
            <tr
              key={categoryKey(c)}
              className="h-11 border-b border-border-default"
            >
              <th scope="row" className="px-4 text-left font-normal">
                {categoryName(c)}
              </th>
              {c.points.map((amount, i) => (
                <td key={i} className="px-4 text-right tabular-nums">
                  {cellOf(c, amount, points[i]?.point_id)}
                </td>
              ))}
              {shared && (
                <td className="px-4 text-right tabular-nums">
                  {cellOf(c, c.shared ?? "0", SHARED)}
                </td>
              )}
              <td className="px-4 text-right font-semibold tabular-nums">
                {money(c.total)}
              </td>
            </tr>
          ))}
        </tbody>
        <tfoot className="bg-bg-subtle">
          <tr className="h-11">
            <th scope="row" className="px-4 text-left font-normal">
              {t.report.total}
            </th>
            {points.map((p, i) => (
              <td
                key={p.point_id}
                className="px-4 text-right font-semibold tabular-nums"
              >
                {money(sum(categories.map((c) => c.points[i])))}
              </td>
            ))}
            {shared && (
              <td className="px-4 text-right font-semibold tabular-nums">
                {money(sum(categories.map((c) => c.shared)))}
              </td>
            )}
            <td className="px-4 text-right font-semibold tabular-nums">
              {money(sum(categories.map((c) => c.total)))}
            </td>
          </tr>
        </tfoot>
      </table>
    </div>
  );
  const categoryCards = (
    <ul className="flex flex-col gap-3">
      {categories.map((c) => (
        <li
          key={categoryKey(c)}
          aria-label={categoryName(c)}
          className="flex flex-col gap-2 rounded-card border border-border-default bg-bg-canvas px-4 py-3"
        >
          <div className="flex items-start justify-between gap-3">
            <span className="text-h3 text-text-primary">{categoryName(c)}</span>
            <span className="text-h3 text-text-primary tabular-nums">
              {money(c.total)}
            </span>
          </div>
          <dl className="flex flex-col gap-0.5 text-small text-text-secondary">
            {points.map((p, i) =>
              Number(c.points[i] ?? "0") === 0 ? null : (
                <div key={p.point_id} className="flex justify-between">
                  <dt>{p.point_name}</dt>
                  <dd className="tabular-nums">
                    {cellOf(c, c.points[i] ?? "0", p.point_id)}
                  </dd>
                </div>
              ),
            )}
            {shared && Number(c.shared ?? "0") !== 0 && (
              <div className="flex justify-between">
                <dt>{t.report.shared}</dt>
                <dd className="tabular-nums">
                  {cellOf(c, c.shared ?? "0", SHARED)}
                </dd>
              </div>
            )}
          </dl>
        </li>
      ))}
    </ul>
  );

  return (
    <>
      <div className="max-md:hidden">{byCategoryTable}</div>
      <div className="md:hidden">{categoryCards}</div>
    </>
  );
}
