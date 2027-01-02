import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";

import type { components } from "../api/schema";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { EmptyState } from "../components/ui/EmptyState";
import { Segmented } from "../components/ui/Segmented";
import { Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { formatDay, formatTime } from "../lib/format";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useListView } from "../lib/listView";
import {
  guestOrderPath,
  inProgressKey,
  pointOrderPath,
  shipmentsKey,
} from "../lib/salesOrders";
import {
  completePointOrder,
  missingOf,
  useRefreshPointOrders,
} from "./pointOrders";
import { quantityOf } from "./Stock";
import { entryOf } from "./StockCounts";

// In progress in Sales (#1132, the sales feature), from the mock-up "sales in progress": the guests' orders in
// progress as cards, the oldest first — an earlier day before all, saying its date. Each card shows the number,
// since when, the type, what to make with quantities, the tags and the comment, and a delivery's day and guest.
// Complete stands on the card, at once and with no question; the type changes there between On site and
// Takeaway; the order opens from the card (the `order` parameter of the address, which the order's view reads,
// #1134). Writing needs sales.edit at the point. Times, and which day is earlier, are on the point's clock (#1210).
// An order for another point is a card among them (#1367): it says the point's name, opens its page, and a product
// without a recipe that is not all there is named in red over its Complete, which works all the same (#1387). First
// stand those without a day and those for today or before, the oldest first, then the later days; what has a day shows it. Above the cards, while anything is
// ordered for a day, Ordered: for a chosen day each product, how much and for whom, each order opening. See
// docs/web/sales.md#in-progress.

type SaleOrder = components["schemas"]["SaleOrder"];
type PointOrder = components["schemas"]["Order"];
type OrderedProduct = components["schemas"]["ToMakeProduct"];
type SalePoint = components["schemas"]["SalePoint"];
type Kind = "on_site" | "takeaway";

/** How long ago, in minutes and then hours: `6 min`, `1 h 5 min`. */
export function sinceText(
  createdAt: string,
  now: Date,
  minutes: string,
  hours: string,
): string {
  const total = Math.max(
    Math.floor((now.getTime() - new Date(createdAt).getTime()) / 60000),
    0,
  );
  if (total < 60) {
    return fill(minutes, { n: String(total) });
  }
  return fill(hours, {
    h: String(Math.floor(total / 60)),
    m: String(total % 60),
  });
}

/** A day and month, as the mock-up writes a delivery's day: `2 Dec`. */
export function dayMonth(day: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, {
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  })
    .format(new Date(`${day}T00:00:00Z`))
    .replace(/\.$/, "");
}

