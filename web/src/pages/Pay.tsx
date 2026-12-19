import { useSearchParams } from "react-router";

import type { components } from "../api/schema";
import { type Money } from "../lib/money";

type AbsencePayLine = components["schemas"]["AbsencePayLine"];

/** The month this calendar month is, YYYY-MM. */
export function thisMonth(now = new Date()): string {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}

/** The month asked for in the address, or this month. */
export function useMonth(): [string, (month: string) => void] {
  const [search, setSearch] = useSearchParams();
  const asked = search.get("month");
  const month =
    asked !== null && /^\d{4}-(0[1-9]|1[0-2])$/.test(asked)
      ? asked
      : thisMonth();
  return [month, (m) => setSearch(m === thisMonth() ? {} : { month: m })];
}

export const kinds: Record<AbsencePayLine["kind"], string> = {
  paid_vacation: "Paid vacation",
  unpaid_vacation: "Unpaid vacation",
  sick_leave: "Sick leave",
};

/** An absence's figure: its amount, its share of the month when it spans months. */
export function absenceFormula(a: AbsencePayLine, money: Money): string {
  if (a.waiting === true) {
    return "waiting for an amount";
  }
  const amount = money(a.absence_amount ?? a.amount);
  return a.days === a.of ? amount : `${amount} × ${a.days}/${a.of}`;
}

/** A vacation whose amount was changed from its calculation shows both. */
export function differs(a: AbsencePayLine, money: Money): string | undefined {
  return a.calculated_amount !== undefined &&
    a.absence_amount !== undefined &&
    a.calculated_amount !== a.absence_amount
    ? `Calculated ${money(a.calculated_amount)}, set to ${money(a.absence_amount)}.`
    : undefined;
}
