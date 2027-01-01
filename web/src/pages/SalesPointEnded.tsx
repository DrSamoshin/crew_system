import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { useSearchParams } from "react-router";

import type { components } from "../api/schema";
import { Badge, type BadgeTone } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Drawer } from "../components/ui/Dialog";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import { message, refused } from "../lib/errors";
import { formatDate, formatTime } from "../lib/format";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useMoney } from "../lib/money";
import {
  requestText,
  usePointOrder,
  useRefreshPointOrders,
} from "./pointOrders";
import { PointRefundDialog } from "./SalesPointRefund";
import { quantityOf } from "./Stock";

// An order for another point once it is not open (#1367), in Shipments (#1368) and Completed of Sales: a drawer on a desktop, a page on a
// phone, opened by the `point_order` parameter of the address. For whom and the day, its request, what was sent and what
// came, its shipment with the status, the refunds, the system's for a shortage included, and with prices.view the
// material cost and the sum at internal prices. Ship again and Refund, with sales.edit, when its shipment was cancelled
// and something is not refunded: what another point received is not refunded by hand. See docs/web/sales.md#an-order
// and docs/operations/selling/refunds.md#an-order-with-a-shipment.

type Order = components["schemas"]["Order"];
type SalePoint = components["schemas"]["SalePoint"];
type Unit = components["schemas"]["OrderLine"]["base_unit"];

/** A day of the API (YYYY-MM-DD) as a date. */
function dayOf(day: string): Date {
  return new Date(`${day}T00:00:00Z`);
}

const SHIPMENT_TONES: Record<
  NonNullable<Order["shipment_status"]>,
  BadgeTone
> = {
  ready: "info",
  on_the_way: "warning",
  received: "positive",
  cancelled: "neutral",
  not_accepted: "neutral",
};

/** How a shipment stands; one that a guest received is Delivered (#1368). */
export function ShipmentBadge({
  status,
  guest = false,
}: {
  status: NonNullable<Order["shipment_status"]>;
  guest?: boolean;
}) {
  const t = useT();
  return (
    <Badge tone={SHIPMENT_TONES[status]}>
      {guest && status === "received"
        ? t.sales.completed.delivered
        : t.sales.completed.shipments[status]}
    </Badge>
  );
}

/** How an order for a point stands once it is not open: Cancelled, or Refunded or Partly refunded; else nothing. */
function PointOrderBadge({ order: o }: { order: Order }) {
  const t = useT();
  if (o.status === "cancelled") {
    return <Badge>{t.sales.completed.cancelled}</Badge>;
  }
  return o.refunded === undefined ? null : (
    <Badge tone={o.refunded === "refunded" ? "neutral" : "warning"}>
      {t.sales.completed.refunded[o.refunded]}
    </Badge>
  );
}

/** What a row of Completed says of an order for a point: Cancelled, or how its shipment ended and how far it is refunded. */
export function PointOrderBadges({ order: o }: { order: Order }) {
  return (
    <span className="flex flex-wrap gap-1">
      {o.shipment_status !== undefined && (
        <ShipmentBadge status={o.shipment_status} />
      )}
      <PointOrderBadge order={o} />
    </span>
  );
}

/** The order for a point that the address of Shipments or Completed names (`point_order`): a drawer, a page on a phone. */
export function PointOrderView({
  orgId,
  point,
}: {
  orgId: string;
  point: SalePoint;
}) {
  const t = useT();
  const f = t.sales.pointOrder;
  const [params, setParams] = useSearchParams();
  const orderId = params.get("point_order") ?? "";
  const order = usePointOrder(orgId, point.id, orderId);
  const refresh = useRefreshPointOrders(orgId, point.id);
  const [refunding, setRefunding] = useState(false);
  const again = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/ship-again",
        {
          params: {
            path: { org_id: orgId, point_id: point.id, order_id: orderId },
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: refresh,
  });
  if (orderId === "") {
    return null;
  }
  const o = order.data;
  // Its shipment was cancelled and something is not refunded: shipped again, or refunded. What another point received
  // is not refunded by hand.
  const loose =
    point.edit &&
    o?.status === "completed" &&
    o.refunded !== "refunded" &&
    (o.shipment_status === "cancelled" || o.shipment_status === "not_accepted");
  if (refunding && loose) {
    return (
      <PointRefundDialog
        orgId={orgId}
        pointId={point.id}
        order={o}
        onClose={() => setRefunding(false)}
        onDone={async () => {
          await refresh();
          setRefunding(false);
        }}
      />
    );
  }
  return (
    <Drawer
      title={
        o === undefined
          ? fill(t.sales.order.title, { n: "" }).trim()
          : fill(t.sales.order.title, { n: String(o.number) })
      }
      onClose={() =>
        setParams((p) => {
          p.delete("point_order");
          return p;
        })
      }
      {...(loose && {
        footer: (
          <div className="flex w-full flex-col gap-2">
            {again.error !== null && (
              <Banner tone="error">{message(again.error)}</Banner>
            )}
            <div className="flex w-full gap-3">
              <Button
                className="flex-1"
                disabled={again.isPending}
                onClick={() => again.mutate()}
              >
                {t.sales.order.shipAgain}
              </Button>
              <Button className="flex-1" onClick={() => setRefunding(true)}>
                {t.sales.order.refund}
              </Button>
            </div>
          </div>
        ),
      })}
    >
      {order.isError ? (
        <ErrorPanel
          title={t.sales.order.failed}
          onRetry={() => void order.refetch()}
        />
      ) : o === undefined ? (
        <SkeletonRows rows={4} />
      ) : (
        <EndedOrder point={point} order={o} f={f} />
      )}
    </Drawer>
  );
}

