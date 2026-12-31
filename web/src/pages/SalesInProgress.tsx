import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useSearchParams } from "react-router";

import type { components } from "../api/schema";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { EmptyState } from "../components/ui/EmptyState";
import { Segmented } from "../components/ui/Segmented";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { formatDay, formatTime } from "../lib/format";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { quantityOf } from "./Stock";

// In progress in Sales (#1132, the sales feature), from the mock-up "sales in progress": the guests' orders in
// progress as cards, the oldest first — an earlier day before all, saying its date. Each card shows the number,
// since when, the type, what to make with quantities, the tags and the comment, and a delivery's day and guest.
// Complete stands on the card, at once and with no question; the type changes there between On site and
// Takeaway; the order opens from the card (the `order` parameter of the address, which the order's view reads,
// #1134). Writing needs sales.edit at the point. Times, and which day is earlier, are on the point's clock (#1210).
// The order is the answer's. See
// docs/web/sales.md#in-progress.

type SaleOrder = components["schemas"]["SaleOrder"];
type SalePoint = components["schemas"]["SalePoint"];
type Kind = "on_site" | "takeaway";

/** The key of the point's orders in progress, which the tab's count reads too. */
export function inProgressKey(orgId: string, pointId: string) {
  return ["orgs", orgId, "sales", "points", pointId, "orders"];
}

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
function dayMonth(day: string, locale: string): string {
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
  // A completed delivery's shipment appears in Stock's Shipments.
  const completed = async () => {
    await refresh();
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "stock", "points", point.id, "shipments"],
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
          {earlier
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
            {[
              order.needed_on !== undefined &&
                fill(f.forDay, {
                  day: dayMonth(order.needed_on, locale),
                }),
              order.guest_name,
            ]
              .filter((x) => typeof x === "string" && x !== "")
              .join(" · ")}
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

export function SalesInProgress({
  orgId,
  point,
  orders,
}: {
  orgId: string;
  point: SalePoint;
  orders: readonly SaleOrder[];
}) {
  const t = useT();
  // The point's today decides which orders are of an earlier day (#1210).
  const [today] = useState(() =>
    new Date().toLocaleDateString("sv", { timeZone: point.timezone }),
  );
  if (orders.length === 0) {
    return <EmptyState title={t.sales.inProgress.empty} help={null} />;
  }
  return (
    <ul className="grid grid-cols-1 gap-3 md:grid-cols-[repeat(auto-fill,minmax(320px,1fr))] md:gap-5">
      {orders.map((o) => (
        <OrderCard
          key={o.id}
          orgId={orgId}
          point={point}
          order={o}
          today={today}
        />
      ))}
    </ul>
  );
}