function OrderCard({
  orgId,
  point,
  order,
  today,
}: {
  orgId: string;
  point: SalePoint;
  order: SaleOrder;
  today: string;
}) {
  const t = useT();
  const f = t.sales.inProgress;
  const locale = useLocale();
  const { language } = useLanguage();
  const queryClient = useQueryClient();
  const [, setParams] = useSearchParams();
  const edit = point.edit;
  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: inProgressKey(orgId, point.id) });
  // A completed delivery's shipment appears in Shipments (#1368).
  const completed = async () => {
    await refresh();
    await queryClient.invalidateQueries({
      queryKey: shipmentsKey(orgId, point.id),
    });
  };
  const path = {
    org_id: orgId,
    point_id: point.id,
    order_id: order.id,
  };
  const complete = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}/complete",
        { params: { path } },
      );
      return data ?? refused(response, error);
    },
    onSuccess: completed,
  });
  const retype = useMutation({
    mutationFn: async (type: Kind) => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}/type",
        { params: { path }, body: { type } },
      );
      return data ?? refused(response, error);
    },
    onSuccess: refresh,
  });
  const created = new Date(order.created_at);
  const earlier = order.date !== today;
  // The types it changes between: those the point works with, and its own.
  const kinds = (["on_site", "takeaway"] as const).filter(
    (k) =>
      k === order.type || (k === "on_site" ? point.on_site : point.takeaway),
  );
  const open = () =>
    setParams((p) => {
      p.set("order", order.id);
      return p;
    });
  const error = complete.error ?? retype.error;
  return (
    <li className="flex flex-col gap-3 rounded-card border border-border-default bg-bg-canvas p-4">
      <div className="flex items-baseline justify-between gap-4">
        <button
          type="button"
          onClick={open}
          aria-label={fill(f.open, { n: String(order.number) })}
          className="text-h1 tabular-nums text-text-primary hover:text-accent-text focus-visible:outline-2 focus-visible:outline-accent-default"
        >
          {order.number}
        </button>
        <span className="text-small tabular-nums text-text-secondary">
          {order.needed_on !== undefined
            ? fill(f.forDay, { day: dayMonth(order.needed_on, locale) })
            : earlier
              ? `${formatDay(new Date(`${order.date}T00:00:00Z`), locale, "UTC")} · ${formatTime(created, locale, point.timezone)}`
              : `${formatTime(created, locale, point.timezone)} · ${sinceText(order.created_at, new Date(), f.minutes, f.hours)}`}
        </span>
      </div>
      {order.type === "shipment" ? (
        <span>
          <Badge tone="info">{f.delivery}</Badge>
        </span>
      ) : kinds.length < 2 ? (
        <span className="text-small text-text-secondary">
          {t.sales.new.types[order.type]}
        </span>
      ) : (
        <div>
          <Segmented<Kind>
            label={f.type}
            options={kinds.map((k) => ({
              value: k,
              label: t.sales.new.types[k],
            }))}
            value={order.type}
            disabled={!edit || retype.isPending}
            onChange={(k) => {
              if (k !== order.type) {
                retype.mutate(k);
              }
            }}
          />
        </div>
      )}
      <button
        type="button"
        onClick={open}
        className="flex flex-col gap-1 text-left focus-visible:outline-2 focus-visible:outline-accent-default"
      >
        <ul className="flex flex-col gap-0.5">
          {order.lines.map((l) => (
            <li key={l.id} className="text-body-strong text-text-primary">
              {l.base_unit === "pcs"
                ? `${Number(l.quantity)} × ${l.name}`
                : `${l.name}, ${quantityOf(l.quantity, l.base_unit, t, language, locale)}`}
            </li>
          ))}
        </ul>
        {order.comment !== undefined && order.comment !== "" && (
          <span className="text-small text-text-secondary">
            {order.comment}
          </span>
        )}
        {order.type === "shipment" && (
          <span className="text-small text-text-secondary">
            {order.guest_name}
          </span>
        )}
      </button>
      {order.tags.length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {order.tags.map((tag) => (
            <Badge key={tag.id} tone="warning">
              {tag.name}
            </Badge>
          ))}
        </div>
      )}
      {error !== null && <Banner tone="error">{message(error)}</Banner>}
      {edit && (
        <Button
          variant="primary"
          className="mt-auto w-full"
          disabled={complete.isPending}
          onClick={() => complete.mutate()}
        >
          {f.complete}
        </Button>
      )}
    </li>
  );
}

