import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useSearchParams } from "react-router";

import type { components } from "../api/schema";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Drawer } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { formatDate, formatShortDate, formatTime } from "../lib/format";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useMoney } from "../lib/money";
import { inProgressKey, shipmentsKey } from "../lib/salesOrders";
import { ShipmentBadge } from "./SalesPointEnded";
import { quantityOf } from "./Stock";

// An order in Sales (#1134, the sales feature), from the mock-up "sales an order": opened from a card of In
// progress or a row of Completed by the `order` parameter of the address — a drawer on a desktop, a page on a
// phone. The number, the day and time, the type, who took it; a delivery's guest; the lines with their discounts;
// the total and how and when it was paid (#1376); a delivery's shipment with its status (#1368); the tags and the comment, changed there with sales.edit; its refunds with who,
// when, how the money was given back (#1364) and the reason. Refund stands while something is left to give back —
// only on a completed order, and on a delivery once its shipment has ended, as the answer's `refundable` says; it
// opens the refund (the `refund` parameter, #1135). Ship again, with sales.edit, for a delivery whose latest
// shipment was cancelled or not accepted while something is not refunded, as the answer's `ships_again` says
// (#1155). Times are on the point's clock (#1210). See docs/web/sales.md#an-order.

type SaleOrder = components["schemas"]["SaleOrder"];
type SalePoint = components["schemas"]["SalePoint"];

/** The key of one order in Sales. */
export function saleOrderKey(orgId: string, pointId: string, orderId: string) {
  return ["orgs", orgId, "sales", "points", pointId, "orders", orderId];
}

/** A chip of the tags: chosen in the accent colour. */
function TagChip({
  on,
  disabled,
  onClick,
  children,
}: {
  on: boolean;
  disabled: boolean;
  onClick: () => void;
  children: string;
}) {
  return (
    <button
      type="button"
      aria-pressed={on}
      disabled={disabled}
      onClick={onClick}
      className={`inline-flex h-8 items-center rounded-full border px-4 text-small focus-visible:outline-2 focus-visible:outline-accent-default disabled:cursor-default ${
        on
          ? "border-accent-border bg-accent-subtle text-accent-text"
          : "border-border-control bg-bg-canvas text-text-primary"
      }`}
    >
      {children}
    </button>
  );
}