/** A completed order for a point, or one cancelled while it was open. */
function EndedOrder({
  point,
  order: o,
  f,
}: {
  point: SalePoint;
  order: Order;
  f: Dictionary["sales"]["pointOrder"];
}) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  const created =
    o.created_at === undefined ? undefined : new Date(o.created_at);
  const day = formatDate(dayOf(o.date), locale, "UTC");
  const shipped = o.shipped ?? [];
  const came = shipped.some((l) => l.came !== undefined);
  const refunds = o.refunds ?? [];
  const row = (label: string, value: string) => (
    <div className="flex items-baseline justify-between gap-4">
      <dt className="text-body text-text-secondary">{label}</dt>
      <dd className="text-body-strong tabular-nums text-text-primary">
        {value}
      </dd>
    </div>
  );
  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-2">
        {(o.status === "cancelled" || o.refunded !== undefined) && (
          <span>
            <PointOrderBadge order={o} />
          </span>
        )}
        <p className="text-small text-text-secondary">
          {fill(t.sales.order.meta, {
            type: fill(t.sales.completed.forPoint, {
              who: o.customer_point_name ?? "",
            }),
            when:
              created === undefined
                ? day
                : `${day}, ${formatTime(created, locale, point.timezone)}`,
            who: o.created_by_name,
          })}
        </p>
        {o.needed_on !== undefined && (
          <p className="text-small text-text-secondary">
            {[
              fill(f.forDay, {
                day: formatDate(dayOf(o.needed_on), locale, "UTC"),
              }),
              requestText(o, f),
            ]
              .filter((x) => x !== undefined)
              .join(" · ")}
          </p>
        )}
      </div>
      {shipped.length > 0 ? (
        <Table
          columns={[
            { label: f.product },
            { label: f.sent, align: "right" },
            ...(came ? [{ label: f.came, align: "right" as const }] : []),
          ]}
        >
          {shipped.map((l) => (
            <TableRow key={l.product_id}>
              <TableCell>{l.name}</TableCell>
              <TableCell align="right">
                {quantity(l.sent, l.base_unit)}
              </TableCell>
              {came && (
                <TableCell align="right">
                  {l.came === undefined ? "" : quantity(l.came, l.base_unit)}
                </TableCell>
              )}
            </TableRow>
          ))}
        </Table>
      ) : (
        <Table
          columns={[
            { label: f.product },
            { label: f.inTheOrder, align: "right" },
          ]}
        >
          {o.lines.map((l) => (
            <TableRow key={l.product_id}>
              <TableCell>{l.name}</TableCell>
              <TableCell align="right">
                {quantity(l.planned, l.base_unit)}
              </TableCell>
            </TableRow>
          ))}
        </Table>
      )}
      {o.shipment_status !== undefined && (
        <div className="flex items-center justify-between gap-4">
          <span className="text-body-strong text-text-primary">
            {f.shipment}
          </span>
          <ShipmentBadge status={o.shipment_status} />
        </div>
      )}
      {(o.cost !== undefined || o.brings !== undefined) && (
        <dl className="flex flex-col gap-2">
          {o.cost !== undefined && row(f.cost, money(o.cost))}
          {o.brings !== undefined && row(f.internal, money(o.brings))}
        </dl>
      )}
      {o.comment !== undefined && o.comment !== "" && (
        <div className="flex flex-col gap-1">
          <span className="text-body-strong text-text-primary">
            {t.sales.order.comment}
          </span>
          <p className="text-body text-text-primary">{o.comment}</p>
        </div>
      )}
      {refunds.length > 0 && (
        <div className="flex flex-col gap-2">
          <h3 className="text-h3 text-text-primary">{t.sales.order.refunds}</h3>
          <ul className="flex flex-col gap-2">
            {refunds.map((r) => (
              <li
                key={r.id}
                className="flex flex-col gap-1 rounded-small-card bg-bg-subtle px-3.5 py-3"
              >
                <span className="flex items-baseline justify-between gap-4">
                  <span className="text-body-strong text-text-primary">
                    {`${r.name}, ${quantity(r.quantity, r.base_unit)}`}
                  </span>
                  {r.total !== undefined && (
                    <span className="text-body-strong tabular-nums text-status-missed-text">
                      {`\u2212${money(r.total)}`}
                    </span>
                  )}
                </span>
                <span className="text-caption text-text-secondary">
                  {[
                    formatDate(dayOf(r.date), locale, "UTC"),
                    r.refunded_at === undefined
                      ? undefined
                      : formatTime(
                          new Date(r.refunded_at),
                          locale,
                          point.timezone,
                        ),
                    r.refunded_by_name,
                    r.back_in_stock
                      ? t.sales.refund.backInStock
                      : t.sales.refund.lost,
                    r.reason,
                  ]
                    .filter((x) => x !== undefined)
                    .join(" · ")}
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
