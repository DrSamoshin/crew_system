import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { type Money, useMoney } from "../lib/money";
import { kinds } from "./Pay";
import { clock } from "./Schedule";
import { input, message, primary, refused } from "./Staff";

type Absence = components["schemas"]["Absence"];
type Kind = Absence["kind"];
type InTheWay = components["schemas"]["AbsenceInTheWay"];

/** A shift in the way, in its point's time: "Centre on 2026-12-22, 08:00–12:00". */
export function inTheWayText(a: InTheWay): string {
  return `${a.point_name} on ${a.date}, ${clock(a.planned_from, a.timezone)}–${clock(a.planned_to, a.timezone)}`;
}

/** Calendar days from the first to the last, inclusive; zero when the last is before the first. */
export function daysOf(first: string, last: string): number {
  const ms = Date.parse(`${last}T00:00:00Z`) - Date.parse(`${first}T00:00:00Z`);
  return Number.isNaN(ms) || ms < 0 ? 0 : ms / 86_400_000 + 1;
}

/** "1 March" from `YYYY-MM-DD`. */
function dayName(date: string): string {
  return new Intl.DateTimeFormat("en-GB", {
    day: "numeric",
    month: "long",
    timeZone: "UTC",
  }).format(new Date(`${date}T00:00:00Z`));
}

/** The balance before a paid vacation: "by 1 March 16 days accrued; 2 left after this vacation". */
export function balanceText(on: string, accrued: number, left: number): string {
  return `by ${dayName(on)} ${accrued} days accrued; ${left} left after this vacation`;
}

/**
 * What is left after a vacation: the server's figure, less nothing twice. A paid vacation being
 * changed that started before the new first day is already counted as used there, so its own
 * days are given back. See docs/operations/staff/absence.md#the-vacation-balance.
 */
export function leftAfter(
  serverLeft: number,
  first: string,
  own?: { kind: string; starts_on: string; ends_on: string },
): number {
  if (
    own === undefined ||
    own.kind !== "paid_vacation" ||
    own.starts_on >= first
  ) {
    return serverLeft;
  }
  return (
    Math.round((serverLeft + daysOf(own.starts_on, own.ends_on)) * 100) / 100
  );
}

/**
 * The balance on a paid vacation's first day and what remains after it, read before saving; a
 * warning when it goes negative, which is allowed — vacation in advance. See
 * docs/operations/staff/absence.md#the-vacation-balance.
 */
