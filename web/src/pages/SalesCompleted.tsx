import { useQuery } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { type ReactNode, useState } from "react";
import { useSearchParams } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Badge } from "../components/ui/Badge";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { DayPicker } from "../components/ui/PeriodPicker";
import { pinnedFilters } from "../components/ui/pinned";
import { named, Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { refused } from "../lib/errors";
import { formatDate, formatTime, isDay } from "../lib/format";
import { todayIn } from "../lib/hours";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { useMoney } from "../lib/money";
import { PointOrderBadges, ShipmentBadge } from "./SalesPointEnded";
import { quantityOf } from "./Stock";

// Completed in Sales (#1133, the sales feature), from the mock-up "sales completed": a day — today by default,
// between arrows, chosen from the calendar — a search by number and filters by type, payment and tag; above the
// list what the day brought for what is shown: the sum less refunds, how many orders, and cash, card and
// transfer apart; then the orders completed that day, the latest first, each row with the number, the time it
// was completed, what, the type, the tags, how it was paid, the sum, and Refunded or Partly refunded. A row opens
// the order (the `order` parameter of the address, which the order's view reads, #1134). With sales.view; the
// tags offered are the till's with sales.edit, else those the day's orders carry. Today is the point's, from
// the answer; times of day are on the point's clock (#1210). An order for another point stands among them (#1367), with
// For and its name, a dash for the payment and the sum, and how its shipment ended; one cancelled while it was
// open stands as Cancelled. An order with a shipment comes here once that has ended, with Delivered, Received, Not
// accepted or Shipment cancelled (#1368). One for a point is in none of the figures and opens by the `point_order` parameter. See
// docs/web/sales.md#completed.

type SaleOrder = components["schemas"]["SaleOrder"];
type PointOrder = components["schemas"]["Order"];
type SalePoint = components["schemas"]["SalePoint"];
type Kind = "on_site" | "takeaway" | "shipment" | "point";
type Payment = "cash" | "card" | "transfer";

const KINDS: readonly Kind[] = ["on_site", "takeaway", "shipment", "point"];
const TYPES: readonly (Kind | "")[] = ["", ...KINDS];
const PAYMENTS: readonly (Payment | "")[] = ["", "cash", "card", "transfer"];

/** `2026-12-01` moved by n days. */
function shiftDay(day: string, n: number): string {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

/** What an order holds, in a row: `Flat white, 2 × Croissant`, `Beans, 250 g`. */
export function whatText(
  order: SaleOrder,
  quantity: (q: string, unit: "g" | "ml" | "pcs") => string,
): string {
  return order.lines
    .map((l) => {
      if (l.base_unit !== "pcs") {
        return `${l.name}, ${quantity(l.quantity, l.base_unit)}`;
      }
      const n = Number(l.quantity);
      return n === 1 ? l.name : `${n} × ${l.name}`;
    })
    .join(", ");
}

/** What an order for a point holds, in a row: what was sent, or what was in it: `Croissant 12 pcs`. */
export function pointWhatText(
  order: PointOrder,
  quantity: (q: string, unit: "g" | "ml" | "pcs") => string,
): string {
  const shipped = order.shipped ?? [];
  return (
    shipped.length > 0
      ? shipped.map((l) => `${l.name} ${quantity(l.sent, l.base_unit)}`)
      : order.lines.map((l) => `${l.name} ${quantity(l.planned, l.base_unit)}`)
  ).join(", ");
}

/** A row of the day: a guest's order, or one for another point, as both are shown. */
interface Row {
  id: string;
  number: number;
  /** When it was completed, or cancelled. */
  at: string;
  what: string;
  type: string;
  tags: readonly { id: string; name: string }[];
  payment: string;
  sum: string;
  badge: ReactNode;
  open: () => void;
}

export function SalesCompleted({
  orgId,
  point,
}: {
  orgId: string;
  point: SalePoint;
}) {
  const t = useT();
  const f = t.sales.completed;
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const [, setParams] = useSearchParams();
  // The point's today comes from the first answer, asked for with no date; a day chosen is asked for by date.
  const [today, setToday] = useState<string | undefined>();
  const [view, set] = useListView({
    day: "",
    number: "",
    type: TYPES,
    payment: PAYMENTS,
    tag: "",
  });
  const { number, type: kind, payment, tag } = view;
  const day = isDay(view.day) ? view.day : undefined;
  const setDay = (d: string) => set({ day: d });
  // The name of the tag chosen: the address keeps its id only.
  const [tagName, setTagName] = useState("");
  const [filtersOpen, setFiltersOpen] = useState(false);
  const wanted = /^\d{1,7}$/.test(number.trim())
    ? Number(number.trim())
    : undefined;
  // A number past the largest there can be matches nothing; it is not asked for.
  const beyond = wanted !== undefined && wanted > 1000000;
  const query = {
    ...(day !== undefined && { date: day }),
    ...(wanted !== undefined && wanted >= 1 && !beyond && { number: wanted }),
    ...(kind !== "" && { type: kind }),
    ...(payment !== "" && { payment }),
    ...(tag !== "" && { tag_id: tag }),
  };
  const sales = useQuery({
    queryKey: ["orgs", orgId, "sales", "points", point.id, "completed", query],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points/{point_id}/completed",
        { params: { path: { org_id: orgId, point_id: point.id }, query } },
      );
      return data ?? refused(response, error);
    },
    enabled: !beyond,
  });
  // The block of the list, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(sales.data !== undefined, block);
  if (today === undefined && day === undefined && sales.data !== undefined) {
    setToday(sales.data.date);
  }
  const shown = day ?? today;
  // Opened at a day of the address, no answer has said the point's today: its clock does.
  const current =
    today ?? (day === undefined ? undefined : todayIn(point.timezone));
  const tillTags = useQuery({
    queryKey: ["orgs", orgId, "sales", "points", point.id, "tags"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points/{point_id}/tags",
        { params: { path: { org_id: orgId, point_id: point.id } } },
      );
      return (data ?? refused(response, error)).tags;
    },
    enabled: point.edit,
  });
  // The tags offered: the till's with sales.edit, else those the day's orders carry; the chosen one stays.
  const carried = [
    ...(sales.data?.orders ?? []).flatMap((o) => o.tags),
    ...(tag === "" ? [] : [{ id: tag, name: tagName || f.columns.tags }]),
  ].filter((g, i, all) => all.findIndex((x) => x.id === g.id) === i);
  const tags =
    point.edit && tillTags.data !== undefined ? tillTags.data : carried;
  const open = (key: "order" | "point_order", id: string) =>
    setParams((p) => {
      p.set(key, id);
      return p;
    });
  // An amount without the currency, in the language's number format, as the phone's breakdown shows it.
  const plain = (v: string) =>
    new Intl.NumberFormat(locale, {
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(Number(v));
  const quantity = (q: string, unit: "g" | "ml" | "pcs") =>
    quantityOf(q, unit, t, language, locale);
  const timeOf = (r: Row) => formatTime(new Date(r.at), locale, point.timezone);
  // Both kinds in one list, the latest first.
  const rows: Row[] = [
    ...(sales.data?.orders ?? []).map((o): Row => ({
      id: o.id,
      number: o.number,
      at: o.completed_at ?? o.created_at,
      what: whatText(o, quantity),
      type: f.types[o.type],
      tags: o.tags,
      payment:
        o.payment_method === undefined
          ? ""
          : t.sales.new.payments[o.payment_method],
      sum: money(o.total),
      badge: (o.shipment_status !== undefined || o.refunded !== undefined) && (
        <span className="flex flex-wrap gap-1">
          {o.shipment_status !== undefined && (
            <ShipmentBadge status={o.shipment_status} guest />
          )}
          {o.refunded !== undefined && (
            <Badge tone={o.refunded === "refunded" ? "neutral" : "warning"}>
              {f.refunded[o.refunded]}
            </Badge>
          )}
        </span>
      ),
      open: () => open("order", o.id),
    })),
    ...(sales.data?.point_orders ?? []).map((o): Row => ({
      id: o.id,
      number: o.number,
      at: o.completed_at ?? o.cancelled_at ?? o.date,
      what: pointWhatText(o, quantity),
      type: fill(f.forPoint, { who: o.customer_point_name ?? "" }),
      tags: [],
      payment: "\u2014",
      sum: "\u2014",
      badge: <PointOrderBadges order={o} />,
      open: () => open("point_order", o.id),
    })),
  ].sort((a, b) => Date.parse(b.at) - Date.parse(a.at));

  const selects = (
    <>
      <Select
        aria-label={f.columns.type}
        className="md:w-40"
        value={kind}
        onChange={(v) => set({ type: v as Kind | "" })}
        empty={f.allTypes}
        options={KINDS.map((k) => ({
          value: k,
          label: f.types[k],
        }))}
      />
      <Select
        aria-label={f.columns.payment}
        className="md:w-40"
        value={payment}
        onChange={(v) => set({ payment: v as Payment | "" })}
        empty={f.allPayments}
        options={(["cash", "card", "transfer"] as const).map((p) => ({
          value: p,
          label: t.sales.new.payments[p],
        }))}
      />
      <Select
        aria-label={f.columns.tags}
        className="md:w-40"
        value={tag}
        onChange={(id) => {
          setTagName(tags.find((g) => g.id === id)?.name ?? "");
          set({ tag: id });
        }}
        empty={f.allTags}
        search
        options={named(tags)}
      />
    </>
  );
  const arrow =
    "flex size-9 items-center justify-center rounded-control border border-border-control bg-bg-canvas text-text-secondary hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-accent-default";

  return (
    <div className="flex flex-col gap-4">
      <div
        className={`flex flex-col gap-2 md:flex-row md:flex-wrap md:items-center md:gap-3 ${pinnedFilters}`}
      >
        <div className="flex items-center gap-2">
          <button
            type="button"
            aria-label={f.previousDay}
            className={arrow}
            disabled={shown === undefined}
            onClick={() => shown !== undefined && setDay(shiftDay(shown, -1))}
          >
            <Icon icon={ChevronLeft} />
          </button>
          <div className="relative flex h-9 flex-1 items-center rounded-control border border-border-control bg-bg-canvas md:w-37 md:flex-none">
            {shown !== undefined && current !== undefined && (
              <DayPicker
                day={shown}
                label={formatDate(
                  new Date(`${shown}T00:00:00Z`),
                  locale,
                  "UTC",
                )}
                today={current}
                onChoose={setDay}
              />
            )}
          </div>
          <button
            type="button"
            aria-label={f.nextDay}
            className={arrow}
            disabled={shown === undefined}
            onClick={() => shown !== undefined && setDay(shiftDay(shown, 1))}
          >
            <Icon icon={ChevronRight} />
          </button>
        </div>
        <div className="flex gap-2 md:contents">
          <input
            type="text"
            inputMode="numeric"
            aria-label={f.number}
            placeholder={f.number}
            value={number}
            onChange={(e) => set({ number: e.target.value })}
            className="h-9 min-w-0 flex-1 rounded-control border border-border-control bg-bg-canvas px-3 text-body text-text-primary placeholder:text-text-muted focus:border-accent-default focus:outline-none md:w-44 md:flex-none"
          />
          <Button className="md:hidden" onClick={() => setFiltersOpen(true)}>
            {f.filters}
          </Button>
        </div>
        <div className="hidden md:contents">{selects}</div>
      </div>
      {filtersOpen && (
        <Modal
          kind="confirm"
          title={f.filters}
          onClose={() => setFiltersOpen(false)}
          footer={
            <Button variant="primary" onClick={() => setFiltersOpen(false)}>
              {f.done}
            </Button>
          }
        >
          <div className="flex flex-col gap-3">{selects}</div>
        </Modal>
      )}
      {sales.isError ? (
        <ErrorPanel title={f.failed} onRetry={() => void sales.refetch()} />
      ) : beyond ? (
        <EmptyState title={f.empty} help={null} />
      ) : sales.data === undefined ? (
        <SkeletonRows rows={6} />
      ) : (
        <>
          <section
            aria-label={f.sales}
            className="rounded-large-card border border-border-default bg-bg-canvas p-4 md:px-5"
          >
            <dl className="hidden grid-cols-5 gap-4 md:grid">
              {(
                [
                  [f.sales, money(sales.data.sum)],
                  [f.orders, String(sales.data.count)],
                  [t.sales.new.payments.cash, money(sales.data.cash)],
                  [t.sales.new.payments.card, money(sales.data.card)],
                  [t.sales.new.payments.transfer, money(sales.data.transfer)],
                ] as const
              ).map(([label, value]) => (
                <div key={label} className="flex flex-col gap-1">
                  <dt className="text-caption text-text-muted">{label}</dt>
                  <dd className="text-h3 tabular-nums text-text-primary">
                    {value}
                  </dd>
                </div>
              ))}
            </dl>
            <div className="flex flex-col gap-3 md:hidden">
              <div className="flex items-baseline justify-between gap-4">
                <span className="text-h1 tabular-nums text-text-primary">
                  {money(sales.data.sum)}
                </span>
                <span className="text-small text-text-secondary">
                  {fill(f.ordersCount, { n: String(sales.data.count) })}
                </span>
              </div>
              <dl className="grid grid-cols-3 gap-2">
                {(["cash", "card", "transfer"] as const).map((p) => (
                  <div key={p} className="flex flex-col gap-0.5">
                    <dt className="text-caption text-text-muted">
                      {t.sales.new.payments[p]}
                    </dt>
                    <dd className="text-body tabular-nums text-text-primary">
                      {plain(sales.data[p])}
                    </dd>
                  </div>
                ))}
              </dl>
            </div>
          </section>
          {rows.length === 0 ? (
            <EmptyState title={f.empty} help={null} />
          ) : (
            <>
              <div className="hidden md:block">
                <Table
                  opensRows
                  scrolls
                  onBlock={setBlock}
                  columns={[
                    { label: f.columns.number },
                    { label: f.columns.time },
                    { label: f.columns.what },
                    { label: f.columns.type },
                    { label: f.columns.tags },
                    { label: f.columns.payment },
                    { label: f.columns.sum, align: "right" },
                    { label: "" },
                  ]}
                >
                  {rows.map((o) => (
                    <TableRow key={o.id} onOpen={o.open}>
                      <TableCell>
                        <span className="text-body-strong">{o.number}</span>
                      </TableCell>
                      <TableCell>{timeOf(o)}</TableCell>
                      <TableCell>{o.what}</TableCell>
                      <TableCell>{o.type}</TableCell>
                      <TableCell>
                        <span className="flex flex-wrap gap-1">
                          {o.tags.map((g) => (
                            <Badge key={g.id}>{g.name}</Badge>
                          ))}
                        </span>
                      </TableCell>
                      <TableCell>{o.payment}</TableCell>
                      <TableCell align="right">{o.sum}</TableCell>
                      <TableCell>{o.badge}</TableCell>
                    </TableRow>
                  ))}
                </Table>
              </div>
              <ul className="flex flex-col gap-2 md:hidden">
                {rows.map((o) => (
                  <li key={o.id}>
                    <button
                      type="button"
                      aria-label={fill(f.open, { n: String(o.number) })}
                      onClick={o.open}
                      className="flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas px-4 py-3 text-left focus-visible:outline-2 focus-visible:outline-accent-default"
                    >
                      <span className="flex w-full items-baseline justify-between gap-2">
                        <span className="text-caption text-text-secondary tabular-nums">
                          {o.number} · {timeOf(o)}
                        </span>
                        <span className="text-body-strong tabular-nums text-text-primary">
                          {o.sum}
                        </span>
                      </span>
                      <span className="text-body-strong text-text-primary">
                        {o.what}
                      </span>
                      <span className="flex w-full items-center justify-between gap-2">
                        <span className="text-caption text-text-muted">
                          {[o.type, o.payment]
                            .filter((x) => x !== "")
                            .join(" · ")}
                        </span>
                        {o.badge}
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
            </>
          )}
        </>
      )}
    </div>
  );
}
