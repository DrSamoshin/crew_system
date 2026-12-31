import { useMutation, useQuery } from "@tanstack/react-query";
import {
  AlertTriangle,
  ChevronLeft,
  ChevronRight,
  Download,
} from "lucide-react";
import { type ReactNode, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Icon } from "../components/Icon";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { BlocksPage } from "../components/ui/BlocksPage";
import { Button } from "../components/ui/Button";
import { EmptyState } from "../components/ui/EmptyState";
import {
  pinnedFilters,
  pinnedHead,
  pinnedTotal,
} from "../components/ui/pinned";
import { Segmented } from "../components/ui/Segmented";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { backToList, useListPlace, useListView } from "../lib/listView";
import { type Money, useMoney } from "../lib/money";
import { useListBlock } from "../lib/window-height";
import { CalculationTaxes, sumAmounts } from "./CalculationTaxes";
import { MineHeader, MonthSwitcher } from "./DesignCalendar";
import { absenceFormula, differs, thisMonth, useMonth } from "./Pay";
import { message, refused } from "./Staff";

// The Payroll tab of Economics, an employee's calculation and My pay, built from the mock-ups (the
// design flag). The figures are the server's; the screen lays them out, and adds up only the
// total row of the table by point and what an employee's lines charge to each point. See
// docs/web/payroll.md and docs/web/design.md.

type OrgPayroll = components["schemas"]["OrgPayroll"];
type PayrollPoint = components["schemas"]["PayrollPoint"];
type PayrollWarning = components["schemas"]["PayrollWarning"];
type EmployeePayroll = components["schemas"]["EmployeePayroll"];
type PayCharge = components["schemas"]["PayCharge"];

function format(
  d: string,
  options: Intl.DateTimeFormatOptions,
  locale: string,
): string {
  return new Intl.DateTimeFormat(locale, {
    ...options,
    timeZone: "UTC",
  }).format(new Date(`${d}T00:00:00Z`));
}

/** `9 Nov`. */
function shortDay(d: string, locale: string): string {
  return format(d, { day: "numeric", month: "short" }, locale);
}

/** `February 2026`, `Февраль 2026`: the month named on its own, capitalised, and the year. */
function monthLabel(month: string, locale: string): string {
  const name = monthName(month, locale);
  return `${name.slice(0, 1).toLocaleUpperCase(locale)}${name.slice(1)} ${month.slice(0, 4)}`;
}

function monthName(month: string, locale: string): string {
  return format(`${month}-01`, { month: "long" }, locale);
}

function range(first: string, last: string, locale: string): string {
  return first === last
    ? shortDay(first, locale)
    : `${shortDay(first, locale)} – ${shortDay(last, locale)}`;
}

/** The API's hours, `6.00`, in the language's number format with the same digits. */
function hoursOf(hours: string, locale: string): string {
  const digits = hours.split(".")[1]?.length ?? 0;
  return new Intl.NumberFormat(locale, {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
    useGrouping: false,
  }).format(Number(hours));
}

/** The hours a point was open in a month, `390.00`, with no digits a whole number does not need. */
function openingHours(hours: string | undefined, locale: string): string {
  return new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(
    Number(hours ?? "0"),
  );
}

/** Sums the API's amounts exactly, in cents, for a table's total row. */
export function sum(amounts: (string | undefined)[]): string {
  const cents = amounts.reduce(
    (total, a) => total + Math.round(Number(a ?? "0") * 100),
    0,
  );
  const sign = cents < 0 ? "-" : "";
  const abs = Math.abs(cents);
  return `${sign}${Math.floor(abs / 100)}.${String(abs % 100).padStart(2, "0")}`;
}

