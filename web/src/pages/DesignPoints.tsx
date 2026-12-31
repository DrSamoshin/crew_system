import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, Plus, Store } from "lucide-react";
import { type FormEvent, useId, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Icon } from "../components/Icon";
import { Badge, type BadgeTone } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Drawer, Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { pinnedFilters } from "../components/ui/pinned";
import { PinnedAction } from "../components/ui/PinnedAction";
import { Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { Toggle } from "../components/ui/Toggle";
import { client } from "../lib/client";
import { useIsPhone } from "../lib/phone";
import { useAccess } from "../lib/queries";
import { rightsOf } from "./EmployeeCard";
import type { Dictionary } from "../lib/dictionaries/en";
import { explain } from "../lib/errors";
import { formatDate } from "../lib/format";
import {
  browserTimezone,
  type DayHours,
  hoursInShort,
  todayIn,
  type WeekHours,
  type Weekday,
  weekdays,
} from "../lib/hours";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { backToList, useListPlace, useListView } from "../lib/listView";
import {
  dayAfter,
  message,
  type Point,
  refused,
  useHours,
  usePoints,
  useRights,
  weekdaysOpen,
} from "./Points";

// The Points section built from the mock-ups (the design flag): the list, a new point, a point's
// card, changing hours from a date and closing. See docs/web/organisation.md#points and
// docs/web/design.md.

/** A `YYYY-MM-DD` day as the interface writes it: `5 Jan 2027`. */
function day(d: string, locale: string): string {
  return formatDate(new Date(`${d}T00:00:00Z`), locale, "UTC");
}

/** The day before a `YYYY-MM-DD` day. */
function dayBefore(d: string): string {
  const t = new Date(`${d}T00:00:00Z`);
  t.setUTCDate(t.getUTCDate() - 1);
  return t.toISOString().slice(0, 10);
}

/** A point's status: opens on a date, working, closed since a date. */
function status(
  p: Point,
  t: Dictionary,
  locale: string,
): { tone: BadgeTone; label: string } {
  switch (p.status) {
    case "opens":
      return {
        tone: "info",
        label: fill(t.points.statusOpens, {
          date: day(p.opens_on ?? "", locale),
        }),
      };
    case "closed":
      return {
        tone: "neutral",
        label: fill(t.points.statusClosedSince, {
          date: day(p.closes_on ?? "", locale),
        }),
      };
    default:
      return { tone: "positive", label: t.points.statusWorking };
  }
}

function StatusBadge({ point }: { point: Point }) {
  const t = useT();
  const locale = useLocale();
  const { tone, label } = status(point, t, locale);
  return <Badge tone={tone}>{label}</Badge>;
}

function NoRight() {
  const t = useT();
  return <p className="text-body text-text-secondary">{t.points.noRight}</p>;
}

/** Opening hours per weekday: open from and to, or closed. */
function HoursEditor({
  value,
  onChange,
}: {
  value: WeekHours;
  onChange: (h: WeekHours) => void;
}) {
  const t = useT();
  const set = (d: Weekday, h: DayHours | undefined) => {
    // A weekday left out is closed.
    const next: WeekHours = {};
    for (const w of weekdays) {
      const hours = w === d ? h : value[w];
      if (hours !== undefined) {
        next[w] = hours;
      }
    }
    onChange(next);
  };
  const time =
    "h-9 w-24 rounded-control border border-border-control bg-bg-canvas px-2 text-center text-body text-text-primary focus:border-accent-default focus:ring-2 focus:ring-accent-border focus:outline-none";
  return (
    <div className="flex flex-col gap-2">
      {weekdays.map((d) => {
        const h = value[d];
        const name = t.points.weekdays[d];
        return (
          <div key={d} className="flex h-9 items-center gap-3">
            <span className="w-24 shrink-0 text-body text-text-primary">
              {name}
            </span>
            <Toggle
              checked={h !== undefined}
              hideLabel
              label={fill(t.points.dayOpen, { day: name })}
              onChange={(open) =>
                set(d, open ? { open: "08:00", close: "20:00" } : undefined)
              }
            />
            {h === undefined ? (
              <span className="text-body text-text-muted">
                {t.points.dayClosed}
              </span>
            ) : (
              <>
                <input
                  aria-label={fill(t.points.dayOpens, { day: name })}
                  className={time}
                  type="time"
                  value={h.open}
                  onChange={(e) => set(d, { ...h, open: e.target.value })}
                />
                <span aria-hidden="true" className="text-text-muted">
                  –
                </span>
                <input
                  aria-label={fill(t.points.dayCloses, { day: name })}
                  className={time}
                  type="time"
                  value={h.close}
                  onChange={(e) => set(d, { ...h, close: e.target.value })}
                />
              </>
            )}
          </div>
        );
      })}
    </div>
  );
}

type OrderTypes = components["schemas"]["OrderTypes"];

const NO_ORDER_TYPES: OrderTypes = {
  on_site: false,
  takeaway: false,
  to_stock: false,
};

/**
 * The orders a point works with (the orders_to_stock feature): on site, takeaway, shipment (with the
 * shipments feature, #941) and to stock, each on or off, two by two on a phone; a line says the first two
 * only mark the point until guests' orders are built. See docs/web/organisation.md#points.
 */
function OrderTypesField({
  value,
  onChange,
  disabled = false,
  shipments = false,
  sales = false,
}: {
  value: OrderTypes;
  onChange: (value: OrderTypes) => void;
  disabled?: boolean;
  shipments?: boolean;
  // The sales feature: On site and Takeaway no longer only mark the point (#1128).
  sales?: boolean;
}) {
  const t = useT();
  const kinds = shipments
    ? (["on_site", "takeaway", "shipment", "to_stock"] as const)
    : (["on_site", "takeaway", "to_stock"] as const);
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-2 text-body-strong text-text-primary">
        {t.points.orderTypes}
      </legend>
      <div className="grid grid-cols-2 gap-x-6 gap-y-3 md:flex md:flex-wrap md:gap-x-10">
        {kinds.map((k) => (
          <Toggle
            key={k}
            label={t.points.orderType[k]}
            checked={value[k] ?? false}
            disabled={disabled}
            onChange={(on) => onChange({ ...value, [k]: on })}
          />
        ))}
      </div>
      {/* With sales On site and Takeaway take guests' orders: the hint is gone. */}
      {!sales && (
        <>
          <p className="text-caption text-text-muted max-md:hidden">
            {t.points.orderTypesHint}
          </p>
          <p className="text-caption text-text-muted md:hidden">
            {t.points.orderTypesHintPhone}
          </p>
        </>
      )}
    </fieldset>
  );
}

