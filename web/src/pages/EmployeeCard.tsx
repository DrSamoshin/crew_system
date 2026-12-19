import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link, useParams } from "react-router";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { type Money, useMoney } from "../lib/money";
import { useAccess } from "../lib/queries";
import { input, message, primary, refused, usePoints } from "./Staff";

type Card = components["schemas"]["EmployeeCard"];
type Row = components["schemas"]["EmployeeRoleRow"];
type Givable = components["schemas"]["GivableRole"];
type Pay = components["schemas"]["EmployeeRolePay"];
type ScheduleDay = components["schemas"]["ScheduleDay"];
type MyAccess = components["schemas"]["MyAccess"];

const weekdays = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];

function today(): string {
  return new Date().toISOString().slice(0, 10);
}

export function useCard(orgId: string, employeeId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["orgs", orgId, "staff", employeeId, "card"],
    enabled,
    queryFn: async () => {
      const { data } = await client.GET(
        "/v1/orgs/{org_id}/staff/{employee_id}",
        { params: { path: { org_id: orgId, employee_id: employeeId } } },
      );
      if (data === undefined) {
        throw new Error("employee request failed");
      }
      return data;
    },
  });
}

/** Every right the user holds for the organisation, and those of their point roles by point. */
export function rightsOf(access: MyAccess | undefined) {
  const org = new Set(access?.rights.map((r) => r.right) ?? []);
  const points = new Map(
    (access?.points ?? []).map((p) => [p.point_id, new Set(p.rights)]),
  );
  const at = (right: string, pointId: string) =>
    org.has(right) || (points.get(pointId)?.has(right) ?? false);
  const anywhere = (right: string) =>
    org.has(right) || [...points.values()].some((s) => s.has(right));
  return { org, at, anywhere };
}

/**
 * Whether pay may be set: payroll.edit in the role's scope — org.payroll.edit for an organisation
 * role, point.payroll.edit at every point of a point role. See docs/web/staff.md#rights-on-this-screen.
 */
export function payEditable(
  access: MyAccess | undefined,
  level: "org" | "point",
  points: string[],
): boolean {
  const r = rightsOf(access);
  if (r.org.has("org.payroll.edit")) {
    return true;
  }
  return (
    level === "point" &&
    points.length > 0 &&
    points.every((p) => r.at("point.payroll.edit", p))
  );
}

function payText(pay: Pay | undefined, money: Money): string {
  if (pay === undefined) {
    return "";
  }
  const parts = [
    ...(pay.salary !== undefined ? [`salary ${money(pay.salary)}`] : []),
    ...(pay.hourly_rate !== undefined
      ? [`${money(pay.hourly_rate)} an hour`]
      : []),
  ];
  return parts.length === 0 ? "no pay" : parts.join(", ");
}

function scheduleText(days: ScheduleDay[]): string {
  return days
    .map((d) => `${weekdays[d.weekday - 1]} ${d.starts_at}–${d.ends_at}`)
    .join(", ");
}

/** Pay as typed: empty for none. */
interface PayInput {
  salary: string;
  hourly: string;
}

function payInput(pay: Pay | undefined): PayInput {
  return { salary: pay?.salary ?? "", hourly: pay?.hourly_rate ?? "" };
}

function payBody(p: PayInput): Pay {
  return {
    ...(p.salary.trim() !== "" && { salary: p.salary.trim() }),
    ...(p.hourly.trim() !== "" && { hourly_rate: p.hourly.trim() }),
  };
}

function PayFields({
  value,
  onChange,
}: {
  value: PayInput;
  onChange: (p: PayInput) => void;
}) {
  return (
    <div className="flex flex-wrap gap-3 text-sm">
      <label className="flex flex-col gap-1">
        Salary
        <input
          className={input}
          inputMode="decimal"
          value={value.salary}
          onChange={(e) => onChange({ ...value, salary: e.target.value })}
        />
      </label>
      <label className="flex flex-col gap-1">
        Hourly rate
        <input
          className={input}
          inputMode="decimal"
          value={value.hourly}
          onChange={(e) => onChange({ ...value, hourly: e.target.value })}
        />
      </label>
    </div>
  );
}