/** The card of an order for another point: it opens the order, where it may still be changed. */
function PointOrderCard({
  orgId,
  point,
  order,
}: {
  orgId: string;
  point: SalePoint;
  order: PointOrder;
}) {
  const t = useT();
  const f = t.sales.inProgress;
  const locale = useLocale();
  const { language } = useLanguage();
  const navigate = useNavigate();
  const refresh = useRefreshPointOrders(orgId, point.id);
  const complete = useMutation({
    mutationFn: () => completePointOrder(orgId, point.id, order.id),
    onSuccess: refresh,
  });
  const open = () => void navigate(pointOrderPath(orgId, point.id, order.id));
  const missing = missingOf(order);
  return (
    <li className="flex flex-col gap-3 rounded-card border border-border-default bg-bg-canvas p-4">
      <div className="flex items-baseline justify-between gap-4">
        <button
          type="button"
          onClick={open}
          aria-label={fill(f.open, { n: String(order.number) })}
          className="text-h1 tabular-nums text-text-primary hover:text-accent-text focus-visible:outline-2 focus-visible:outline-accent-default"
        >
          {order.number}
        </button>
        {order.needed_on !== undefined && (
          <span className="text-small tabular-nums text-text-secondary">
            {fill(f.forDay, { day: dayMonth(order.needed_on, locale) })}
          </span>
        )}
      </div>
      <span>
        <Badge tone="event">
          {fill(f.forPoint, { who: order.customer_point_name ?? "" })}
        </Badge>
      </span>
      <button
        type="button"
        onClick={open}
        className="flex flex-col gap-1 text-left focus-visible:outline-2 focus-visible:outline-accent-default"
      >
        <ul className="flex flex-col gap-0.5">
          {order.lines.map((l) => (
            <li
              key={l.product_id}
              className="text-body-strong text-text-primary"
            >
              {l.base_unit === "pcs"
                ? `${Number(l.planned)} × ${l.name}`
                : `${l.name}, ${quantityOf(l.planned, l.base_unit, t, language, locale)}`}
            </li>
          ))}
        </ul>
        {order.comment !== undefined && order.comment !== "" && (
          <span className="text-small text-text-secondary">
            {order.comment}
          </span>
        )}
      </button>
      {complete.error !== null && (
        <Banner tone="error">{message(complete.error)}</Banner>
      )}
      {point.edit && (
        <div className="mt-auto flex flex-col gap-2">
          {missing.length > 0 && (
            <p className="text-small text-status-missed-text">
              {fill(f.missing, { names: missing.join(", ") })}
            </p>
          )}
          <Button
            variant="primary"
            className="w-full"
            disabled={complete.isPending}
            onClick={() => complete.mutate()}
          >
            {f.complete}
          </Button>
        </div>
      )}
    </li>
  );
}

