import { useQuery } from "@tanstack/react-query";
import { NavLink, useParams, useSearchParams } from "react-router";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { input, message, refused } from "./Staff";

type EmployeePayroll = components["schemas"]["EmployeePayroll"];
type PayCharge = components["schemas"]["PayCharge"];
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

/** Where a line goes: one point, shared costs, or each part with its amount. */
export function chargedTo(charges: PayCharge[]): string {
  const name = (c: PayCharge) => c.point_name ?? "shared costs";
  if (charges.length === 1 && charges[0] !== undefined) {
    return `→ ${name(charges[0])}`;
  }
  return `→ ${charges.map((c) => `${name(c)} ${c.amount}`).join(", ")}`;
}

export const kinds: Record<AbsencePayLine["kind"], string> = {
  paid_vacation: "Paid vacation",
  unpaid_vacation: "Unpaid vacation",
  sick_leave: "Sick leave",
};

/** An absence's figure: its amount, its share of the month when it spans months. */
function absenceFormula(a: AbsencePayLine): string {
  if (a.waiting === true) {
    return "waiting for an amount";
  }
  const amount = a.absence_amount ?? a.amount;
  return a.days === a.of ? amount : `${amount} × ${a.days}/${a.of}`;
}

/** A vacation whose amount was changed from its calculation shows both. */
function differs(a: AbsencePayLine): string | undefined {
  return a.calculated_amount !== undefined &&
    a.absence_amount !== undefined &&
    a.calculated_amount !== a.absence_amount
    ? `Calculated ${a.calculated_amount}, set to ${a.absence_amount}.`
    : undefined;
}

function Line({
  label,
  formula,
  amount,
  charges,
  note,
}: {
  label: string;
  formula: string;
  amount: string;
  charges: PayCharge[];
  note?: string | undefined;
}) {
  return (
    <li className="flex flex-col gap-0.5 border-b border-gray-200 py-2">
      <div className="flex items-baseline justify-between gap-3">
        <span className="font-medium">{label}</span>
        <span className="font-mono">{amount}</span>
      </div>
      <div className="text-sm text-gray-600">
        {formula} {chargedTo(charges)}
      </div>
      {note !== undefined && <div className="text-sm">{note}</div>}
    </li>
  );
}

/**
 * An employee's calculation for a month: every line with its formula and the point it is charged
 * to; the total is the sum of the rounded lines. Built for a phone first: one column. See
 * docs/web/payroll.md#an-employees-calculation.
 */
function Calculation({
  data,
  month,
  setMonth,
}: {
  data: EmployeePayroll | undefined;
  month: string;
  setMonth: (month: string) => void;
}) {
  return (
    <div className="flex max-w-xl flex-col gap-3">
      <label className="flex items-center gap-2 text-sm">
        Month
        <input
          className={input}
          type="month"
          value={month}
          onChange={(e) => {
            if (e.target.value !== "") {
              setMonth(e.target.value);
            }
          }}
        />
      </label>
      {data !== undefined && (
        <>
          <ul className="flex flex-col">
            {data.salaries.map((l, i) => (
              <Line
                key={`s${i}`}
                amount={l.amount}
                charges={l.charges}
                formula={`${l.salary} × ${l.days}/${l.of}`}
                label={`${l.role_name}, salary`}
              />
            ))}
            {data.shifts.map((l) => (
              <Line
                key={`h${l.point_id}`}
                amount={l.amount}
                charges={[
                  {
                    point_id: l.point_id,
                    point_name: l.point_name,
                    amount: l.amount,
                  },
                ]}
                formula={l.parts
                  .map((p) => `${p.hours} h × ${p.rate}`)
                  .join(" + ")}
                label={`${[...new Set(l.parts.map((p) => p.role_name))].join(", ")}, shifts`}
              />
            ))}
            {data.absences.map((l) => (
              <Line
                key={l.absence_id}
                amount={l.amount}
                charges={l.charges}
                formula={absenceFormula(l)}
                label={`${kinds[l.kind]}, ${l.starts_on} – ${l.ends_on}`}
                note={differs(l)}
              />
            ))}
          </ul>
          {data.salaries.length + data.shifts.length + data.absences.length ===
            0 && <p>Nothing this month.</p>}
          <div className="flex items-baseline justify-between gap-3 font-semibold">
            <span>Total</span>
            <span className="font-mono">{data.total}</span>
          </div>
          {data.unpaid_shifts !== undefined && (
            <p role="status">
              {data.unpaid_shifts} shift(s) pay nothing: their role has no
              hourly rate on their date.
            </p>
          )}
        </>
      )}
    </div>
  );
}

/** Mine's two screens, my calendar and my pay. See docs/web/_index.md#the-frame. */
export function MineNav() {
  const { orgId = "" } = useParams();
  const tab = ({ isActive }: { isActive: boolean }) =>
    isActive ? "font-semibold" : "underline";
  return (
    <nav aria-label="Mine" className="flex gap-4 text-sm">
      <NavLink className={tab} to={`/orgs/${orgId}/me/calendar`}>
        My calendar
      </NavLink>
      <NavLink className={tab} to={`/orgs/${orgId}/me/payroll`}>
        My pay
      </NavLink>
    </nav>
  );
}

/** My pay: the user's own calculation, in Mine, for every employee with no right. */
export function MyPay() {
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
    <div className="flex flex-col gap-3">
      <MineNav />
      <h1 className="text-xl font-semibold">My pay</h1>
      {pay.isError && <p role="alert">{message(pay.error)}</p>}
      <Calculation data={pay.data} month={month} setMonth={setMonth} />
    </div>
  );
}

/** An employee's calculation, opened from the month's payroll or their card. */
export function EmployeePay() {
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
  return (
    <div className="flex flex-col gap-3">
      <h1 className="text-xl font-semibold">
        {pay.data?.name ?? "Calculation"}
      </h1>
      {pay.isError && <p role="alert">{message(pay.error)}</p>}
      <Calculation data={pay.data} month={month} setMonth={setMonth} />
    </div>
  );
}
