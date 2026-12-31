import { useSearchParams } from "react-router";

import type { components } from "../api/schema";
import type { Dictionary } from "../lib/dictionaries/en";
import { fill } from "../lib/language";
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
  // What else the address keeps, such as a list's filters, stays.
  const set = (m: string) =>
    setSearch((params) => {
      if (m === thisMonth()) {
        params.delete("month");
      } else {
        params.set("month", m);
      }
      return params;
    });
  return [month, set];
}

/** The kinds of absence in the order they are offered; each one's name is t.kinds[kind]. */
export const ABSENCE_KINDS: readonly AbsencePayLine["kind"][] = [
  "paid_vacation",
  "unpaid_vacation",
  "sick_leave",
];

/** An absence's figure: its amount, its share of the month when it spans months. */
export function absenceFormula(
  a: AbsencePayLine,
  money: Money,
  t: Dictionary,
): string {
  if (a.waiting === true) {
    return t.absencePay.waiting;
  }
  const amount = money(a.absence_amount ?? a.amount);
  return a.days === a.of ? amount : `${amount} × ${a.days}/${a.of}`;
}

/** A vacation whose amount was changed from its calculation shows both. */
export function differs(
  a: AbsencePayLine,
  money: Money,
  t: Dictionary,
): string | undefined {
  return a.calculated_amount !== undefined &&
    a.absence_amount !== undefined &&
    a.calculated_amount !== a.absence_amount
    ? fill(t.absencePay.differs, {
        calculated: money(a.calculated_amount),
        set: money(a.absence_amount),
      })
    : undefined;
}