/** A salary's weekdays and hours. */
function ScheduleFields({
  value,
  onChange,
}: {
  value: ScheduleDay[];
  onChange: (days: ScheduleDay[]) => void;
}) {
  return (
    <fieldset className="flex flex-col gap-1 text-sm">
      <legend>Weekdays and hours</legend>
      {weekdays.map((name, i) => {
        const weekday = i + 1;
        const day = value.find((d) => d.weekday === weekday);
        const set = (d: ScheduleDay | undefined) =>
          onChange(
            [
              ...value.filter((x) => x.weekday !== weekday),
              ...(d === undefined ? [] : [d]),
            ].sort((a, b) => a.weekday - b.weekday),
          );
        return (
          <div key={name} className="flex items-center gap-2">
            <label className="flex w-16 items-center gap-1">
              <input
                checked={day !== undefined}
                type="checkbox"
                onChange={(e) =>
                  set(
                    e.target.checked
                      ? { weekday, starts_at: "09:00", ends_at: "18:00" }
                      : undefined,
                  )
                }
              />
              {name}
            </label>
            {day !== undefined && (
              <>
                <input
                  aria-label={`${name} from`}
                  className={input}
                  type="time"
                  value={day.starts_at}
                  onChange={(e) => set({ ...day, starts_at: e.target.value })}
                />
                <input
                  aria-label={`${name} to`}
                  className={input}
                  type="time"
                  value={day.ends_at}
                  onChange={(e) => set({ ...day, ends_at: e.target.value })}
                />
              </>
            )}
          </div>
        );
      })}
    </fieldset>
  );
}

function PointChoice({
  options,
  value,
  onChange,
  pointName,
}: {
  options: string[];
  value: string[];
  onChange: (points: string[]) => void;
  pointName: (id: string) => string;
}) {
  return (
    <fieldset className="flex flex-wrap gap-3 text-sm">
      <legend>Points</legend>
      {options.map((p) => (
        <label key={p} className="flex items-center gap-1">
          <input
            checked={value.includes(p)}
            type="checkbox"
            onChange={(e) =>
              onChange(
                e.target.checked ? [...value, p] : value.filter((x) => x !== p),
              )
            }
          />
          {pointName(p)}
        </label>
      ))}
    </fieldset>
  );
}

/** Invalidates the employees list and every card after a change. */
export function useStaffChange(orgId: string) {
  const queryClient = useQueryClient();
  return () =>
    queryClient.invalidateQueries({ queryKey: ["orgs", orgId, "staff"] });
}

/**
 * Give a role: the role, its points, a start date — today by default and possibly in the past —
 * pay filled in from the role's defaults and changed only with payroll.edit, and for a salary the
 * weekdays and hours. See docs/web/staff.md#an-employees-card.
 */
