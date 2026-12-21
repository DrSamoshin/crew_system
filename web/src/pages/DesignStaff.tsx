import { useMutation } from "@tanstack/react-query";
import { Check, ChevronLeft, Plus } from "lucide-react";
import { type ReactNode, useId, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Icon } from "../components/Icon";
import { Badge, type BadgeTone } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { Segmented } from "../components/ui/Segmented";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { Toggle } from "../components/ui/Toggle";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import { explain } from "../lib/errors";
import { formatDate } from "../lib/format";
import { fill, useLocale, useT } from "../lib/language";
import { type Money, useMoney } from "../lib/money";
import { useAccess, useMyOrganisations } from "../lib/queries";
import { payEditable, rightsOf, useCard, useStaffChange } from "./EmployeeCard";
import {
  type Filter,
  message,
  refused,
  staffRights,
  useEmployees,
  usePoints,
} from "./Staff";

// The Employees tab of the Employees section and an employee's card, built from the mock-ups (the
// design flag). See docs/web/staff.md and docs/web/design.md.

type Employee = components["schemas"]["Employee"];
type EmployeeRole = components["schemas"]["EmployeeRole"];
type Card = components["schemas"]["EmployeeCard"];
type Row = components["schemas"]["EmployeeRoleRow"];
type Givable = components["schemas"]["GivableRole"];
type Pay = components["schemas"]["EmployeeRolePay"];
type ScheduleDay = components["schemas"]["ScheduleDay"];
type MyAccess = components["schemas"]["MyAccess"];

/** Today as `YYYY-MM-DD`. */
function today(): string {
  return new Date().toISOString().slice(0, 10);
}

/** A `YYYY-MM-DD` day as the interface writes it in its locale: `5 Jan 2027`. */
function day(d: string, locale: string): string {
  return formatDate(new Date(`${d}T00:00:00Z`), locale, "UTC");
}

/** The day before a `YYYY-MM-DD` day. */
function dayBefore(d: string): string {
  const t = new Date(`${d}T00:00:00Z`);
  t.setUTCDate(t.getUTCDate() - 1);
  return t.toISOString().slice(0, 10);
}

/** An account's badge: its tone, its label and the phone's shorter label. */
function accountBadge(
  account: Employee["account"],
  t: Dictionary,
): { tone: BadgeTone; label: string; short: string } {
  const a = t.staff.accounts;
  switch (account) {
    case "linked":
      return { tone: "positive", label: a.linked, short: a.linkedShort };
    case "invited":
      return { tone: "info", label: a.invited, short: a.invitedShort };
    case "none":
      return { tone: "neutral", label: a.none, short: a.noneShort };
  }
}

/** The weekdays from Monday, as the interface writes them. */
function weekdays(t: Dictionary): string[] {
  const w = t.staff.weekdays;
  return [w.mon, w.tue, w.wed, w.thu, w.fri, w.sat, w.sun];
}

const select =
  "h-10 w-44 rounded-control border border-border-control bg-bg-canvas px-3 text-body text-text-primary focus:border-accent-default focus:ring-2 focus:ring-accent-border focus:outline-none max-md:w-full";

function NoRight() {
  const t = useT();
  return <p className="text-body text-text-secondary">{t.staff.noRight}</p>;
}

/** Where a role reaches: `organisation`, or its points by name. */
function whereText(
  level: "org" | "point",
  points: string[],
  pointName: (id: string) => string,
  t: Dictionary,
): string {
  return level === "org"
    ? t.staff.organisation
    : points.map(pointName).join(", ");
}

// ---------------------------------------------------------------------------------------------
// The list

/** A role in the list: its name, then a later start and where it reaches, muted. */
function RoleInList({
  role,
  pointName,
  now,
}: {
  role: EmployeeRole;
  pointName: (id: string) => string;
  now: string;
}) {
  const t = useT();
  const locale = useLocale();
  const meta = [
    role.starts_on > now
      ? fill(t.staff.fromDate, { date: day(role.starts_on, locale) })
      : undefined,
    role.ends_on !== undefined
      ? fill(t.staff.untilDate, { date: day(role.ends_on, locale) })
      : undefined,
    whereText(role.level, role.points, pointName, t),
  ].filter(Boolean);
  return (
    <span className="whitespace-nowrap">
      <span className="text-text-primary">{role.name}</span>
      {meta.length > 0 && (
        <span className="text-text-muted"> · {meta.join(" · ")}</span>
      )}
    </span>
  );
}

/** A phone card's line: the first role and how many more. */
function rolesShort(
  e: Employee,
  pointName: (id: string) => string,
  now: string,
  t: Dictionary,
  locale: string,
): string {
  const first = e.roles[0];
  if (first === undefined) {
    return e.former ? t.staff.formerEmployee : t.staff.noRoles;
  }
  const where = whereText(first.level, first.points, pointName, t);
  const parts = [
    first.name,
    first.starts_on > now
      ? fill(t.staff.fromDate, { date: day(first.starts_on, locale) })
      : where,
  ];
  const more = e.roles.length - 1;
  return `${parts.join(" · ")}${more > 0 ? ` +${more}` : ""}`;
}

