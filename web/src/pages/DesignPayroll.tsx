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
import { Button } from "../components/ui/Button";
import { EmptyState } from "../components/ui/EmptyState";
import { Segmented } from "../components/ui/Segmented";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { ENGLISH } from "../lib/format";
import { type Money, useMoney } from "../lib/money";
import { MineHeader, MonthSwitcher } from "./DesignCalendar";
import { absenceFormula, differs, kinds, useMonth } from "./Pay";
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

function format(d: string, options: Intl.DateTimeFormatOptions): string {
  return new Intl.DateTimeFormat(ENGLISH, {
    ...options,
    timeZone: "UTC",
  }).format(new Date(`${d}T00:00:00Z`));
}

/** `9 Nov`. */
function shortDay(d: string): string {
  return format(d, { day: "numeric", month: "short" });
}

function monthLabel(month: string): string {
  return format(`${month}-01`, { month: "long", year: "numeric" });
}

function monthName(month: string): string {
  return format(`${month}-01`, { month: "long" });
}

function range(first: string, last: string): string {
  return first === last
    ? shortDay(first)
    : `${shortDay(first)} – ${shortDay(last)}`;
}

/** Sums the API's amounts exactly, in cents, for a table's total row. */
function sum(amounts: (string | undefined)[]): string {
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

function warningText(w: PayrollWarning, money: Money): string {
  return w.kind === "sick_leave_waiting"
    ? `Sick leave waits for an amount — ${w.name}, ${range(w.starts_on, w.ends_on)}`
    : `Vacation amount differs from its calculation — ${w.name}, ${
        w.amount === undefined ? "—" : money(w.amount)
      } entered, ${
        w.calculated_amount === undefined ? "—" : money(w.calculated_amount)
      } calculated`;
}

/** A figure on a card: its label, the amount and a line under it. */
function Figure({
  label,
  amount,
  note,
  main = false,
  display = main,
}: {
  label: string;
  amount: string;
  note?: ReactNode;
  // The page's main figure, on an accent card.
  main?: boolean;
  // The page's main total, in the display size.
  display?: boolean;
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
        className={`tabular-nums text-text-primary ${display ? "text-display" : "text-h1"}`}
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
  if (warnings.length === 0) {
    return null;
  }
  return (
    <Banner tone="warning">
      <div className="flex items-center justify-between gap-3 md:hidden">
        <span className="flex items-center gap-2 text-body-strong">
          <Icon icon={AlertTriangle} />
          {warnings.length === 1
            ? "1 thing needs attention"
            : `${warnings.length} things need attention`}
        </span>
        <button
          type="button"
          className="inline-flex items-center gap-1 text-body-strong"
          aria-expanded={shown}
          onClick={() => setShown(!shown)}
        >
          {shown ? "Hide" : "Show"}
          <Icon icon={ChevronRight} />
        </button>
      </div>
      <ul
        aria-label="Warnings"
        className={`flex flex-col gap-1 ${shown ? "max-md:mt-2" : "max-md:hidden"}`}
      >
        {warnings.map((w) => (
          <li key={`${w.kind}/${w.absence_id}`} className="flex gap-2">
            <span className="mt-0.5 shrink-0">
              <Icon icon={AlertTriangle} />
            </span>
            {warningText(w, money)}
          </li>
        ))}
      </ul>
    </Banner>
  );
}

const th =
  "h-10 border-b border-border-default px-4 text-caption font-semibold text-text-muted";

/** The table by point, with its total row in the organisation's view. */
function PointsTable({
  data,
  org,
  money,
}: {
  data: OrgPayroll;
  org: boolean;
  money: Money;
}) {
  const cells = (p: {
    shifts: string;
    salaries: string;
    absences: string;
    labour: string;
    working_days?: number | undefined;
    share?: string | undefined;
    after_distribution?: string | undefined;
  }) => [
    money(p.shifts),
    money(p.salaries),
    money(p.absences),
    money(p.labour),
    ...(org
      ? [
          String(p.working_days ?? 0),
          money(p.share),
          money(p.after_distribution),
        ]
      : []),
  ];
  const heads = [
    "Shifts",
    "Salaries",
    "Absences",
    "Labour of the point",
    ...(org ? ["Working days", "Shared costs", "After distribution"] : []),
  ];
  const total =
    org && data.totals !== undefined
      ? {
          shifts: sum(data.points.map((p) => p.shifts)),
          salaries: sum(data.points.map((p) => p.salaries)),
          absences: sum(data.points.map((p) => p.absences)),
          labour: data.totals.labour,
          working_days: data.points.reduce(
            (n, p) => n + (p.working_days ?? 0),
            0,
          ),
          share: sum(data.points.map((p) => p.share)),
          after_distribution: sum(data.points.map((p) => p.after_distribution)),
        }
      : undefined;
  return (
    <div className="overflow-x-auto rounded-card border border-border-default">
      <table className="w-full border-collapse text-small text-text-primary">
        <thead className="bg-bg-subtle">
          <tr>
            <th scope="col" className={`${th} text-left`}>
              Point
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
            <tr className="h-11">
              <th scope="row" className="px-4 text-left font-normal">
                Total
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
  money,
}: {
  points: PayrollPoint[];
  org: boolean;
  money: Money;
}) {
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
                  after distribution
                </span>
              )}
            </span>
          </div>
          {org && (
            <dl className="flex flex-col gap-0.5 text-small text-text-secondary">
              <div className="flex justify-between">
                <dt>Labour of the point</dt>
                <dd className="tabular-nums">{money(p.labour)}</dd>
              </div>
              <div className="flex justify-between">
                <dt>Shared costs · {p.working_days ?? 0} working days</dt>
                <dd className="tabular-nums">+ {money(p.share)}</dd>
              </div>
            </dl>
          )}
          <span className="text-caption text-text-muted">
            Shifts {money(p.shifts)} · Salaries {money(p.salaries)} · Absences{" "}
            {money(p.absences)}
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
 * See docs/web/payroll.md#the-months-payroll.
 */
export function DesignPayroll({ parts }: { parts: boolean }) {
  const { orgId = "" } = useParams();
  const navigate = useNavigate();
  const [month, setMonth] = useMonth();
  const money = useMoney();
  const [view, setView] = useState<"points" | "employees">("employees");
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
  const data = payroll.data;
  const totals = data?.totals;
  const org = totals !== undefined;
  const undistributed = totals?.undistributed;
  const kept = parts && undistributed !== undefined && undistributed !== "0.00";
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
          <span className="max-md:hidden">Export CSV</span>
          <span className="md:hidden">CSV</span>
          <Icon icon={Download} />
        </Button>
      )}
    </div>
  );

  let body: ReactNode;
  if (payroll.isError) {
    body = (
      <ErrorPanel
        title="The payroll could not be loaded"
        onRetry={() => void payroll.refetch()}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={6} />;
  } else {
    const labour = org ? undefined : sum(data.points.map((p) => p.labour));
    const employees =
      data.employees.length === 0 ? (
        <EmptyState
          title="Nobody this month"
          help="No pay is charged in this month yet."
        />
      ) : (
        <>
          <div className="max-md:hidden">
            <Table
              columns={[
                { label: "Employee" },
                { label: "" },
                { label: "Salaries", align: "right" },
                { label: "Shifts", align: "right" },
                { label: "Absences", align: "right" },
                { label: "Total", align: "right" },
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
                  <TableCell align="right">
                    <span className="font-semibold">{money(e.total)}</span>
                  </TableCell>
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
                        e.salaries !== "0.00" && `Salary ${money(e.salaries)}`,
                        e.shifts !== "0.00" && `Shifts ${money(e.shifts)}`,
                        e.absences !== "0.00" &&
                          `Absences ${money(e.absences)}`,
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                  </span>
                  <span className="flex items-center gap-2">
                    <span className="flex flex-col items-end gap-1">
                      <span className="text-body-strong text-text-primary tabular-nums">
                        {money(e.total)}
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
    const rule = org
      ? "Shared costs are distributed by working days: each point’s share = shared costs × its working days ÷ all working days."
      : "The labour of your points only, without shared costs.";
    body = (
      <div className="flex flex-col gap-6">
        <p className="text-small text-text-secondary max-md:hidden">
          Recalculated when read — no month is closed yet
        </p>
        {totals !== undefined ? (
          <>
            <div className="grid gap-4 max-md:hidden md:grid-cols-3">
              <Figure
                display
                label="Organisation payroll"
                amount={money(totals.payroll)}
                note="Labour of points + shared costs"
              />
              <Figure
                label="Labour of points"
                amount={money(totals.labour)}
                note={
                  data.points.length === 1
                    ? "1 point"
                    : `${data.points.length} points`
                }
              />
              <Figure
                label="Shared costs"
                amount={money(totals.shared)}
                note="Organisation roles, distributed to points"
              />
            </div>
            <div className="flex flex-col gap-1 rounded-card border border-accent-border bg-accent-subtle px-4 py-3 md:hidden">
              <span className="text-small text-accent-text">
                Organisation payroll
              </span>
              <span className="text-display text-text-primary tabular-nums">
                {money(totals.payroll)}
              </span>
              <span className="flex justify-between text-small text-text-secondary">
                Labour of points
                <span className="tabular-nums">{money(totals.labour)}</span>
              </span>
              <span className="flex justify-between text-small text-text-secondary">
                Shared costs
                <span className="tabular-nums">{money(totals.shared)}</span>
              </span>
            </div>
          </>
        ) : (
          <Figure
            main
            label="Labour of your points"
            amount={money(labour)}
            note="Pay charged to your points"
          />
        )}
        {kept && (
          <Banner
            tone="info"
            title={`Kept on the organisation, undistributed: ${money(undistributed)}`}
          >
            No point had a working day this month, so the shared costs stay on
            the organisation as a line of their own and no point carries them.
          </Banner>
        )}
        <Warnings warnings={data.warnings ?? []} money={money} />
        <div className="md:hidden">
          <Segmented
            label="View"
            value={view}
            options={[
              { value: "points", label: "By point" },
              { value: "employees", label: "By employee" },
            ]}
            onChange={setView}
          />
        </div>
        <section
          className={`flex flex-col gap-3 ${view === "points" ? "" : "max-md:hidden"}`}
        >
          <h2 className="text-h3 text-text-primary max-md:hidden">By point</h2>
          <div className="max-md:hidden">
            <PointsTable data={data} org={org} money={money} />
          </div>
          <div className="md:hidden">
            <PointCards points={data.points} org={org} money={money} />
          </div>
          <p className="text-caption text-text-muted">{rule}</p>
        </section>
        <section
          className={`flex flex-col gap-3 ${view === "employees" ? "" : "max-md:hidden"}`}
        >
          <div className="flex items-baseline justify-between gap-3 max-md:hidden">
            <h2 className="text-h3 text-text-primary">By employee</h2>
            <span className="text-caption text-text-muted">
              A row opens the employee’s calculation
            </span>
          </div>
          {!org && (
            <p className="text-caption text-text-muted">
              The part of each employee’s pay charged to your points.
            </p>
          )}
          {employees}
        </section>
        {exported.isError && (
          <Banner tone="error">{message(exported.error)}</Banner>
        )}
      </div>
    );
  }

  return (
    <section>
      <SectionHeader action={<div className="max-md:hidden">{controls}</div>} />
      <div className="mb-4 md:hidden">{controls}</div>
      {body}
    </section>
  );
}

function EmployeeBadges({ kinds: k }: { kinds?: PayrollWarning["kind"][] }) {
  if (k === undefined) {
    return null;
  }
  return (
    <span className="flex gap-1">
      {k.includes("vacation_differs") && <Badge tone="warning">Differs</Badge>}
      {k.includes("sick_leave_waiting") && (
        <Badge tone="warning">No amount</Badge>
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
}

function linesOf(data: EmployeePayroll, money: Money): Line[] {
  return [
    ...data.salaries.map(
      (l, i): Line => ({
        key: `s${i}`,
        label: `${l.role_name}, salary`,
        formula:
          l.divided === true
            ? `${l.days}/${l.of} days`
            : `${l.salary === undefined ? "—" : money(l.salary)} × ${l.days}/${l.of}`,
        charges: l.charges,
        amount: l.amount,
      }),
    ),
    ...data.shifts.map(
      (l): Line => ({
        key: `h${l.point_id}`,
        label: `${[...new Set(l.parts.map((p) => p.role_name))].join(", ")}, shifts`,
        formula: l.parts
          .map((p) => `${p.hours} h × ${money(p.rate)}`)
          .join(" + "),
        charges: [
          { point_id: l.point_id, point_name: l.point_name, amount: l.amount },
        ],
        amount: l.amount,
      }),
    ),
    ...data.absences.map((l): Line => {
      const note = differs(l, money);
      return {
        key: l.absence_id,
        label: `${kinds[l.kind]}, ${range(l.starts_on, l.ends_on)}`,
        formula:
          l.divided === true ? "Your points’ share" : absenceFormula(l, money),
        charges: l.charges,
        amount: l.amount,
        ...(note !== undefined && { note }),
      };
    }),
  ];
}

const pointOf = (c: PayCharge) => c.point_name ?? "Shared costs";

function chargedText(charges: PayCharge[], money: Money): string {
  if (charges.length === 1 && charges[0] !== undefined) {
    return pointOf(charges[0]);
  }
  return charges.map((c) => `${pointOf(c)} ${money(c.amount)}`).join(" · ");
}

/** What is charged where, summed over the lines: one card per point, then shared costs. */
function byPlace(lines: Line[]): [string, string][] {
  const amounts = new Map<string, string[]>();
  for (const l of lines) {
    for (const c of l.charges) {
      amounts.set(pointOf(c), [...(amounts.get(pointOf(c)) ?? []), c.amount]);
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
}: {
  data: EmployeePayroll;
  month: string;
  part: boolean;
  title: string;
}) {
  const money = useMoney();
  const lines = linesOf(data, money);
  const places = part ? [] : byPlace(lines);
  const total = part
    ? "Your points’ part"
    : "Total — the sum of the rounded lines";
  return (
    <div className="flex flex-col gap-6">
      <div className="grid gap-4 md:grid-cols-3">
        <Figure
          main
          label={title}
          amount={money(data.total)}
          note={
            part
              ? data.charged_elsewhere === true
                ? "Also has pay charged to other points or as shared costs — not shown"
                : undefined
              : "Recalculated until the month is closed"
          }
        />
        {places.length > 1 &&
          places.map(([place, amount]) => (
            <div key={place} className="max-md:hidden">
              <Figure label={`Charged to ${place}`} amount={money(amount)} />
            </div>
          ))}
      </div>
      {data.unpaid_shifts !== undefined && data.unpaid_shifts > 0 && (
        <Banner tone="warning">
          {data.unpaid_shifts === 1
            ? "1 shift pays nothing"
            : `${data.unpaid_shifts} shifts pay nothing`}
          : their role has no hourly rate on their date.
        </Banner>
      )}
      <section className="flex flex-col gap-3">
        <h2 className="text-h3 text-text-primary max-md:text-micro max-md:text-text-muted max-md:uppercase">
          How it is calculated
        </h2>
        {lines.length === 0 ? (
          <EmptyState
            title="Nothing this month"
            help={`No pay for ${monthName(month)} yet.`}
          />
        ) : (
          <>
            <div className="max-md:hidden">
              <div className="overflow-x-auto rounded-card border border-border-default">
                <table className="w-full border-collapse text-small text-text-primary">
                  <thead className="bg-bg-subtle">
                    <tr>
                      <th scope="col" className={`${th} text-left`}>
                        Line
                      </th>
                      <th scope="col" className={`${th} text-left`}>
                        Calculation
                      </th>
                      <th scope="col" className={`${th} text-left`}>
                        Charged to
                      </th>
                      <th scope="col" className={`${th} text-right`}>
                        Amount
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
                          {chargedText(l.charges, money)}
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
                    → {chargedText(l.charges, money)}
                  </span>
                  {l.note !== undefined && (
                    <span className="text-caption text-status-absence-text">
                      {l.note}
                    </span>
                  )}
                </li>
              ))}
              <li className="flex justify-between gap-3 border-t border-border-default pt-3">
                <span className="text-body text-text-secondary">{total}</span>
                <span className="text-body-strong text-text-primary tabular-nums">
                  {money(data.total)}
                </span>
              </li>
            </ul>
          </>
        )}
      </section>
    </div>
  );
}

/**
 * `/orgs/{org_id}/staff/{employee_id}/payroll?month=` from the mock-ups: an employee's calculation,
 * opened from the month's payroll or the card. With parts a point-level reader sees only their
 * points' part.
 */
export function DesignEmployeePay({ parts }: { parts: boolean }) {
  const { orgId = "", employeeId = "" } = useParams();
  const [month, setMonth] = useMonth();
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
            to={
              part
                ? `/orgs/${orgId}/staff/${employeeId}`
                : `/orgs/${orgId}/payroll?month=${month}`
            }
            className="inline-flex items-center gap-1 self-start text-small text-text-secondary"
          >
            <Icon icon={ChevronLeft} />
            {part ? (data?.name ?? "") : `Payroll · ${monthLabel(month)}`}
          </Link>
          <h1 className={`text-h1 text-text-primary ${part ? "sr-only" : ""}`}>
            {data?.name ?? "Calculation"}
          </h1>
        </div>
        <MonthSwitcher month={month} setMonth={setMonth} />
      </div>
      {pay.isError ? (
        <ErrorPanel
          title="The calculation could not be loaded"
          onRetry={() => void pay.refetch()}
        />
      ) : data === undefined ? (
        <SkeletonRows rows={4} />
      ) : (
        <Calculation
          data={data}
          month={month}
          part={part}
          title={
            part ? "Pay charged to your points" : `Pay for ${monthName(month)}`
          }
        />
      )}
    </section>
  );
}

/**
 * `/orgs/{org_id}/me/payroll?month=` from the mock-ups, in Mine: the user's own calculation, for
 * every employee with no right. Built for a phone first.
 */
export function DesignMyPay() {
  const { orgId = "" } = useParams();
  const [month, setMonth] = useMonth();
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
          title="Your pay could not be loaded"
          onRetry={() => void pay.refetch()}
        />
      ) : pay.data === undefined ? (
        <SkeletonRows rows={4} />
      ) : (
        <Calculation
          data={pay.data}
          month={month}
          part={false}
          title={`Your pay for ${monthName(month)}`}
        />
      )}
      <Link
        to={`/orgs/${orgId}/me/calendar?month=${month}`}
        className="inline-flex items-center gap-1 self-start text-body text-accent-text"
      >
        Shifts of the month in my calendar
        <Icon icon={ChevronRight} />
      </Link>
    </section>
  );
}
