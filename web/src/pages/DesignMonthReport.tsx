import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useId, useState } from "react";
import { Link, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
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
// without payroll.view no labour. See docs/web/costs.md#month-report and docs/web/design.md.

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
export function DesignMonthReport({ taxes = false }: { taxes?: boolean }) {
  const { orgId = "" } = useParams();
  const [month, setMonth] = useMonth();
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const [view, setView] = useState<"points" | "categories">("points");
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
    const ownNote = pluralText(
      language,
      data.points.length,
      t.report.pointsOwnNote,
    );

    const totals = (
      <>
        <div
          className={`grid gap-4 max-md:hidden ${org ? "md:grid-cols-3" : "md:grid-cols-2"}`}
        >
          <Figure
            display
            label={monthCostLabel}
            amount={money(data.totals.total)}
            note={
              taxed ? (
                <>
                  <span className="block">
                    {t.report.monthCostNoteWithTaxes}
                  </span>
                  <span className="block">
                    {fill(t.report.orgLabourOpened, {
                      takeHome: money(data.totals.labour_take_home),
                      taxes: money(data.totals.labour_taxes),
                    })}
                  </span>
                </>
              ) : labour ? (
                t.report.monthCostNote
              ) : (
                t.report.monthCostNoteWithoutLabour
              )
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
          <span className="text-small text-accent-text">{monthCostLabel}</span>
          <span className="text-display text-text-primary tabular-nums">
            {money(data.totals.total)}
          </span>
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

    // The table by point: labour opens the month's payroll, costs the Costs tab filtered by the
    // point, equipment the Equipment tab.
    const heads = [
      ...(labour ? [labourLabel] : []),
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
            onChange={setView}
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