/** The timezones the browser knows, with `current` among them. */
function timezones(current: string): string[] {
  const known = Intl.supportedValuesOf("timeZone");
  return known.includes(current) ? known : [current, ...known];
}

/** A timezone chosen from the list. */
function TimezoneSelect({
  value,
  onChange,
  hint,
}: {
  value: string;
  onChange: (tz: string) => void;
  hint: string;
}) {
  const t = useT();
  return (
    <Select
      label={t.points.timezone}
      hint={hint}
      value={value}
      onChange={onChange}
      search
      options={timezones(value).map((tz) => ({ value: tz, label: tz }))}
    />
  );
}

/** A new point: a drawer on a desktop, a full-screen page on a phone. */
function NewPoint({
  orgId,
  orderTypes = false,
  shipments = false,
  sales = false,
  onClose,
}: {
  orgId: string;
  // The orders_to_stock feature: the orders it works with, all off by default.
  orderTypes?: boolean;
  // The shipments feature: Shipment among them (#941).
  shipments?: boolean;
  // The sales feature: On site and Takeaway no longer only mark the point (#1128).
  sales?: boolean;
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const formId = useId();
  const [name, setName] = useState("");
  const [address, setAddress] = useState("");
  const [timezone, setTimezone] = useState(browserTimezone());
  const [opensOn, setOpensOn] = useState(todayIn(browserTimezone()));
  const [hours, setHours] = useState<WeekHours>(weekdaysOpen);
  const [types, setTypes] = useState<OrderTypes>(
    shipments ? { ...NO_ORDER_TYPES, shipment: false } : NO_ORDER_TYPES,
  );
  const create = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/points",
        {
          params: { path: { org_id: orgId } },
          body: {
            name: name.trim(),
            address: address.trim(),
            timezone,
            opens_on: opensOn,
            hours,
            ...(orderTypes && { order_types: types }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async (p) => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "points"],
      });
      navigate(`/orgs/${orgId}/points/${p.id}`);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate();
  };
  return (
    <Drawer
      title={t.points.newPoint}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.points.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={create.isPending || name.trim() === ""}
          >
            {t.points.createPoint}
          </Button>
        </>
      }
    >
      <form id={formId} className="flex flex-col gap-5" onSubmit={submit}>
        <Input
          label={t.points.name}
          maxLength={100}
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <Input
          label={t.points.address}
          hint={t.points.addressHint}
          value={address}
          onChange={(e) => setAddress(e.target.value)}
        />
        <div className="grid gap-5 md:grid-cols-2">
          <TimezoneSelect
            value={timezone}
            onChange={setTimezone}
            hint={t.points.timezoneHint}
          />
          <Input
            label={t.points.opensOn}
            hint={t.points.opensOnHint}
            required
            type="date"
            value={opensOn}
            onChange={(e) => setOpensOn(e.target.value)}
          />
        </div>
        <div className="flex flex-col gap-3">
          <div className="flex flex-col gap-0.5">
            <span className="text-body-strong text-text-primary">
              {t.points.openingHours}
            </span>
            <span className="text-caption text-text-muted">
              {t.points.openingHoursHint}
            </span>
          </div>
          <HoursEditor value={hours} onChange={setHours} />
        </div>
        {orderTypes && (
          <OrderTypesField
            value={types}
            onChange={setTypes}
            shipments={shipments}
            sales={sales}
          />
        )}
        {create.isError && (
          <Banner tone="error">{message(create.error)}</Banner>
        )}
      </form>
    </Drawer>
  );
}

