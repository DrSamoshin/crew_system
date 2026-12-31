import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useId } from "react";
import { Link, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { EmptyState } from "../components/ui/EmptyState";
import { Segmented } from "../components/ui/Segmented";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { type Money, useMoney } from "../lib/money";
import { MonthSwitcher } from "./DesignCalendar";
import { monthName, SHARED } from "./DesignCosts";
import { Figure, sum } from "./DesignPayroll";
import { useMonth } from "./Pay";
import { refused } from "./Staff";

// The Month report tab of Economics, built from the mock-ups (the month_report feature): what the
// month cost — totals, the table by point with the rule of the distribution under it, and the table
// by category. The figures are the server's; the screen lays them out and adds up its total rows, and
// a figure opens what it is made of. The rule's payroll part is the shared costs less their costs and
// write-off. The server decides what the reader sees: a reader of one point that point only, and
// without payroll.view no labour. With the ingredients_report feature (#824) By point gains Ingredients
// between labour and costs, with each point's last count and the products taken at no price, and under it
// what the points earned so far — shipped at internal prices, their cost, the profit on shipments,
// deliveries to guests — with the profit of a point that only makes goods; these figures open nothing.
// With the sales feature (#1152) Sales to guests is the first of the totals, with Without a recipe under it when
// there is any, and What the points earned has both for each point and the total in place of deliveries. With it
// too (#1153) By point has From own points after Ingredients, and What the points earned names shipments Internal
// income; the organisation shows neither, and a line with nothing in it at any point is not shown.
// With the consumables feature (#1146) By point gains Consumables after Ingredients, among the costs,
// shown only when a point has any.
// See docs/web/costs.md#month-report and docs/web/design.md.

type MonthReport = components["schemas"]["MonthReport"];
type ReportPoint = components["schemas"]["MonthReportPoint"];

const th =
  "h-10 border-b border-border-default px-4 text-caption font-semibold text-text-muted";

const linkClass =
  "rounded-control hover:text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-accent-default";

/** An amount that opens what it is made of; a dash for nothing. */
function Opens({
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

/**
 * Labour with taxes, opened: the amount opens the month's payroll, and hovering or focusing it shows
 * what it is made of — take-home and taxes.
 */
function LabourOpened({
  to,
  title,
  labour,
  takeHome,
  taxes,
  money,
}: {
  to: string;
  title: string;
  labour: string;
  takeHome: string;
  taxes: string;
  money: Money;
}) {
  const t = useT();
  const id = useId();
  return (
    <span className="group relative inline-block" aria-describedby={id}>
      <Opens to={to} amount={labour} money={money} />
      <span
        id={id}
        role="tooltip"
        className="absolute top-full right-0 z-10 mt-1 hidden w-64 flex-col gap-1 rounded-small-card border border-border-default bg-bg-canvas p-3 text-left text-small text-text-primary shadow-lg group-focus-within:flex group-hover:flex"
      >
        <span className="text-body-strong">{title}</span>
        <span className="flex justify-between gap-3">
          {t.taxes.takeHome}
          <span className="tabular-nums">{money(takeHome)}</span>
        </span>
        <span className="flex justify-between gap-3">
          {t.taxes.taxes}
          <span className="tabular-nums">{money(taxes)}</span>
        </span>
        <span className="flex justify-between gap-3 text-body-strong">
          {t.report.labourWithTaxes}
          <span className="tabular-nums">{money(labour)}</span>
        </span>
      </span>
    </span>
  );
}

/** The shared costs by kind, for the rule under the table by point. */
function sharedParts(data: MonthReport) {
  const costs = sum(
    data.categories.filter((c) => !c.equipment).map((c) => c.shared),
  );
  const equipment = sum(
    data.categories.filter((c) => c.equipment).map((c) => c.shared),
  );
  const payroll = sum([data.totals.shared, `-${costs}`, `-${equipment}`]);
  return { costs, equipment, payroll };
}

/**
 * `/orgs/{org_id}/costs/report?month=` from the mock-ups. With org.costs.view the organisation's
 * report; with point.costs.view only, those points without shared costs. With taxes (the pay_taxes
 * feature), while the month has a list, labour is with taxes and opens into take-home and taxes. See
 * docs/web/costs.md#month-report.
 */
export function DesignMonthReport({
  taxes = false,
  ingredients = false,
  consumables = false,
  sales = false,
}: {
  taxes?: boolean;
  ingredients?: boolean;
  consumables?: boolean;
  sales?: boolean;
}) {
  const { orgId = "" } = useParams();
  const [month, setMonth] = useMonth();
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const [{ view }, set] = useListView({ view: ["points", "categories"] });
  const report = useQuery({
    queryKey: ["orgs", orgId, "month-report", month],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/month-report",
        { params: { path: { org_id: orgId }, query: { month } } },
      );
      return data ?? refused(response, error);
    },
  });

  const base = `/orgs/${orgId}`;
  const payrollOf = `${base}/payroll?month=${month}`;
  const costsOf = (point?: string, category?: string) => {
    const query = new URLSearchParams({ month });
    if (point !== undefined) {
      query.set("point", point);
    }
    if (category !== undefined) {
      query.set("category", category);
    }
    return `${base}/costs?${query.toString()}`;
  };
  const equipmentOf = `${base}/equipment`;

  useListPlace(report.data !== undefined);
  const data = report.data;
  let body: ReactNode;
  if (report.isError) {
    body = (
      <ErrorPanel
        title={t.report.loadFailed}
        onRetry={() => void report.refetch()}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={6} />;
  } else if (data.points.length === 0 && Number(data.totals.total) === 0) {
    body = (
      <EmptyState
        title={fill(t.report.nothing, { month: monthName(month, locale) })}
        help={t.report.nothingHelp}
      />
    );
  } else {
    const org = data.totals.shared !== undefined;
    const labour = data.with_labour;
    // Labour with taxes, opened into take-home and taxes, while the month has a list.
    const taxed = taxes && labour && data.totals.labour_taxes !== undefined;
    const labourLabel = taxed ? t.report.labourWithTaxes : t.report.labour;
    const undistributed = data.totals.undistributed;
    const parts = sharedParts(data);
    const rule = !org
      ? undefined
      : labour
        ? fill(taxed ? t.report.ruleWithTaxes : t.report.rule, {
            payroll: money(parts.payroll),
            costs: money(parts.costs),
            equipment: money(parts.equipment),
          })
        : fill(t.report.ruleWithoutLabour, {
            costs: money(parts.costs),
            equipment: money(parts.equipment),
          });
    const monthCostLabel = labour
      ? t.report.monthCost
      : t.report.monthCostWithoutLabour;
    const ownLabel = labour
      ? t.report.pointsOwn
      : t.report.pointsOwnWithoutLabour;
    // Ingredients and what the points earned, as the server answers them with the feature (#824).
    const withIngredients =
      ingredients && data.points.some((p) => p.ingredients !== undefined);
    // Consumables, a line among the costs, not shown when no point has anything in it (#1146).
    const withConsumables =
      consumables &&
      withIngredients &&
      data.points.some((p) => Number(p.consumables ?? "0") !== 0);
    // Sales to guests, as the server answers them with the feature (#1152).
    const withSales =
      sales && withIngredients && data.totals.sales !== undefined;
    const withoutRecipe =
      withSales && Number(data.totals.without_recipe ?? "0") !== 0;
    // Goods from own points, a line among the costs after Ingredients, not shown when no point has any (#1153).
    const withOwn =
      withSales &&
      data.points.some((p) => Number(p.goods_from_own_points ?? "0") !== 0);
    const shipmentProfit = data.totals.shipment_profit;
    // With sales the organisation shows no internal income: the profit on shipments is taken off unnamed (#1153).
    const takenOff =
      !withSales &&
      withIngredients &&
      shipmentProfit !== undefined &&
      Number(shipmentProfit) !== 0;
    const shortDay = (day: string) =>
      new Intl.DateTimeFormat(locale, {
        day: "numeric",
        month: "short",
        timeZone: "UTC",
      }).format(new Date(`${day}T00:00:00Z`));
    // The last counts, points counted on the same day together: "A and B on 30 Nov, C not counted yet".
    const countsLine = () => {
      const days = new Map<string, string[]>();
      const never: string[] = [];
      for (const p of data.points) {
        if (p.last_count === undefined) {
          never.push(p.point_name);
        } else {
          days.set(p.last_count, [
            ...(days.get(p.last_count) ?? []),
            p.point_name,
          ]);
        }
      }
      const and = (names: string[]) =>
        new Intl.ListFormat(locale, { type: "conjunction" }).format(names);
      return [
        ...[...days.entries()].map(([day, names]) =>
          fill(t.report.countedOn, { point: and(names), day: shortDay(day) }),
        ),
        ...(never.length === 0
          ? []
          : [fill(t.report.notCountedYet, { point: and(never) })]),
      ].join(", ");
    };
    const ownNote = pluralText(
      language,
      data.points.length,
      t.report.pointsOwnNote,
    );

    // The cards of the totals: the month cost and the points' own, the shared costs and sales to guests.
    const columnsOf: Record<number, string> = {
      2: "md:grid-cols-2",
      3: "md:grid-cols-3",
      4: "md:grid-cols-4",
    };
    const totals = (
      <>
        <div
          className={`grid gap-4 max-md:hidden ${columnsOf[(org ? 3 : 2) + (withSales ? 1 : 0)]}`}
        >
          {withSales && (
            <Figure
              label={t.report.salesToGuests}
              amount={money(data.totals.sales)}
              note={
                withoutRecipe
                  ? fill(t.report.withoutRecipeNote, {
                      amount: money(data.totals.without_recipe),
                    })
                  : undefined
              }
            />
          )}
          <Figure
            display={!withSales}
            label={monthCostLabel}
            amount={money(data.totals.total)}
            note={
              <>
                <span className="block">
                  {withIngredients
                    ? taxed
                      ? t.report.monthCostNoteWithTaxesAndIngredients
                      : labour
                        ? t.report.monthCostNoteWithIngredients
                        : t.report.monthCostNoteWithoutLabourWithIngredients
                    : taxed
                      ? t.report.monthCostNoteWithTaxes
                      : labour
                        ? t.report.monthCostNote
                        : t.report.monthCostNoteWithoutLabour}
                </span>
                {taxed && (
                  <span className="block">
                    {fill(t.report.orgLabourOpened, {
                      takeHome: money(data.totals.labour_take_home),
                      taxes: money(data.totals.labour_taxes),
                    })}
                  </span>
                )}
                {takenOff && (
                  <span className="block">
                    {fill(t.report.shipmentProfitTakenOff, {
                      amount: money(shipmentProfit),
                    })}
                  </span>
                )}
              </>
            }
          />
          <Figure
            label={ownLabel}
            amount={money(data.totals.own)}
            note={ownNote}
          />
          {org && (
            <Figure
              label={t.report.sharedCosts}
              amount={money(data.totals.shared)}
              note={t.report.sharedCostsNote}
            />
          )}
        </div>
        <div className="flex flex-col gap-1 rounded-card border border-accent-border bg-accent-subtle px-4 py-3 md:hidden">
          {withSales ? (
            <>
              <span className="flex justify-between text-body-strong text-text-primary">
                {t.report.salesToGuests}
                <span className="tabular-nums">{money(data.totals.sales)}</span>
              </span>
              {withoutRecipe && (
                <span className="flex justify-between text-small text-text-secondary">
                  {t.report.withoutRecipe}
                  <span className="tabular-nums">
                    {money(data.totals.without_recipe)}
                  </span>
                </span>
              )}
              <span className="flex justify-between text-body-strong text-text-primary">
                {monthCostLabel}
                <span className="tabular-nums">{money(data.totals.total)}</span>
              </span>
            </>
          ) : (
            <>
              <span className="text-small text-accent-text">
                {monthCostLabel}
              </span>
              <span className="text-display text-text-primary tabular-nums">
                {money(data.totals.total)}
              </span>
            </>
          )}
          <span className="flex justify-between text-small text-text-secondary">
            {ownLabel}
            <span className="tabular-nums">{money(data.totals.own)}</span>
          </span>
          {org && (
            <span className="flex justify-between text-small text-text-secondary">
              {t.report.sharedCosts}
              <span className="tabular-nums">{money(data.totals.shared)}</span>
            </span>
          )}
          {takenOff && (
            <span className="flex justify-between text-small text-text-secondary">
              {t.report.shipmentProfit}
              <span className="tabular-nums">
                {money((-Number(shipmentProfit)).toFixed(2))}
              </span>
            </span>
          )}
          {taxed && (
            <span className="text-caption text-text-muted">
              {fill(t.report.orgLabourOpened, {
                takeHome: money(data.totals.labour_take_home),
                taxes: money(data.totals.labour_taxes),
              })}
            </span>
          )}
        </div>
      </>
    );

    // A figure that opens nothing, a dash for nothing.
    const dashed = (v: string | undefined) =>
      v === undefined || Number(v) === 0 ? (
        <span className="text-text-muted">—</span>
      ) : (
        money(v)
      );
    // The table by point: labour opens the month's payroll, costs the Costs tab filtered by the
    // point, equipment the Equipment tab.
    const heads = [
      ...(labour ? [labourLabel] : []),
      ...(withIngredients ? [t.report.ingredients] : []),
      ...(withOwn ? [t.report.fromOwnPoints] : []),
      ...(withConsumables ? [t.report.consumables] : []),
      t.report.costs,
      t.report.equipment,
      t.report.pointsTotal,
      ...(org
        ? [
            t.report.workingDays,
            t.report.sharedCosts,
            t.report.afterDistribution,
          ]
        : []),
    ];
    const pointCells = (p: ReportPoint): ReactNode[] => [
      ...(labour
        ? [
            taxed ? (
              <LabourOpened
                key="l"
                to={payrollOf}
                title={fill(t.report.labourOf, { point: p.point_name })}
                labour={p.labour ?? "0"}
                takeHome={p.labour_take_home ?? "0"}
                taxes={p.labour_taxes ?? "0"}
                money={money}
              />
            ) : (
              <Opens
                key="l"
                to={payrollOf}
                amount={p.labour ?? "0"}
                money={money}
              />
            ),
          ]
        : []),
      ...(withIngredients ? [money(p.ingredients ?? "0")] : []),
      ...(withOwn ? [dashed(p.goods_from_own_points)] : []),
      ...(withConsumables ? [dashed(p.consumables)] : []),
      <Opens key="c" to={costsOf(p.point_id)} amount={p.costs} money={money} />,
      <Opens key="e" to={equipmentOf} amount={p.write_off} money={money} />,
      money(p.before),
      ...(org
        ? [
            String(p.working_days ?? 0),
            money(p.share),
            <span key="a" className="font-semibold">
              {money(p.after)}
            </span>,
          ]
        : []),
    ];
    const totalCells: ReactNode[] = [
      ...(labour ? [money(sum(data.points.map((p) => p.labour)))] : []),
      ...(withIngredients
        ? [money(sum(data.points.map((p) => p.ingredients)))]
        : []),
      ...(withOwn
        ? [money(sum(data.points.map((p) => p.goods_from_own_points)))]
        : []),
      ...(withConsumables
        ? [money(sum(data.points.map((p) => p.consumables)))]
        : []),
      money(sum(data.points.map((p) => p.costs))),
      money(sum(data.points.map((p) => p.write_off))),
      money(data.totals.own),
      ...(org
        ? [
            String(data.points.reduce((n, p) => n + (p.working_days ?? 0), 0)),
            money(sum(data.points.map((p) => p.share))),
            money(sum(data.points.map((p) => p.after))),
          ]
        : []),
    ];
    const byPointTable = (
      <div className="overflow-x-auto rounded-card border border-border-default">
        <table className="w-full border-collapse text-small text-text-primary">
          <thead className="bg-bg-subtle">
            <tr>
              <th scope="col" className={`${th} text-left`}>
                {t.report.point}
              </th>
              {heads.map((h) => (
                <th key={h} scope="col" className={`${th} text-right`}>
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {data.points.map((p) => (
              <tr
                key={p.point_id}
                className="h-11 border-b border-border-default"
              >
                <th scope="row" className="px-4 text-left font-normal">
                  {p.point_name}
                </th>
                {pointCells(p).map((c, i) => (
                  <td key={i} className="px-4 text-right tabular-nums">
                    {c}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
          <tfoot className="bg-bg-subtle">
            <tr className="h-11">
              <th scope="row" className="px-4 text-left font-normal">
                {t.report.total}
              </th>
              {totalCells.map((c, i) => (
                <td
                  key={i}
                  className="px-4 text-right font-semibold tabular-nums"
                >
                  {c}
                </td>
              ))}
            </tr>
          </tfoot>
        </table>
      </div>
    );
    // What a point earned on its card: green, with the profit of a workshop under it.
    const nothing = (v: string | undefined) =>
      v === undefined || Number(v) === 0;
    const signed = (v: string) =>
      Number(v) < 0 ? "text-status-missed-text" : "";
    // A workshop's profit shows even when it earned nothing in the month.
    const earnedOf = (p: ReportPoint): ReactNode => {
      if (!withIngredients) {
        return null;
      }
      const earns = p.earned !== undefined && !nothing(p.earned);
      if (!earns && p.profit_before === undefined) {
        return null;
      }
      const shipments = !nothing(p.shipment_profit);
      const deliveries = !nothing(p.deliveries);
      return (
        <div className="flex flex-col gap-0.5 text-small">
          {/* With sales: Sales to guests in green and Without a recipe under it, each only when there is any (#1152). */}
          {withSales && !nothing(p.sales) && (
            <span className="flex justify-between text-status-positive-text">
              {t.report.salesToGuests}
              <span className="tabular-nums">{money(p.sales)}</span>
            </span>
          )}
          {withSales && !nothing(p.without_recipe) && (
            <span className="flex justify-between text-text-secondary">
              {t.report.withoutRecipe}
              <span className="tabular-nums">{money(p.without_recipe)}</span>
            </span>
          )}
          {/* Internal income and the profit on shipments of a point that sent goods to others (#1153). */}
          {withSales && !nothing(p.shipped) && (
            <span className="flex justify-between text-status-positive-text">
              {t.report.internalIncome}
              <span className="tabular-nums">{money(p.shipped)}</span>
            </span>
          )}
          {withSales && shipments && (
            <span className="flex justify-between text-status-positive-text">
              {t.report.shipmentProfit}
              <span className="tabular-nums">{money(p.shipment_profit)}</span>
            </span>
          )}
          {!withSales && earns && (
            <span className="text-status-positive-text">
              {shipments && deliveries
                ? fill(t.report.earnedBoth, {
                    shipments: money(p.shipment_profit),
                    deliveries: money(p.deliveries),
                  })
                : shipments
                  ? fill(t.report.earnedShipments, {
                      amount: money(p.shipment_profit),
                    })
                  : fill(t.report.earnedDeliveries, {
                      amount: money(p.deliveries),
                    })}
            </span>
          )}
          {p.profit_before !== undefined && (
            <span className="flex justify-between text-body-strong text-text-primary">
              {t.report.profit}
              <span className={`tabular-nums ${signed(p.profit_before)}`}>
                {money(p.profit_before)}
              </span>
            </span>
          )}
          {p.profit_after !== undefined && (
            <span className="flex justify-between text-body-strong text-text-primary">
              {t.report.profitAfter}
              <span className={`tabular-nums ${signed(p.profit_after)}`}>
                {money(p.profit_after)}
              </span>
            </span>
          )}
        </div>
      );
    };
    // What the points earned so far, under By point (#824): it is not yet the points' whole income.
    const showsEarned =
      withIngredients && data.points.some((p) => p.earned !== undefined);
    const profits = data.points.some((p) => p.profit_before !== undefined);
    const afters = data.points.some((p) => p.profit_after !== undefined);
    const dash = (v: string | undefined) =>
      nothing(v) ? <span className="text-text-muted">—</span> : money(v);
    // With sales: Sales to guests and Without a recipe first, in place of deliveries and what was earned (#1152).
    const earnedColumns: {
      head: string;
      of: (p: ReportPoint) => string | undefined;
      strong?: boolean;
    }[] = withSales
      ? [
          // A line with nothing in it at any point is not shown.
          ...(data.points.some((p) => !nothing(p.sales))
            ? [
                {
                  head: t.report.salesToGuests,
                  of: (p: ReportPoint) => p.sales,
                },
              ]
            : []),
          ...(data.points.some((p) => !nothing(p.without_recipe))
            ? [
                {
                  head: t.report.withoutRecipe,
                  of: (p: ReportPoint) => p.without_recipe,
                },
              ]
            : []),
          // Internal income, its cost and the profit on shipments, when a point sent goods to others (#1153).
          ...(data.points.some((p) => !nothing(p.shipped))
            ? [
                {
                  head: t.report.internalIncome,
                  of: (p: ReportPoint) => p.shipped,
                },
                {
                  head: t.report.shippedCost,
                  of: (p: ReportPoint) => p.shipped_cost,
                },
                {
                  head: t.report.shipmentProfit,
                  of: (p: ReportPoint) => p.shipment_profit,
                },
              ]
            : []),
        ]
      : [
          { head: t.report.shipped, of: (p) => p.shipped },
          { head: t.report.shippedCost, of: (p) => p.shipped_cost },
          { head: t.report.shipmentProfit, of: (p) => p.shipment_profit },
          { head: t.report.deliveries, of: (p) => p.deliveries },
          { head: t.report.earned, of: (p) => p.earned, strong: true },
        ];
    const earnedHeads = [
      ...earnedColumns.map((c) => c.head),
      ...(profits ? [t.report.profit] : []),
      ...(afters ? [t.report.afterDistribution] : []),
    ];
    const earnedTable = !showsEarned ? null : (
      <section className="flex flex-col gap-3 max-md:hidden">
        <div className="flex items-center gap-3">
          <h2 className="text-h3 text-text-primary">
            {withSales ? t.report.earnedTitleSales : t.report.earnedTitle}
          </h2>
          {!withSales && <Badge tone="warning">{t.report.earnedBadge}</Badge>}
        </div>
        <div className="overflow-x-auto rounded-card border border-border-default">
          <table className="w-full border-collapse text-small text-text-primary">
            <thead className="bg-bg-subtle">
              <tr>
                <th scope="col" className={`${th} text-left`}>
                  {t.report.point}
                </th>
                {earnedHeads.map((h) => (
                  <th key={h} scope="col" className={`${th} text-right`}>
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {data.points.map((p) => (
                <tr
                  key={p.point_id}
                  className="h-11 border-b border-border-default"
                >
                  <th scope="row" className="px-4 text-left font-normal">
                    {p.point_name}
                  </th>
                  {earnedColumns.map((c) => (
                    <td
                      key={c.head}
                      className={
                        c.strong === true
                          ? "px-4 text-right font-semibold tabular-nums"
                          : "px-4 text-right tabular-nums"
                      }
                    >
                      {dash(c.of(p))}
                    </td>
                  ))}
                  {profits && (
                    <td
                      className={`px-4 text-right tabular-nums ${p.profit_before === undefined ? "" : signed(p.profit_before)}`}
                    >
                      {p.profit_before === undefined ? (
                        <span className="text-text-muted">—</span>
                      ) : (
                        money(p.profit_before)
                      )}
                    </td>
                  )}
                  {afters && (
                    <td
                      className={`px-4 text-right tabular-nums ${p.profit_after === undefined ? "" : signed(p.profit_after)}`}
                    >
                      {p.profit_after === undefined ? (
                        <span className="text-text-muted">—</span>
                      ) : (
                        money(p.profit_after)
                      )}
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
            <tfoot className="bg-bg-subtle">
              <tr className="h-11">
                <th scope="row" className="px-4 text-left font-normal">
                  {t.report.total}
                </th>
                {earnedColumns
                  .map((c) => data.points.map(c.of))
                  .map((amounts, i) => (
                    <td
                      key={i}
                      className="px-4 text-right font-semibold tabular-nums"
                    >
                      {money(sum(amounts))}
                    </td>
                  ))}
                {profits && <td />}
                {afters && <td />}
              </tr>
            </tfoot>
          </table>
        </div>
        {!withSales && (
          <p className="text-caption text-text-muted">{t.report.earnedNote}</p>
        )}
      </section>
    );
    const pointCards = (
      <ul className="flex flex-col gap-3">
        {data.points.map((p) => (
          <li
            key={p.point_id}
            aria-label={p.point_name}
            className="flex flex-col gap-2 rounded-card border border-border-default bg-bg-canvas px-4 py-3"
          >
            <div className="flex items-start justify-between gap-3">
              <span className="text-h3 text-text-primary">{p.point_name}</span>
              <span className="flex flex-col items-end">
                <span className="text-h3 text-text-primary tabular-nums">
                  {money(org ? p.after : p.before)}
                </span>
                {org && (
                  <span className="text-caption text-text-muted">
                    {t.report.afterDistributionNote}
                  </span>
                )}
              </span>
            </div>
            <dl className="flex flex-col gap-0.5 text-small text-text-secondary">
              {labour && (
                <div className="flex justify-between gap-3">
                  <dt className="flex flex-col">
                    {labourLabel}
                    {taxed && (
                      <span className="text-caption text-text-muted">
                        {fill(t.report.labourOpened, {
                          takeHome: money(p.labour_take_home ?? "0"),
                          taxes: money(p.labour_taxes ?? "0"),
                        })}
                      </span>
                    )}
                  </dt>
                  <dd className="tabular-nums">
                    <Opens
                      to={payrollOf}
                      amount={p.labour ?? "0"}
                      money={money}
                    />
                  </dd>
                </div>
              )}
              {withIngredients && (
                <div className="flex justify-between">
                  <dt>
                    {p.last_count === undefined
                      ? t.report.ingredientsNotCounted
                      : fill(t.report.ingredientsCounted, {
                          day: shortDay(p.last_count),
                        })}
                  </dt>
                  <dd className="tabular-nums">
                    {money(p.ingredients ?? "0")}
                  </dd>
                </div>
              )}
              {withOwn && !nothing(p.goods_from_own_points) && (
                <div className="flex justify-between">
                  <dt>{t.report.fromOwnPoints}</dt>
                  <dd className="tabular-nums">
                    {money(p.goods_from_own_points)}
                  </dd>
                </div>
              )}
              {/* On a phone a point with nothing in it has no line, as the mock-up shows. */}
              {withConsumables && Number(p.consumables ?? "0") !== 0 && (
                <div className="flex justify-between">
                  <dt>{t.report.consumables}</dt>
                  <dd className="tabular-nums">{money(p.consumables)}</dd>
                </div>
              )}
              <div className="flex justify-between">
                <dt>{t.report.costs}</dt>
                <dd className="tabular-nums">
                  <Opens
                    to={costsOf(p.point_id)}
                    amount={p.costs}
                    money={money}
                  />
                </dd>
              </div>
              <div className="flex justify-between">
                <dt>{t.report.equipment}</dt>
                <dd className="tabular-nums">
                  <Opens to={equipmentOf} amount={p.write_off} money={money} />
                </dd>
              </div>
              {org && (
                <div className="mt-1 flex justify-between">
                  <dt>
                    {pluralText(
                      language,
                      p.working_days ?? 0,
                      t.report.sharedCostsDays,
                    )}
                  </dt>
                  <dd className="tabular-nums">+ {money(p.share)}</dd>
                </div>
              )}
            </dl>
            {withIngredients && (p.no_price ?? []).length > 0 && (
              <p className="text-caption text-text-muted">
                {fill(t.report.noPriceCard, {
                  names: (p.no_price ?? []).map((n) => n.name).join(", "),
                })}
              </p>
            )}
            {earnedOf(p)}
          </li>
        ))}
      </ul>
    );

    // The table by category: a category opens the Costs tab filtered by it and the point, the
    // write-off the Equipment tab. Labour is not in it.
    const categoryName = (c: MonthReport["categories"][number]) =>
      c.equipment ? t.report.writeOff : (c.category_name ?? "");
    const cellOf = (
      c: MonthReport["categories"][number],
      amount: string,
      point?: string,
    ) => (
      <Opens
        to={c.equipment ? equipmentOf : costsOf(point, c.category_id)}
        amount={amount}
        money={money}
      />
    );
    const byCategoryTable = (
      <div className="overflow-x-auto rounded-card border border-border-default">
        <table className="w-full border-collapse text-small text-text-primary">
          <thead className="bg-bg-subtle">
            <tr>
              <th scope="col" className={`${th} text-left`}>
                {t.report.category}
              </th>
              {data.points.map((p) => (
                <th key={p.point_id} scope="col" className={`${th} text-right`}>
                  {p.point_name}
                </th>
              ))}
              {org && (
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
            {data.categories.map((c) => (
              <tr
                key={c.equipment ? "equipment" : c.category_id}
                className="h-11 border-b border-border-default"
              >
                <th scope="row" className="px-4 text-left font-normal">
                  {categoryName(c)}
                </th>
                {c.points.map((amount, i) => (
                  <td key={i} className="px-4 text-right tabular-nums">
                    {cellOf(c, amount, data.points[i]?.point_id)}
                  </td>
                ))}
                {org && (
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
              {data.points.map((p, i) => (
                <td
                  key={p.point_id}
                  className="px-4 text-right font-semibold tabular-nums"
                >
                  {money(sum(data.categories.map((c) => c.points[i])))}
                </td>
              ))}
              {org && (
                <td className="px-4 text-right font-semibold tabular-nums">
                  {money(sum(data.categories.map((c) => c.shared)))}
                </td>
              )}
              <td className="px-4 text-right font-semibold tabular-nums">
                {money(sum(data.categories.map((c) => c.total)))}
              </td>
            </tr>
          </tfoot>
        </table>
      </div>
    );
    const categoryCards = (
      <ul className="flex flex-col gap-3">
        {data.categories.map((c) => (
          <li
            key={c.equipment ? "equipment" : c.category_id}
            aria-label={categoryName(c)}
            className="flex flex-col gap-2 rounded-card border border-border-default bg-bg-canvas px-4 py-3"
          >
            <div className="flex items-start justify-between gap-3">
              <span className="text-h3 text-text-primary">
                {categoryName(c)}
              </span>
              <span className="text-h3 text-text-primary tabular-nums">
                {money(c.total)}
              </span>
            </div>
            <dl className="flex flex-col gap-0.5 text-small text-text-secondary">
              {data.points.map((p, i) =>
                Number(c.points[i] ?? "0") === 0 ? null : (
                  <div key={p.point_id} className="flex justify-between">
                    <dt>{p.point_name}</dt>
                    <dd className="tabular-nums">
                      {cellOf(c, c.points[i] ?? "0", p.point_id)}
                    </dd>
                  </div>
                ),
              )}
              {org && Number(c.shared ?? "0") !== 0 && (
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

    body = (
      <div className="flex flex-col gap-6">
        <p className="text-small text-text-secondary max-md:hidden">
          {t.report.recalculated}
        </p>
        {totals}
        {undistributed !== undefined && Number(undistributed) !== 0 && (
          <Banner
            tone="info"
            title={fill(t.report.kept, { amount: money(undistributed) })}
          />
        )}
        <div className="md:hidden">
          <Segmented
            label={t.report.view}
            value={view}
            options={[
              { value: "points", label: t.report.byPoint },
              { value: "categories", label: t.report.byCategory },
            ]}
            onChange={(v) => set({ view: v })}
          />
        </div>
        <section
          className={`flex flex-col gap-3 ${view === "points" ? "" : "max-md:hidden"}`}
        >
          <div className="flex items-baseline justify-between gap-3 max-md:hidden">
            <h2 className="text-h3 text-text-primary">{t.report.byPoint}</h2>
            <span className="text-caption text-text-muted">
              {t.report.opens}
            </span>
          </div>
          <div className="max-md:hidden">{byPointTable}</div>
          <div className="md:hidden">{pointCards}</div>
          {showsEarned &&
            !withSales &&
            !data.points.every((p) => p.profit_before !== undefined) && (
              <p className="text-caption text-text-muted md:hidden">
                {t.report.earnedNoteShort}
              </p>
            )}
          {withIngredients && (
            <div className="flex flex-col gap-1 text-caption text-text-muted max-md:hidden">
              <p>
                {fill(t.report.ingredientsNote, {
                  counts: countsLine(),
                })}
              </p>
              {data.points
                .filter((p) => (p.no_price ?? []).length > 0)
                .map((p) => (
                  <p key={p.point_id}>
                    {fill(t.report.noPrice, {
                      point: p.point_name,
                      names: (p.no_price ?? []).map((n) => n.name).join(", "),
                    })}
                  </p>
                ))}
            </div>
          )}
          {rule !== undefined && (
            <>
              <p className="text-caption text-text-muted max-md:hidden">
                {rule}
              </p>
              <p className="text-caption text-text-muted md:hidden">
                {t.report.ruleShort}
              </p>
            </>
          )}
        </section>
        {earnedTable}
        <section
          className={`flex flex-col gap-3 ${view === "categories" ? "" : "max-md:hidden"}`}
        >
          <div className="flex items-baseline justify-between gap-3 max-md:hidden">
            <h2 className="text-h3 text-text-primary">{t.report.byCategory}</h2>
            <span className="text-caption text-text-muted">
              {t.report.withoutLabour}
            </span>
          </div>
          <div className="max-md:hidden">{byCategoryTable}</div>
          <div className="md:hidden">{categoryCards}</div>
        </section>
      </div>
    );
  }

  const switcher = <MonthSwitcher month={month} setMonth={setMonth} />;
  return (
    <section>
      <SectionHeader action={<div className="max-md:hidden">{switcher}</div>} />
      <div className="mb-4 md:hidden">{switcher}</div>
      {body}
    </section>
  );
}