function OrderBody({
  orgId,
  point,
  order,
}: {
  orgId: string;
  point: SalePoint;
  order: SaleOrder;
}) {
  const t = useT();
  const f = t.sales.order;
  const money = useMoney();
  const locale = useLocale();
  const { language } = useLanguage();
  const queryClient = useQueryClient();
  const edit = point.edit;
  const [comment, setComment] = useState(order.comment ?? "");
  const tillTags = useQuery({
    queryKey: ["orgs", orgId, "sales", "points", point.id, "tags"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points/{point_id}/tags",
        { params: { path: { org_id: orgId, point_id: point.id } } },
      );
      return (data ?? refused(response, error)).tags;
    },
    enabled: edit,
  });
  const save = useMutation({
    mutationFn: async (change: { tags: string[]; comment: string }) => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}/tags",
        {
          params: {
            path: { org_id: orgId, point_id: point.id, order_id: order.id },
          },
          body: { tag_ids: change.tags, comment: change.comment },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: (saved) => {
      queryClient.setQueryData(saleOrderKey(orgId, point.id, order.id), saved);
      void queryClient.invalidateQueries({
        queryKey: inProgressKey(orgId, point.id),
      });
      // The comment is the shipment's too, corrected there as well (#1368).
      void queryClient.invalidateQueries({
        queryKey: shipmentsKey(orgId, point.id),
      });
    },
  });
  const chosen = order.tags.map((g) => g.id);
  // The tags offered: the till's with sales.edit, and those it carries.
  const tags = [...(edit ? (tillTags.data ?? []) : []), ...order.tags].filter(
    (g, i, all) => all.findIndex((x) => x.id === g.id) === i,
  );
  const created = new Date(order.created_at);
  const when = `${formatDate(new Date(`${order.date}T00:00:00Z`), locale, "UTC")}, ${formatTime(created, locale, point.timezone)}`;
  const paidAt = new Date(order.paid_at);
  const paid = `${formatShortDate(paidAt, locale, point.timezone)}, ${formatTime(paidAt, locale, point.timezone)}`;
  const quantity = (q: string, unit: "g" | "ml" | "pcs") =>
    unit === "pcs"
      ? `× ${Number(q)}`
      : quantityOf(q, unit, t, language, locale);
  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-2">
        {order.refunded !== undefined && (
          <span>
            <Badge tone={order.refunded === "refunded" ? "neutral" : "warning"}>
              {t.sales.completed.refunded[order.refunded]}
            </Badge>
          </span>
        )}
        <p className="text-small text-text-secondary">
          {fill(f.meta, {
            type: t.sales.completed.types[order.type],
            when,
            who: order.created_by_name,
          })}
        </p>
        {order.type === "shipment" && order.guest_name !== undefined && (
          <p className="text-small text-text-secondary">
            {fill(f.guest, {
              name: order.guest_name,
              phone: order.guest_phone ?? "",
              address: order.guest_address ?? "",
            })}
          </p>
        )}
      </div>
      <ul className="flex flex-col divide-y divide-border-default border-y border-border-default">
        {order.lines.map((l) => {
          const off =
            l.discount_amount !== undefined && l.discount_amount !== ""
              ? Number(l.discount_amount)
              : 0;
          return (
            <li key={l.id} className="flex items-center gap-4 py-3">
              <div className="flex min-w-0 flex-1 flex-col">
                <span className="text-body-strong text-text-primary">
                  {l.name}
                </span>
                {l.discount_name !== undefined && l.discount_name !== "" && (
                  <span className="text-caption text-accent-text">
                    {l.discount_name}
                  </span>
                )}
              </div>
              <span className="text-small tabular-nums text-text-secondary">
                {quantity(l.quantity, l.base_unit)}
              </span>
              <span className="flex w-20 flex-col items-end">
                <span className="text-body-strong tabular-nums text-text-primary">
                  {money(l.total)}
                </span>
                {off > 0 && (
                  <s className="text-caption tabular-nums text-text-muted">
                    {money((Number(l.total) + off).toFixed(2))}
                  </s>
                )}
              </span>
            </li>
          );
        })}
        {order.type === "shipment" && order.delivery_price !== undefined && (
          <li className="flex items-center justify-between gap-4 py-3">
            <span className="text-body-strong text-text-primary">
              {f.delivery}
            </span>
            <span className="text-body-strong tabular-nums text-text-primary">
              {money(order.delivery_price)}
            </span>
          </li>
        )}
      </ul>
      <div className="flex items-baseline justify-between gap-4">
        <span className="text-body-strong text-text-primary">
          {fill(f.paid[order.payment_method], { when: paid })}
        </span>
        <span className="text-h2 tabular-nums text-text-primary">
          {money(order.total)}
        </span>
      </div>
      {order.shipment_status !== undefined && (
        <div className="flex items-center justify-between gap-4">
          <span className="text-body-strong text-text-primary">
            {f.shipment}
          </span>
          <ShipmentBadge status={order.shipment_status} guest />
        </div>
      )}
      {tags.length > 0 && (
        <div className="flex flex-col gap-2">
          <span className="text-body-strong text-text-primary">{f.tags}</span>
          <div
            role="group"
            aria-label={f.tags}
            className="flex flex-wrap gap-2"
          >
            {tags.map((g) => {
              const on = chosen.includes(g.id);
              return (
                <TagChip
                  key={g.id}
                  on={on}
                  disabled={!edit || save.isPending}
                  onClick={() =>
                    save.mutate({
                      tags: on
                        ? chosen.filter((x) => x !== g.id)
                        : [...chosen, g.id],
                      comment: comment.trim(),
                    })
                  }
                >
                  {g.name}
                </TagChip>
              );
            })}
          </div>
        </div>
      )}
      {edit ? (
        <Input
          label={f.comment}
          maxLength={500}
          value={comment}
          onChange={(e) => setComment(e.target.value)}
          onBlur={() => {
            if (comment.trim() !== (order.comment ?? "")) {
              save.mutate({ tags: chosen, comment: comment.trim() });
            }
          }}
        />
      ) : (
        order.comment !== undefined &&
        order.comment !== "" && (
          <div className="flex flex-col gap-1">
            <span className="text-body-strong text-text-primary">
              {f.comment}
            </span>
            <p className="text-body text-text-primary">{order.comment}</p>
          </div>
        )
      )}
      {save.isError && (
        <Banner tone="error" title={f.saveFailed}>
          {message(save.error)}
        </Banner>
      )}
      {order.refunds !== undefined && order.refunds.length > 0 && (
        <div className="flex flex-col gap-2">
          <h3 className="text-h3 text-text-primary">{f.refunds}</h3>
          <ul className="flex flex-col gap-2">
            {order.refunds.map((r) => (
              <li
                key={r.id}
                className="flex flex-col gap-1 rounded-small-card bg-bg-subtle px-3.5 py-3"
              >
                <span className="flex items-baseline justify-between gap-4">
                  <span className="text-body-strong text-text-primary">
                    {r.base_unit === "pcs"
                      ? fill(f.refundLine, {
                          name: r.name,
                          n: String(Number(r.quantity)),
                        })
                      : `${r.name}, ${quantityOf(r.quantity, r.base_unit, t, language, locale)}`}
                  </span>
                  {r.total !== undefined && r.total !== "" && (
                    <span className="text-body-strong tabular-nums text-status-missed-text">
                      {`\u2212${money(r.total)}`}
                    </span>
                  )}
                </span>
                <span className="text-caption text-text-secondary">
                  {[
                    formatTime(new Date(r.refunded_at), locale, point.timezone),
                    r.refunded_by_name,
                    r.method === undefined
                      ? undefined
                      : t.sales.new.payments[r.method],
                    r.reason,
                  ]
                    .filter((x) => x !== undefined && x !== "")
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

/** The order the address names, when it names one: a drawer on a desktop, a page on a phone. */
export function SaleOrderView({
  orgId,
  point,
}: {
  orgId: string;
  point: SalePoint;
}) {
  const t = useT();
  const f = t.sales.order;
  const queryClient = useQueryClient();
  const [params, setParams] = useSearchParams();
  const orderId = params.get("order") ?? "";
  const order = useQuery({
    queryKey: saleOrderKey(orgId, point.id, orderId),
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}",
        {
          params: {
            path: { org_id: orgId, point_id: point.id, order_id: orderId },
          },
        },
      );
      return data ?? refused(response, error);
    },
    enabled: orderId !== "",
  });
  // Ship again (#1155): a new ready shipment of what was not refunded.
  const again = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}/ship-again",
        {
          params: {
            path: { org_id: orgId, point_id: point.id, order_id: orderId },
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async (data) => {
      queryClient.setQueryData(saleOrderKey(orgId, point.id, orderId), data);
      // It leaves Completed and stands in Shipments again (#1368).
      await Promise.all(
        [
          shipmentsKey(orgId, point.id),
          ["orgs", orgId, "sales", "points", point.id, "completed"],
        ].map((queryKey) => queryClient.invalidateQueries({ queryKey })),
      );
    },
  });
  // While its refund is open the order stands behind it, and comes back when the refund closes (#1135).
  if (
    orderId === "" ||
    (params.has("refund") && point.edit && order.data?.refundable === true)
  ) {
    return null;
  }
  const close = () =>
    setParams((p) => {
      p.delete("order");
      return p;
    });
  const refundable = order.data?.refundable === true && point.edit;
  const shipsAgain = order.data?.ships_again === true && point.edit;
  return (
    <Drawer
      title={
        order.data === undefined
          ? fill(f.title, { n: "" }).trim()
          : fill(f.title, { n: String(order.data.number) })
      }
      onClose={close}
      {...((refundable || shipsAgain) && {
        footer: (
          <div className="flex w-full flex-col gap-2">
            {again.error !== null && (
              <Banner tone="error">{message(again.error)}</Banner>
            )}
            <div className="flex w-full gap-3">
              {shipsAgain && (
                <Button
                  className="flex-1"
                  disabled={again.isPending}
                  onClick={() => again.mutate()}
                >
                  {f.shipAgain}
                </Button>
              )}
              {refundable && (
                <Button
                  className="flex-1"
                  onClick={() =>
                    setParams((p) => {
                      p.set("refund", orderId);
                      return p;
                    })
                  }
                >
                  {f.refund}
                </Button>
              )}
            </div>
          </div>
        ),
      })}
    >
      {order.isError ? (
        <ErrorPanel title={f.failed} onRetry={() => void order.refetch()} />
      ) : order.data === undefined ? (
        <SkeletonRows rows={4} />
      ) : (
        <OrderBody
          key={order.data.id}
          orgId={orgId}
          point={point}
          order={order.data}
        />
      )}
    </Drawer>
  );
}