/**
 * `/orgs/{org_id}/points` from the mock-ups: name, address and status only — hours and timezone
 * are on the card; closed points alone behind a toggle; a new point with points.edit. See
 * docs/web/organisation.md#points.
 */
export function DesignPoints({
  orderTypes = false,
  shipments = false,
  sales = false,
}: {
  // The orders_to_stock feature: a new point asks the orders it works with.
  orderTypes?: boolean;
  // The shipments feature: Shipment among them (#941).
  shipments?: boolean;
  // The sales feature: On site and Takeaway no longer only mark the point (#1128).
  sales?: boolean;
}) {
  const t = useT();
  const { orgId = "" } = useParams();
  const navigate = useNavigate();
  const points = usePoints(orgId);
  const { view, edit } = useRights(orgId);
  const [{ closed }, set] = useListView({ closed: false });
  // The block of the list, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(points.data !== undefined, block);
  const [creating, setCreating] = useState(false);
  const phone = useIsPhone();
  if (!view) {
    return <NoRight />;
  }
  const all = points.data ?? [];
  const list = all.filter((p) => (p.status === "closed") === closed);
  // With no point yet the button stands in the empty state; with some, in the header or, on a phone, at
  // the bottom.
  const pinned = phone && edit && all.length > 0;
  const newPoint = edit ? (
    <Button
      variant="primary"
      large={pinned}
      className={pinned ? "w-full" : undefined}
      onClick={() => setCreating(true)}
    >
      <Icon icon={Plus} />
      {t.points.newPoint}
    </Button>
  ) : undefined;
  const open = (p: Point) => navigate(`/orgs/${orgId}/points/${p.id}`);

  let body;
  if (points.isError) {
    body = (
      <ErrorPanel
        title={t.points.loadFailed}
        onRetry={() => void points.refetch()}
      />
    );
  } else if (points.data === undefined) {
    body = <SkeletonRows rows={4} />;
  } else if (all.length === 0) {
    body = (
      <EmptyState
        icon={<Icon icon={Store} place="bar" />}
        title={t.points.emptyTitle}
        help={t.points.emptyHelp}
        action={newPoint}
      />
    );
  } else if (closed && list.length === 0) {
    body = <EmptyState title={t.points.noClosed} />;
  } else {
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            columns={[
              { label: t.points.columnPoint },
              { label: t.points.columnStatus, align: "right" },
            ]}
            opensRows
            scrolls
            onBlock={setBlock}
          >
            {list.map((p) => (
              <TableRow key={p.id} onOpen={() => open(p)}>
                <TableCell>
                  <RowTitle title={p.name} secondary={p.address || undefined} />
                </TableCell>
                <TableCell align="right">
                  <StatusBadge point={p} />
                </TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {list.map((p) => (
            <li key={p.id}>
              <Link
                to={`/orgs/${orgId}/points/${p.id}`}
                className="flex items-start justify-between gap-3 rounded-card border border-border-default bg-bg-canvas px-4 py-3"
              >
                <RowTitle title={p.name} secondary={p.address || undefined} />
                <StatusBadge point={p} />
              </Link>
            </li>
          ))}
        </ul>
      </>
    );
  }

  return (
    <section className={edit && all.length > 0 ? "max-md:pb-20" : undefined}>
      <SectionHeader action={all.length > 0 && !phone ? newPoint : undefined} />
      <div className="flex flex-col gap-4">
        {all.length > 0 && (
          <div className={pinnedFilters}>
            <Toggle
              checked={closed}
              onChange={(on) => set({ closed: on })}
              label={t.points.showOnlyClosed}
            />
          </div>
        )}
        {body}
      </div>
      {pinned && <PinnedAction>{newPoint}</PinnedAction>}
      {creating && (
        <NewPoint
          orgId={orgId}
          orderTypes={orderTypes}
          shipments={shipments}
          sales={sales}
          onClose={() => setCreating(false)}
        />
      )}
    </section>
  );
}

/** Name and address freely; timezone and opening date only while the point has not opened. */
function Details({
  orgId,
  point,
  edit,
  orderTypes = false,
  shipments = false,
  sales = false,
}: {
  orgId: string;
  point: Point;
  edit: boolean;
  // The orders_to_stock feature: the orders it works with.
  orderTypes?: boolean;
  // The shipments feature: Shipment among them (#941).
  shipments?: boolean;
  // The sales feature: On site and Takeaway no longer only mark the point (#1128).
  sales?: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const queryClient = useQueryClient();
  const [name, setName] = useState(point.name);
  const [address, setAddress] = useState(point.address ?? "");
  const [timezone, setTimezone] = useState(point.timezone ?? "");
  const [opensOn, setOpensOn] = useState(point.opens_on ?? "");
  const [types, setTypes] = useState<OrderTypes>(
    point.order_types ?? NO_ORDER_TYPES,
  );
  const before = point.status === "opens";
  const save = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/points/{point_id}",
        {
          params: { path: { org_id: orgId, point_id: point.id } },
          body: {
            name: name.trim(),
            address: address.trim(),
            timezone,
            opens_on: opensOn,
            ...(orderTypes && { order_types: types }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: ["orgs", orgId, "points"] }),
  });
  return (
    <Card title={t.points.details}>
      <form
        aria-label={t.points.details}
        className="flex flex-col gap-5"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <div className="grid gap-5 md:grid-cols-2">
          <Input
            label={t.points.name}
            locked={!edit}
            maxLength={100}
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <Input
            label={t.points.address}
            locked={!edit}
            value={address}
            onChange={(e) => setAddress(e.target.value)}
          />
          {edit && before ? (
            <TimezoneSelect
              value={timezone}
              onChange={setTimezone}
              hint={t.points.timezoneHint}
            />
          ) : (
            <Input
              label={t.points.timezone}
              locked
              value={timezone}
              hint={before ? undefined : t.points.timezoneFixed}
            />
          )}
          {edit && before ? (
            <Input
              label={t.points.opensOn}
              type="date"
              min={todayIn(point.timezone ?? "UTC")}
              required
              value={opensOn}
              onChange={(e) => setOpensOn(e.target.value)}
              hint={t.points.opensOnHint}
            />
          ) : (
            <Input
              label={t.points.opensOn}
              locked
              value={opensOn === "" ? "" : day(opensOn, locale)}
              hint={before ? undefined : t.points.opensOnFixed}
            />
          )}
        </div>
        {orderTypes && (
          <OrderTypesField
            value={types}
            onChange={setTypes}
            disabled={!edit}
            shipments={shipments}
            sales={sales}
          />
        )}
        {save.isError && <Banner tone="error">{message(save.error)}</Banner>}
        {save.isSuccess && <Banner tone="success">{t.points.saved}</Banner>}
        {edit && (
          <div className="flex justify-end">
            <Button variant="primary" type="submit" disabled={save.isPending}>
              {t.points.save}
            </Button>
          </div>
        )}
      </form>
    </Card>
  );
}

/** Changing the hours asks for the day they change from: today or later. */
function ChangeHours({
  orgId,
  point,
  onClose,
}: {
  orgId: string;
  point: Point;
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const formId = useId();
  const today = todayIn(point.timezone ?? "UTC");
  const earliest =
    point.opens_on !== undefined && point.opens_on > today
      ? point.opens_on
      : today;
  const [from, setFrom] = useState(earliest);
  const [hours, setHours] = useState<WeekHours>(point.hours);
  const change = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/points/{point_id}/hours",
        {
          params: { path: { org_id: orgId, point_id: point.id } },
          body: { starts_on: from, hours },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "points"],
      });
      onClose();
    },
  });
  return (
    <Modal
      title={t.points.changeHoursTitle}
      context={point.name}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.points.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={change.isPending}
          >
            {t.points.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-5"
        onSubmit={(e) => {
          e.preventDefault();
          change.mutate();
        }}
      >
        <Input
          label={t.points.from}
          type="date"
          min={earliest}
          required
          value={from}
          onChange={(e) => setFrom(e.target.value)}
          hint={t.points.fromHint}
        />
        <HoursEditor value={hours} onChange={setHours} />
        {change.isError && (
          <Banner tone="error">{message(change.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/** The current hours, the planned ones, "change from a date" and their history. */
function Hours({
  orgId,
  point,
  edit,
}: {
  orgId: string;
  point: Point;
  edit: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const history = useHours(orgId, point.id);
  const [changing, setChanging] = useState(false);
  const today = todayIn(point.timezone ?? "UTC");
  const rows = [...(history.data ?? [])].sort((a, b) =>
    a.starts_on.localeCompare(b.starts_on),
  );
  const planned = rows.filter((r) => r.starts_on > today);
  const past = rows.filter((r) => r.starts_on <= today);
  const current = past.at(-1);
  const closed = point.status === "closed";
  return (
    <Card
      title={t.points.openingHours}
      action={
        edit &&
        !closed && (
          <Button onClick={() => setChanging(true)}>
            {t.points.changeFromDate}
          </Button>
        )
      }
    >
      {current !== undefined && (
        <p className="-mt-3 text-caption text-text-muted">
          {fill(t.points.inForceSince, {
            date: day(current.starts_on, locale),
          })}
        </p>
      )}
      <dl className="grid grid-cols-[4.5rem_1fr] gap-y-2 text-body">
        {weekdays.map((d) => {
          const h = point.hours[d];
          return (
            <div key={d} className="contents">
              <dt className="text-text-secondary">
                {t.points.weekdaysShort[d]}
              </dt>
              <dd
                className={
                  h === undefined
                    ? "text-text-muted"
                    : "text-text-primary tabular-nums"
                }
              >
                {h === undefined ? t.points.dayClosed : `${h.open}–${h.close}`}
              </dd>
            </div>
          );
        })}
      </dl>
      {history.isError && (
        <ErrorPanel
          title={t.points.historyLoadFailed}
          onRetry={() => void history.refetch()}
        />
      )}
      {(planned.length > 0 || past.length > 0) && (
        <div className="flex flex-col gap-4 border-t border-border-default pt-4">
          {planned.length > 0 && (
            <div className="flex flex-col gap-2">
              <h4 className="text-micro text-text-muted uppercase">
                {t.points.planned}
              </h4>
              {planned.map((r) => (
                <p
                  key={r.id}
                  className="rounded-small-card border border-accent-border bg-accent-subtle px-3 py-2 text-small text-accent-text"
                >
                  {fill(t.points.plannedFrom, {
                    date: day(r.starts_on, locale),
                    hours: hoursInShort(r.hours, {
                      short: t.points.weekdaysShort,
                      closed: t.points.closedShort,
                    }),
                  })}
                </p>
              ))}
            </div>
          )}
          {past.length > 0 && (
            <div className="flex flex-col gap-2">
              <h4 className="text-micro text-text-muted uppercase">
                {t.points.history}
              </h4>
              <ul className="flex flex-col gap-1 text-small text-text-secondary">
                {past
                  .map((r, i) => {
                    const next = rows[rows.indexOf(r) + 1];
                    const until =
                      i === past.length - 1 || next === undefined
                        ? t.points.historyNow
                        : day(dayBefore(next.starts_on), locale);
                    return (
                      <li key={r.id}>
                        {fill(t.points.historyRow, {
                          from: day(r.starts_on, locale),
                          until,
                          hours: hoursInShort(r.hours, {
                            short: t.points.weekdaysShort,
                            closed: t.points.closedShort,
                          }),
                        })}
                      </li>
                    );
                  })
                  .reverse()}
              </ul>
            </div>
          )}
        </div>
      )}
      {changing && (
        <ChangeHours
          orgId={orgId}
          point={point}
          onClose={() => setChanging(false)}
        />
      )}
    </Card>
  );
}

type Shift = {
  point?: string;
  date: string;
  from: string;
  to: string;
  // The employee's name, with the point_close_names_employee feature.
  employee?: string;
};

/**
 * What a refused closing says is in the way: the shifts the server names (shifts_after_closing),
 * the point already closed, or the server's words while it answers with text.
 */
type InTheWay =
  | { kind: "shifts"; shifts: Shift[]; more: number }
  | { kind: "goods"; products: { id: string; name: string }[] }
  | { kind: "orders"; orders: { number: number; date: string }[] }
  | { kind: "costs"; costs: { id: string; name: string }[] }
  | { kind: "equipment"; equipment: { id: string; name: string }[] }
  | { kind: "closed" }
  | { kind: "text"; text: string };

class Refused extends Error {
  constructor(readonly inTheWay: InTheWay) {
    super("refused");
  }
}

/**
 * Reads a refusal's body: the code's shifts, with costs (the costs feature) the recurring costs that
 * run on, or the text while the server answers with text.
 */
function named(list: unknown): { id: string; name: string }[] {
  return (Array.isArray(list) ? list : []).map((c) => {
    const one = (typeof c === "object" && c !== null ? c : {}) as {
      id?: unknown;
      name?: unknown;
    };
    return {
      id: typeof one.id === "string" ? one.id : "",
      name: typeof one.name === "string" ? one.name : "",
    };
  });
}

function inTheWay(
  error: unknown,
  costs: boolean,
  equipment = false,
  orders = false,
): InTheWay {
  if (typeof error === "object" && error !== null) {
    if (costs && "code" in error && error.code === "costs_after_closing") {
      const params = (
        "params" in error && error.params ? error.params : {}
      ) as { costs?: unknown };
      return { kind: "costs", costs: named(params.costs) };
    }
    // The equipment feature: the items that stand at the point, each named.
    if (
      equipment &&
      "code" in error &&
      error.code === "equipment_after_closing"
    ) {
      const params = (
        "params" in error && error.params ? error.params : {}
      ) as { equipment?: unknown };
      return { kind: "equipment", equipment: named(params.equipment) };
    }
    // The stock feature: the products the point holds; the orders_to_stock feature: its open orders.
    if ("code" in error && error.code === "stock_after_closing") {
      const params = (
        "params" in error && error.params ? error.params : {}
      ) as { products?: unknown };
      return { kind: "goods", products: named(params.products) };
    }
    if (orders && "code" in error && error.code === "orders_after_closing") {
      const params = (
        "params" in error && error.params ? error.params : {}
      ) as { orders?: unknown };
      const orders = (Array.isArray(params.orders) ? params.orders : []).map(
        (o) => {
          const one = (typeof o === "object" && o !== null ? o : {}) as {
            number?: unknown;
            date?: unknown;
          };
          return {
            number: typeof one.number === "number" ? one.number : 0,
            date: typeof one.date === "string" ? one.date : "",
          };
        },
      );
      return { kind: "orders", orders };
    }
    if ("code" in error && error.code === "shifts_after_closing") {
      const params = (
        "params" in error && error.params ? error.params : {}
      ) as {
        shifts?: unknown;
        more?: unknown;
      };
      return {
        kind: "shifts",
        shifts: Array.isArray(params.shifts) ? (params.shifts as Shift[]) : [],
        more: typeof params.more === "number" ? params.more : 0,
      };
    }
    if ("code" in error && error.code === "point_already_closed") {
      return { kind: "closed" };
    }
  }
  return { kind: "text", text: explain(error) };
}

/**
 * Closing from a date, confirmed. A refusal names the shifts on or after the date in a red block,
 * and Close point stays disabled until the date changes. A closed point does not reopen.
 */
function ClosePoint({
  orgId,
  point,
  namesEmployee,
  costs,
  costsAt,
  equipment = false,
  orders = false,
  onClose,
}: {
  // The orders_to_stock feature: open orders in the way are named one by one.
  orders?: boolean;
  orgId: string;
  point: Point;
  // The point_close_names_employee feature: each shift's line names its employee.
  namesEmployee: boolean;
  // The costs feature: recurring costs that run on are named one by one.
  costs: boolean;
  // The equipment feature: the items standing there are named one by one, each linking to its card.
  equipment?: boolean;
  // Where the costs are read, with costs.view at the point: each one links there.
  costsAt: ((month: string) => string) | undefined;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const queryClient = useQueryClient();
  // Today or later, and after the opening date.
  const today = todayIn(point.timezone ?? "UTC");
  const afterOpening =
    point.opens_on === undefined ? today : dayAfter(point.opens_on);
  const earliest = afterOpening > today ? afterOpening : today;
  const [on, setOn] = useState(earliest);
  const close = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/points/{point_id}/close",
        {
          params: { path: { org_id: orgId, point_id: point.id } },
          body: { closes_on: on },
        },
      );
      if (data !== undefined) {
        return data;
      }
      if (response.status === 409) {
        throw new Refused(inTheWay(error, costs, equipment, orders));
      }
      return refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "points"],
      });
      onClose();
    },
  });
  const blocked = close.error instanceof Refused ? close.error.inTheWay : null;
  const count =
    blocked?.kind === "shifts" ? blocked.shifts.length + blocked.more : 0;
  return (
    <Modal
      kind="confirm"
      title={fill(t.points.closeTitle, { name: point.name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.points.cancel}</Button>
          <Button
            variant="danger"
            disabled={close.isPending || blocked !== null}
            onClick={() => close.mutate()}
          >
            {t.points.closePoint}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-body text-text-secondary">{t.points.closeText}</p>
        <Input
          label={t.points.closesOn}
          type="date"
          min={earliest}
          required
          value={on}
          onChange={(e) => {
            setOn(e.target.value);
            // A new date is asked again.
            close.reset();
          }}
        />
        {blocked?.kind === "shifts" && (
          <Banner
            tone="error"
            title={
              count > 0
                ? fill(pluralText(language, count, t.points.shiftsInTheWay), {
                    date: day(on, locale),
                  })
                : fill(t.points.shiftsInTheWayUncounted, {
                    date: day(on, locale),
                  })
            }
          >
            {blocked.shifts.length > 0 && (
              <ul className="list-disc pl-5">
                {blocked.shifts.map((s, i) => (
                  <li key={i}>
                    {[
                      formatShiftDay(s.date, locale),
                      namesEmployee ? s.employee : undefined,
                      `${s.from}–${s.to}`,
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </li>
                ))}
                {blocked.more > 0 && (
                  <li>
                    {fill(t.points.andMore, { count: String(blocked.more) })}
                  </li>
                )}
              </ul>
            )}
            <p className="text-caption">{t.points.removeShifts}</p>
          </Banner>
        )}
        {blocked?.kind === "costs" && (
          <Banner tone="error" title={t.points.costsInTheWay}>
            {blocked.costs.length > 0 && (
              <ul className="list-disc pl-5">
                {blocked.costs.map((c, i) => (
                  <li key={i}>
                    {costsAt === undefined ? (
                      c.name
                    ) : (
                      // The costs of the point in the month of the closing date, which they reach.
                      <Link to={costsAt(on.slice(0, 7))} className="underline">
                        {c.name}
                      </Link>
                    )}
                  </li>
                ))}
              </ul>
            )}
            <p className="text-caption">{t.points.endCosts}</p>
          </Banner>
        )}
        {blocked?.kind === "equipment" && (
          <Banner tone="error" title={t.points.equipmentInTheWay}>
            {blocked.equipment.length > 0 && (
              <ul className="list-disc pl-5">
                {blocked.equipment.map((item, i) => (
                  <li key={i}>
                    <Link
                      to={`/orgs/${orgId}/equipment/${item.id}`}
                      className="underline"
                    >
                      {item.name}
                    </Link>
                  </li>
                ))}
              </ul>
            )}
            <p className="text-caption">{t.points.moveEquipment}</p>
          </Banner>
        )}
        {blocked?.kind === "goods" && (
          <Banner tone="error" title={t.points.goodsInTheWay}>
            <ul className="list-disc pl-5">
              {blocked.products.map((p, i) => (
                <li key={i}>{p.name}</li>
              ))}
            </ul>
            <p className="text-caption">{t.points.moveGoods}</p>
          </Banner>
        )}
        {blocked?.kind === "orders" && (
          <Banner tone="error" title={t.points.ordersInTheWay}>
            <ul className="list-disc pl-5">
              {blocked.orders.map((o, i) => (
                <li key={i}>
                  {fill(t.points.orderLine, {
                    number: String(o.number),
                    date: o.date === "" ? "" : day(o.date, locale),
                  })}
                </li>
              ))}
            </ul>
            <p className="text-caption">{t.points.finishOrders}</p>
          </Banner>
        )}
        {blocked?.kind === "closed" && (
          <Banner tone="error">{t.points.alreadyClosed}</Banner>
        )}
        {blocked?.kind === "text" && (
          <Banner tone="error">{blocked.text}</Banner>
        )}
        {close.isError && blocked === null && (
          <Banner tone="error">{message(close.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** A shift's day without its year: `31 Dec`. */
function formatShiftDay(d: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, {
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  }).format(new Date(`${d}T00:00:00Z`));
}

/**
 * `/orgs/{org_id}/points/{point_id}` from the mock-ups: details, opening hours with the planned
 * ones and their history, and closing. What a point sells and produces is not shown. See
 * docs/web/organisation.md#points.
 */
export function DesignPointCard({
  namesEmployee = false,
  costs = false,
  equipment = false,
  orderTypes = false,
  shipments = false,
  sales = false,
}: {
  // The orders_to_stock feature: the orders the point works with.
  orderTypes?: boolean;
  // The shipments feature: Shipment among them (#941).
  shipments?: boolean;
  // The sales feature: On site and Takeaway no longer only mark the point (#1128).
  sales?: boolean;
  // The point_close_names_employee feature.
  namesEmployee?: boolean;
  // The costs feature: the card links to the point's costs, and a refused closing names them.
  costs?: boolean;
  // The equipment feature: the card links to the point's equipment, and a refused closing names it.
  equipment?: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const { orgId = "", pointId = "" } = useParams();
  const points = usePoints(orgId);
  const { view, edit } = useRights(orgId);
  const access = useAccess(orgId);
  // costs.view at the point: on the organisation, a point right in an organisation role, or a point
  // role's right there. See docs/web/costs.md#from-a-points-card.
  const held = rightsOf(access.data);
  const costsView =
    costs &&
    (held.org.has("org.costs.view") || held.at("point.costs.view", pointId));
  const costsAt = (month?: string) =>
    `/orgs/${orgId}/costs?${new URLSearchParams({
      ...(month === undefined ? {} : { month }),
      point: pointId,
    }).toString()}`;
  const [closing, setClosing] = useState(false);
  if (!view) {
    return <NoRight />;
  }
  if (points.isError) {
    return (
      <ErrorPanel
        title={t.points.cardLoadFailed}
        onRetry={() => void points.refetch()}
      />
    );
  }
  if (points.data === undefined) {
    return <SkeletonRows rows={3} />;
  }
  const point = points.data.find((p) => p.id === pointId);
  if (point === undefined) {
    return (
      <EmptyState
        title={t.points.noSuchPoint}
        help={t.points.noSuchPointHelp}
        action={
          <Link
            {...backToList(`/orgs/${orgId}/points`)}
            className="text-accent-text"
          >
            {t.points.allPoints}
          </Link>
        }
      />
    );
  }
  const since =
    point.opens_on === undefined
      ? undefined
      : fill(point.status === "opens" ? t.points.statusOpens : t.points.since, {
          date: day(point.opens_on, locale),
        });
  return (
    <section className="flex flex-col gap-6">
      <div className="flex flex-col gap-1">
        <Link
          {...backToList(`/orgs/${orgId}/points`)}
          className="inline-flex items-center gap-1 self-start text-small text-text-secondary"
        >
          <Icon icon={ChevronLeft} />
          {t.points.back}
        </Link>
        <div className="flex flex-wrap items-center gap-3">
          <h1 className="text-h1 text-text-primary">{point.name}</h1>
          <StatusBadge point={point} />
        </div>
        <p className="text-small text-text-muted">
          {[since, point.timezone].filter(Boolean).join(" · ")}
        </p>
        {costsView && (
          <Link
            to={costsAt()}
            className="self-start text-small text-accent-text"
          >
            {t.points.costsOfThePoint}
          </Link>
        )}
        {costsView && equipment && (
          <Link
            to={`/orgs/${orgId}/equipment?${new URLSearchParams({ point: pointId }).toString()}`}
            className="self-start text-small text-accent-text"
          >
            {t.points.equipmentOfThePoint}
          </Link>
        )}
      </div>
      <div className="grid items-start gap-6 lg:grid-cols-[3fr_2fr]">
        <div className="flex flex-col gap-6">
          <Details
            key={point.id}
            edit={edit}
            orgId={orgId}
            point={point}
            orderTypes={orderTypes}
            shipments={shipments}
            sales={sales}
          />
          {edit && point.status !== "closed" && (
            <section className="flex flex-col items-start gap-2 rounded-card border border-status-danger-border bg-bg-canvas p-5">
              <h3 className="text-h3 text-text-primary">
                {t.points.closeSection}
              </h3>
              <p className="text-body text-text-secondary">
                {t.points.closeSectionText}
              </p>
              <Button
                variant="danger-outline"
                className="mt-2"
                onClick={() => setClosing(true)}
              >
                {t.points.closePointEllipsis}
              </Button>
            </section>
          )}
        </div>
        <Hours
          key={`${point.id}-hours`}
          edit={edit}
          orgId={orgId}
          point={point}
        />
      </div>
      {closing && (
        <ClosePoint
          orgId={orgId}
          point={point}
          namesEmployee={namesEmployee}
          costs={costs}
          costsAt={costsView ? costsAt : undefined}
          equipment={equipment}
          orders={orderTypes}
          onClose={() => setClosing(false)}
        />
      )}
    </section>
  );
}