function GiveRole({
  orgId,
  card,
  access,
  pointName,
  onDone,
}: {
  orgId: string;
  card: Card;
  access: MyAccess | undefined;
  pointName: (id: string) => string;
  onDone: () => void;
}) {
  const changed = useStaffChange(orgId);
  const [roleId, setRoleId] = useState(card.givable_roles[0]?.id ?? "");
  const money = useMoney();
  const role: Givable | undefined = card.givable_roles.find(
    (g) => g.id === roleId,
  );
  const [points, setPoints] = useState<string[]>([]);
  const [startsOn, setStartsOn] = useState(today());
  const [pay, setPay] = useState<PayInput>(payInput(role?.default_pay));
  const [schedule, setSchedule] = useState<ScheduleDay[]>([]);
  // Pay starts as the role's defaults, so it is edited only when they are known (payroll.view).
  const editPay =
    role?.default_pay !== undefined && payEditable(access, role.level, points);
  const salaried = editPay ? pay.salary.trim() !== "" : role?.salaried;

  const give = useMutation({
    mutationFn: async () => {
      if (role === undefined) {
        throw new Error("Choose a role.");
      }
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/staff/{employee_id}/roles",
        {
          params: { path: { org_id: orgId, employee_id: card.id } },
          body: {
            role_id: role.id,
            starts_on: startsOn,
            ...(role.level === "point" && { points }),
            ...(editPay && { pay: payBody(pay) }),
            ...(salaried === true && { schedule }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onDone();
    },
  });

  return (
    <form
      aria-label="Give a role"
      className="flex flex-col gap-3 rounded-lg border border-gray-200 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        give.mutate();
      }}
    >
      <label className="flex flex-col gap-1 text-sm">
        Role
        <select
          className={input}
          value={roleId}
          onChange={(e) => {
            const next = card.givable_roles.find(
              (g) => g.id === e.target.value,
            );
            setRoleId(e.target.value);
            setPoints([]);
            setPay(payInput(next?.default_pay));
            setSchedule([]);
          }}
        >
          {card.givable_roles.map((g) => (
            <option key={g.id} value={g.id}>
              {g.name}
            </option>
          ))}
        </select>
      </label>
      {role?.level === "point" && (
        <PointChoice
          options={role.points}
          pointName={pointName}
          value={points}
          onChange={setPoints}
        />
      )}
      <label className="flex flex-col gap-1 text-sm">
        Start
        <input
          className={input}
          required
          type="date"
          value={startsOn}
          onChange={(e) => setStartsOn(e.target.value)}
        />
      </label>
      {editPay ? (
        <PayFields value={pay} onChange={setPay} />
      ) : (
        <p className="text-sm text-gray-500">
          Pay: the role's defaults
          {role?.default_pay !== undefined &&
            ` (${payText(role.default_pay, money)})`}
          .
        </p>
      )}
      {salaried === true && (
        <ScheduleFields value={schedule} onChange={setSchedule} />
      )}
      {give.isError && <p role="alert">{message(give.error)}</p>}
      <div className="flex gap-3">
        <button className={primary} disabled={give.isPending} type="submit">
          Give
        </button>
        <button className="text-sm underline" type="button" onClick={onDone}>
          Cancel
        </button>
      </div>
    </form>
  );
}

/**
 * Change a role from a date — pay, schedule or points: the row ends the day before and a new one
 * opens. Only what changed is sent.
 */
function ChangeRole({
  orgId,
  card,
  row,
  access,
  pointName,
  onDone,
}: {
  orgId: string;
  card: Card;
  row: Row;
  access: MyAccess | undefined;
  pointName: (id: string) => string;
  onDone: () => void;
}) {
  const changed = useStaffChange(orgId);
  const [from, setFrom] = useState(today());
  const [points, setPoints] = useState<string[]>(row.points);
  const [pay, setPay] = useState<PayInput>(payInput(row.pay));
  const [schedule, setSchedule] = useState<ScheduleDay[]>(row.schedule);
  const options = [
    ...new Set([
      ...row.points,
      ...(card.givable_roles.find((g) => g.id === row.role_id)?.points ?? []),
    ]),
  ];
  // The current pay and the new points both need payroll.edit for a change of pay.
  const editPay =
    row.pay !== undefined &&
    payEditable(access, row.level, [...new Set([...row.points, ...points])]);
  const salaried = editPay ? pay.salary.trim() !== "" : row.salaried;
  const same = (a: unknown, b: unknown) =>
    JSON.stringify(a) === JSON.stringify(b);

  const change = useMutation({
    mutationFn: async () => {
      const newPay = payBody(pay);
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/staff/{employee_id}/roles/{employee_role_id}/changes",
        {
          params: {
            path: {
              org_id: orgId,
              employee_id: card.id,
              employee_role_id: row.id,
            },
          },
          body: {
            from,
            ...(!same([...points].sort(), [...row.points].sort()) && {
              points,
            }),
            ...(editPay && !same(newPay, row.pay) && { pay: newPay }),
            ...(salaried && !same(schedule, row.schedule) && { schedule }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onDone();
    },
  });

  return (
    <form
      aria-label={`Change ${row.name}`}
      className="flex flex-col gap-3 rounded-lg border border-gray-200 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        change.mutate();
      }}
    >
      <label className="flex flex-col gap-1 text-sm">
        From
        <input
          className={input}
          required
          type="date"
          value={from}
          onChange={(e) => setFrom(e.target.value)}
        />
      </label>
      {row.level === "point" && (
        <PointChoice
          options={options}
          pointName={pointName}
          value={points}
          onChange={setPoints}
        />
      )}
      {editPay && <PayFields value={pay} onChange={setPay} />}
      {salaried && <ScheduleFields value={schedule} onChange={setSchedule} />}
      {change.isError && <p role="alert">{message(change.error)}</p>}
      <div className="flex gap-3">
        <button className={primary} disabled={change.isPending} type="submit">
          Change
        </button>
        <button className="text-sm underline" type="button" onClick={onDone}>
          Cancel
        </button>
      </div>
    </form>
  );
}

/** A date and a button: ending a role, or dismissing the employee. */
function DateAction({
  label,
  button,
  confirm,
  run,
  onDone,
}: {
  label: string;
  button: string;
  confirm?: string;
  run: (day: string) => Promise<unknown>;
  onDone: () => void;
}) {
  const [day, setDay] = useState(today());
  const action = useMutation({ mutationFn: () => run(day), onSuccess: onDone });
  return (
    <form
      aria-label={label}
      className="flex flex-col gap-3 rounded-lg border border-gray-200 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (confirm === undefined || window.confirm(confirm)) {
          action.mutate();
        }
      }}
    >
      <label className="flex flex-col gap-1 text-sm">
        Last day
        <input
          className={input}
          required
          type="date"
          value={day}
          onChange={(e) => setDay(e.target.value)}
        />
      </label>
      {action.isError && <p role="alert">{message(action.error)}</p>}
      <div className="flex gap-3">
        <button className={primary} disabled={action.isPending} type="submit">
          {button}
        </button>
        <button className="text-sm underline" type="button" onClick={onDone}>
          Cancel
        </button>
      </div>
    </form>
  );
}

