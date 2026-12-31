import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, X } from "lucide-react";
import { useState } from "react";
import { Link, useLocation } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Badge, type BadgeTone } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { BlocksPage } from "../components/ui/BlocksPage";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { PinnedAction } from "../components/ui/PinnedAction";
import { Segmented } from "../components/ui/Segmented";
import { named, Select } from "../components/ui/Select";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { formatDate } from "../lib/format";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { backToList } from "../lib/listView";
import { useMoney } from "../lib/money";
import { useIsPhone } from "../lib/phone";
import {
  decimalOf,
  quantityOf,
  useSalesInStock,
  useStockPoints,
} from "./Stock";
import { entryOf, entryUnit } from "./StockCounts";

// An order to ship on the Orders tab (#930, the shipments feature), built from the mock-ups "stock order for
// a request": its type and for whom at the top, changed while it is open; each line what was asked when it
// came from a request, the quantity, how much is from stock and what is left to make — or, of a product
// without a recipe, missing, to buy; what leaves stock to make the rest, the short first in red; what it
// brings; Complete, disabled with the reason while something is missing; a completed one names its shipment.
// Completing a guest's order asks how it was paid, with the sum (#816). A completed one has Ship again
// when its shipment was cancelled or not accepted, and Refund once its shipment has ended — not when another
// point received it — and lists its refunds, the system's for a shortage included (#932).
// See docs/web/stock.md#orders and docs/operations/selling/refunds.md.

type Order = components["schemas"]["Order"];
type OrderLine = components["schemas"]["OrderLine"];
type Unit = OrderLine["base_unit"];
type Draft = { product: string; quantity: string; fromStock: string };

const TONES: Record<Order["status"], BadgeTone> = {
  open: "info",
  completed: "positive",
  cancelled: "neutral",
};

/** A day of the API (YYYY-MM-DD) as a date. */
function dayOf(day: string): Date {
  return new Date(`${day}T00:00:00Z`);
}

/** A typed decimal, with a comma as a point. */
function typed(v: string): string {
  return v.trim().replace(",", ".");
}