/** What is ordered for a chosen day, of the days there are orders for: each product, how much and for whom. */
function Ordered({
  orgId,
  point,
  days,
  today,
}: {
  orgId: string;
  point: SalePoint;
  /** The days something is ordered for, the earliest first. */
  days: readonly string[];
  today: string;
}) {
  const t = useT();
  const f = t.sales.inProgress.ordered;
  const locale = useLocale();
  const { language } = useLanguage();
  const [{ ordered: asked }, set] = useListView({ ordered: "" });
  // The nearest day to come; a day whose orders are all completed gives way to it.
  const day =
    days.find((d) => d === asked) ??
    days.find((d) => d >= today) ??
    days.at(-1) ??
    today;
  const plan = useQuery({
    queryKey: [...inProgressKey(orgId, point.id), "ordered", day],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/to-make",
        {
          params: {
            path: { org_id: orgId, point_id: point.id },
            query: { date: day },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const dayLabel = (d: string) =>
    new Intl.DateTimeFormat(locale, {
      weekday: "short",
      day: "numeric",
      month: "short",
      timeZone: "UTC",
    }).format(new Date(`${d}T00:00:00Z`));
  const quantity = (p: OrderedProduct) =>
    quantityOf(p.quantity, p.base_unit, t, language, locale);
  // A guest without a name is named by the type of the order.
  const forWhom = (p: OrderedProduct) =>
    p.orders.map((o, i) => (
      <span key={o.order_id}>
        {i > 0 && " · "}
        <Link
          to={
            o.customer === "point"
              ? pointOrderPath(orgId, point.id, o.order_id)
              : guestOrderPath(orgId, point.id, o.order_id)
          }
          className="text-text-primary hover:text-accent-text hover:underline"
        >
          {fill(f.order, {
            n: String(o.number),
            who:
              o.customer_point?.name ??
              o.guest_name ??
              t.sales.new.types[o.type],
            quantity: entryOf(o.quantity, p.base_unit, locale),
          })}
        </Link>
      </span>
    ));
  let body: ReactNode;
  if (plan.isError) {
    body = <ErrorPanel title={f.failed} onRetry={() => void plan.refetch()} />;
  } else if (plan.data === undefined) {
    body = <SkeletonRows rows={2} />;
  } else {
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            columns={[
              { label: f.product },
              { label: f.howMany, align: "right" },
              { label: f.forWhom },
            ]}
          >
            {plan.data.products.map((p) => (
              <TableRow key={p.product_id}>
                <TableCell>{p.name}</TableCell>
                <TableCell align="right">{quantity(p)}</TableCell>
                <TableCell>{forWhom(p)}</TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {plan.data.products.map((p) => (
            <li key={p.product_id} className="flex justify-between gap-3">
              <span className="flex flex-col">
                <span className="text-body text-text-primary">{p.name}</span>
                <span className="text-caption text-text-muted">
                  {forWhom(p)}
                </span>
              </span>
              <span className="text-body-strong text-text-primary">
                {quantity(p)}
              </span>
            </li>
          ))}
        </ul>
      </>
    );
  }
  return (
    <section
      aria-label={f.title}
      className="flex flex-col gap-3 max-md:rounded-card max-md:border max-md:border-accent-border max-md:bg-accent-subtle max-md:p-4"
    >
      <div className="flex items-center gap-4">
        <h2 className="text-h3 text-text-primary">{f.title}</h2>
        <Select
          aria-label={f.day}
          className="w-52 max-md:flex-1"
          value={day}
          onChange={(v) => set({ ordered: v })}
          options={days.map((d) => ({
            value: d,
            label: fill(f.forDay, { day: dayLabel(d) }),
          }))}
        />
      </div>
      {body}
    </section>
  );
}

/** A card of In progress: a guest's order, or one for another point. */
type Card =
  { guest: SaleOrder; point?: never } | { guest?: never; point: PointOrder };

/**
 * The cards in their order: first those without a day and those for today or before, the oldest first; then the later
 * days, the nearest first.
 */
export function inOrder(
  orders: readonly SaleOrder[],
  pointOrders: readonly PointOrder[],
  today: string,
): Card[] {
  const order = (c: Card) => c.guest ?? c.point;
  const later = (c: Card) => {
    const day = order(c).needed_on ?? "";
    return day > today ? day : "";
  };
  const keys = (c: Card) => [
    later(c),
    order(c).date,
    // The same moment reads the same whatever its zone is written as.
    new Date(order(c).created_at ?? 0).toISOString(),
    String(order(c).number).padStart(7, "0"),
  ];
  return [
    ...orders.map((guest): Card => ({ guest })),
    ...pointOrders.map((point): Card => ({ point })),
  ]
    .map((card) => ({ card, key: keys(card).join(" ") }))
    .sort((a, b) => (a.key < b.key ? -1 : a.key > b.key ? 1 : 0))
    .map((x) => x.card);
}

export function SalesInProgress({
  orgId,
  point,
  orders,
  pointOrders,
}: {
  orgId: string;
  point: SalePoint;
  orders: readonly SaleOrder[];
  pointOrders: readonly PointOrder[];
}) {
  const t = useT();
  // The point's today decides which orders are of an earlier day (#1210).
  const [today] = useState(() =>
    new Date().toLocaleDateString("sv", { timeZone: point.timezone }),
  );
  const cards = inOrder(orders, pointOrders, today);
  const days = [
    ...new Set(
      [...orders, ...pointOrders].flatMap((o) =>
        o.needed_on === undefined ? [] : [o.needed_on],
      ),
    ),
  ].sort();
  if (cards.length === 0) {
    return <EmptyState title={t.sales.inProgress.empty} help={null} />;
  }
  return (
    <div className="flex flex-col gap-4">
      {days.length > 0 && (
        <Ordered orgId={orgId} point={point} days={days} today={today} />
      )}
      <ul className="grid grid-cols-1 gap-3 md:grid-cols-[repeat(auto-fill,minmax(320px,1fr))] md:gap-5">
        {cards.map((c) =>
          c.guest !== undefined ? (
            <OrderCard
              key={c.guest.id}
              orgId={orgId}
              point={point}
              order={c.guest}
              today={today}
            />
          ) : (
            <PointOrderCard
              key={c.point.id}
              orgId={orgId}
              point={point}
              order={c.point}
            />
          ),
        )}
      </ul>
    </div>
  );
}