function Rename({ orgId, card }: { orgId: string; card: Card }) {
  const changed = useStaffChange(orgId);
  const [name, setName] = useState<string | null>(null);
  const rename = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/staff/{employee_id}",
        {
          params: { path: { org_id: orgId, employee_id: card.id } },
          body: { name: (name ?? "").trim() },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      setName(null);
    },
  });
  if (name === null) {
    return (
      <button
        className="self-start text-sm underline"
        type="button"
        onClick={() => setName(card.name)}
      >
        Rename
      </button>
    );
  }
  return (
    <form
      aria-label="Rename"
      className="flex flex-wrap items-end gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        rename.mutate();
      }}
    >
      <label className="flex flex-col gap-1 text-sm">
        Name
        <input
          className={input}
          maxLength={100}
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <button
        className={primary}
        disabled={rename.isPending || name.trim() === ""}
        type="submit"
      >
        Save
      </button>
      <button
        className="text-sm underline"
        type="button"
        onClick={() => setName(null)}
      >
        Cancel
      </button>
      {rename.isError && <p role="alert">{message(rename.error)}</p>}
    </form>
  );
}

function Copy({ label, text }: { label: string; text: string }) {
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  return (
    <button
      className="underline"
      type="button"
      onClick={() => {
        // The clipboard is missing outside a secure context; copying is the only way to share.
        const write =
          navigator.clipboard === undefined
            ? Promise.reject(new Error("no clipboard"))
            : navigator.clipboard.writeText(text);
        void write.then(
          () => setState("copied"),
          () => setState("failed"),
        );
      }}
    >
      {state === "copied"
        ? "Copied"
        : state === "failed"
          ? "Could not copy — select and copy it by hand"
          : label}
    </button>
  );
}

/**
 * The account: with no account, Invite creates a link and a code to copy, with the date it
 * expires, and a sent invitation can be revoked; a linked user shows their name and email, and
 * Unlink is confirmed. No invitation is sent on one's own card. The invitation's code comes only
 * to whoever could have created it. See docs/web/staff.md#an-employees-card.
 */
