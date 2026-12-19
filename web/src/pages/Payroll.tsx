import { useMutation, useQuery } from "@tanstack/react-query";
import { Link, useParams } from "react-router";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { type Money, useMoney } from "../lib/money";
import { useMonth } from "./Pay";
import { input, message, primary, refused } from "./Staff";

type PayrollWarning = components["schemas"]["PayrollWarning"];

const cell = "p-2 text-right font-mono";
const head = "p-2 text-right font-medium";

function warningText(w: PayrollWarning, money: Money): string {
  const days = `${w.starts_on} – ${w.ends_on}`;
  return w.kind === "sick_leave_waiting"
    ? `${w.name}: sick leave ${days} is waiting for an amount; it counts as zero.`
    : `${w.name}: paid vacation ${days} is ${w.amount === undefined ? "—" : money(w.amount)}, calculated ${w.calculated_amount === undefined ? "—" : money(w.calculated_amount)}.`;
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
  // Some browsers start the download after the click returns.
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

/**
 * `/orgs/{org_id}/payroll?month=`: the month's payroll. With org.payroll.view the organisation's
 * view — totals, the table by point with its rule, the table by employee opening a calculation,
 * warnings and the CSV export; with point.payroll.view only, those points' labour and the parts of
 * employees' pay charged to them. The server decides which view comes. See docs/web/payroll.md.
 * With parts (the payroll_parts feature) the organisation's view shows the shared costs of a month
 * in which no point has a working day as a line of their own, see
 * docs/operations/economics/profit.md#shared-costs-are-distributed-by-working-days.
 */
export function Payroll({ parts }: { parts: boolean }) {
  const { orgId = "" } = useParams();
  const [month, setMonth] = useMonth();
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

  const money = useMoney();
  const data = payroll.data;
  const org = data?.totals !== undefined;
  const undistributed = data?.totals?.undistributed;
  // Only the organisation's view has totals; the server sends 0.00 when nothing is kept.
  const kept =
    parts && org && undistributed !== undefined && undistributed !== "0.00";

  return (
    <div className="flex flex-col gap-4">
      <h1 className="text-xl font-semibold">Payroll</h1>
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
      {payroll.isError && <p role="alert">{message(payroll.error)}</p>}
      {payroll.isPending && <p>Loading…</p>}
      {data !== undefined && (
        <>
          {data.totals !== undefined && (
            <dl className="flex flex-wrap gap-6">
              <div>
                <dt className="text-sm text-gray-600">Payroll</dt>
                <dd className="font-mono text-lg">
                  {money(data.totals.payroll)}
                </dd>
              </div>
              <div>
                <dt className="text-sm text-gray-600">Labour of the points</dt>
                <dd className="font-mono text-lg">
                  {money(data.totals.labour)}
                </dd>
              </div>
              <div>
                <dt className="text-sm text-gray-600">Shared costs</dt>
                <dd className="font-mono text-lg">
                  {money(data.totals.shared)}
                </dd>
              </div>
              {kept && (
                <div>
                  <dt className="text-sm text-gray-600">
                    Kept on the organisation, undistributed
                  </dt>
                  <dd className="font-mono text-lg">{money(undistributed)}</dd>
                </div>
              )}
            </dl>
          )}
          {kept && (
            <p className="text-sm text-gray-600">
              No point had a working day this month, so the shared costs stay on
              the organisation as a line of their own and no point carries them.
            </p>
          )}

          <section className="flex flex-col gap-1">
            <h2 className="font-semibold">By point</h2>
            <div className="overflow-x-auto">
              <table className="min-w-full border-collapse text-sm">
                <thead>
                  <tr>
                    <th className="p-2 text-left font-medium">Point</th>
                    <th className={head}>Shifts</th>
                    <th className={head}>Salaries</th>
                    <th className={head}>Absences</th>
                    <th className={head}>Labour of the point</th>
                    {org && (
                      <>
                        <th className={head}>Working days</th>
                        <th className={head}>Share of shared costs</th>
                        <th className={head}>After distribution</th>
                      </>
                    )}
                  </tr>
                </thead>
                <tbody>
                  {data.points.map((p) => (
                    <tr key={p.point_id} className="border-t border-gray-200">
                      <th className="p-2 text-left font-normal" scope="row">
                        {p.name}
                      </th>
                      <td className={cell}>{money(p.shifts)}</td>
                      <td className={cell}>{money(p.salaries)}</td>
                      <td className={cell}>{money(p.absences)}</td>
                      <td className={cell}>{money(p.labour)}</td>
                      {org && (
                        <>
                          <td className={cell}>{p.working_days}</td>
                          <td className={cell}>{money(p.share)}</td>
                          <td className={cell}>
                            {money(p.after_distribution)}
                          </td>
                        </>
                      )}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {org ? (
              <p className="text-sm text-gray-600">
                Shared costs are distributed by working days: each point carries
                them in proportion to the days of its working period that its
                opening hours cover in the month.
              </p>
            ) : (
              <p className="text-sm text-gray-600">
                The labour of your points only, without shared costs.
              </p>
            )}
          </section>

          <section className="flex flex-col gap-1">
            <div className="flex items-center justify-between gap-3">
              <h2 className="font-semibold">By employee</h2>
              {org && (
                <button
                  className={primary}
                  disabled={exported.isPending}
                  type="button"
                  onClick={() => exported.mutate()}
                >
                  Export to CSV
                </button>
              )}
            </div>
            {exported.isError && <p role="alert">{message(exported.error)}</p>}
            {!org && (
              <p className="text-sm text-gray-600">
                The part of each employee's pay charged to your points.
              </p>
            )}
            <div className="overflow-x-auto">
              <table className="min-w-full border-collapse text-sm">
                <thead>
                  <tr>
                    <th className="p-2 text-left font-medium">Employee</th>
                    <th className={head}>Salaries</th>
                    <th className={head}>Shifts</th>
                    <th className={head}>Absences</th>
                    <th className={head}>Total</th>
                  </tr>
                </thead>
                <tbody>
                  {data.employees.length === 0 && (
                    <tr>
                      <td className="p-2" colSpan={5}>
                        Nobody this month.
                      </td>
                    </tr>
                  )}
                  {data.employees.map((e) => (
                    <tr
                      key={e.employee_id}
                      className="border-t border-gray-200"
                    >
                      <th className="p-2 text-left font-normal" scope="row">
                        <Link
                          className="underline"
                          to={`/orgs/${orgId}/staff/${e.employee_id}/payroll?month=${month}`}
                        >
                          {e.name}
                        </Link>
                      </th>
                      <td className={cell}>{money(e.salaries)}</td>
                      <td className={cell}>{money(e.shifts)}</td>
                      <td className={cell}>{money(e.absences)}</td>
                      <td className={cell}>{money(e.total)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>

          {data.warnings !== undefined && data.warnings.length > 0 && (
            <section className="flex flex-col gap-1">
              <h2 className="font-semibold">Warnings</h2>
              <ul className="list-disc pl-5 text-sm">
                {data.warnings.map((w) => (
                  <li key={`${w.kind}/${w.absence_id}`}>
                    {warningText(w, money)}
                  </li>
                ))}
              </ul>
            </section>
          )}
        </>
      )}
    </div>
  );
}
