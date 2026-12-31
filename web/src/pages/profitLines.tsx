import { useQuery } from "@tanstack/react-query";
import { ChevronRight } from "lucide-react";
import type { ReactNode } from "react";
import { Link, useLocation } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import type { Dictionary } from "../lib/dictionaries/en";
import { client } from "../lib/client";
import { fill, useLocale, useT } from "../lib/language";
import { costsAddress } from "./MonthCategories";
import { taxText } from "./SettingsEconomics";
import { percentText } from "./SettingsTaxes";
import { refused } from "./Staff";

// The lines of the profit of a month and what their figures open: shared by the table of Profit, by the page of
// one column and by the discounts (the month_economics feature, #1313 and #1314). See docs/web/economics.md#profit.

type Lines = components["schemas"]["MonthProfitLines"];

/** The organisation in the address, where a point stands by its id. */
export const ORG = "org";

/** A column of the table: the organisation, or a point by its id. */
export interface Column {
  point?: string;
  name: string;
  lines: Lines;
}

/** A line of the table: its figure in a column, and what the figure opens. */
export interface Line {
  key: keyof Lines;
  label: string;
  /** Taken off: shown with a minus. */
  off?: boolean;
  /** A result of the lines above it. */
  strong?: boolean;
  /** An expense that adds to the profit when it is below zero: shown with a plus then. */
  signed?: boolean;
  to?: (column: Column) => string;
}

export const isNothing = (amount: string | undefined) =>
  amount === undefined || Number(amount) === 0;

export const minus = (text: string) => text.replace(/^-/, "−");

export function useMonthProfit(orgId: string, month: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "month-profit", month],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/month-profit",
        { params: { path: { org_id: orgId }, query: { month } } },
      );
      return data ?? refused(response, error);
    },
  });
}

/** The columns of a month: the organisation first, when the reader sees it, then each point. */
export function columnsOf(
  data: components["schemas"]["MonthProfit"],
  t: Dictionary,
): Column[] {
  return [
    ...(data.organisation === undefined
      ? []
      : [{ name: t.profit.organisation, lines: data.organisation }]),
    ...data.points.map((p) => ({
      point: p.point_id,
      name: p.point_name,
      lines: p.lines,
    })),
  ];
}

/** This page with a parameter of its address set, the others as they are. */
export function useAddressWith(): (key: string, value: string) => string {
  const { search } = useLocation();
  return (key, value) => {
    const params = new URLSearchParams(search);
    params.set(key, value);
    return `?${params.toString()}`;
  };
}

/** What the tax of a month is taken of and its rate: of the revenue without VAT when the sums are with it (#1321). */
export function monthTaxText(
  {
    tax,
    with_vat,
  }: Pick<components["schemas"]["MonthProfit"], "tax" | "with_vat">,
  t: Dictionary,
  locale: string,
): string | undefined {
  if (tax === undefined) {
    return undefined;
  }
  return tax.base === "revenue" && with_vat === true
    ? fill(t.vat.ofRevenueWithout, {
        rate: percentText(Number(tax.rate), locale),
      })
    : taxText(tax, t, locale);
}

/** The figure of the line VAT: below zero it adds to the profit, as at a workshop, and has a plus. */
export const vatText = (vat: string, plain: (amount: number) => string) =>
  Number(vat) < 0 ? `+${plain(-Number(vat))}` : plain(Number(vat));

/** The lines in the order of the table; the tax in force in the month is named in its line. */
export function useProfitLines(
  orgId: string,
  month: string,
  data: components["schemas"]["MonthProfit"] | undefined,
): Line[] {
  const t = useT();
  const locale = useLocale();
  const addressWith = useAddressWith();
  const base = `/orgs/${orgId}`;
  const tax = data === undefined ? undefined : monthTaxText(data, t, locale);
  return [
    { key: "full_price", label: t.profit.fullPrice },
    {
      key: "discounts",
      label: t.profit.discounts,
      off: true,
      to: (c) => addressWith("discounts", c.point ?? ORG),
    },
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
      key: "vat",
      label: t.vat.vat,
      signed: true,
      to: (c) => addressWith("vat", c.point ?? ORG),
    },
    {
      key: "tax",
      label: tax === undefined ? t.profit.tax : `${t.profit.tax}, ${tax}`,
    },
    { key: "net", label: t.profit.net, strong: true },
  ];
}

/** An amount with no sign of the currency: every figure of the tables is money. */
export function usePlain(): (amount: number) => string {
  const plain = new Intl.NumberFormat(useLocale(), {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
  return (amount) => minus(plain.format(amount));
}

/** The share an amount is of another, in percent; a dash where that is zero or below. */
export function useShare(): (amount: string, of: string) => string {
  const locale = useLocale();
  return (amount, of) => {
    const whole = Number(of);
    if (!(whole > 0)) {
      return "—";
    }
    const digits = Number(amount) === whole ? 0 : 1;
    return minus(
      new Intl.NumberFormat(locale, {
        style: "percent",
        minimumFractionDigits: digits,
        maximumFractionDigits: digits,
      }).format(Number(amount) / whole),
    );
  };
}

/** A figure that opens what it is made of, with an arrow on a phone. */
export function OpensFigure({
  to,
  phone = false,
  children,
}: {
  to: string;
  phone?: boolean;
  children: ReactNode;
}) {
  return (
    <Link
      to={to}
      className="inline-flex items-center gap-1 rounded-control text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-accent-default"
    >
      {children}
      {phone && <Icon icon={ChevronRight} />}
    </Link>
  );
}

/** The figure of a line in a column: a dash for nothing, a loss in red. */
export function LineFigure({
  line,
  column,
  phone = false,
}: {
  line: Line;
  column: Column;
  phone?: boolean;
}) {
  const plain = usePlain();
  const amount = column.lines[line.key];
  if (isNothing(amount)) {
    return <span className="text-text-muted">—</span>;
  }
  const value = line.off === true ? -Number(amount) : Number(amount);
  const text =
    line.signed === true ? vatText(amount ?? "0", plain) : plain(value);
  if (line.to !== undefined) {
    return (
      <OpensFigure to={line.to(column)} phone={phone}>
        {text}
      </OpensFigure>
    );
  }
  return line.strong === true && value < 0 ? (
    <span className="text-status-missed-text">{text}</span>
  ) : (
    text
  );
}