function Account({
  orgId,
  card,
  invite,
  unlink,
}: {
  orgId: string;
  card: Card;
  invite: boolean;
  unlink: boolean;
}) {
  const changed = useStaffChange(orgId);
  const path = { org_id: orgId, employee_id: card.id };
  const create = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/staff/{employee_id}/invitations",
        { params: { path } },
      );
      return data ?? refused(response, error);
    },
    onSuccess: changed,
  });
  const revoke = useMutation({
    mutationFn: async (invitationId: string) => {
      const { error, response } = await client.POST(
        "/v1/orgs/{org_id}/staff/{employee_id}/invitations/{invitation_id}/revoke",
        { params: { path: { ...path, invitation_id: invitationId } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: changed,
  });
  const remove = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/staff/{employee_id}/user",
        { params: { path } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: changed,
  });
  const mutations = [create, revoke, remove];
  const failed = mutations.find((m) => m.isError);
  // A new action clears the error an earlier one left on screen.
  const clear = () => mutations.forEach((m) => m.reset());
  const inv = card.invitation;

  return (
    <div className="flex flex-col gap-2 rounded-lg border border-gray-200 p-3 text-sm">
      <h2 className="font-semibold">Account</h2>
      {card.account === "linked" && card.user !== undefined && (
        <div className="flex flex-wrap items-baseline gap-3">
          <span>
            {card.user.name}
            {card.user.email !== undefined && `, ${card.user.email}`}
          </span>
          {unlink && (
            <button
              className="underline"
              disabled={remove.isPending}
              type="button"
              onClick={() => {
                if (
                  window.confirm(
                    `Unlink ${card.user?.name ?? "the user"} from ${card.name}? The employee, their pay and their history stay.`,
                  )
                ) {
                  clear();
                  remove.mutate();
                }
              }}
            >
              Unlink
            </button>
          )}
        </div>
      )}
      {card.account === "invited" && inv === undefined && (
        <p>Invitation sent.</p>
      )}
      {card.account === "invited" && inv !== undefined && (
        <div className="flex flex-col gap-1">
          <p>
            Invitation sent, valid until{" "}
            {new Date(inv.expires_at).toLocaleString()}.
          </p>
          <p className="break-all">
            Link: <span className="font-mono">{inv.link}</span>{" "}
            <Copy label="Copy the link" text={inv.link} />
          </p>
          <p>
            Code: <span className="font-mono">{inv.code}</span>{" "}
            <Copy label="Copy the code" text={inv.code} />
          </p>
          <button
            className="self-start underline"
            disabled={revoke.isPending}
            type="button"
            onClick={() => {
              clear();
              revoke.mutate(inv.id);
            }}
          >
            Revoke
          </button>
        </div>
      )}
      {card.account === "none" && (
        <div className="flex flex-wrap items-baseline gap-3">
          <span>No account.</span>
          {invite && (
            <button
              className="underline"
              disabled={create.isPending}
              type="button"
              onClick={() => {
                clear();
                create.mutate();
              }}
            >
              Invite
            </button>
          )}
        </div>
      )}
      {failed !== undefined && <p role="alert">{message(failed.error)}</p>}
    </div>
  );
}

type Open =
  | { kind: "give" }
  | { kind: "dismiss" }
  | { kind: "change"; rowId: string }
  | { kind: "end"; rowId: string }
  | null;

/**
 * `/orgs/{org_id}/staff/{employee_id}`: an employee's card — the name, the account, and every
 * role row, current, to come and past, with giving, changing from a date, ending and dismissing.
 * Amounts show only with payroll.view and change only with payroll.edit; on one's own card only the name changes. The server checks every request. See docs/web/staff.md#an-employees-card.
 */
export function EmployeeCard() {
  const { orgId = "", employeeId = "" } = useParams();
  const access = useAccess(orgId);
  const r = rightsOf(access.data);
  const view = r.anywhere("org.staff.view") || r.anywhere("point.staff.view");
  const card = useCard(orgId, employeeId, view);
  const points = usePoints(orgId, view);
  const money = useMoney();
  const [open, setOpen] = useState<Open>(null);
  const changed = useStaffChange(orgId);

  if (access.data !== undefined && !view) {
    return <p>You may not see the organisation's employees.</p>;
  }
  if (card.isError) {
    return <p>This employee is not available.</p>;
  }
  if (card.data === undefined) {
    return <p className="text-sm text-gray-500">Loading…</p>;
  }
  const c = card.data;
  // The name changes freely; roles are not given, changed or ended on one's own card, which the
  // server refuses too.
  const staffEdit =
    r.anywhere("org.staff.edit") || r.anywhere("point.staff.edit");
  const edit = staffEdit && access.data?.employee_id !== c.id;
  const names = new Map((points.data ?? []).map((p) => [p.id, p.name]));
  const pointName = (id: string) => names.get(id) ?? "a point";
  const now = today();
  const groups: [string, Row[]][] = [
    [
      "Current",
      c.roles.filter(
        (x) =>
          x.starts_on <= now && (x.ends_on === undefined || x.ends_on >= now),
      ),
    ],
    ["To come", c.roles.filter((x) => x.starts_on > now)],
    ["Past", c.roles.filter((x) => x.ends_on !== undefined && x.ends_on < now)],
  ];
  const close = () => setOpen(null);
  const endRole = async (rowId: string, day: string) => {
    const { error, response } = await client.POST(
      "/v1/orgs/{org_id}/staff/{employee_id}/roles/{employee_role_id}/end",
      {
        params: {
          path: { org_id: orgId, employee_id: c.id, employee_role_id: rowId },
        },
        body: { ends_on: day },
      },
    );
    if (!response.ok) {
      refused(response, error);
    }
  };
  const dismiss = async (day: string) => {
    const { error, response } = await client.POST(
      "/v1/orgs/{org_id}/staff/{employee_id}/dismiss",
      {
        params: { path: { org_id: orgId, employee_id: c.id } },
        body: { ends_on: day },
      },
    );
    if (!response.ok) {
      refused(response, error);
    }
  };
  const done = () => {
    void changed();
    close();
  };

  return (
    <section className="flex max-w-2xl flex-col gap-4">
      <Link className="text-sm underline" to={`/orgs/${orgId}/staff`}>
        Employees
      </Link>
      <h1 className="text-xl font-semibold">{c.name}</h1>
      {staffEdit && <Rename card={c} orgId={orgId} />}
      {c.former && <p className="text-sm">Former employee</p>}
      <Account card={c} invite={edit} orgId={orgId} unlink={staffEdit} />

      <h2 className="font-semibold">Roles</h2>
      {c.roles.length === 0 && (
        <p className="text-sm text-gray-500">No roles.</p>
      )}
      {groups
        .filter(([, rows]) => rows.length > 0)
        .map(([title, rows]) => (
          <div key={title} className="flex flex-col gap-2">
            <h3 className="text-sm font-medium text-gray-600">{title}</h3>
            <ul className="flex flex-col gap-2">
              {rows.map((row) => (
                <li
                  key={row.id}
                  aria-label={`${row.name} from ${row.starts_on}`}
                  className="flex flex-col gap-1 rounded-lg border border-gray-200 p-3 text-sm"
                >
                  <span className="font-medium">
                    {row.name}
                    {row.level === "point" &&
                      ` at ${row.points.map(pointName).join(", ")}`}
                  </span>
                  <span>
                    {row.starts_on} – {row.ends_on ?? "no end"}
                  </span>
                  {row.schedule.length > 0 && (
                    <span>{scheduleText(row.schedule)}</span>
                  )}
                  {row.pay !== undefined && (
                    <span>{payText(row.pay, money)}</span>
                  )}
                  {edit && title !== "Past" && open === null && (
                    <div className="flex gap-3">
                      <button
                        className="underline"
                        type="button"
                        onClick={() =>
                          setOpen({ kind: "change", rowId: row.id })
                        }
                      >
                        Change from a date
                      </button>
                      <button
                        className="underline"
                        type="button"
                        onClick={() => setOpen({ kind: "end", rowId: row.id })}
                      >
                        End
                      </button>
                    </div>
                  )}
                  {open?.kind === "change" && open.rowId === row.id && (
                    <ChangeRole
                      access={access.data}
                      card={c}
                      orgId={orgId}
                      pointName={pointName}
                      row={row}
                      onDone={close}
                    />
                  )}
                  {open?.kind === "end" && open.rowId === row.id && (
                    <DateAction
                      button="End the role"
                      label={`End ${row.name}`}
                      run={(day) => endRole(row.id, day)}
                      onDone={done}
                    />
                  )}
                </li>
              ))}
            </ul>
          </div>
        ))}

      {edit && open === null && (
        <div className="flex gap-4 text-sm">
          {c.givable_roles.length > 0 && (
            <button
              className="underline"
              type="button"
              onClick={() => setOpen({ kind: "give" })}
            >
              Give a role
            </button>
          )}
          {!c.former && c.roles.length > 0 && (
            <button
              className="underline"
              type="button"
              onClick={() => setOpen({ kind: "dismiss" })}
            >
              Dismiss
            </button>
          )}
        </div>
      )}
      {open?.kind === "give" && (
        <GiveRole
          access={access.data}
          card={c}
          orgId={orgId}
          pointName={pointName}
          onDone={close}
        />
      )}
      {open?.kind === "dismiss" && (
        <DateAction
          button="Dismiss"
          confirm={`Dismiss ${c.name}? Every valid role ends on the chosen day, and a role given from a later day is deleted.`}
          label="Dismiss"
          run={dismiss}
          onDone={done}
        />
      )}
    </section>
  );
}