function Balance({
  orgId,
  employeeId,
  first,
  days,
  own,
}: {
  orgId: string;
  employeeId: string;
  first: string;
  days: number;
  own?: Absence | undefined;
}) {
  const balance = useQuery({
    queryKey: [
      "orgs",
      orgId,
      "staff",
      employeeId,
      "vacation-balance",
      first,
      days,
    ],
    enabled: first !== "" && days > 0,
    retry: false,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/staff/{employee_id}/vacation-balance",
        {
          params: {
            path: { org_id: orgId, employee_id: employeeId },
            query: { on: first, days },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  if (balance.isError) {
    // The balance needs absences.view, which adding an absence does not.
    return (
      <p className="text-gray-600">The vacation balance cannot be read.</p>
    );
  }
  const b = balance.data;
  if (b === undefined || b.left_after === undefined) {
    return null;
  }
  const left = leftAfter(b.left_after, first, own);
  return (
    <div className="flex flex-col gap-1">
      <p>{balanceText(b.on, b.accrued, left)}</p>
      {left < 0 && (
        <p className="text-amber-700" role="status">
          The balance goes negative: this vacation is taken in advance.
        </p>
      )}
    </div>
  );
}

/**
 * The absence dialog of an employee's calendar: kind and dates with absences.edit; before saving,
 * the balance on a paid vacation's first day, the suggested amount with payroll.view and the shifts
 * in the way, which block saving until they are removed; changing or deleting an absence; its
 * amount only with payroll.edit. See docs/web/calendar.md#adding-an-absence.
 */
export function AbsenceDialog({
  orgId,
  employeeId,
  absence,
  payrollEdit,
  onDone,
}: {
  orgId: string;
  employeeId: string;
  /** The absence to change; none to add one. */
  absence?: Absence | undefined;
  payrollEdit: boolean;
  onDone: () => void;
}) {
  const queryClient = useQueryClient();
  const [kind, setKind] = useState<Kind>(absence?.kind ?? "paid_vacation");
  const money = useMoney();
  const [first, setFirst] = useState(absence?.starts_on ?? "");
  const [last, setLast] = useState(absence?.ends_on ?? "");
  const [amount, setAmount] = useState(absence?.amount ?? "");
  const base = { org_id: orgId, employee_id: employeeId };

  async function refresh() {
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "staff", employeeId],
    });
    onDone();
  }

  const save = useMutation({
    mutationFn: async () => {
      const body = { kind, starts_on: first, ends_on: last };
      const { data, error, response } =
        absence === undefined
          ? await client.POST(
              "/v1/orgs/{org_id}/staff/{employee_id}/absences",
              {
                params: { path: base },
                body,
              },
            )
          : await client.PUT(
              "/v1/orgs/{org_id}/staff/{employee_id}/absences/{absence_id}",
              { params: { path: { ...base, absence_id: absence.id } }, body },
            );
      return data ?? refused(response, error);
    },
    onSuccess: refresh,
  });
  const remove = useMutation({
    mutationFn: async () => {
      if (absence === undefined) {
        return;
      }
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/staff/{employee_id}/absences/{absence_id}",
        { params: { path: { ...base, absence_id: absence.id } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: refresh,
  });
  const setPay = useMutation({
    mutationFn: async () => {
      if (absence === undefined) {
        return;
      }
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/staff/{employee_id}/absences/{absence_id}/amount",
        {
          params: { path: { ...base, absence_id: absence.id } },
          body: { amount },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: refresh,
  });

  function submit(event: FormEvent) {
    event.preventDefault();
    save.mutate();
  }

  const days = daysOf(first, last);
  // What the absence would meet, read before saving: the server sends the suggestion only with
  // payroll.view, and lists the scheduled assignments on its days.
  const preview = useQuery({
    queryKey: [
      "orgs",
      orgId,
      "staff",
      employeeId,
      "absence-preview",
      kind,
      first,
      last,
    ],
    enabled: first !== "" && last !== "" && days > 0,
    retry: false,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/staff/{employee_id}/absences/preview",
        {
          params: {
            path: base,
            query: { kind, starts_on: first, ends_on: last },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const inTheWay = days > 0 ? (preview.data?.assignments ?? []) : [];
  // An absence kept as it was shows its stored amounts; a new one, or new dates, the preview's.
  const unchanged =
    absence !== undefined &&
    absence.kind === kind &&
    absence.starts_on === first &&
    absence.ends_on === last;
  const suggested =
    !unchanged && days > 0 ? preview.data?.calculated_amount : undefined;
  const busy = save.isPending || remove.isPending || setPay.isPending;
  const failed = [save, remove, setPay].find((m) => m.isError);
  return (
    <div className="flex max-w-md flex-col gap-3 rounded-lg border border-gray-200 p-3 text-sm">
      <form
        aria-label={
          absence === undefined ? "Add an absence" : "Change the absence"
        }
        className="flex flex-col gap-2"
        onSubmit={submit}
      >
        <label className="flex flex-col gap-1">
          Kind
          <select
            className={input}
            value={kind}
            onChange={(e) => setKind(e.target.value as Kind)}
          >
            {(Object.keys(kinds) as Kind[]).map((k) => (
              <option key={k} value={k}>
                {kinds[k]}
              </option>
            ))}
          </select>
        </label>
        <div className="flex flex-wrap gap-3">
          <label className="flex flex-col gap-1">
            First day
            <input
              className={input}
              required
              type="date"
              value={first}
              onChange={(e) => setFirst(e.target.value)}
            />
          </label>
          <label className="flex flex-col gap-1">
            Last day
            <input
              className={input}
              min={first}
              required
              type="date"
              value={last}
              onChange={(e) => setLast(e.target.value)}
            />
          </label>
        </div>
        {unchanged && absence?.calculated_amount !== undefined && (
          <p className="text-gray-600">
            Suggested {money(absence.calculated_amount)}
            {absence.amount !== undefined && `, paid ${money(absence.amount)}`}
          </p>
        )}
        {suggested !== undefined && (
          <p className="text-gray-600">Suggested amount {money(suggested)}</p>
        )}
        {inTheWay.length > 0 && (
          <div
            aria-label="Shifts in the way"
            className="flex flex-col gap-1"
            role="group"
          >
            <p className="text-red-700">
              Shifts in the way — remove them, or mark them missed once their
              day has come, before saving:
            </p>
            <ul className="list-disc pl-5">
              {inTheWay.map((a) => (
                <li key={a.id}>{inTheWayText(a)}</li>
              ))}
            </ul>
          </div>
        )}
        {kind === "paid_vacation" && days > 0 && (
          <Balance
            days={days}
            employeeId={employeeId}
            first={first}
            orgId={orgId}
            own={absence}
          />
        )}
        <div className="flex gap-3">
          <button
            className={primary}
            disabled={busy || inTheWay.length > 0}
            type="submit"
          >
            Save
          </button>
          {absence !== undefined && (
            <button
              className="underline"
              disabled={busy}
              type="button"
              onClick={() => {
                if (window.confirm("Delete this absence?")) {
                  remove.mutate();
                }
              }}
            >
              Delete
            </button>
          )}
          <button className="underline" type="button" onClick={onDone}>
            Cancel
          </button>
        </div>
      </form>
      {absence !== undefined &&
        payrollEdit &&
        absence.kind !== "unpaid_vacation" && (
          <form
            aria-label="The amount"
            className="flex items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              setPay.mutate();
            }}
          >
            <label className="flex flex-col gap-1">
              Amount
              <input
                className={input}
                inputMode="decimal"
                required
                value={amount}
                onChange={(e) => setAmount(e.target.value)}
              />
            </label>
            <button className={primary} disabled={busy} type="submit">
              Set the amount
            </button>
          </form>
        )}
      {failed !== undefined && <p role="alert">{message(failed.error)}</p>}
    </div>
  );
}