export function ShipOrder({
  orgId,
  pointId,
  order: o,
  edits,
  prices,
  reload,
}: {
  orgId: string;
  pointId: string;
  order: Order;
  edits: boolean;
  prices: boolean;
  reload: () => Promise<unknown>;
}) {
  const t = useT();
  const s = t.stock.orders.ship;
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const queryClient = useQueryClient();
  const points = useStockPoints(orgId);
  const [drafts, setDrafts] = useState<Draft[] | undefined>(undefined);
  const [cancelling, setCancelling] = useState(false);
  const [adding, setAdding] = useState(false);
  const phone = useIsPhone();
  // The stock cards a line may be added from, only while the order can be changed.
  const cards = useQuery({
    queryKey: ["orgs", orgId, "stock", "directory"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/directory",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
    enabled: edits && o.status === "open",
  });
  const isOpen = o.status === "open";
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  const lines: Draft[] =
    drafts ??
    o.lines.map((l) => ({
      product: l.product_id,
      quantity: entryOf(l.planned, l.base_unit, locale),
      fromStock: entryOf(l.from_stock ?? "0", l.base_unit, locale),
    }));
  const lineOf = (product: string) =>
    o.lines.find((l) => l.product_id === product);
  const cardOf = (product: string) =>
    (cards.data?.cards ?? []).find((c) => c.id === product);
  const unitOf = (product: string): Unit =>
    lineOf(product)?.base_unit ?? cardOf(product)?.base_unit ?? "pcs";
  const nameOf = (product: string) =>
    lineOf(product)?.name ?? cardOf(product)?.name ?? "";
  const who = o.customer_point_name ?? o.guest_name ?? "";
  const point = (points.data ?? []).find((p) => p.id === pointId);
  const pointName = point?.name ?? "";
  // The types of those the point works with: To stock only where the point works to stock.
  const types = point?.to_stock === true;
  // The other open points that take goods, for whom it may be; not those opened for Limits alone (#1233).
  const others = (points.data ?? []).filter(
    (p) => p.id !== pointId && (p.stock || p.inventory),
  );

  const change = useMutation({
    mutationFn: async (to: {
      type?: "shipment" | "to_stock";
      customerPointId?: string;
      lines?: Draft[];
    }) => {
      const kind = to.type ?? "shipment";
      const body = {
        type: kind,
        lines: (to.lines ?? lines).map((d) => {
          const unit = entryUnit(unitOf(d.product));
          return kind === "to_stock"
            ? { product_id: d.product, quantity: typed(d.quantity), unit }
            : {
                product_id: d.product,
                quantity: typed(d.quantity),
                unit,
                from_stock: typed(d.fromStock),
              };
        }),
        ...(kind === "shipment" && {
          needed_on: o.needed_on,
          comment: o.comment,
          ...(o.customer === "guest"
            ? {
                guest: {
                  name: o.guest_name ?? "",
                  phone: o.guest_phone ?? "",
                  address: o.guest_address ?? "",
                  delivery_price: o.delivery_price ?? "0",
                },
              }
            : { customer_point_id: to.customerPointId ?? o.customer_point_id }),
        }),
      };
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, order_id: o.id },
          },
          body,
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      setDrafts(undefined);
      await reload();
    },
  });
  const complete = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/complete",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, order_id: o.id },
          },
          body: {},
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: reload,
  });
  const cancel = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/cancel",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, order_id: o.id },
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      setCancelling(false);
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "stock", "points", pointId],
      });
    },
  });

  const missing = o.lines.filter((l) => Number(l.missing ?? "0") > 0);
  const short = o.ingredients.filter((i) => i.short);
  const toMake = o.lines.filter((l) => Number(l.to_make ?? "0") > 0);
  const dirty = drafts !== undefined;
  const valid = lines.every(
    (d) =>
      d.product !== "" &&
      decimalOf(d.quantity, 4) !== undefined &&
      Number(typed(d.quantity)) > 0 &&
      decimalOf(d.fromStock, 4) !== undefined,
  );
  // Completing a guest's order asks how it was paid: #816.
  const completes = edits && isOpen;
  const [paying, setPaying] = useState(false);
  const [refunding, setRefunding] = useState(false);
  // Ship again and Refund (#932), while something is not refunded.
  const ended =
    o.shipment_status === "cancelled" || o.shipment_status === "not_accepted";
  const notWhole = o.status === "completed" && o.refunded !== "refunded";
  // With the sales feature a guest's delivery is shipped again and refunded in Sales, not here (#1136).
  const inSales = useSalesInStock() && o.customer === "guest";
  const shipsAgain = edits && notWhole && ended && !inSales;
  const refundable =
    edits &&
    notWhole &&
    !inSales &&
    (ended || (o.shipment_status === "received" && o.customer === "guest"));
  const again = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/ship-again",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, order_id: o.id },
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: reload,
  });
  // A new order whose completion was refused comes here with the reason (#816).
  const refusedOnOpening = (useLocation().state as { refused?: string } | null)
    ?.refused;
  // A guest's order asks how it was paid; one for a point asks nothing more (#816).
  const finish = () =>
    o.customer === "guest" ? setPaying(true) : complete.mutate();
  const reason =
    missing.length > 0
      ? fill(s.missingReason, { names: missing.map((l) => l.name).join(", ") })
      : dirty
        ? s.saveFirst
        : undefined;
  const set = (i: number, field: "quantity" | "fromStock", v: string) =>
    setDrafts(lines.map((d, j) => (j === i ? { ...d, [field]: v } : d)));
  const remove = (i: number) => setDrafts(lines.filter((_, j) => j !== i));
  const offered = (cards.data?.cards ?? []).filter(
    (c) => !lines.some((d) => d.product === c.id),
  );
  const add = (product: string) => {
    setDrafts([...lines, { product, quantity: "", fromStock: "0" }]);
    setAdding(false);
  };
  const left = (l: OrderLine | undefined) => {
    if (l === undefined) {
      return "";
    }
    if (Number(l.missing ?? "0") > 0) {
      return (
        <span className="text-status-missed-text">
          {fill(s.toBuy, {
            quantity: quantity(l.missing ?? "0", l.base_unit),
          })}
        </span>
      );
    }
    if (Number(l.to_make ?? "0") > 0) {
      return (
        <span className="text-body-strong">
          {quantity(l.to_make ?? "0", l.base_unit)}
        </span>
      );
    }
    return <span className="text-status-positive-text">{s.allInStock}</span>;
  };
  // The cost of one kilogram, litre or piece of each line.
  const perUnit = o.lines.flatMap((l) =>
    l.unit_cost === undefined
      ? []
      : [
          fill(s.perUnit, {
            name: l.name,
            cost: money(l.unit_cost),
            unit: t.stock.orders.ship.units[l.base_unit],
          }),
        ],
  );
  const brings = () => {
    if (o.brings === undefined) {
      return undefined;
    }
    const what = o.lines
      .map((l) => `${quantity(l.planned, l.base_unit)} ${l.name}`)
      .join(", ");
    if (!isOpen) {
      return fill(s.brought, { sum: money(o.brings) });
    }
    return fill(o.customer === "guest" ? s.bringsGuest : s.brings, {
      sum: money(o.brings),
      what,
    });
  };

  const back = (
    <Link
      {...backToList(`/orgs/${orgId}/points/${pointId}/orders`)}
      className="inline-flex items-center gap-1 self-start text-small text-accent-text"
    >
      <Icon icon={ChevronLeft} />
      {t.stock.orders.detail.back}
    </Link>
  );

  // On a phone the actions stay at the bottom.
  const pinned = (edits && isOpen) || refundable || shipsAgain;
  // Refund and Ship again, of a completed order.
  const later = (large: boolean) => (
    <>
      {refundable && (
        <Button large={large} onClick={() => setRefunding(true)}>
          {s.refund}
        </Button>
      )}
      {shipsAgain && (
        <Button
          variant="primary"
          large={large}
          disabled={again.isPending}
          onClick={() => again.mutate()}
        >
          {s.shipAgain}
        </Button>
      )}
    </>
  );

  return (
    <BlocksPage
      className={`flex flex-col gap-6 ${pinned ? "max-md:pb-36" : ""}`}
    >
      <div className="flex items-start justify-between gap-4 max-md:flex-col">
        <div className="flex flex-col gap-1">
          {back}
          <h1 className="flex items-center gap-3 text-h1 text-text-primary">
            {fill(s.title, { number: String(o.number), who })}
            <OrderBadge order={o} />
          </h1>
          <p className="text-small text-text-secondary">
            {fill(o.request_id === undefined ? s.subtitle : s.subtitleRequest, {
              point: pointName,
              day:
                o.needed_on === undefined
                  ? ""
                  : formatDate(dayOf(o.needed_on), locale, "UTC"),
            })}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          {edits && isOpen && (
            <Button
              variant="secondary"
              className="max-md:hidden"
              onClick={() => setCancelling(true)}
            >
              {s.cancel}
            </Button>
          )}
          {edits && isOpen && types && (
            <Select
              aria-label={s.type}
              className="w-40"
              value="shipment"
              disabled={change.isPending}
              onChange={(v) => change.mutate({ type: v as "to_stock" })}
              options={(["shipment", "to_stock"] as const).map((k) => ({
                value: k,
                label: s.types[k],
              }))}
            />
          )}
          {edits && isOpen && o.customer === "point" && (
            <Select
              aria-label={s.forWhom}
              className="w-40"
              value={o.customer_point_id ?? ""}
              disabled={change.isPending}
              onChange={(v) => change.mutate({ customerPointId: v })}
              search
              options={named(others)}
            />
          )}
          {completes && (
            <Button
              variant="primary"
              className="max-md:hidden"
              disabled={reason !== undefined || complete.isPending}
              onClick={finish}
            >
              {s.complete}
            </Button>
          )}
          {!phone && later(false)}
        </div>
      </div>
      {completes && reason !== undefined && (
        <p className="text-small text-status-missed-text">{reason}</p>
      )}
      {refusedOnOpening !== undefined && complete.error === null && (
        <Banner tone="error">{refusedOnOpening}</Banner>
      )}
      {[change.error, complete.error, again.error].map(
        (e, i) =>
          e !== null && (
            <Banner key={i} tone="error">
              {message(e)}
            </Banner>
          ),
      )}
      {!isOpen && o.shipment_status !== undefined && (
        <Banner tone="info">
          {fill(s.shipment, {
            who,
            status: t.stock.requests.shipmentStatuses[o.shipment_status],
          })}
        </Banner>
      )}

      <div className="flex flex-col gap-3">
        <h2 className="text-h3 text-text-primary">{s.whatIsInTheOrder}</h2>
        <div className="max-md:hidden">
          <Table
            scrolls
            columns={[
              { label: t.stock.orders.detail.product },
              { label: s.asked, align: "right" },
              { label: s.inTheOrder, align: "right" },
              { label: s.fromStock, align: "right" },
              { label: s.toMake, align: "right" },
              ...(edits && isOpen ? [{ label: "" }] : []),
            ]}
          >
            {lines.map((d, i) => {
              const l = lineOf(d.product);
              const unit = unitOf(d.product);
              const field = (
                which: "quantity" | "fromStock",
                label: string,
              ) => (
                <input
                  aria-label={fill(label, { name: nameOf(d.product) })}
                  inputMode="decimal"
                  maxLength={20}
                  className="h-9 w-28 rounded-control border border-border-default bg-bg-canvas px-3 text-right text-body tabular-nums"
                  value={d[which]}
                  onChange={(e) => set(i, which, e.target.value)}
                />
              );
              return (
                <TableRow key={d.product}>
                  <TableCell>{nameOf(d.product)}</TableCell>
                  <TableCell align="right">
                    {l?.asked === undefined ? "" : quantity(l.asked, unit)}
                  </TableCell>
                  <TableCell align="right">
                    {edits && isOpen
                      ? field("quantity", s.quantityLabel)
                      : l === undefined
                        ? ""
                        : quantity(l.planned, unit)}
                  </TableCell>
                  <TableCell align="right">
                    {edits && isOpen
                      ? field("fromStock", s.fromStockLabel)
                      : quantity(l?.from_stock ?? "0", unit)}
                  </TableCell>
                  <TableCell align="right">{left(l)}</TableCell>
                  {edits && isOpen && (
                    <TableCell align="right">
                      {lines.length > 1 && (
                        <button
                          type="button"
                          aria-label={fill(s.remove, {
                            name: nameOf(d.product),
                          })}
                          className="text-text-muted hover:text-text-primary"
                          onClick={() => remove(i)}
                        >
                          <Icon icon={X} />
                        </button>
                      )}
                    </TableCell>
                  )}
                </TableRow>
              );
            })}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {lines.map((d, i) => {
            const l = lineOf(d.product);
            const unit = unitOf(d.product);
            return (
              <li
                key={d.product}
                className="flex flex-col gap-3 rounded-card border border-border-default bg-bg-canvas p-4"
              >
                <span className="flex justify-between gap-3">
                  <span className="text-body-strong text-text-primary">
                    {nameOf(d.product)}
                  </span>
                  {l?.asked !== undefined && (
                    <span className="text-caption text-text-muted">
                      {fill(s.askedLine, { quantity: quantity(l.asked, unit) })}
                    </span>
                  )}
                </span>
                <span className="grid grid-cols-3 items-end gap-3">
                  {(["quantity", "fromStock"] as const).map((which) => (
                    <label key={which} className="flex flex-col gap-1">
                      <span className="text-caption text-text-muted">
                        {which === "quantity" ? s.inTheOrder : s.fromStock}
                      </span>
                      {edits && isOpen ? (
                        <input
                          inputMode="decimal"
                          maxLength={20}
                          className="h-11 rounded-control border border-border-default bg-bg-canvas px-3 text-right text-body tabular-nums"
                          value={d[which]}
                          onChange={(e) => set(i, which, e.target.value)}
                        />
                      ) : (
                        <span className="text-body tabular-nums">
                          {which === "quantity"
                            ? quantity(l?.planned ?? "0", unit)
                            : quantity(l?.from_stock ?? "0", unit)}
                        </span>
                      )}
                    </label>
                  ))}
                  <span className="flex flex-col items-end gap-1">
                    <span className="text-caption text-text-muted">
                      {s.toMake}
                    </span>
                    <span className="flex h-11 items-center">{left(l)}</span>
                  </span>
                </span>
              </li>
            );
          })}
        </ul>
        {edits &&
          isOpen &&
          (adding ? (
            <Select
              aria-label={s.addProduct}
              className="w-62"
              placeholder={t.stock.orders.form.choose}
              value=""
              onChange={add}
              search
              options={named(offered)}
            />
          ) : (
            <button
              type="button"
              className="self-start text-small text-accent-text"
              onClick={() => setAdding(true)}
            >
              {s.addProduct}
            </button>
          ))}
        <div className="flex items-center justify-between gap-3 max-md:flex-col max-md:items-start">
          {edits && isOpen && dirty ? (
            <div className="flex gap-3">
              <Button
                onClick={() => {
                  setDrafts(undefined);
                  setAdding(false);
                }}
              >
                {s.discard}
              </Button>
              <Button
                variant="primary"
                disabled={!valid || change.isPending}
                onClick={() => change.mutate({ lines })}
              >
                {s.save}
              </Button>
            </div>
          ) : (
            <span />
          )}
          {isOpen && (
            <p className="text-caption text-text-muted">{s.reserved}</p>
          )}
        </div>
      </div>

      {(isOpen ? toMake.length > 0 : o.status === "completed") &&
        o.ingredients.length > 0 && (
          <div className="flex flex-col gap-3">
            <h2 className="text-h3 text-text-primary">
              {isOpen ? s.leavesToMake : s.left}
            </h2>
            <div className="max-md:hidden">
              <Table
                scrolls
                total={
                  prices && o.cost !== undefined ? (
                    <>
                      <td className="px-4 text-body-strong">
                        {t.stock.orders.detail.total}
                      </td>
                      <td colSpan={isOpen ? 3 : 1} />
                      <td className="px-4 text-right text-body-strong tabular-nums">
                        {money(o.cost)}
                      </td>
                    </>
                  ) : undefined
                }
                columns={[
                  { label: t.stock.orders.detail.ingredient },
                  { label: t.stock.orders.detail.leaves, align: "right" },
                  ...(isOpen
                    ? [
                        {
                          label: t.stock.orders.detail.onHand,
                          align: "right" as const,
                        },
                        {
                          label: t.stock.orders.detail.stays,
                          align: "right" as const,
                        },
                      ]
                    : []),
                  ...(prices
                    ? [
                        {
                          label: t.stock.orders.detail.cost,
                          align: "right" as const,
                        },
                      ]
                    : []),
                ]}
              >
                {[...short, ...o.ingredients.filter((i) => !i.short)].map(
                  (i) => {
                    const red = (text: string) =>
                      i.short ? (
                        <span className="text-status-missed-text">{text}</span>
                      ) : (
                        text
                      );
                    return (
                      <TableRow key={i.product_id}>
                        <TableCell>{i.name}</TableCell>
                        <TableCell align="right">
                          {quantity(i.leaves, i.base_unit)}
                        </TableCell>
                        {isOpen && (
                          <>
                            <TableCell align="right">
                              {red(quantity(i.on_hand ?? "0", i.base_unit))}
                            </TableCell>
                            <TableCell align="right">
                              {red(quantity(i.stays ?? "0", i.base_unit))}
                            </TableCell>
                          </>
                        )}
                        {prices && (
                          <TableCell align="right">
                            {i.cost === undefined ? "" : money(i.cost)}
                          </TableCell>
                        )}
                      </TableRow>
                    );
                  },
                )}
              </Table>
            </div>
            <ul className="flex flex-col divide-y divide-border-default rounded-card border border-border-default bg-bg-canvas px-4 md:hidden">
              {[...short, ...o.ingredients.filter((i) => !i.short)].map((i) => (
                <li
                  key={i.product_id}
                  className="grid grid-cols-3 items-center gap-3 py-3 text-body"
                >
                  <span className="text-text-primary">{i.name}</span>
                  <span className="text-right tabular-nums">
                    {quantity(i.leaves, i.base_unit)}
                  </span>
                  <span
                    className={`text-right text-caption ${i.short ? "text-status-missed-text" : "text-text-muted"}`}
                  >
                    {!isOpen
                      ? prices && i.cost !== undefined
                        ? money(i.cost)
                        : ""
                      : i.short
                        ? s.short
                        : fill(s.stays, {
                            quantity: quantity(i.stays ?? "0", i.base_unit),
                          })}
                  </span>
                </li>
              ))}
            </ul>
            {prices && perUnit.length > 0 && (
              <p className="text-small text-text-secondary">
                {[
                  ...(o.cost === undefined
                    ? []
                    : [fill(t.stock.orders.ship.cost, { sum: money(o.cost) })]),
                  ...perUnit,
                ].join(" \u00b7 ")}
              </p>
            )}
            {isOpen && short.length > 0 && (
              <Banner tone="warning">
                {fill(
                  pluralText(
                    language,
                    short.length,
                    t.stock.orders.detail.short,
                  ),
                  { names: short.map((i) => i.name).join(", ") },
                )}
              </Banner>
            )}
            {prices && o.unpriced.length > 0 && (
              <Banner tone="info">
                {fill(t.stock.orders.detail.unpriced, {
                  names: o.unpriced.map((n) => n.name).join(", "),
                })}
              </Banner>
            )}
          </div>
        )}

      {brings() !== undefined && <Banner tone="info">{brings()}</Banner>}

      {((o.refunds ?? []).length > 0 ||
        o.delivery_refunded_on !== undefined) && (
        <div className="flex flex-col gap-3">
          <h2 className="text-h3 text-text-primary">{s.refundsTitle}</h2>
          {(o.refunds ?? []).length > 0 && (
            <Table
              scrolls
              columns={[
                { label: s.refundDay },
                { label: t.stock.orders.detail.product },
                { label: s.refundQuantity, align: "right" },
                { label: s.refundGoods },
                { label: s.refundSum, align: "right" },
              ]}
            >
              {(o.refunds ?? []).map((r) => (
                <TableRow key={r.id}>
                  <TableCell>
                    {formatDate(dayOf(r.date), locale, "UTC")}
                  </TableCell>
                  <TableCell>{r.name}</TableCell>
                  <TableCell align="right">
                    {quantity(r.quantity, r.base_unit)}
                  </TableCell>
                  <TableCell>
                    {r.back_in_stock ? s.backInStock : s.lost}
                  </TableCell>
                  <TableCell align="right">
                    {r.total === undefined ? "" : money(r.total)}
                  </TableCell>
                </TableRow>
              ))}
            </Table>
          )}
          {o.delivery_refunded_on !== undefined && (
            <p className="text-small text-text-secondary">
              {fill(s.deliveryRefunded, {
                day: formatDate(dayOf(o.delivery_refunded_on), locale, "UTC"),
              })}
            </p>
          )}
        </div>
      )}

      {edits && isOpen && (
        <PinnedAction>
          <div className="flex flex-col gap-3">
            {completes && (
              <Button
                variant="primary"
                large
                className="w-full"
                disabled={reason !== undefined || complete.isPending}
                onClick={finish}
              >
                {s.complete}
              </Button>
            )}
            <Button
              large
              className="w-full"
              onClick={() => setCancelling(true)}
            >
              {s.cancel}
            </Button>
          </div>
        </PinnedAction>
      )}
      {phone && (refundable || shipsAgain) && (
        <PinnedAction>
          <div className="flex flex-col-reverse gap-3">{later(true)}</div>
        </PinnedAction>
      )}

      {refunding && (
        <RefundDialog
          orgId={orgId}
          pointId={pointId}
          order={o}
          onClose={() => setRefunding(false)}
          onDone={async () => {
            setRefunding(false);
            await reload();
          }}
        />
      )}
      {paying && (
        <CompleteGuestDialog
          orgId={orgId}
          pointId={pointId}
          order={o}
          onClose={() => setPaying(false)}
          onDone={async () => {
            setPaying(false);
            await reload();
          }}
        />
      )}
      {cancelling && (
        <Modal
          kind="confirm"
          title={fill(t.stock.orders.detail.cancelTitle, {
            number: String(o.number),
          })}
          onClose={() => setCancelling(false)}
          footer={
            <>
              <Button onClick={() => setCancelling(false)}>
                {t.stock.orders.detail.keep}
              </Button>
              <Button
                variant="danger"
                disabled={cancel.isPending}
                onClick={() => cancel.mutate()}
              >
                {t.stock.orders.detail.cancelConfirm}
              </Button>
            </>
          }
        >
          <div className="flex flex-col gap-3">
            <p className="text-body text-text-secondary">{s.cancelText}</p>
            {cancel.error !== null && (
              <Banner tone="error">{message(cancel.error)}</Banner>
            )}
          </div>
        </Modal>
      )}
    </BlocksPage>
  );
}

