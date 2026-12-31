import { ChevronLeft } from "lucide-react";
import { type ReactNode, useState } from "react";
import { Link, Navigate, useParams } from "react-router";

import { Icon } from "../components/Icon";
import { EmptyState } from "../components/ui/EmptyState";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { fill, useLocale, useT } from "../lib/language";
import { backToList } from "../lib/listView";
import { MonthSwitcher } from "./DesignCalendar";
import { monthName } from "./DesignCosts";
import { MonthDiscounts } from "./MonthDiscounts";
import { MonthVat } from "./MonthVat";
import { thisMonth, useMonth } from "./Pay";
import {
  columnsOf,
  isNothing,
  LineFigure,
  ORG,
  useMonthProfit,
  useProfitLines,
  useShare,
} from "./profitLines";

// One column of Profit alone (the month_economics feature, #1314): the organisation or a point, the same lines with
// the share of the revenue of each. A point with internal income and no revenue has the shares of that, and the
// column says so. See docs/web/economics.md#the-organisation-or-a-point-alone.

/** `/orgs/{org_id}/costs/report?month=&of=`, `of` a point's id or `org`. */
export function MonthProfitColumn({ of }: { of: string }) {
  const { orgId = "" } = useParams();
  const [month, setMonth] = useMonth();
  const t = useT();
  const locale = useLocale();
  const share = useShare();
  const profit = useMonthProfit(orgId, month);
  const lines = useProfitLines(orgId, month, profit.data);
  const data = profit.data;
  const columns = data === undefined ? [] : columnsOf(data, t);
  const column = columns.find((c) => (c.point ?? ORG) === of);
  // A point is not in a month it did nothing in: it keeps the name it had in the month before.
  const [name, setName] = useState(of === ORG ? t.profit.organisation : "");
  if (column !== undefined && column.name !== name) {
    setName(column.name);
  }

  // Back to the table as it was looked at, in the month chosen here.
  const list = backToList(`/orgs/${orgId}/costs/report`);
  const [path = "", kept] = list.to.split("?");
  const params = new URLSearchParams(kept);
  // The current month may be left out of an address: the same address finds its place in the table again.
  if (params.get("month") !== month) {
    if (month === thisMonth()) {
      params.delete("month");
    } else {
      params.set("month", month);
    }
  }
  params.delete("discounts");
  params.delete("vat");
  const search = params.toString();
  const table = search === "" ? path : `${path}?${search}`;

  let body: ReactNode;
  if (profit.isError) {
    body = (
      <ErrorPanel
        title={t.profit.loadFailed}
        onRetry={() => void profit.refetch()}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={6} />;
  } else if (of === ORG && column === undefined) {
    // A reader of points has no organisation to open.
    return <Navigate to={table} replace />;
  } else {
    const shown =
      column === undefined
        ? []
        : lines.filter((line) => !isNothing(column.lines[line.key]));
    if (column === undefined || shown.length === 0) {
      body = (
        <EmptyState
          title={fill(t.profit.nothing, { month: monthName(month, locale) })}
          help={t.profit.nothingHelp}
        />
      );
    } else {
      const internal =
        isNothing(column.lines.revenue) &&
        !isNothing(column.lines.internal_income);
      const whole = internal
        ? (column.lines.internal_income ?? "0")
        : column.lines.revenue;
      // The share of a VAT that adds to the profit has its plus too.
      const vatShare = (amount: string, of: string) =>
        Number(amount) < 0 && Number(of) > 0
          ? `+${share(String(-Number(amount)), of)}`
          : share(amount, of);
      const cell =
        "h-10 border-b border-border-default px-3 group-last:border-b-0 md:px-4";
      const head =
        "h-10 border-b border-border-default bg-bg-subtle px-3 text-right text-caption font-semibold text-text-muted md:px-4";
      body = (
        <div className="overflow-hidden rounded-card border border-border-default">
          <table className="w-full border-separate border-spacing-0 text-small text-text-primary">
            <thead>
              <tr>
                <td className={head} />
                <th scope="col" className={head}>
                  {data.with_vat === true ? t.vat.withVat : t.profit.sum}
                </th>
                <th scope="col" className={head}>
                  {internal ? t.profit.ofInternalHead : t.profit.ofRevenueHead}
                </th>
              </tr>
            </thead>
            <tbody>
              {shown.map((line) => (
                <tr
                  key={line.key}
                  className={`group ${line.strong === true ? "bg-bg-subtle" : ""}`}
                >
                  <th
                    scope="row"
                    className={`${cell} text-left ${
                      line.strong === true
                        ? "font-semibold"
                        : "font-normal text-text-secondary"
                    }`}
                  >
                    {line.label}
                  </th>
                  <td
                    className={`${cell} text-right whitespace-nowrap tabular-nums ${line.strong === true ? "font-semibold" : ""}`}
                  >
                    <LineFigure line={line} column={column} />
                  </td>
                  <td
                    className={`${cell} text-right whitespace-nowrap text-text-muted tabular-nums`}
                  >
                    {line.signed === true
                      ? vatShare(column.lines[line.key] ?? "0", whole)
                      : share(column.lines[line.key] ?? "0", whole)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
    }
  }

  return (
    <section>
      <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <div className="flex flex-col gap-1">
          <Link
            to={table}
            state={list.state}
            className="inline-flex items-center gap-1 self-start text-small text-accent-text"
          >
            <Icon icon={ChevronLeft} />
            {t.menu.economics}
          </Link>
          <h1 className="text-h1 text-text-primary">
            {name === "" ? t.profit.profit : name}
          </h1>
        </div>
        <div className="max-md:w-full">
          <MonthSwitcher month={month} setMonth={setMonth} />
        </div>
      </div>
      {body}
      <MonthDiscounts orgId={orgId} month={month} columns={columns} />
      <MonthVat month={month} columns={columns} />
    </section>
  );
}
