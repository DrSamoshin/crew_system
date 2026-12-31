import { useQuery } from "@tanstack/react-query";
import { ChevronRight } from "lucide-react";
import type { ReactNode } from "react";
import { Link, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Icon } from "../components/Icon";
import { EmptyState } from "../components/ui/EmptyState";
import { Segmented } from "../components/ui/Segmented";
import { Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import { fill, useLocale, useT } from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { useMoney } from "../lib/money";
import { MonthSwitcher } from "./DesignCalendar";
import { monthName } from "./DesignCosts";
import { Figure } from "./DesignPayroll";
import { costsAddress, CostsByCategory } from "./MonthCategories";
import { useMonth } from "./Pay";
import { taxText } from "./SettingsEconomics";
import { refused } from "./Staff";

// The Profit tab of Economics, from the mock-ups (the month_economics feature, #1313): what the organisation
// earned in a month and what each point did, the same lines for everybody in one table, and Costs by category as
// its second view. The figures are the server's, and so is what the reader sees: a reader of points has their
// columns down to the profit before common costs, and without payroll.view the lines end at Equipment. The columns
// need not add up, and nothing stands under the table. See docs/web/economics.md#profit.

type Lines = components["schemas"]["MonthProfitLines"];

/** A column of the table: the organisation, or a point by its id. */
interface Column {
  point?: string;
  name: string;
  lines: Lines;
}

/** A line of the table: its figure in a column, and what the figure opens. */
interface Line {
  key: keyof Lines;
  label: string;
  /** Taken off: shown with a minus. */
  off?: boolean;
  /** A result of the lines above it. */
  strong?: boolean;
  to?: (column: Column) => string;
}

const isNothing = (amount: string | undefined) =>
  amount === undefined || Number(amount) === 0;

/** `/orgs/{org_id}/costs/report?month=` with the month_economics feature. */
export function MonthProfit() {
  const { orgId = "" } = useParams();
  const [month, setMonth] = useMonth();
  const t = useT();
  const locale = useLocale();
  const money = useMoney();
  // On a phone one column is shown: the organisation, or the point chosen.
  const [{ view, point }, set] = useListView({
    view: ["profit", "categories"],
    point: "",
  });
  const profit = useQuery({
    queryKey: ["orgs", orgId, "month-profit", month],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/month-profit",
        { params: { path: { org_id: orgId }, query: { month } } },
      );
      return data ?? refused(response, error);
    },
  });
  useListPlace(profit.data !== undefined);

  const base = `/orgs/${orgId}`;
  const tax = profit.data?.tax;
  const lines: Line[] = [
    { key: "full_price", label: t.profit.fullPrice },
    { key: "discounts", label: t.profit.discounts, off: true },
    { key: "refunds", label: t.profit.refunds, off: true },
    { key: "revenue", label: t.profit.revenue, strong: true },
    { key: "internal_income", label: t.profit.internalIncome },
    { key: "ingredients", label: t.profit.ingredients },
    { key: "goods_from_own_points", label: t.profit.fromOwnPoints },
    { key: "consumables", label: t.profit.consumables },
    {
      key: "labour",
      label: t.profit.labour,
      to: () => `${base}/payroll?month=${month}`,
    },
    {
      key: "costs",
      label: t.profit.costs,
      to: (c) => costsAddress(orgId, month, { point: c.point }),
    },
    { key: "card_fee", label: t.profit.cardFee },
    {
      key: "write_off",
      label: t.profit.equipment,
      to: (c) =>
        c.point === undefined
          ? `${base}/equipment`
          : `${base}/equipment?point=${c.point}`,
    },
    { key: "before_common", label: t.profit.beforeCommon, strong: true },
    { key: "common", label: t.profit.common },
    {
      key: "tax",
      label:
        tax === undefined
          ? t.profit.tax
          : `${t.profit.tax}, ${taxText(tax, t, locale)}`,
    },
    { key: "net", label: t.profit.net, strong: true },
  ];

  // The table has no sign of the currency: every figure of it is money.
  const plain = new Intl.NumberFormat(locale, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
  const minus = (text: string) => text.replace(/^-/, "−");
  const figure = (line: Line, column: Column, phone = false): ReactNode => {
    const amount = column.lines[line.key];
    if (isNothing(amount)) {
      return <span className="text-text-muted">—</span>;
    }
    const value = line.off === true ? -Number(amount) : Number(amount);
    const text = minus(plain.format(value));
    if (line.to !== undefined) {
      return (
        <Link
          to={line.to(column)}
          className="inline-flex items-center gap-1 rounded-control text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-accent-default"
        >
          {text}
          {phone && <Icon icon={ChevronRight} />}
        </Link>
      );
    }
    return line.strong === true && value < 0 ? (
      <span className="text-status-missed-text">{text}</span>
    ) : (
      text
    );
  };

  const data = profit.data;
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
  } else {
    const organisation = data.organisation;
    const columns: Column[] = [
      ...(organisation === undefined
        ? []
        : [{ name: t.profit.organisation, lines: organisation }]),
      ...data.points.map((p) => ({
        point: p.point_id,
        name: p.point_name,
        lines: p.lines,
      })),
    ];
    // The point chosen on a phone; the first column when it is not in this month.
    const chosen = columns.find((c) => c.point === point) ?? columns[0];
    const shown = lines.filter((line) =>
      columns.some((c) => !isNothing(c.lines[line.key])),
    );
    if (
      chosen === undefined ||
      (shown.length === 0 && data.categories.every((c) => isNothing(c.total)))
    ) {
      body = (
        <EmptyState
          title={fill(t.profit.nothing, { month: monthName(month, locale) })}
          help={t.profit.nothingHelp}
        />
      );
    } else {
      /** The share of the revenue the net profit is; a dash when there is no revenue. */
      const share = (of: Lines) =>
        Number(of.revenue) > 0 && of.net !== undefined
          ? fill(t.profit.ofRevenue, {
              share: minus(
                new Intl.NumberFormat(locale, {
                  style: "percent",
                  minimumFractionDigits: 1,
                  maximumFractionDigits: 1,
                }).format(Number(of.net) / Number(of.revenue)),
              ),
            })
          : "—";
      // The figures of the organisation; without pay only its revenue.
      const figures = organisation !== undefined && (
        <div className="grid gap-4 max-md:hidden md:grid-cols-2 lg:grid-cols-4">
          <Figure
            label={t.profit.revenue}
            amount={minus(money(organisation.revenue))}
            note={
              isNothing(organisation.discounts)
                ? undefined
                : fill(t.profit.discountsTookOff, {
                    amount: money(organisation.discounts),
                  })
            }
          />
          {organisation.expenses !== undefined && (
            <Figure
              label={t.profit.expenses}
              amount={minus(money(organisation.expenses))}
              note={
                isNothing(organisation.common)
                  ? undefined
                  : fill(t.profit.commonAmong, {
                      amount: money(organisation.common),
                    })
              }
            />
          )}
          {organisation.tax !== undefined && (
            <Figure
              label={t.profit.tax}
              amount={minus(money(organisation.tax))}
              note={
                tax === undefined
                  ? t.profit.withoutTax
                  : taxText(tax, t, locale)
              }
            />
          )}
          {organisation.net !== undefined && (
            <Figure
              label={t.profit.net}
              amount={minus(money(organisation.net))}
              loss={Number(organisation.net) < 0}
              note={share(organisation)}
            />
          )}
        </div>
      );
      const top = organisation !== undefined && (
        <dl className="flex justify-between gap-3 rounded-card border border-accent-border bg-accent-subtle px-4 py-3 md:hidden">
          {chosen.lines.net !== undefined && (
            <div className="flex flex-col gap-1">
              <dt className="text-small text-text-secondary">{t.profit.net}</dt>
              <dd
                className={`text-h1 tabular-nums ${Number(chosen.lines.net) < 0 ? "text-status-missed-text" : "text-text-primary"}`}
              >
                {minus(money(chosen.lines.net))}
              </dd>
            </div>
          )}
          <div className="ml-auto flex flex-col gap-1 text-right">
            <dt className="text-small text-text-secondary">
              {t.profit.revenue}
            </dt>
            <dd className="text-h1 text-text-primary tabular-nums">
              {minus(money(chosen.lines.revenue))}
            </dd>
          </div>
        </dl>
      );
      const cell = "h-9 border-b border-border-default px-4";
      // The lines and the organisation stay in view while the points scroll under them.
      const pinned = (c: Column) =>
        c.point === undefined ? "sticky left-60 z-10 bg-accent-subtle" : "";
      const table = (
        <div className="overflow-x-auto rounded-card border border-border-default">
          <table className="w-full border-separate border-spacing-0 text-small text-text-primary">
            <thead>
              <tr>
                <td className="sticky left-0 z-20 h-10 w-60 max-w-60 min-w-60 border-b border-border-default bg-bg-subtle px-4" />
                {columns.map((c) => (
                  <th
                    key={c.point ?? "org"}
                    scope="col"
                    className={`h-10 min-w-36 border-b border-border-default px-4 text-right text-caption font-semibold text-text-muted ${pinned(c) || "bg-bg-subtle"}`}
                  >
                    {c.name}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {shown.map((line, i) => {
                const last = i === shown.length - 1 ? "border-b-0" : "";
                const weight = line.strong === true ? "font-semibold" : "";
                const ground =
                  line.strong === true ? "bg-bg-subtle" : "bg-bg-canvas";
                return (
                  <tr key={line.key}>
                    <th
                      scope="row"
                      className={`${cell} sticky left-0 z-20 w-60 max-w-60 min-w-60 text-left ${ground} ${last} ${
                        line.strong === true
                          ? "font-semibold"
                          : "font-normal text-text-secondary"
                      }`}
                    >
                      {line.label}
                    </th>
                    {columns.map((c) => (
                      <td
                        key={c.point ?? "org"}
                        className={`${cell} text-right whitespace-nowrap tabular-nums ${pinned(c) || ground} ${last} ${weight}`}
                      >
                        {figure(line, c)}
                      </td>
                    ))}
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      );
      // On a phone the chosen column alone: a line with nothing in it is left out.
      const list = (
        <dl
          aria-label={chosen.name}
          className="overflow-hidden rounded-card border border-border-default bg-bg-canvas text-small text-text-primary"
        >
          {lines
            .filter((line) => !isNothing(chosen.lines[line.key]))
            .map((line) => (
              <div
                key={line.key}
                className={`flex min-h-9 items-center justify-between gap-3 border-b border-border-default px-4 py-2 last:border-b-0 ${line.strong === true ? "bg-bg-subtle font-semibold" : ""}`}
              >
                <dt
                  className={line.strong === true ? "" : "text-text-secondary"}
                >
                  {line.label}
                </dt>
                <dd className="tabular-nums">{figure(line, chosen, true)}</dd>
              </div>
            ))}
        </dl>
      );
      body = (
        <div className="flex flex-col gap-4 md:gap-5">
          {figures}
          {view === "profit" && (
            <div className="md:hidden">
              <Select
                aria-label={t.profit.column}
                options={columns.map((c) => ({
                  value: c.point ?? "",
                  label: c.name,
                }))}
                value={chosen.point ?? ""}
                onChange={(value) => set({ point: value })}
              />
            </div>
          )}
          <div className="max-md:*:w-full max-md:*:*:flex-1">
            <Segmented
              label={t.profit.view}
              value={view}
              options={[
                { value: "profit", label: t.profit.profit },
                { value: "categories", label: t.profit.byCategory },
              ]}
              onChange={(v) => set({ view: v })}
            />
          </div>
          {view === "profit" ? (
            <>
              {top}
              <div className="max-md:hidden">{table}</div>
              <div className="md:hidden">{list}</div>
            </>
          ) : (
            <CostsByCategory
              orgId={orgId}
              month={month}
              categories={data.categories}
              points={data.points}
              shared={organisation !== undefined}
            />
          )}
        </div>
      );
    }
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