/** Hands the browser a file to save; a browser without object URLs gets nothing. */
function save(blob: Blob, name: string) {
  if (typeof URL.createObjectURL !== "function") {
    return;
  }
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function warningText(
  w: PayrollWarning,
  money: Money,
  t: Dictionary,
  locale: string,
): string {
  return w.kind === "sick_leave_waiting"
    ? fill(t.payroll.sickLeaveWaiting, {
        name: w.name,
        dates: range(w.starts_on, w.ends_on, locale),
      })
    : fill(t.payroll.vacationDiffers, {
        name: w.name,
        entered: w.amount === undefined ? "—" : money(w.amount),
        calculated:
          w.calculated_amount === undefined ? "—" : money(w.calculated_amount),
      });
}

/** A figure on a card: its label, the amount and a line under it. */
export function Figure({
  label,
  amount,
  note,
  main = false,
  display = main,
  loss = false,
}: {
  label: string;
  amount: string;
  note?: ReactNode;
  // The page's main figure, on an accent card.
  main?: boolean;
  // The page's main total, in the display size.
  display?: boolean;
  // Below zero, in red.
  loss?: boolean;
}) {
  return (
    <div
      className={`flex flex-col gap-1 rounded-card border px-5 py-4 ${
        main
          ? "border-accent-border bg-accent-subtle"
          : "border-border-default bg-bg-canvas"
      }`}
    >
      <span
        className={`text-small ${main ? "text-accent-text" : "text-text-secondary"}`}
      >
        {label}
      </span>
      <span
        className={`tabular-nums ${loss ? "text-status-missed-text" : "text-text-primary"} ${display ? "text-display" : "text-h1"}`}
      >
        {amount}
      </span>
      {note !== undefined && (
        <span className="text-caption text-text-muted">{note}</span>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------------------------
// The month's payroll

function Warnings({
  warnings,
  money,
}: {
  warnings: PayrollWarning[];
  money: Money;
}) {
  const [shown, setShown] = useState(false);
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  if (warnings.length === 0) {
    return null;
  }
  return (
    <Banner tone="warning">
      <div className="flex items-center justify-between gap-3 md:hidden">
        <span className="flex items-center gap-2 text-body-strong">
          <Icon icon={AlertTriangle} />
          {pluralText(language, warnings.length, t.payroll.attention)}
        </span>
        <button
          type="button"
          className="inline-flex items-center gap-1 text-body-strong"
          aria-expanded={shown}
          onClick={() => setShown(!shown)}
        >
          {shown ? t.payroll.hide : t.payroll.show}
          <Icon icon={ChevronRight} />
        </button>
      </div>
      <ul
        aria-label={t.payroll.warnings}
        className={`flex flex-col gap-1 ${shown ? "max-md:mt-2" : "max-md:hidden"}`}
      >
        {warnings.map((w) => (
          <li key={`${w.kind}/${w.absence_id}`} className="flex gap-2">
            <span className="mt-0.5 shrink-0">
              <Icon icon={AlertTriangle} />
            </span>
            {warningText(w, money, t, locale)}
          </li>
        ))}
      </ul>
    </Banner>
  );
}

const th = `h-10 ${pinnedHead} px-4 text-caption font-semibold text-text-muted`;

/** The table by point, with its total row in the organisation's view. */
function PointsTable({
  data,
  org,
  taxed,
  byHours,
  money,
}: {
  data: OrgPayroll;
  org: boolean;
  // With taxes: Taxes stand between Absences and Labour of the point, which includes them.
  taxed: boolean;
  // Opening hours in place of Working days (the month_economics feature).
  byHours: boolean;
  money: Money;
}) {
  const t = useT();
  const locale = useLocale();
  const block = useListBlock(true);
  const cells = (p: {
    shifts: string;
    salaries: string;
    absences: string;
    taxes?: string | undefined;
    labour: string;
    working_days?: number | undefined;
    opening_hours?: string | undefined;
    share?: string | undefined;
    after_distribution?: string | undefined;
  }) => [
    money(p.shifts),
    money(p.salaries),
    money(p.absences),
    ...(taxed ? [money(p.taxes ?? "0.00")] : []),
    money(p.labour),
    ...(org
      ? [
          byHours
            ? openingHours(p.opening_hours, locale)
            : String(p.working_days ?? 0),
          money(p.share),
          money(p.after_distribution),
        ]
      : []),
  ];
  const heads = [
    t.payroll.shifts,
    t.payroll.salaries,
    t.payroll.absences,
    ...(taxed ? [t.taxes.taxes] : []),
    t.payroll.labourOfThePoint,
    ...(org
      ? [
          byHours ? t.payroll.openingHours : t.payroll.workingDays,
          t.payroll.sharedCosts,
          t.payroll.afterDistribution,
        ]
      : []),
  ];
  const total =
    org && data.totals !== undefined
      ? {
          shifts: sum(data.points.map((p) => p.shifts)),
          salaries: sum(data.points.map((p) => p.salaries)),
          absences: sum(data.points.map((p) => p.absences)),
          taxes: sum(data.points.map((p) => p.taxes)),
          labour: data.totals.labour,
          working_days: data.points.reduce(
            (n, p) => n + (p.working_days ?? 0),
            0,
          ),
          opening_hours: sum(data.points.map((p) => p.opening_hours)),
          share: sum(data.points.map((p) => p.share)),
          after_distribution: sum(data.points.map((p) => p.after_distribution)),
        }
      : undefined;
  return (
    <div
      {...block}
      className="scroll-pt-10 overflow-x-auto overflow-y-auto rounded-card border border-border-default"
    >
      <table className="w-full border-collapse text-small text-text-primary">
        <thead className="bg-bg-subtle">
          <tr>
            <th scope="col" className={`${th} text-left`}>
              {t.payroll.point}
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
              className="h-11 border-b border-border-default last:border-b-0"
            >
              <th scope="row" className="px-4 text-left font-normal">
                {p.name}
              </th>
              {cells(p).map((c, i) => (
                <td key={i} className="px-4 text-right tabular-nums">
                  {c}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
        {total !== undefined && (
          <tfoot className="bg-bg-subtle">
            <tr className={`h-11 ${pinnedTotal}`}>
              <th scope="row" className="px-4 text-left font-normal">
                {t.payroll.total}
              </th>
              {cells(total).map((c, i) => (
                <td
                  key={i}
                  className="px-4 text-right font-semibold tabular-nums"
                >
                  {c}
                </td>
              ))}
            </tr>
          </tfoot>
        )}
      </table>
    </div>
  );
}

function PointCards({
  points,
  org,
  taxed,
  byHours,
  money,
}: {
  points: PayrollPoint[];
  org: boolean;
  taxed: boolean;
  byHours: boolean;
  money: Money;
}) {
  const t = useT();
  const { language } = useLanguage();
  return (
    <ul className="flex flex-col gap-3">
      {points.map((p) => (
        <li
          key={p.point_id}
          aria-label={p.name}
          className="flex flex-col gap-2 rounded-card border border-border-default bg-bg-canvas px-4 py-3"
        >
          <div className="flex items-start justify-between gap-3">
            <span className="text-h3 text-text-primary">{p.name}</span>
            <span className="flex flex-col items-end">
              <span className="text-h3 text-text-primary tabular-nums">
                {money(org ? p.after_distribution : p.labour)}
              </span>
              {org && (
                <span className="text-caption text-text-muted">
                  {t.payroll.afterDistributionNote}
                </span>
              )}
            </span>
          </div>
          {org && (
            <dl className="flex flex-col gap-0.5 text-small text-text-secondary">
              <div className="flex justify-between">
                <dt>{t.payroll.labourOfThePoint}</dt>
                <dd className="tabular-nums">{money(p.labour)}</dd>
              </div>
              <div className="flex justify-between">
                <dt>
                  {byHours
                    ? pluralText(
                        language,
                        Number(p.opening_hours ?? "0"),
                        t.payroll.sharedCostsHours,
                      )
                    : pluralText(
                        language,
                        p.working_days ?? 0,
                        t.payroll.sharedCostsDays,
                      )}
                </dt>
                <dd className="tabular-nums">+ {money(p.share)}</dd>
              </div>
            </dl>
          )}
          <span className="text-caption text-text-muted">
            {fill(t.payroll.pointSummary, {
              shifts: money(p.shifts),
              salaries: money(p.salaries),
              absences: money(p.absences),
            })}
            {taxed &&
              ` · ${fill(t.taxes.pointTaxes, { amount: money(p.taxes ?? "0.00") })}`}
          </span>
        </li>
      ))}
    </ul>
  );
}

/**
 * `/orgs/{org_id}/payroll?month=` from the mock-ups, the Payroll tab of Economics. With
 * org.payroll.view the organisation's view — totals, warnings, the table by point with its rule,
 * the table by employee opening a calculation, and the CSV export; with point.payroll.view only,
 * the labour of those points and the parts of employees' pay charged to them. The server decides
 * which view comes. A phone shows the main total and either the points or the employees. With
 * parts (the payroll_parts feature) shared costs kept on the organisation show as their own line.
 * With taxes (the pay_taxes feature), while the month has a list, the With taxes layout: take-home,
 * taxes and the total with taxes, a point's taxes, each employee's taxes by name.
 * With byHours (the month_economics feature) shared costs are distributed by opening hours, which
 * stand in place of working days.
 * See docs/web/payroll.md#the-months-payroll and #with-taxes.
 */
export function DesignPayroll({
  parts,
  taxes = false,
  byHours = false,
}: {
  parts: boolean;
  taxes?: boolean;
  byHours?: boolean;
}) {
  const { orgId = "" } = useParams();
  const navigate = useNavigate();
  const [month, setMonth] = useMonth();
  const money = useMoney();
  const t = useT();
  const { language } = useLanguage();
  const [{ view }, set] = useListView({ view: ["employees", "points"] });
  const payroll = useQuery({
    queryKey: ["orgs", orgId, "payroll", month],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/payroll",
        { params: { path: { org_id: orgId }, query: { month } } },
      );
      return data ?? refused(response, error);
    },
  });
  const exported = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/payroll/export",
        {
          params: { path: { org_id: orgId }, query: { month } },
          parseAs: "blob",
        },
      );
      if (data === undefined) {
        refused(response, error);
      }
      save(data, `payroll-${month}.csv`);
    },
  });
  // The block of the employees, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(payroll.data !== undefined, block);
  const data = payroll.data;
  const totals = data?.totals;
  const org = totals !== undefined;
  const undistributed = totals?.undistributed;
  const kept = parts && undistributed !== undefined && undistributed !== "0.00";
  // The With taxes layout, while the month has a list: the server then answers the taxes.
  const taxed =
    taxes &&
    data !== undefined &&
    (totals?.taxes !== undefined ||
      data.points.some((p) => p.taxes !== undefined) ||
      data.employees.some((e) => e.taxes !== undefined));
  const taxNames =
    data?.employees
      .find((e) => e.taxes !== undefined)
      ?.taxes?.map((x) => x.name) ?? [];
  const flags = new Map<string, PayrollWarning["kind"][]>();
  for (const w of data?.warnings ?? []) {
    flags.set(w.employee_id, [...(flags.get(w.employee_id) ?? []), w.kind]);
  }
  const calculation = (employeeId: string) =>
    `/orgs/${orgId}/staff/${employeeId}/payroll?month=${month}`;

  const controls = (
    <div className="flex items-center gap-3 max-md:w-full">
      <div className="max-md:flex-1">
        <MonthSwitcher month={month} setMonth={setMonth} />
      </div>
      {org && (
        <Button
          variant="primary"
          disabled={exported.isPending}
          onClick={() => exported.mutate()}
        >
          <span className="max-md:hidden">{t.payroll.exportCsv}</span>
          <span className="md:hidden">{t.payroll.csv}</span>
          <Icon icon={Download} />
        </Button>
      )}
    </div>
  );

  let body: ReactNode;
  if (payroll.isError) {
    body = (
      <ErrorPanel
        title={t.payroll.loadFailed}
        onRetry={() => void payroll.refetch()}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={6} />;
  } else {
    const labour = org ? undefined : sum(data.points.map((p) => p.labour));
    const employees =
      data.employees.length === 0 ? (
        <EmptyState title={t.payroll.nobody} help={t.payroll.nobodyHelp} />
      ) : (
        <>
          <div className="max-md:hidden">
            <Table
              scrolls
              onBlock={setBlock}
              columns={[
                { label: t.payroll.employee },
                { label: "" },
                { label: t.payroll.salaries, align: "right" },
                { label: t.payroll.shifts, align: "right" },
                { label: t.payroll.absences, align: "right" },
                ...(taxed
                  ? [
                      { label: t.taxes.takeHome, align: "right" as const },
                      ...taxNames.map((n) => ({
                        label: n,
                        align: "right" as const,
                      })),
                      {
                        label: t.taxes.totalWithTaxes,
                        align: "right" as const,
                      },
                    ]
                  : [{ label: t.payroll.total, align: "right" as const }]),
              ]}
              opensRows
            >
              {data.employees.map((e) => (
                <TableRow
                  key={e.employee_id}
                  onOpen={() => void navigate(calculation(e.employee_id))}
                >
                  <TableCell>
                    <span className="text-body-strong text-text-primary">
                      {e.name}
                    </span>
                  </TableCell>
                  <TableCell>
                    <EmployeeBadges kinds={flags.get(e.employee_id)} />
                  </TableCell>
                  <TableCell align="right">{money(e.salaries)}</TableCell>
                  <TableCell align="right">{money(e.shifts)}</TableCell>
                  <TableCell align="right">{money(e.absences)}</TableCell>
                  {taxed ? (
                    <>
                      <TableCell align="right">
                        <span className="font-semibold">{money(e.total)}</span>
                      </TableCell>
                      {taxNames.map((n) => (
                        <TableCell key={n} align="right">
                          {money(
                            e.taxes?.find((x) => x.name === n)?.amount ??
                              "0.00",
                          )}
                        </TableCell>
                      ))}
                      <TableCell align="right">
                        <span className="font-semibold">
                          {money(e.total_with_taxes ?? e.total)}
                        </span>
                      </TableCell>
                    </>
                  ) : (
                    <TableCell align="right">
                      <span className="font-semibold">{money(e.total)}</span>
                    </TableCell>
                  )}
                </TableRow>
              ))}
            </Table>
          </div>
          <ul className="flex flex-col md:hidden">
            {data.employees.map((e) => (
              <li
                key={e.employee_id}
                className="border-b border-border-default"
              >
                <Link
                  to={calculation(e.employee_id)}
                  className="flex items-center justify-between gap-3 py-3"
                >
                  <span className="flex flex-col">
                    <span className="text-body-strong text-text-primary">
                      {e.name}
                    </span>
                    <span className="text-caption text-text-muted">
                      {[
                        e.salaries !== "0.00" &&
                          fill(t.payroll.salaryAmount, {
                            amount: money(e.salaries),
                          }),
                        e.shifts !== "0.00" &&
                          fill(t.payroll.shiftsAmount, {
                            amount: money(e.shifts),
                          }),
                        e.absences !== "0.00" &&
                          fill(t.payroll.absencesAmount, {
                            amount: money(e.absences),
                          }),
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                    {taxed && (
                      <span className="text-caption text-text-muted">
                        {fill(t.taxes.takeHomeAndTaxes, {
                          takeHome: money(e.total),
                          taxes: money(
                            sum((e.taxes ?? []).map((x) => x.amount)),
                          ),
                        })}
                      </span>
                    )}
                  </span>
                  <span className="flex items-center gap-2">
                    <span className="flex flex-col items-end gap-1">
                      <span className="text-body-strong text-text-primary tabular-nums">
                        {money(
                          taxed ? (e.total_with_taxes ?? e.total) : e.total,
                        )}
                      </span>
                      <EmployeeBadges kinds={flags.get(e.employee_id)} />
                    </span>
                    <span className="text-text-muted">
                      <Icon icon={ChevronRight} />
                    </span>
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </>
      );
    const rule = !org ? (
      t.payroll.ruleOwn
    ) : byHours ? (
      <>
        <span className="max-md:hidden">{t.payroll.ruleOrgHours}</span>
        <span className="md:hidden">{t.payroll.ruleOrgHoursShort}</span>
      </>
    ) : (
      t.payroll.ruleOrg
    );
    body = (
      <div className="flex flex-col gap-6">
        <p className="text-small text-text-secondary max-md:hidden">
          {t.payroll.recalculated}
        </p>
        {totals !== undefined && taxed ? (
          <>
            <div className="grid gap-4 max-md:hidden md:grid-cols-3">
              <Figure
                display
                label={t.taxes.takeHome}
                amount={money(totals.payroll)}
                note={t.taxes.takeHomeNote}
              />
              <Figure
                display
                label={t.taxes.taxes}
                amount={money(totals.taxes)}
                note={taxNames.join(", ")}
              />
              <Figure
                display
                label={t.taxes.totalWithTaxes}
                amount={money(totals.total_with_taxes)}
                note={fill(t.taxes.totalWithTaxesNote, {
                  points: money(totals.labour),
                  shared: money(totals.shared),
                })}
              />
            </div>
            <div className="flex flex-col gap-1 rounded-card border border-accent-border bg-accent-subtle px-4 py-3 md:hidden">
              <span className="text-small text-accent-text">
                {t.taxes.totalWithTaxes}
              </span>
              <span className="text-display text-text-primary tabular-nums">
                {money(totals.total_with_taxes)}
              </span>
              <span className="flex justify-between text-small text-text-secondary">
                {t.taxes.takeHome}
                <span className="tabular-nums">{money(totals.payroll)}</span>
              </span>
              <span className="flex justify-between text-small text-text-secondary">
                {t.taxes.taxes}
                <span className="tabular-nums">{money(totals.taxes)}</span>
              </span>
            </div>
          </>
        ) : totals !== undefined ? (
          <>
            <div className="grid gap-4 max-md:hidden md:grid-cols-3">
              <Figure
                display
                label={t.payroll.orgPayroll}
                amount={money(totals.payroll)}
                note={t.payroll.orgPayrollNote}
              />
              <Figure
                label={t.payroll.labourOfPoints}
                amount={money(totals.labour)}
                note={pluralText(
                  language,
                  data.points.length,
                  t.payroll.pointCount,
                )}
              />
              <Figure
                label={t.payroll.sharedCosts}
                amount={money(totals.shared)}
                note={t.payroll.sharedCostsNote}
              />
            </div>
            <div className="flex flex-col gap-1 rounded-card border border-accent-border bg-accent-subtle px-4 py-3 md:hidden">
              <span className="text-small text-accent-text">
                {t.payroll.orgPayroll}
              </span>
              <span className="text-display text-text-primary tabular-nums">
                {money(totals.payroll)}
              </span>
              <span className="flex justify-between text-small text-text-secondary">
                {t.payroll.labourOfPoints}
                <span className="tabular-nums">{money(totals.labour)}</span>
              </span>
              <span className="flex justify-between text-small text-text-secondary">
                {t.payroll.sharedCosts}
                <span className="tabular-nums">{money(totals.shared)}</span>
              </span>
            </div>
          </>
        ) : (
          <Figure
            main
            label={t.payroll.labourOfYourPoints}
            amount={money(labour)}
            note={t.payroll.payChargedToYourPoints}
          />
        )}
        {kept && (
          <Banner
            tone="info"
            title={fill(t.payroll.kept, { amount: money(undistributed) })}
          >
            {t.payroll.keptText}
          </Banner>
        )}
        <Warnings warnings={data.warnings ?? []} money={money} />
        <div className={`md:hidden ${pinnedFilters}`}>
          <Segmented
            label={t.payroll.view}
            value={view}
            options={[
              { value: "points", label: t.payroll.byPoint },
              { value: "employees", label: t.payroll.byEmployee },
            ]}
            onChange={(v) => set({ view: v })}
          />
        </div>
        <section
          className={`flex flex-col gap-3 ${view === "points" ? "" : "max-md:hidden"}`}
        >
          <h2 className="text-h3 text-text-primary max-md:hidden">
            {t.payroll.byPoint}
          </h2>
          <div className="max-md:hidden">
            <PointsTable
              data={data}
              org={org}
              taxed={taxed}
              byHours={byHours}
              money={money}
            />
          </div>
          <div className="md:hidden">
            <PointCards
              points={data.points}
              org={org}
              taxed={taxed}
              byHours={byHours}
              money={money}
            />
          </div>
          <p className="text-caption text-text-muted">{rule}</p>
        </section>
        <section
          className={`flex flex-col gap-3 ${view === "employees" ? "" : "max-md:hidden"}`}
        >
          <div className="flex items-baseline justify-between gap-3 max-md:hidden">
            <h2 className="text-h3 text-text-primary">
              {t.payroll.byEmployee}
            </h2>
            <span className="text-caption text-text-muted">
              {t.payroll.rowOpens}
            </span>
          </div>
          {!org && (
            <p className="text-caption text-text-muted">{t.payroll.yourPart}</p>
          )}
          {employees}
        </section>
        {taxed && (
          <p className="text-caption text-text-muted">
            <span className="max-md:hidden">{t.taxes.averageRates}</span>
            <span className="md:hidden">{t.taxes.averageRatesShort}</span>
          </p>
        )}
        {exported.isError && (
          <Banner tone="error">{message(exported.error)}</Banner>
        )}
      </div>
    );
  }

  return (
    <BlocksPage>
      <SectionHeader action={<div className="max-md:hidden">{controls}</div>} />
      <div className="mb-4 md:hidden">{controls}</div>
      {body}
    </BlocksPage>
  );
}

function EmployeeBadges({ kinds: k }: { kinds?: PayrollWarning["kind"][] }) {
  const t = useT();
  if (k === undefined) {
    return null;
  }
  return (
    <span className="flex gap-1">
      {k.includes("vacation_differs") && (
        <Badge tone="warning">{t.payroll.differsBadge}</Badge>
      )}
      {k.includes("sick_leave_waiting") && (
        <Badge tone="warning">{t.payroll.noAmountBadge}</Badge>
      )}
    </span>
  );
}

// ---------------------------------------------------------------------------------------------
// An employee's calculation

interface Line {
  key: string;
  label: string;
  formula: string;
  charges: PayCharge[];
  amount: string;
  note?: string;
  // How a salary line was divided: "by shifts 12 : 6", "by opening hours 390 : 312" or "equally".
  division?: string;
}

/**
 * How a salary line was divided: by the role's shifts at each
 * point ("by shifts 12 : 6"), or when it had none by the opening hours of its points with byHours
 * ("by opening hours 390 : 312"), and equally without it or when no point had any; nothing for a
 * single charge with no shifts. See docs/operations/staff/pay.md#where-a-salary-is-charged and
 * docs/operations/economics/point-economics.md#common-costs-go-by-working-hours.
 */
function divisionOf(
  charges: PayCharge[],
  t: Dictionary,
  locale: string,
  byHours: boolean,
): string | undefined {
  if (charges.some((c) => c.shifts !== undefined)) {
    return fill(t.payroll.byShifts, {
      counts: charges.map((c) => String(c.shifts ?? 0)).join(" : "),
    });
  }
  if (charges.length < 2) {
    return undefined;
  }
  return byHours && charges.some((c) => c.opening_hours !== undefined)
    ? fill(t.payroll.byOpeningHours, {
        counts: charges
          .map((c) => openingHours(c.opening_hours, locale))
          .join(" : "),
      })
    : t.payroll.equally;
}

/**
 * The calculation's lines: a salary is by calendar days and says how it was divided, and shifts at
 * a rate per shift read count × rate.
 */
function linesOf(
  data: EmployeePayroll,
  money: Money,
  t: Dictionary,
  locale: string,
  byHours: boolean,
): Line[] {
  return [
    ...data.salaries.map((l, i): Line => ({
      key: `s${i}`,
      label: fill(t.payroll.salaryLine, { role: l.role_name }),
      formula:
        l.divided === true
          ? fill(t.payroll.dividedDays, {
              days: String(l.days),
              of: String(l.of),
            })
          : fill(t.payroll.salaryCalendarDays, {
              salary: l.salary === undefined ? "—" : money(l.salary),
              days: String(l.days),
              of: String(l.of),
            }),
      charges: l.charges,
      amount: l.amount,
      ...(l.divided !== true && {
        division: divisionOf(l.charges, t, locale, byHours),
      }),
    })),
    // The shifts at a rate per shift at a point are lines of their own, "Runner, shifts 2 × 20.00",
    // whose amounts are exact; the hourly part keeps the rest.
    ...data.shifts.flatMap((l): Line[] => {
      const perShift = l.parts.filter((p) => p.shifts !== undefined);
      const hourly = l.parts.filter((p) => !perShift.includes(p));
      const charged = (amount: string): PayCharge[] => [
        { point_id: l.point_id, point_name: l.point_name, amount },
      ];
      const perShiftAmount = (p: (typeof l.parts)[number]) =>
        ((Math.round(Number(p.rate) * 100) * (p.shifts ?? 0)) / 100).toFixed(2);
      const rest = (
        (Math.round(Number(l.amount) * 100) -
          perShift.reduce(
            (n, p) => n + Math.round(Number(perShiftAmount(p)) * 100),
            0,
          )) /
        100
      ).toFixed(2);
      return [
        ...(hourly.length > 0
          ? [
              {
                key: `h${l.point_id}`,
                label: fill(t.payroll.shiftsLine, {
                  roles: [...new Set(hourly.map((p) => p.role_name))].join(
                    ", ",
                  ),
                }),
                formula: hourly
                  .map((p) =>
                    fill(t.payroll.hoursTimesRate, {
                      hours: hoursOf(p.hours, locale),
                      rate: money(p.rate),
                    }),
                  )
                  .join(" + "),
                charges: charged(perShift.length > 0 ? rest : l.amount),
                amount: perShift.length > 0 ? rest : l.amount,
              },
            ]
          : []),
        ...perShift.map((p, i): Line => ({
          key: `p${l.point_id}-${p.role_id}-${i}`,
          label: fill(t.payroll.shiftsLine, { roles: p.role_name }),
          formula: fill(t.payroll.shiftsTimesRate, {
            count: String(p.shifts),
            rate: money(p.rate),
          }),
          charges: charged(perShiftAmount(p)),
          amount: perShiftAmount(p),
        })),
      ];
    }),
    ...data.absences.map((l): Line => {
      const note = differs(l, money, t);
      return {
        key: l.absence_id,
        label: `${t.kinds[l.kind]}, ${range(l.starts_on, l.ends_on, locale)}`,
        formula:
          l.divided === true
            ? t.payroll.pointsShare
            : absenceFormula(l, money, t),
        charges: l.charges,
        amount: l.amount,
        ...(note !== undefined && { note }),
      };
    }),
  ];
}

const pointOf = (c: PayCharge, t: Dictionary) =>
  c.point_name ?? t.payroll.sharedCosts;

function chargedText(
  charges: PayCharge[],
  money: Money,
  t: Dictionary,
): string {
  if (charges.length === 1 && charges[0] !== undefined) {
    return pointOf(charges[0], t);
  }
  return charges.map((c) => `${pointOf(c, t)} ${money(c.amount)}`).join(" · ");
}

/** What is charged where, summed over the lines: one card per point, then shared costs. */
function byPlace(lines: Line[], t: Dictionary): [string, string][] {
  const amounts = new Map<string, string[]>();
  for (const l of lines) {
    for (const c of l.charges) {
      const place = pointOf(c, t);
      amounts.set(place, [...(amounts.get(place) ?? []), c.amount]);
    }
  }
  return [...amounts].map(([place, list]) => [place, sum(list)]);
}

/**
 * An employee's calculation: every line with its formula and where it is charged; the total is the
 * sum of the rounded lines. A point-level reader's part (charged_elsewhere given, with parts)
 * shows the lines and shares charged to their points, their total, and a note that pay is charged
 * elsewhere, without amounts. See docs/web/payroll.md#an-employees-calculation.
 */
function Calculation({
  data,
  month,
  part,
  title,
  taxes = false,
  byHours,
}: {
  data: EmployeePayroll;
  month: string;
  part: boolean;
  title: string;
  // With taxes (the pay_taxes feature) the taxes stand under the total while the month has a list.
  taxes?: boolean;
  // A salary with no shifts says it was divided by opening hours (the month_economics feature).
  byHours: boolean;
}) {
  const money = useMoney();
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const lines = linesOf(data, money, t, locale, byHours);
  const tax = taxes ? data.taxes : undefined;
  const places = part || tax !== undefined ? [] : byPlace(lines, t);
  const total = part
    ? t.payroll.yourPointsPart
    : tax !== undefined
      ? t.taxes.takeHomeOfLines
      : t.payroll.totalOfLines;
  const note = part
    ? data.charged_elsewhere === true
      ? t.payroll.chargedElsewhere
      : undefined
    : t.payroll.recalculatedUntilClosed;
  return (
    <div className="flex flex-col gap-6">
      <div className="grid gap-4 md:grid-cols-3">
        <Figure
          main
          label={title}
          amount={money(data.total)}
          note={
            tax === undefined ? (
              note
            ) : (
              <>
                {/* On a phone the total with taxes takes the place of "recalculated"; a point
                    reader keeps the note on pay charged elsewhere. */}
                {note !== undefined && (
                  <span className={part ? "block" : "max-md:hidden"}>
                    {note}
                  </span>
                )}
                <span className="md:hidden">
                  {fill(t.taxes.withTaxes, {
                    amount: money(tax.total_with_taxes),
                  })}
                </span>
              </>
            )
          }
        />
        {tax !== undefined && (
          <>
            <div className="max-md:hidden">
              <Figure
                label={t.taxes.taxes}
                amount={money(sumAmounts(tax.taxes.map((x) => x.amount)))}
              />
            </div>
            <div className="max-md:hidden">
              <Figure
                label={t.taxes.totalWithTaxes}
                amount={money(tax.total_with_taxes)}
              />
            </div>
          </>
        )}
        {places.length > 1 &&
          places.map(([place, amount]) => (
            <div key={place} className="max-md:hidden">
              <Figure
                label={fill(t.payroll.chargedTo, { place })}
                amount={money(amount)}
              />
            </div>
          ))}
      </div>
      {data.unpaid_shifts !== undefined && data.unpaid_shifts > 0 && (
        <Banner tone="warning">
          {pluralText(language, data.unpaid_shifts, t.payroll.unpaidShifts)}
        </Banner>
      )}
      <section className="flex flex-col gap-3">
        <h2 className="text-h3 text-text-primary max-md:text-micro max-md:text-text-muted max-md:uppercase">
          {t.payroll.howCalculated}
        </h2>
        {lines.length === 0 ? (
          <EmptyState
            title={t.payroll.nothing}
            help={fill(t.payroll.nothingHelp, {
              month: monthName(month, locale),
            })}
          />
        ) : (
          <>
            <div className="max-md:hidden">
              <div className="overflow-x-auto rounded-card border border-border-default">
                <table className="w-full border-collapse text-small text-text-primary">
                  <thead className="bg-bg-subtle">
                    <tr>
                      <th scope="col" className={`${th} text-left`}>
                        {t.payroll.line}
                      </th>
                      <th scope="col" className={`${th} text-left`}>
                        {t.payroll.calculation}
                      </th>
                      <th scope="col" className={`${th} text-left`}>
                        {t.payroll.chargedToHead}
                      </th>
                      <th scope="col" className={`${th} text-right`}>
                        {t.payroll.amount}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {lines.map((l) => (
                      <tr
                        key={l.key}
                        className="border-b border-border-default"
                      >
                        <th
                          scope="row"
                          className="px-4 py-3 text-left text-body-strong"
                        >
                          {l.label}
                          {l.note !== undefined && (
                            <span className="block text-caption font-normal text-status-absence-text">
                              {l.note}
                            </span>
                          )}
                        </th>
                        <td className="px-4 py-3 text-text-secondary tabular-nums">
                          {l.formula}
                        </td>
                        <td className="px-4 py-3 text-text-secondary tabular-nums">
                          {l.division !== undefined && `${l.division}, `}
                          {chargedText(l.charges, money, t)}
                        </td>
                        <td className="px-4 py-3 text-right text-body-strong tabular-nums">
                          {money(l.amount)}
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
                        {total}
                      </th>
                      <td className="px-4 py-3 text-right text-h3 tabular-nums">
                        {money(data.total)}
                      </td>
                    </tr>
                  </tfoot>
                </table>
              </div>
            </div>
            <ul className="flex flex-col gap-3 md:hidden">
              {lines.map((l) => (
                <li
                  key={l.key}
                  className="flex flex-col gap-0.5 rounded-card border border-border-default px-4 py-3"
                >
                  <span className="flex items-start justify-between gap-3">
                    <span className="text-body-strong text-text-primary">
                      {l.label}
                    </span>
                    <span className="text-body-strong text-text-primary tabular-nums">
                      {money(l.amount)}
                    </span>
                  </span>
                  <span className="text-body text-text-secondary tabular-nums">
                    {l.formula}
                  </span>
                  <span className="text-caption text-text-muted">
                    → {l.division !== undefined && `${l.division}, `}
                    {chargedText(l.charges, money, t)}
                  </span>
                  {l.note !== undefined && (
                    <span className="text-caption text-status-absence-text">
                      {l.note}
                    </span>
                  )}
                </li>
              ))}
              <li className="flex justify-between gap-3 border-t border-border-default pt-3">
                <span className="text-body text-text-secondary">
                  {tax !== undefined && !part ? t.taxes.takeHome : total}
                </span>
                <span className="text-body-strong text-text-primary tabular-nums">
                  {money(data.total)}
                </span>
              </li>
            </ul>
          </>
        )}
      </section>
      {tax !== undefined && <CalculationTaxes taxes={tax} money={money} />}
    </div>
  );
}

/** The payroll as it was last looked at, in the month the calculation is of. */
function backToPayroll(orgId: string, month: string) {
  const { to, state } = backToList(`/orgs/${orgId}/payroll`);
  const [path = "", search = ""] = to.split("?");
  const params = new URLSearchParams(search);
  if ((params.get("month") ?? thisMonth()) !== month) {
    params.set("month", month);
  }
  const kept = params.toString();
  return { to: kept === "" ? path : `${path}?${kept}`, state };
}

/**
 * `/orgs/{org_id}/staff/{employee_id}/payroll?month=` from the mock-ups: an employee's calculation,
 * opened from the month's payroll or the card. With parts a point-level reader sees only their
 * points' part. With taxes (the pay_taxes feature) the taxes stand under the total.
 */
export function DesignEmployeePay({
  parts,
  taxes = false,
  byHours = false,
}: {
  parts: boolean;
  taxes?: boolean;
  byHours?: boolean;
}) {
  const { orgId = "", employeeId = "" } = useParams();
  const [month, setMonth] = useMonth();
  const t = useT();
  const locale = useLocale();
  const pay = useQuery({
    queryKey: ["orgs", orgId, "staff", employeeId, "payroll", month],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/staff/{employee_id}/payroll",
        {
          params: {
            path: { org_id: orgId, employee_id: employeeId },
            query: { month },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const data = pay.data;
  const part = parts && data?.charged_elsewhere !== undefined;
  return (
    <section className="flex flex-col gap-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="flex flex-col gap-1">
          {/* A point reader comes back to the employee; the organisation's reader to the payroll. */}
          <Link
            {...(part
              ? { to: `/orgs/${orgId}/staff/${employeeId}` }
              : backToPayroll(orgId, month))}
            className="inline-flex items-center gap-1 self-start text-small text-text-secondary"
          >
            <Icon icon={ChevronLeft} />
            {part
              ? (data?.name ?? "")
              : fill(t.payroll.backToPayroll, {
                  month: monthLabel(month, locale),
                })}
          </Link>
          <h1 className={`text-h1 text-text-primary ${part ? "sr-only" : ""}`}>
            {data?.name ?? t.payroll.calculationTitle}
          </h1>
        </div>
        <MonthSwitcher month={month} setMonth={setMonth} />
      </div>
      {pay.isError ? (
        <ErrorPanel
          title={t.payroll.calculationLoadFailed}
          onRetry={() => void pay.refetch()}
        />
      ) : data === undefined ? (
        <SkeletonRows rows={4} />
      ) : (
        <Calculation
          data={data}
          month={month}
          part={part}
          taxes={taxes}
          byHours={byHours}
          title={
            part
              ? t.payroll.payChargedToYourPoints
              : fill(t.payroll.payFor, { month: monthName(month, locale) })
          }
        />
      )}
    </section>
  );
}

/**
 * `/orgs/{org_id}/me/payroll?month=` from the mock-ups, in Mine: the user's own calculation, for
 * every employee with no right. Built for a phone first. With taxes (the pay_taxes feature) the
 * taxes stand under the total.
 */
export function DesignMyPay({
  taxes = false,
  byHours = false,
}: {
  taxes?: boolean;
  byHours?: boolean;
}) {
  const { orgId = "" } = useParams();
  const [month, setMonth] = useMonth();
  const t = useT();
  const locale = useLocale();
  const pay = useQuery({
    queryKey: ["orgs", orgId, "me", "payroll", month],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/me/payroll",
        { params: { path: { org_id: orgId }, query: { month } } },
      );
      return data ?? refused(response, error);
    },
  });
  return (
    <section className="flex flex-col gap-4">
      <MineHeader month={month} setMonth={setMonth} />
      {pay.isError ? (
        <ErrorPanel
          title={t.payroll.myPayLoadFailed}
          onRetry={() => void pay.refetch()}
        />
      ) : pay.data === undefined ? (
        <SkeletonRows rows={4} />
      ) : (
        <Calculation
          data={pay.data}
          month={month}
          part={false}
          taxes={taxes}
          byHours={byHours}
          title={fill(
            taxes && pay.data.taxes !== undefined
              ? t.taxes.takeHomeFor
              : t.payroll.yourPayFor,
            { month: monthName(month, locale) },
          )}
        />
      )}
      <Link
        to={`/orgs/${orgId}/me/calendar?month=${month}`}
        className="inline-flex items-center gap-1 self-start text-body text-accent-text"
      >
        {t.payroll.shiftsInCalendar}
        <Icon icon={ChevronRight} />
      </Link>
    </section>
  );
}