/**
 * Complete a guest's order (#816): the goods, the delivery price and what is to pay, and how it was paid —
 * cash, card or transfer. The goods leave stock and the shipment is ready to go. See
 * docs/web/stock.md#orders and docs/operations/selling/order.md#payment.
 */
export function CompleteGuestDialog({
  orgId,
  pointId,
  order: o,
  onClose,
  onDone,
}: {
  orgId: string;
  pointId: string;
  order: Order;
  onClose: () => void;
  onDone: () => void | Promise<void>;
}) {
  const t = useT();
  const c = t.stock.orders.completeGuest;
  const money = useMoney();
  const [method, setMethod] = useState<"" | "cash" | "card" | "transfer">("");
  const locale = useLocale();
  const plain = (v: string | undefined) =>
    v === undefined
      ? undefined
      : new Intl.NumberFormat(locale, {
          minimumFractionDigits: 2,
          maximumFractionDigits: 2,
        }).format(Number(v));
  const delivery = o.delivery_price ?? "0";
  const toPay = o.brings;
  const goods =
    toPay === undefined
      ? undefined
      : (
          (Math.round(Number(toPay) * 100) -
            Math.round(Number(delivery) * 100)) /
          100
        ).toFixed(2);
  const complete = useMutation({
    mutationFn: async () => {
      if (method === "") {
        return undefined;
      }
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/complete",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, order_id: o.id },
          },
          body: { payment_method: method },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: onDone,
  });
  const row = (label: string, value: string | undefined) => (
    <div className="flex justify-between text-body text-text-primary">
      <span>{label}</span>
      <span className="tabular-nums">{value ?? ""}</span>
    </div>
  );
  return (
    <Modal
      title={c.title}
      context={fill(t.stock.orders.ship.title, {
        number: String(o.number),
        who: o.guest_name ?? "",
      })}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {c.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            disabled={method === "" || complete.isPending}
            onClick={() => complete.mutate()}
          >
            {c.complete}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <div className="flex flex-col gap-2">
          {row(c.goods, plain(goods))}
          {row(c.delivery, plain(delivery))}
        </div>
        <div className="flex justify-between border-t border-border-default pt-3 text-h3 text-text-primary">
          <span>{c.toPay}</span>
          <span className="tabular-nums">{money(toPay)}</span>
        </div>
        <span className="text-small font-semibold text-text-primary">
          {c.how}
        </span>
        <div className="-mt-2 *:w-full *:*:flex-1">
          <Segmented
            label={c.how}
            options={[
              { value: "cash", label: c.methods.cash },
              { value: "card", label: c.methods.card },
              { value: "transfer", label: c.methods.transfer },
            ]}
            value={method}
            onChange={setMethod}
          />
        </div>
        <Banner tone="info">{c.ready}</Banner>
        {complete.error !== null && (
          <Banner tone="error">{message(complete.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/**
 * Refund (#932): for each line how many of what is not refunded yet, and Lost — the default — or Back in
 * stock; for a guest also the delivery price, whole, while not given back. No reason is asked. It says what
 * is given back and that the money itself is returned outside the system. See
 * docs/operations/selling/refunds.md#any-completed-order-whole-or-in-part.
 */
function RefundDialog({
  orgId,
  pointId,
  order: o,
  onClose,
  onDone,
}: {
  orgId: string;
  pointId: string;
  order: Order;
  onClose: () => void;
  onDone: () => void | Promise<void>;
}) {
  const t = useT();
  const r = t.stock.orders.refund;
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const plain = (v: number) =>
    new Intl.NumberFormat(locale, {
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(v);
  // What is left of each line: the answer's lines are already less what was refunded, their totals too.
  const leftOf = (l: OrderLine) => Number(l.planned);
  const lines = o.lines.filter((l) => leftOf(l) > 0);
  const [back, setBack] = useState<string[]>(
    lines.map((l) => entryOf(l.planned, l.base_unit, locale)),
  );
  const [stock, setStock] = useState<boolean[]>(lines.map(() => false));
  const deliveryLeft =
    o.customer === "guest" &&
    o.delivery_refunded_on === undefined &&
    Number(o.delivery_price ?? "0") > 0;
  const [delivery, setDelivery] = useState(deliveryLeft);
  const baseOf = (v: string, l: OrderLine) => {
    const n = decimalOf(v, 4);
    return n === undefined ? undefined : l.base_unit === "pcs" ? n : n * 1000;
  };
  // A line's share of its sum, in cents: the line's total × given back / planned.
  const centsOf = (l: OrderLine, i: number) => {
    const q = baseOf(back[i] ?? "", l);
    if (l.total === undefined || q === undefined || Number(l.planned) === 0) {
      return 0;
    }
    return Math.round(
      (Math.round(Number(l.total) * 100) * q) / Number(l.planned),
    );
  };
  const total =
    lines.reduce((sum, l, i) => sum + centsOf(l, i), 0) +
    (delivery ? Math.round(Number(o.delivery_price ?? "0") * 100) : 0);
  const given = lines.flatMap((l, i) => {
    const q = baseOf(back[i] ?? "", l);
    return q === undefined || q <= 0 ? [] : [{ l, i, q }];
  });
  const valid =
    lines.every((l, i) => {
      const q = baseOf(back[i] ?? "", l);
      return q !== undefined && q <= leftOf(l);
    }) &&
    (given.length > 0 || delivery);
  const refund = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/refund",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, order_id: o.id },
          },
          body: {
            lines: given.map(({ l, i }) => ({
              product_id: l.product_id,
              quantity: (back[i] ?? "").trim().replace(",", "."),
              unit: entryUnit(l.base_unit),
              ...(stock[i] === true && { back_in_stock: true }),
            })),
            ...(delivery && { delivery: true }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: onDone,
  });
  const sum = money((total / 100).toFixed(2));
  const goods = (i: number, label: string) => (
    <Select
      aria-label={label}
      className="md:w-48"
      value={stock[i] === true ? "back" : "lost"}
      onChange={(v) =>
        setStock(stock.map((x, j) => (j === i ? v === "back" : x)))
      }
      options={[
        { value: "lost", label: r.lost },
        { value: "back", label: r.backInStock },
      ]}
    />
  );
  const giveBack = (l: OrderLine, i: number, wide = false) => (
    <input
      aria-label={fill(r.giveBackOf, { name: l.name })}
      inputMode="decimal"
      maxLength={20}
      className={`${wide ? "h-11 w-16" : "h-9 w-20"} rounded-control border border-border-default bg-bg-canvas px-3 text-right text-body tabular-nums`}
      value={back[i] ?? ""}
      onChange={(e) =>
        setBack(back.map((x, j) => (j === i ? e.target.value : x)))
      }
    />
  );
  return (
    <Modal
      title={r.title}
      context={[
        fill(r.order, { number: String(o.number) }),
        o.payment_method === undefined
          ? undefined
          : t.stock.shipments.paidBy[o.payment_method],
        o.shipment_status === undefined
          ? undefined
          : t.stock.requests.shipmentStatuses[o.shipment_status],
      ]
        .filter(Boolean)
        .join(" \u00b7 ")}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {r.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            disabled={!valid || refund.isPending}
            onClick={() => refund.mutate()}
          >
            {total > 0 ? fill(r.refundSum, { sum }) : r.refund}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <div className="max-md:hidden">
          <Table
            columns={[
              { label: t.stock.orders.detail.product },
              { label: r.paidFor, align: "right" },
              { label: r.giveBack, align: "right" },
              { label: r.sum, align: "right" },
              { label: r.goods },
            ]}
          >
            {lines.map((l, i) => (
              <TableRow key={l.product_id}>
                <TableCell>{l.name}</TableCell>
                <TableCell align="right">
                  {quantityOf(l.planned, l.base_unit, t, language, locale)}
                </TableCell>
                <TableCell align="right">{giveBack(l, i)}</TableCell>
                <TableCell align="right">
                  {l.total === undefined ? "" : plain(centsOf(l, i) / 100)}
                </TableCell>
                <TableCell>
                  {goods(i, fill(r.goodsOf, { name: l.name }))}
                </TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {lines.map((l, i) => (
            <li
              key={l.product_id}
              className="flex flex-col gap-3 rounded-card border border-border-default p-4"
            >
              <span className="flex justify-between gap-3 text-body-strong text-text-primary">
                <span>{l.name}</span>
                {l.total !== undefined && (
                  <span>{plain(centsOf(l, i) / 100)}</span>
                )}
              </span>
              <span className="flex items-center gap-3">
                <span className="text-caption text-text-muted">
                  {fill(r.of, {
                    quantity: quantityOf(
                      l.planned,
                      l.base_unit,
                      t,
                      language,
                      locale,
                    ),
                  })}
                </span>
                {giveBack(l, i, true)}
                <span className="flex-1">
                  {goods(i, fill(r.goodsOf, { name: l.name }))}
                </span>
              </span>
            </li>
          ))}
        </ul>
        {deliveryLeft && (
          <label className="flex items-center justify-between gap-3 text-body text-text-primary">
            <span className="flex items-center gap-3">
              <input
                type="checkbox"
                className="size-4"
                checked={delivery}
                onChange={(e) => setDelivery(e.target.checked)}
              />
              {r.delivery}
            </span>
            <span className="tabular-nums">
              {plain(Number(o.delivery_price ?? "0"))}
            </span>
          </label>
        )}
        {(o.customer === "guest" || total > 0) && (
          <div className="flex justify-between border-t border-border-default pt-3 text-h3 text-text-primary">
            <span>{r.giveBackTotal}</span>
            <span className="tabular-nums">{sum}</span>
          </div>
        )}
        <Banner tone="warning">
          <span className="flex flex-col">
            <span>{r.outside}</span>
            <span className="text-caption">{r.outsideHelp}</span>
          </span>
        </Banner>
        {!valid && given.length > 0 && (
          <p className="text-small text-status-missed-text">{r.invalid}</p>
        )}
        {refund.error !== null && (
          <Banner tone="error">{message(refund.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/**
 * An order's status; a completed order to ship refunded whole reads Refunded, in part Partly refunded, as
 * the answer reads them from its refund rows (#943).
 */
export function OrderBadge({
  order: o,
}: {
  order: Pick<Order, "status" | "refunded">;
}) {
  const t = useT();
  if (o.status === "completed" && o.refunded !== undefined) {
    return (
      <Badge tone={o.refunded === "refunded" ? "neutral" : "warning"}>
        {t.stock.orders.refundedStatuses[o.refunded]}
      </Badge>
    );
  }
  return (
    <Badge tone={TONES[o.status]}>{t.stock.orders.statuses[o.status]}</Badge>
  );
}