/** Creating an employee takes only a name; the card opens after. */
function NewEmployee({
  orgId,
  onClose,
}: {
  orgId: string;
  onClose: () => void;
}) {
  const t = useT();
  const navigate = useNavigate();
  const changed = useStaffChange(orgId);
  const formId = useId();
  const [name, setName] = useState("");
  const create = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/staff",
        { params: { path: { org_id: orgId } }, body: { name: name.trim() } },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async (created) => {
      await changed();
      void navigate(`/orgs/${orgId}/staff/${created.id}`);
    },
  });
  return (
    <Modal
      kind="confirm"
      title={t.staff.newEmployee}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.staff.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={create.isPending || name.trim() === ""}
          >
            {t.staff.createAndOpen}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          create.mutate();
        }}
      >
        <p className="text-body text-text-secondary">{t.staff.onlyName}</p>
        <Input
          label={t.staff.name}
          maxLength={100}
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        {create.isError && (
          <Banner tone="error">{message(create.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/**
 * `/orgs/{org_id}/staff` from the mock-ups: a table on a desktop and cards on a phone — name,
 * roles with their points, account — filtered by point and by role, former employees behind a
 * toggle; creating asks only for a name. staff.view to see, staff.edit to create. See
 * docs/web/staff.md#the-list.
 */
export function DesignStaff() {
  const t = useT();
  const locale = useLocale();
  const { orgId = "" } = useParams();
  const navigate = useNavigate();
  const access = useAccess(orgId);
  const rights = staffRights(access.data);
  const [filter, setFilter] = useState<Filter>({
    pointId: "",
    roleId: "",
    former: false,
  });
  const employees = useEmployees(orgId, filter, rights.view);
  // The role filter offers every role anyone listed holds now or later, whatever is filtered: the
  // list carries no ended roles, and listing roles needs org.roles.view, which staff.view lacks.
  const everyone = useEmployees(
    orgId,
    { pointId: "", roleId: "", former: true },
    rights.view,
  );
  const points = usePoints(orgId, rights.view);
  const [creating, setCreating] = useState(false);

  if (access.data !== undefined && !rights.view) {
    return <NoRight />;
  }
  const names = new Map((points.data ?? []).map((p) => [p.id, p.name]));
  const pointName = (id: string) => names.get(id) ?? t.staff.aPoint;
  const roles = new Map(
    (everyone.data ?? [])
      .flatMap((e) => e.roles)
      .map((r) => [r.role_id, r.name]),
  );
  const now = today();
  const open = (e: Employee) => () =>
    void navigate(`/orgs/${orgId}/staff/${e.id}`);
  const filtered =
    filter.pointId !== "" || filter.roleId !== "" || filter.former;

  let body: ReactNode;
  if (employees.isError) {
    body = (
      <ErrorPanel
        title={t.staff.loadFailed}
        onRetry={() => void employees.refetch()}
      />
    );
  } else if (employees.data === undefined) {
    body = <SkeletonRows rows={6} />;
  } else if (employees.data.length === 0) {
    body = filtered ? (
      <EmptyState
        title={t.staff.nobodyMatches}
        help={t.staff.nobodyMatchesHelp}
      />
    ) : (
      <EmptyState
        title={t.staff.noEmployees}
        help={t.staff.noEmployeesHelp}
        action={
          rights.edit ? (
            <Button variant="primary" onClick={() => setCreating(true)}>
              <Icon icon={Plus} />
              {t.staff.newEmployee}
            </Button>
          ) : undefined
        }
      />
    );
  } else {
    const list = employees.data;
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            columns={[
              { label: t.staff.employee },
              { label: t.staff.roles },
              { label: t.staff.account, align: "right" },
            ]}
            opensRows
          >
            {list.map((e) => (
              <TableRow key={e.id} onOpen={open(e)}>
                <TableCell>
                  <div className="flex items-center gap-2">
                    <span className="text-body-strong text-text-primary">
                      {e.name}
                    </span>
                    {e.former && <Badge>{t.staff.former}</Badge>}
                  </div>
                </TableCell>
                <TableCell>
                  {e.roles.length === 0 ? (
                    <span className="text-text-muted">{t.staff.noRoles}</span>
                  ) : (
                    <div className="flex flex-wrap gap-x-6 gap-y-1">
                      {e.roles.map((r) => (
                        <RoleInList
                          key={r.id}
                          role={r}
                          pointName={pointName}
                          now={now}
                        />
                      ))}
                    </div>
                  )}
                </TableCell>
                <TableCell align="right">
                  <Badge tone={accountBadge(e.account, t).tone}>
                    {accountBadge(e.account, t).label}
                  </Badge>
                </TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {list.map((e) => (
            <li key={e.id}>
              <Link
                to={e.id}
                className="flex items-center justify-between gap-3 rounded-card border border-border-default bg-bg-canvas px-4 py-3"
              >
                <span className="flex min-w-0 flex-col gap-0.5">
                  <span className="text-h3 text-text-primary">{e.name}</span>
                  <span className="truncate text-caption text-text-muted">
                    {rolesShort(e, pointName, now, t, locale)}
                  </span>
                </span>
                <Badge tone={accountBadge(e.account, t).tone}>
                  {accountBadge(e.account, t).short}
                </Badge>
              </Link>
            </li>
          ))}
        </ul>
      </>
    );
  }

  return (
    <section>
      <SectionHeader
        action={
          rights.edit ? (
            <Button variant="primary" onClick={() => setCreating(true)}>
              <Icon icon={Plus} />
              <span className="max-md:hidden">{t.staff.newEmployee}</span>
              <span className="md:hidden">{t.staff.newShort}</span>
            </Button>
          ) : undefined
        }
      />
      <div className="mb-4 flex flex-wrap items-center gap-3 max-md:grid max-md:grid-cols-2">
        <select
          aria-label={t.staff.point}
          className={select}
          value={filter.pointId}
          onChange={(e) => setFilter({ ...filter, pointId: e.target.value })}
        >
          <option value="">{t.staff.allPoints}</option>
          {(points.data ?? []).map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
        <select
          aria-label={t.staff.role}
          className={select}
          value={filter.roleId}
          onChange={(e) => setFilter({ ...filter, roleId: e.target.value })}
        >
          <option value="">{t.staff.allRoles}</option>
          {[...roles].map(([id, name]) => (
            <option key={id} value={id}>
              {name}
            </option>
          ))}
        </select>
        <div className="md:ml-6 max-md:col-span-2">
          <Toggle
            checked={filter.former}
            onChange={(former) => setFilter({ ...filter, former })}
            label={t.staff.showFormer}
          />
        </div>
      </div>
      {body}
      {creating && (
        <NewEmployee orgId={orgId} onClose={() => setCreating(false)} />
      )}
    </section>
  );
}

// ---------------------------------------------------------------------------------------------
// The card

/** A row's pay as the card writes it: `€9.50/h`, `€1,500.00 / month`, `€45.00 per shift`, `No pay`. */
function payText(
  pay: Pay | undefined,
  money: Money,
  t: Dictionary,
): string | undefined {
  if (pay === undefined) {
    return undefined;
  }
  if (pay.salary !== undefined) {
    return fill(t.staff.perMonth, { amount: money(pay.salary) });
  }
  if (pay.hourly_rate !== undefined) {
    return fill(t.staff.perHour, { amount: money(pay.hourly_rate) });
  }
  if (pay.shift_rate !== undefined) {
    return fill(t.staff.perShift, { amount: money(pay.shift_rate) });
  }
  return t.staff.noPay;
}

function scheduleText(days: ScheduleDay[], t: Dictionary): string {
  const names = weekdays(t);
  return days
    .map((d) => `${names[d.weekday - 1]} ${d.starts_at}–${d.ends_at}`)
    .join(", ");
}

/** Pay as one choice — salary, hourly rate, rate per shift or none — and its amount as typed. */
type PayKind = "salary" | "hourly" | "shift" | "none";
interface PayInput {
  kind: PayKind;
  amount: string;
}

function payInput(pay: Pay | undefined): PayInput {
  if (pay?.salary !== undefined) {
    return { kind: "salary", amount: pay.salary };
  }
  if (pay?.hourly_rate !== undefined) {
    return { kind: "hourly", amount: pay.hourly_rate };
  }
  if (pay?.shift_rate !== undefined) {
    return { kind: "shift", amount: pay.shift_rate };
  }
  return { kind: pay === undefined ? "salary" : "none", amount: "" };
}

/** The pay sent: one form at most, or none. */
function payBody(p: PayInput): Pay {
  if (p.kind === "salary") {
    return { salary: p.amount.trim() };
  }
  if (p.kind === "hourly") {
    return { hourly_rate: p.amount.trim() };
  }
  if (p.kind === "shift") {
    return { shift_rate: p.amount.trim() };
  }
  return {};
}

/**
 * Pay: Salary, Hourly, Per shift (with shiftsEveryPay, the shifts_every_pay flag) or No pay — the
 * short labels on the control only — and the amount, labelled with the full term, per month, per
 * hour or per shift. See docs/web/languages.md#glossary.
 */
function PayChoice({
  value,
  onChange,
  hint,
  shiftsEveryPay,
}: {
  value: PayInput;
  onChange: (p: PayInput) => void;
  hint?: string;
  shiftsEveryPay: boolean;
}) {
  const t = useT();
  const id = useId();
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-col gap-0.5">
        <span className="text-body-strong text-text-primary">
          {t.staff.pay}
        </span>
        {hint !== undefined && (
          <span className="text-caption text-text-muted">{hint}</span>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <Segmented
          label={t.staff.pay}
          value={value.kind}
          options={[
            { value: "salary", label: t.staff.salary },
            { value: "hourly", label: t.staff.hourlyShort },
            ...(shiftsEveryPay
              ? [{ value: "shift" as const, label: t.staff.shiftShort }]
              : []),
            { value: "none", label: t.staff.noPay },
          ]}
          onChange={(kind) => onChange({ ...value, kind })}
        />
        {value.kind !== "none" && (
          <div className="flex h-10 w-40 items-center gap-2 rounded-control border border-border-control bg-bg-canvas px-3 focus-within:border-accent-default focus-within:ring-2 focus-within:ring-accent-border">
            <input
              id={id}
              aria-label={
                value.kind === "salary"
                  ? t.staff.salary
                  : value.kind === "shift"
                    ? t.staff.shiftRate
                    : t.staff.hourlyRate
              }
              inputMode="decimal"
              required
              className="min-w-0 flex-1 bg-transparent text-body text-text-primary tabular-nums focus:outline-none"
              value={value.amount}
              onChange={(e) => onChange({ ...value, amount: e.target.value })}
            />
            <span className="text-caption text-text-muted">
              {value.kind === "salary"
                ? t.staff.slashMonth
                : value.kind === "shift"
                  ? t.staff.slashShift
                  : t.staff.slashHour}
            </span>
          </div>
        )}
      </div>
    </div>
  );
}

/**
 * With the shifts_every_pay flag a salary has no weekdays or hours: only the note that its days are
 * its shifts in the schedule. See docs/web/staff.md#an-employees-card.
 */
function SalaryDaysNote() {
  const t = useT();
  return (
    <div className="flex flex-col gap-0.5">
      <span className="text-body-strong text-text-primary">
        {t.staff.salaryDays}
      </span>
      <span className="text-caption text-text-muted">
        {t.staff.salaryDaysNote}
      </span>
    </div>
  );
}

/** A salary's weekdays and hours: a toggle per weekday and its hours. */
function SalarySchedule({
  value,
  onChange,
}: {
  value: ScheduleDay[];
  onChange: (days: ScheduleDay[]) => void;
}) {
  const t = useT();
  const time =
    "h-9 w-24 rounded-control border border-border-control bg-bg-canvas px-2 text-center text-body text-text-primary focus:border-accent-default focus:ring-2 focus:ring-accent-border focus:outline-none";
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-col gap-0.5">
        <span className="text-body-strong text-text-primary">
          {t.staff.salarySchedule}
        </span>
        <span className="text-caption text-text-muted">
          {t.staff.salaryScheduleHint}
        </span>
      </div>
      {weekdays(t).map((name, i) => {
        const weekday = i + 1;
        const d = value.find((x) => x.weekday === weekday);
        const set = (next: ScheduleDay | undefined) =>
          onChange(
            [
              ...value.filter((x) => x.weekday !== weekday),
              ...(next === undefined ? [] : [next]),
            ].sort((a, b) => a.weekday - b.weekday),
          );
        return (
          <div key={name} className="flex h-9 items-center gap-3">
            <span className="w-10 shrink-0 text-body text-text-primary">
              {name}
            </span>
            <Toggle
              checked={d !== undefined}
              hideLabel
              label={name}
              onChange={(on) =>
                set(
                  on
                    ? { weekday, starts_at: "09:00", ends_at: "18:00" }
                    : undefined,
                )
              }
            />
            {d === undefined ? (
              <span className="text-body text-text-muted">
                {t.staff.notScheduleDay}
              </span>
            ) : (
              <>
                <input
                  aria-label={fill(t.staff.dayFrom, { day: name })}
                  className={time}
                  type="time"
                  value={d.starts_at}
                  onChange={(e) => set({ ...d, starts_at: e.target.value })}
                />
                <span className="text-text-muted">–</span>
                <input
                  aria-label={fill(t.staff.dayTo, { day: name })}
                  className={time}
                  type="time"
                  value={d.ends_at}
                  onChange={(e) => set({ ...d, ends_at: e.target.value })}
                />
              </>
            )}
          </div>
        );
      })}
    </div>
  );
}

/** A point role's points as chips; a chosen one is ticked. */
function PointChips({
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
  const t = useT();
  return (
    <div className="flex flex-col gap-2">
      <span className="text-body-strong text-text-primary">
        {t.staff.points}
      </span>
      <div
        role="group"
        aria-label={t.staff.points}
        className="flex flex-wrap gap-2"
      >
        {options.map((p) => {
          const on = value.includes(p);
          return (
            <button
              key={p}
              type="button"
              aria-pressed={on}
              onClick={() =>
                onChange(on ? value.filter((x) => x !== p) : [...value, p])
              }
              className={`inline-flex h-8 items-center gap-1 rounded-full border px-4 text-small focus-visible:outline-2 focus-visible:outline-accent-default ${
                on
                  ? "border-accent-border bg-accent-subtle text-accent-text"
                  : "border-border-control bg-bg-canvas text-text-primary"
              }`}
            >
              {on && <Icon icon={Check} />}
              {pointName(p)}
            </button>
          );
        })}
      </div>
    </div>
  );
}

/**
 * Give a role: the role, its points, a start date — today by default and possibly in the past —
 * pay as one choice filled in from the role's defaults and changed only with payroll.edit, and for
 * a salary the weekdays and hours. With shiftsEveryPay (the shifts_every_pay flag) pay may be a
 * rate per shift, and a salary has no weekdays or hours, only a note. Amounts show only with
 * payroll.view. See docs/web/staff.md#an-employees-card.
 */
function GiveRole({
  orgId,
  card,
  access,
  pointName,
  onClose,
  shiftsEveryPay,
}: {
  orgId: string;
  card: Card;
  access: MyAccess | undefined;
  pointName: (id: string) => string;
  onClose: () => void;
  shiftsEveryPay: boolean;
}) {
  const t = useT();
  const changed = useStaffChange(orgId);
  const money = useMoney();
  const formId = useId();
  const [roleId, setRoleId] = useState(card.givable_roles[0]?.id ?? "");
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
  const salaried = editPay ? pay.kind === "salary" : role?.salaried === true;
  // With shifts_every_pay a salary has no schedule.
  const scheduled = salaried && !shiftsEveryPay;
  const incomplete =
    role === undefined ||
    (role.level === "point" && points.length === 0) ||
    (editPay && pay.kind !== "none" && pay.amount.trim() === "") ||
    (scheduled && schedule.length === 0);

  const give = useMutation({
    mutationFn: async () => {
      if (role === undefined) {
        throw new Error(t.staff.chooseRole);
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
            ...(scheduled && { schedule }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  const defaults = payText(role?.default_pay, money, t);

  return (
    <Modal
      title={t.staff.giveARole}
      context={card.name}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.staff.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={give.isPending || incomplete}
          >
            {t.staff.giveRole}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-6"
        onSubmit={(e) => {
          e.preventDefault();
          give.mutate();
        }}
      >
        <div className="grid gap-4 md:grid-cols-[1fr_auto]">
          <div className="flex flex-col gap-1">
            <label
              htmlFor={`${formId}-role`}
              className="text-body-strong text-text-primary"
            >
              {t.staff.role}
            </label>
            <select
              id={`${formId}-role`}
              className={`${select} md:w-full`}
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
                  {g.name} ·{" "}
                  {g.level === "org"
                    ? t.staff.levelOrganisation
                    : t.staff.levelPoint}
                </option>
              ))}
            </select>
            <span className="text-caption text-text-muted">
              {t.staff.notOffered}
            </span>
          </div>
          <Input
            label={t.staff.startsOn}
            type="date"
            required
            value={startsOn}
            hint={t.staff.mayBePast}
            onChange={(e) => setStartsOn(e.target.value)}
          />
        </div>
        {role?.level === "point" && (
          <PointChips
            options={role.points}
            value={points}
            onChange={setPoints}
            pointName={pointName}
          />
        )}
        {editPay ? (
          <PayChoice
            value={pay}
            onChange={setPay}
            hint={t.staff.fromDefault}
            shiftsEveryPay={shiftsEveryPay}
          />
        ) : (
          defaults !== undefined && (
            <div className="flex flex-col gap-0.5">
              <span className="text-body-strong text-text-primary">
                {t.staff.pay}
              </span>
              <span className="text-body text-text-secondary">
                {fill(t.staff.roleDefault, { pay: defaults })}
              </span>
            </div>
          )
        )}
        {scheduled && (
          <SalarySchedule value={schedule} onChange={setSchedule} />
        )}
        {salaried && shiftsEveryPay && <SalaryDaysNote />}
        {give.isError && <Banner tone="error">{message(give.error)}</Banner>}
      </form>
    </Modal>
  );
}

/**
 * Change from a date — points, pay or schedule: the current row ends the day before and a new one
 * opens. Only what changed is sent. With shiftsEveryPay (the shifts_every_pay flag) pay may be a
 * rate per shift and there is no schedule.
 */
function ChangeRole({
  orgId,
  card,
  row,
  access,
  pointName,
  onClose,
  shiftsEveryPay,
}: {
  orgId: string;
  card: Card;
  row: Row;
  access: MyAccess | undefined;
  pointName: (id: string) => string;
  onClose: () => void;
  shiftsEveryPay: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const changed = useStaffChange(orgId);
  const money = useMoney();
  const formId = useId();
  const [from, setFrom] = useState(
    row.starts_on > today() ? row.starts_on : today(),
  );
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
  const salaried = editPay ? pay.kind === "salary" : row.salaried;
  // With shifts_every_pay a salary has no schedule.
  const scheduled = salaried && !shiftsEveryPay;
  const same = (a: unknown, b: unknown) =>
    JSON.stringify(a) === JSON.stringify(b);
  const newPay = payBody(pay);
  const body = {
    ...(!same([...points].sort(), [...row.points].sort()) && { points }),
    ...(editPay && !same(newPay, row.pay) && { pay: newPay }),
    ...(scheduled && !same(schedule, row.schedule) && { schedule }),
  };
  const incomplete =
    Object.keys(body).length === 0 ||
    (row.level === "point" && points.length === 0) ||
    (editPay && pay.kind !== "none" && pay.amount.trim() === "") ||
    (scheduled && schedule.length === 0);

  const change = useMutation({
    mutationFn: async () => {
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
          body: { from, ...body },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  const until = [
    payText(row.pay, money, t),
    row.level === "point" ? row.points.map(pointName).join(", ") : undefined,
  ].filter(Boolean);

  return (
    <Modal
      title={t.staff.changeFromDate}
      context={`${card.name} · ${row.name}`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.staff.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={change.isPending || incomplete}
          >
            {t.staff.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-6"
        onSubmit={(e) => {
          e.preventDefault();
          change.mutate();
        }}
      >
        <div className="grid items-end gap-4 md:grid-cols-2">
          <Input
            label={t.staff.from}
            type="date"
            required
            value={from}
            onChange={(e) => setFrom(e.target.value)}
          />
          {from !== "" && (
            <p className="flex h-10 items-center rounded-control border border-border-default bg-bg-subtle px-3 text-caption text-text-secondary">
              {fill(t.staff.untilDay, { date: day(dayBefore(from), locale) })}
              {until.length > 0 && `: ${until.join(" · ")}`}
            </p>
          )}
        </div>
        {row.level === "point" && (
          <PointChips
            options={options}
            value={points}
            onChange={setPoints}
            pointName={pointName}
          />
        )}
        {editPay && (
          <PayChoice
            value={pay}
            onChange={setPay}
            shiftsEveryPay={shiftsEveryPay}
          />
        )}
        {scheduled && (
          <SalarySchedule value={schedule} onChange={setSchedule} />
        )}
        {from !== "" && (
          <Banner tone="info" title={t.staff.whatHappens}>
            <p>
              {fill(t.staff.whatHappensText, {
                end: day(dayBefore(from), locale),
                start: day(from, locale),
              })}
            </p>
          </Banner>
        )}
        {change.isError && (
          <Banner tone="error">{message(change.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/** Ending one role on a day, confirmed. */
function EndRole({
  orgId,
  card,
  row,
  onClose,
}: {
  orgId: string;
  card: Card;
  row: Row;
  onClose: () => void;
}) {
  const t = useT();
  const changed = useStaffChange(orgId);
  const [on, setOn] = useState(today());
  const end = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.POST(
        "/v1/orgs/{org_id}/staff/{employee_id}/roles/{employee_role_id}/end",
        {
          params: {
            path: {
              org_id: orgId,
              employee_id: card.id,
              employee_role_id: row.id,
            },
          },
          body: { ends_on: on },
        },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.staff.endTitle, { role: row.name })}
      context={card.name}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.staff.cancel}</Button>
          <Button
            variant="danger"
            disabled={end.isPending || on === ""}
            onClick={() => end.mutate()}
          >
            {t.staff.endRole}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-body text-text-secondary">{t.staff.endText}</p>
        <Input
          label={t.staff.lastDay}
          type="date"
          required
          value={on}
          onChange={(e) => {
            setOn(e.target.value);
            end.reset();
          }}
        />
        {end.isError && <Banner tone="error">{message(end.error)}</Banner>}
      </div>
    </Modal>
  );
}

// A shift in the way names its point by name.
type InTheWayShift = { point?: string; date: string; from: string; to: string };
type InTheWayAbsence = { first: string; last: string };

/**
 * What a refused dismissal says is in the way: the shifts or absences after the day the server
 * names, or the server's words while it answers with text.
 */
type InTheWay =
  | { kind: "shifts"; shifts: InTheWayShift[]; more: number }
  | { kind: "absences"; absences: InTheWayAbsence[]; more: number }
  | { kind: "text"; text: string };

// The refusals of a dismissal with nothing to list: what is in the way and how to clear it.
function dismissRefusals(t: Dictionary): Record<string, string> {
  return {
    last_owner: t.staff.lastOwner,
    role_overlap: t.staff.roleOverlap,
  };
}

class Refused extends Error {
  constructor(readonly inTheWay: InTheWay) {
    super("refused");
  }
}

function inTheWay(error: unknown, t: Dictionary): InTheWay {
  if (typeof error === "object" && error !== null) {
    const params = (
      "params" in error && typeof error.params === "object" && error.params
        ? error.params
        : {}
    ) as { shifts?: unknown; absences?: unknown; more?: unknown };
    const more = typeof params.more === "number" ? params.more : 0;
    if ("code" in error && error.code === "shifts_after_end") {
      return {
        kind: "shifts",
        shifts: Array.isArray(params.shifts)
          ? (params.shifts as InTheWayShift[])
          : [],
        more,
      };
    }
    if ("code" in error && error.code === "absences_after_end") {
      return {
        kind: "absences",
        absences: Array.isArray(params.absences)
          ? (params.absences as InTheWayAbsence[])
          : [],
        more,
      };
    }
    if ("code" in error && typeof error.code === "string") {
      const text = dismissRefusals(t)[error.code];
      if (text !== undefined) {
        return { kind: "text", text };
      }
    }
  }
  return { kind: "text", text: explain(error) };
}

/**
 * Dismissing, confirmed: every valid role ends on the day and a role given from a later day is
 * deleted; history, shifts and pay stay. A refusal names what is in the way, and Dismiss stays
 * disabled until the day changes.
 */
function Dismiss({
  orgId,
  card,
  onClose,
}: {
  orgId: string;
  card: Card;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const changed = useStaffChange(orgId);
  const [on, setOn] = useState(today());
  const dismiss = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.POST(
        "/v1/orgs/{org_id}/staff/{employee_id}/dismiss",
        {
          params: { path: { org_id: orgId, employee_id: card.id } },
          body: { ends_on: on },
        },
      );
      if (response.status === 409) {
        throw new Refused(inTheWay(error, t));
      }
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  const blocked =
    dismiss.error instanceof Refused ? dismiss.error.inTheWay : null;
  return (
    <Modal
      kind="confirm"
      title={fill(t.staff.dismissTitle, { name: card.name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.staff.cancel}</Button>
          <Button
            variant="danger"
            disabled={dismiss.isPending || blocked !== null || on === ""}
            onClick={() => dismiss.mutate()}
          >
            {t.staff.dismiss}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-body text-text-secondary">{t.staff.dismissText}</p>
        <Input
          label={t.staff.lastDay}
          type="date"
          required
          value={on}
          error={blocked !== null ? " " : undefined}
          onChange={(e) => {
            setOn(e.target.value);
            // A new day is asked again.
            dismiss.reset();
          }}
        />
        {blocked?.kind === "shifts" && (
          <Banner
            tone="error"
            title={fill(t.staff.shiftsAfter, { date: day(on, locale) })}
          >
            {blocked.shifts.length > 0 && (
              <ul className="list-disc pl-5">
                {blocked.shifts.map((s, i) => (
                  <li key={i}>
                    {[day(s.date, locale), s.point, `${s.from}–${s.to}`]
                      .filter(Boolean)
                      .join(" · ")}
                  </li>
                ))}
                {blocked.more > 0 && (
                  <li>
                    {fill(t.staff.andMore, { count: String(blocked.more) })}
                  </li>
                )}
              </ul>
            )}
            <p className="text-caption">{t.staff.removeShifts}</p>
          </Banner>
        )}
        {blocked?.kind === "absences" && (
          <Banner
            tone="error"
            title={fill(t.staff.absencesAfter, { date: day(on, locale) })}
          >
            {blocked.absences.length > 0 && (
              <ul className="list-disc pl-5">
                {blocked.absences.map((a, i) => (
                  <li key={i}>
                    {a.first === a.last
                      ? day(a.first, locale)
                      : `${day(a.first, locale)} – ${day(a.last, locale)}`}
                  </li>
                ))}
                {blocked.more > 0 && (
                  <li>
                    {fill(t.staff.andMore, { count: String(blocked.more) })}
                  </li>
                )}
              </ul>
            )}
            <p className="text-caption">{t.staff.removeAbsences}</p>
          </Banner>
        )}
        {blocked?.kind === "text" && (
          <Banner tone="error">{blocked.text}</Banner>
        )}
        {dismiss.isError && blocked === null && (
          <Banner tone="error">{message(dismiss.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/**
 * Deleting an employee who has never held a role, confirmed: one created by mistake. Their
 * invitations go with them and an open one stops working; a linked account loses this
 * organisation. On success the person is taken back to the Employees list; a refusal is shown in
 * the dialog. Behind the delete_employee flag. See docs/web/staff.md#an-employees-card.
 */
function Delete({
  orgId,
  card,
  onClose,
}: {
  orgId: string;
  card: Card;
  onClose: () => void;
}) {
  const t = useT();
  const navigate = useNavigate();
  const changed = useStaffChange(orgId);
  const remove = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/staff/{employee_id}",
        { params: { path: { org_id: orgId, employee_id: card.id } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: () => {
      // The card is gone: leave it before the staff queries are read again.
      void navigate(`/orgs/${orgId}/staff`);
      void changed();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.staff.deleteTitle, { name: card.name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.staff.cancel}</Button>
          <Button
            variant="danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            {t.staff.delete}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-body text-text-secondary">{t.staff.deleteText}</p>
        {remove.isError && (
          <Banner tone="error">{message(remove.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** Unlinking the user, confirmed: the employee, their roles, pay and history stay. */
function Unlink({
  orgId,
  card,
  onClose,
}: {
  orgId: string;
  card: Card;
  onClose: () => void;
}) {
  const t = useT();
  const changed = useStaffChange(orgId);
  const orgs = useMyOrganisations();
  const orgName =
    orgs.data?.organisations.find((o) => o.id === orgId)?.name ??
    t.staff.theOrganisation;
  const name = card.user?.name ?? card.name;
  const unlink = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/staff/{employee_id}/user",
        { params: { path: { org_id: orgId, employee_id: card.id } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.staff.unlinkTitle, { name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.staff.cancel}</Button>
          <Button
            variant="danger"
            disabled={unlink.isPending}
            onClick={() => unlink.mutate()}
          >
            {t.staff.unlink}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-body text-text-secondary">
          {fill(t.staff.unlinkText, { organisation: orgName })}
        </p>
        {unlink.isError && (
          <Banner tone="error">{message(unlink.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** A value to copy, read-only, with Copy beside it. */
function CopyField({ label, text }: { label: string; text: string }) {
  const t = useT();
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  return (
    <div className="flex flex-col gap-1">
      <div className="flex gap-2">
        <input
          aria-label={label}
          readOnly
          value={text}
          onFocus={(e) => e.target.select()}
          className="h-10 min-w-0 flex-1 rounded-control border border-border-control bg-bg-subtle px-3 font-mono text-body text-text-primary focus:outline-none"
        />
        <Button
          aria-label={fill(t.staff.copyThe, { label: label.toLowerCase() })}
          className="h-10"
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
          {state === "copied" ? t.staff.copied : t.staff.copy}
        </Button>
      </div>
      {state === "failed" && (
        <span className="text-caption text-status-missed-text">
          {t.staff.copyFailed}
        </span>
      )}
    </div>
  );
}

/**
 * The account: with no account, Invite creates a link and a code to copy, with the date it
 * expires, and a sent invitation can be revoked; a linked user shows their name and email, and
 * Unlink is confirmed. No invitation is sent on one's own card.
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
  const t = useT();
  const locale = useLocale();
  const changed = useStaffChange(orgId);
  const [unlinking, setUnlinking] = useState(false);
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
  const failed = [create, revoke].find((m) => m.isError);
  const inv = card.invitation;
  const account = accountBadge(card.account, t);
  const action =
    "self-start text-body text-status-missed-text hover:underline disabled:opacity-50";

  return (
    <Card
      title={t.staff.account}
      action={<Badge tone={account.tone}>{account.label}</Badge>}
    >
      {card.account === "linked" && card.user !== undefined && (
        <div className="flex flex-col gap-4">
          <div className="flex flex-col">
            <span className="text-body text-text-primary">
              {card.user.name}
            </span>
            {card.user.email !== undefined && (
              <span className="text-small text-text-muted">
                {card.user.email}
              </span>
            )}
          </div>
          {unlink && (
            <button
              type="button"
              className={action}
              onClick={() => setUnlinking(true)}
            >
              {t.staff.unlinkAccount}
            </button>
          )}
        </div>
      )}
      {card.account === "invited" && inv === undefined && (
        <p className="text-body text-text-secondary">{t.staff.invitationOut}</p>
      )}
      {card.account === "invited" && inv !== undefined && (
        <div className="flex flex-col gap-3">
          <p className="text-body text-text-secondary">
            {fill(t.staff.signsInWithLink, { name: card.name })}
          </p>
          <CopyField label={t.staff.link} text={inv.link} />
          <CopyField label={t.staff.code} text={inv.code} />
          <span className="text-caption text-text-muted">
            {fill(t.staff.expires, {
              date: formatDate(new Date(inv.expires_at), locale),
            })}
          </span>
          <button
            type="button"
            className={action}
            disabled={revoke.isPending}
            onClick={() => {
              create.reset();
              revoke.mutate(inv.id);
            }}
          >
            {t.staff.revokeInvitation}
          </button>
        </div>
      )}
      {card.account === "none" && (
        <div className="flex flex-col items-start gap-3">
          <p className="text-body text-text-secondary">
            {t.staff.invitationGives}
          </p>
          {invite && (
            <Button
              disabled={create.isPending}
              onClick={() => {
                revoke.reset();
                create.mutate();
              }}
            >
              {t.staff.invite}
            </Button>
          )}
        </div>
      )}
      {failed !== undefined && (
        <Banner tone="error">{message(failed.error)}</Banner>
      )}
      {unlinking && (
        <Unlink orgId={orgId} card={card} onClose={() => setUnlinking(false)} />
      )}
    </Card>
  );
}

/** The name, changed freely. */
function Name({
  orgId,
  card,
  edit,
}: {
  orgId: string;
  card: Card;
  edit: boolean;
}) {
  const t = useT();
  const changed = useStaffChange(orgId);
  const formId = useId();
  const [name, setName] = useState(card.name);
  const rename = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/staff/{employee_id}",
        {
          params: { path: { org_id: orgId, employee_id: card.id } },
          body: { name: name.trim() },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: changed,
  });
  if (!edit) {
    return (
      <Card>
        <div className="flex flex-col gap-1">
          <span className="text-body-strong text-text-primary">
            {t.staff.name}
          </span>
          <span className="text-body text-text-primary">{card.name}</span>
        </div>
      </Card>
    );
  }
  return (
    <Card>
      <form
        id={formId}
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          rename.mutate();
        }}
      >
        <div className="flex items-end gap-3">
          <Input
            label={t.staff.name}
            className="flex-1"
            maxLength={100}
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <Button
            variant="primary"
            type="submit"
            className="h-10"
            disabled={
              rename.isPending ||
              name.trim() === "" ||
              name.trim() === card.name
            }
          >
            {t.staff.save}
          </Button>
        </div>
        {rename.isError && (
          <Banner tone="error">{message(rename.error)}</Banner>
        )}
      </form>
    </Card>
  );
}

type Open =
  | { kind: "give" }
  | { kind: "dismiss" }
  | { kind: "delete" }
  | { kind: "change"; row: Row }
  | { kind: "end"; row: Row }
  | null;

/** A current or future row: name, points, since or from, pay; its actions on the right. */
function RoleRow({
  row,
  now,
  edit,
  pointName,
  money,
  onChange,
  onEnd,
}: {
  row: Row;
  now: string;
  edit: boolean;
  pointName: (id: string) => string;
  money: Money;
  onChange: () => void;
  onEnd: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const starts = day(row.starts_on, locale);
  const period = [
    row.starts_on > now
      ? fill(t.staff.fromCap, { date: starts })
      : fill(t.staff.since, { date: starts }),
    row.ends_on !== undefined
      ? fill(t.staff.untilDate, { date: day(row.ends_on, locale) })
      : undefined,
  ]
    .filter(Boolean)
    .join(" ");
  const meta = [period, payText(row.pay, money, t)].filter(Boolean).join(" · ");
  return (
    <li
      aria-label={fill(t.staff.roleFrom, {
        role: row.name,
        date: row.starts_on,
      })}
      className="flex items-start justify-between gap-4 rounded-small-card border border-border-default bg-bg-subtle px-4 py-3"
    >
      <div className="flex min-w-0 flex-col gap-0.5">
        <span className="text-body-strong text-text-primary">{row.name}</span>
        <span className="text-caption text-text-secondary">
          {row.level === "org"
            ? t.staff.levelOrganisation
            : row.points.map(pointName).join(", ")}
        </span>
        <span className="text-caption text-text-muted">{meta}</span>
        {row.schedule.length > 0 && (
          <span className="text-caption text-text-muted">
            {scheduleText(row.schedule, t)}
          </span>
        )}
      </div>
      {edit && (
        <div className="flex shrink-0 flex-wrap justify-end gap-x-6 gap-y-1">
          <button
            type="button"
            className="text-small text-accent-text hover:underline"
            onClick={onChange}
          >
            {t.staff.change}
          </button>
          <button
            type="button"
            className="text-small text-status-missed-text hover:underline"
            onClick={onEnd}
          >
            {t.staff.end}
          </button>
        </div>
      )}
    </li>
  );
}

/** A past row, plain: name and points, its period and pay. */
function PastRow({
  row,
  pointName,
  money,
}: {
  row: Row;
  pointName: (id: string) => string;
  money: Money;
}) {
  const t = useT();
  const locale = useLocale();
  const where =
    row.level === "org" ? "" : ` · ${row.points.map(pointName).join(", ")}`;
  const meta = [
    `${day(row.starts_on, locale)} – ${day(row.ends_on ?? row.starts_on, locale)}`,
    payText(row.pay, money, t),
  ]
    .filter(Boolean)
    .join(" · ");
  return (
    <li
      aria-label={fill(t.staff.roleFrom, {
        role: row.name,
        date: row.starts_on,
      })}
      className="flex flex-col gap-0.5"
    >
      <span className="text-body text-text-primary">
        {row.name}
        {where}
      </span>
      <span className="text-caption text-text-muted">{meta}</span>
    </li>
  );
}

/**
 * `/orgs/{org_id}/staff/{employee_id}` from the mock-ups: an employee's card — the name, the
 * account, and every role row, current, to come and past, with giving, changing from a date,
 * ending and dismissing; links to the employee's calendar and calculation. Amounts show only with
 * payroll.view and change only with payroll.edit; on one's own card no role is given and no
 * invitation sent. With `deleteEmployee` (the delete_employee flag) Delete stands in place of
 * Dismiss for an employee who has never held a role. The server checks every request. See
 * docs/web/staff.md#an-employees-card.
 */
export function DesignEmployeeCard({
  deleteEmployee = false,
  shiftsEveryPay = false,
}: {
  deleteEmployee?: boolean;
  /** The shifts_every_pay flag: a rate per shift, and a salary with no schedule. */
  shiftsEveryPay?: boolean;
}) {
  const t = useT();
  const { orgId = "", employeeId = "" } = useParams();
  const access = useAccess(orgId);
  const r = rightsOf(access.data);
  const view = r.anywhere("org.staff.view") || r.anywhere("point.staff.view");
  const card = useCard(orgId, employeeId, view);
  const points = usePoints(orgId, view);
  const money = useMoney();
  const [open, setOpen] = useState<Open>(null);

  if (access.data !== undefined && !view) {
    return <NoRight />;
  }
  const back = (
    <Link
      to={`/orgs/${orgId}/staff`}
      className="inline-flex items-center gap-1 self-start text-small text-text-secondary"
    >
      <Icon icon={ChevronLeft} />
      {t.staff.employees}
    </Link>
  );
  if (card.isError) {
    return (
      <section className="flex flex-col gap-4">
        {back}
        <ErrorPanel
          title={t.staff.cardLoadFailed}
          help={t.staff.cardLoadHelp}
          onRetry={() => void card.refetch()}
        />
      </section>
    );
  }
  if (card.data === undefined) {
    return <SkeletonRows rows={4} />;
  }
  const c = card.data;
  const names = new Map((points.data ?? []).map((p) => [p.id, p.name]));
  const pointName = (id: string) => names.get(id) ?? t.staff.aPoint;
  // The name changes freely; roles are not given, changed or ended on one's own card, and no
  // invitation is sent there, which the server refuses too.
  const staffEdit =
    r.anywhere("org.staff.edit") || r.anywhere("point.staff.edit");
  const edit = staffEdit && access.data?.employee_id !== c.id;
  const payroll =
    r.anywhere("org.payroll.view") || r.anywhere("point.payroll.view");
  const now = today();
  const current = c.roles.filter(
    (x) => x.starts_on <= now && (x.ends_on === undefined || x.ends_on >= now),
  );
  const future = c.roles.filter((x) => x.starts_on > now);
  const past = c.roles.filter(
    (x) => x.ends_on !== undefined && x.ends_on < now,
  );
  // Delete stands in place of Dismiss for an employee who has never held a role (delete_employee).
  const neverHeld = c.roles.length === 0;
  const deletable = deleteEmployee && edit && neverHeld;
  const dismissable = edit && !c.former && current.length + future.length > 0;
  const subtitle = current.map((x) =>
    x.level === "org"
      ? x.name
      : `${x.name} · ${x.points.map(pointName).join(", ")}`,
  );
  const group = (label: string, rows: Row[]) =>
    rows.length > 0 && (
      <div className="flex flex-col gap-2">
        <h4 className="text-micro text-text-muted uppercase">{label}</h4>
        <ul className="flex flex-col gap-2">
          {rows.map((row) => (
            <RoleRow
              key={row.id}
              row={row}
              now={now}
              edit={edit}
              pointName={pointName}
              money={money}
              onChange={() => setOpen({ kind: "change", row })}
              onEnd={() => setOpen({ kind: "end", row })}
            />
          ))}
        </ul>
      </div>
    );
  const links = (
    <>
      <Link
        to={`/orgs/${orgId}/staff/${c.id}/calendar`}
        className="inline-flex h-9 items-center justify-center rounded-control border border-border-control bg-bg-canvas px-4 text-body-strong text-text-primary"
      >
        {t.staff.calendar}
      </Link>
      {payroll && (
        <Link
          to={`/orgs/${orgId}/staff/${c.id}/payroll`}
          className="inline-flex h-9 items-center justify-center rounded-control border border-border-control bg-bg-canvas px-4 text-body-strong text-text-primary"
        >
          {t.staff.payroll}
        </Link>
      )}
    </>
  );

  return (
    <section className="flex flex-col gap-6">
      <div className="flex flex-col gap-1">
        {back}
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="flex flex-col gap-1">
            <div className="flex flex-wrap items-center gap-3">
              <h1 className="text-h1 text-text-primary">{c.name}</h1>
              {c.former && <Badge>{t.staff.formerEmployee}</Badge>}
            </div>
            {subtitle.length > 0 && (
              <p className="flex flex-wrap gap-x-4 text-small text-text-muted max-md:hidden">
                {subtitle.map((text, i) => (
                  <span key={i}>{text}</span>
                ))}
              </p>
            )}
            {deleteEmployee && neverHeld && (
              <p className="text-small text-text-muted max-md:hidden">
                {t.staff.noRoleYet}
              </p>
            )}
          </div>
          <div className="flex gap-3 max-md:grid max-md:w-full max-md:grid-cols-2">
            {links}
            {dismissable && (
              <Button
                variant="danger-outline"
                className="max-md:hidden"
                onClick={() => setOpen({ kind: "dismiss" })}
              >
                {t.staff.dismissMenu}
              </Button>
            )}
            {deletable && (
              <Button
                variant="danger-outline"
                className="max-md:hidden"
                onClick={() => setOpen({ kind: "delete" })}
              >
                {t.staff.deleteMenu}
              </Button>
            )}
          </div>
        </div>
      </div>
      <div className="grid items-start gap-6 lg:grid-cols-[3fr_2fr]">
        <div className="flex flex-col gap-6 max-lg:order-2">
          <Name key={c.name} orgId={orgId} card={c} edit={staffEdit} />
          <Card
            title={t.staff.roles}
            action={
              edit && c.givable_roles.length > 0 ? (
                <Button
                  variant="primary"
                  onClick={() => setOpen({ kind: "give" })}
                >
                  <Icon icon={Plus} />
                  {t.staff.giveARole}
                </Button>
              ) : undefined
            }
          >
            {c.roles.length === 0 ? (
              <p className="text-body text-text-secondary">
                {deletable ? t.staff.noRoleYetDelete : t.staff.noRolesYet}
              </p>
            ) : (
              <div className="flex flex-col gap-5">
                {group(t.staff.current, current)}
                {group(t.staff.toCome, future)}
                {past.length > 0 && (
                  <div className="flex flex-col gap-2">
                    <h4 className="text-micro text-text-muted uppercase">
                      {t.staff.past}
                    </h4>
                    <ul className="flex flex-col gap-3">
                      {past.map((row) => (
                        <PastRow
                          key={row.id}
                          row={row}
                          pointName={pointName}
                          money={money}
                        />
                      ))}
                    </ul>
                  </div>
                )}
              </div>
            )}
          </Card>
        </div>
        <div className="max-lg:order-1">
          <Account orgId={orgId} card={c} invite={edit} unlink={staffEdit} />
        </div>
        {dismissable && (
          <button
            type="button"
            className="order-3 rounded-card border border-status-danger-border bg-bg-canvas px-5 py-4 text-left text-body text-status-missed-text md:hidden"
            onClick={() => setOpen({ kind: "dismiss" })}
          >
            {t.staff.dismissMenu}
          </button>
        )}
        {deletable && (
          <button
            type="button"
            className="order-3 rounded-card border border-status-danger-border bg-bg-canvas px-5 py-4 text-left text-body text-status-missed-text md:hidden"
            onClick={() => setOpen({ kind: "delete" })}
          >
            {t.staff.deleteMenu}
          </button>
        )}
      </div>
      {open?.kind === "give" && (
        <GiveRole
          orgId={orgId}
          card={c}
          access={access.data}
          pointName={pointName}
          onClose={() => setOpen(null)}
          shiftsEveryPay={shiftsEveryPay}
        />
      )}
      {open?.kind === "change" && (
        <ChangeRole
          orgId={orgId}
          card={c}
          row={open.row}
          access={access.data}
          pointName={pointName}
          onClose={() => setOpen(null)}
          shiftsEveryPay={shiftsEveryPay}
        />
      )}
      {open?.kind === "end" && (
        <EndRole
          orgId={orgId}
          card={c}
          row={open.row}
          onClose={() => setOpen(null)}
        />
      )}
      {open?.kind === "dismiss" && (
        <Dismiss orgId={orgId} card={c} onClose={() => setOpen(null)} />
      )}
      {open?.kind === "delete" && (
        <Delete orgId={orgId} card={c} onClose={() => setOpen(null)} />
      )}
    </section>
  );
}
