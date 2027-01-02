import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Minus, Plus } from "lucide-react";
import { useState } from "react";
import { useSearchParams } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { Segmented } from "../components/ui/Segmented";
import { Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useMoney } from "../lib/money";
import { saleOrderKey } from "./SalesOrder";
import { decimalOf, quantityOf } from "./Stock";
import { entryOf, entryUnit } from "./StockCounts";

// The refund of a guest's order in Sales (#1135, the sales feature), from the mock-up "sales refund": opened from
// an order by the `refund` parameter of the address. For each line how many of what is not refunded yet — all of
// it to begin with — its share of the line's sum, and for what the line took from stock Lost, the default, or Back
// in stock; for a delivery its price, whole; how the money was given back, the method it was paid by chosen
// beforehand (#1364); a reason, optional. The button says the sum. An order on site or to go is refunded in Sales
// by line, a delivery as an order to ship by product, with its price. See docs/web/sales.md#refund and
// docs/operations/selling/refunds.md.

type SaleOrder = components["schemas"]["SaleOrder"];
type SaleLine = components["schemas"]["SaleLine"];
type SalePoint = components["schemas"]["SalePoint"];

function RefundForm({
  orgId,
  point,
  order: o,
  onClose,
}: {
  orgId: string;
  point: SalePoint;
  order: SaleOrder;
  onClose: () => void;
}) {
  const t = useT();
  const r = t.sales.refund;
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const queryClient = useQueryClient();
  const plain = (v: number) =>
    new Intl.NumberFormat(locale, {
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(v);
  // The answer's lines are already what is left: a line given back whole is not among them.
  const lines = o.lines.filter((l) => Number(l.quantity) > 0);
  const [back, setBack] = useState<string[]>(
    lines.map((l) => entryOf(l.quantity, l.base_unit, locale)),
  );
  const [stock, setStock] = useState<boolean[]>(lines.map(() => false));
  const [method, setMethod] = useState(o.payment_method);
  const [reason, setReason] = useState("");
  const deliveryLeft =
    o.type === "shipment" &&
    o.delivery_refunded_on === undefined &&
    Number(o.delivery_price ?? "0") > 0;
  const [delivery, setDelivery] = useState(deliveryLeft);
  const baseOf = (v: string, l: SaleLine) => {
    const n = decimalOf(v, 4);
    return n === undefined ? undefined : l.base_unit === "pcs" ? n : n * 1000;
  };
  // A line's share of its sum, in cents: what is left of its total × given back / what is left.
  const centsOf = (l: SaleLine, i: number) => {
    const q = baseOf(back[i] ?? "", l);
    if (q === undefined) {
      return 0;
    }
    return Math.round(
      (Math.round(Number(l.total) * 100) * q) / Number(l.quantity),
    );
  };
  const total =
    lines.reduce((sum, l, i) => sum + centsOf(l, i), 0) +
    (delivery ? Math.round(Number(o.delivery_price ?? "0") * 100) : 0);
  const given = lines.flatMap((l, i) => {
    const q = baseOf(back[i] ?? "", l);
    return q === undefined || q <= 0 ? [] : [{ l, i }];
  });
  // What may still come back into stock: what the line took from stock less what came back already.
  // Nothing of a deleted card does (#1392).
  const room = (l: SaleLine) =>
    l.card_deleted === true
      ? 0
      : Number(l.from_stock ?? "0") -
        o.refunds
          .filter((f) => f.line_id === l.id && f.back_in_stock)
          .reduce((sum, f) => sum + Number(f.quantity), 0);
  const kept = (l: SaleLine) => room(l) > 0;
  // The first line given more than is left of it, or more back in stock than may come back.
  const over = lines.find((l, i) => {
    const q = baseOf(back[i] ?? "", l);
    return (
      q === undefined ||
      q > Number(l.quantity) ||
      (stock[i] === true && kept(l) && q > room(l))
    );
  });
  const valid = over === undefined && (given.length > 0 || delivery);
  const refund = useMutation({
    mutationFn: async () => {
      const path = { org_id: orgId, point_id: point.id, order_id: o.id };
      const why = reason.trim();
      const quantityText = (i: number) =>
        (back[i] ?? "").trim().replace(",", ".");
      if (o.type === "shipment") {
        // A delivery is an order to ship: refunded by product, with its price (#1123).
        const { error, response } = await client.POST(
          "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/refund",
          {
            params: { path },
            body: {
              lines: given.map(({ l, i }) => ({
                product_id: l.product_id,
                quantity: quantityText(i),
                unit: entryUnit(l.base_unit),
                ...(stock[i] === true && kept(l) && { back_in_stock: true }),
              })),
              ...(delivery && { delivery: true }),
              method,
              ...(why !== "" && { reason: why }),
            },
          },
        );
        if (error !== undefined) {
          refused(response, error);
        }
        return;
      }
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/sales/points/{point_id}/orders/{order_id}/refund",
        {
          params: { path },
          body: {
            lines: given.map(({ l, i }) => ({
              line_id: l.id,
              quantity: quantityText(i),
              unit: entryUnit(l.base_unit),
              ...(stock[i] === true && kept(l) && { back_in_stock: true }),
            })),
            method,
            ...(why !== "" && { reason: why }),
          },
        },
      );
      queryClient.setQueryData(
        saleOrderKey(orgId, point.id, o.id),
        data ?? refused(response, error),
      );
    },
    onSuccess: async () => {
      // The order, In progress and Completed read what was given back.
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "sales", "points", point.id],
      });
      // Goods back in stock and a delivery's order change what Stock reads.
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "stock"],
      });
      onClose();
    },
  });
  const sum = money((total / 100).toFixed(2));
  const goods = (l: SaleLine, i: number) =>
    !kept(l) ? null : (
      <Select
        aria-label={fill(r.goodsOf, { name: l.name })}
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
  const setAt = (i: number, v: string) =>
    setBack(back.map((x, j) => (j === i ? v : x)));
  const field = (l: SaleLine, i: number, narrow = false) => (
    <input
      aria-label={fill(r.giveBackOf, { name: l.name })}
      inputMode="decimal"
      maxLength={20}
      className={`${narrow ? "h-8 w-12 border-0 text-center" : "h-9 w-20 rounded-control border border-border-default text-right"} bg-bg-canvas px-2 text-body tabular-nums`}
      value={back[i] ?? ""}
      onChange={(e) => setAt(i, e.target.value)}
    />
  );
  // On a phone pieces have minus and plus around the field, as the mock-up shows; a weight is typed.
  const stepper = (l: SaleLine, i: number) => {
    if (l.base_unit !== "pcs") {
      return field(l, i);
    }
    const n = decimalOf(back[i] ?? "", 4) ?? 0;
    const step = (by: number) =>
      setAt(
        i,
        String(Math.min(Number(l.quantity), Math.max(0, Math.floor(n) + by))),
      );
    return (
      <span className="inline-flex h-8 items-center rounded-control border border-border-control">
        <button
          type="button"
          aria-label={fill(r.less, { name: l.name })}
          onClick={() => step(-1)}
          className="flex h-full w-8 items-center justify-center text-text-secondary focus-visible:outline-2 focus-visible:outline-accent-default"
        >
          <Icon icon={Minus} />
        </button>
        {field(l, i, true)}
        <button
          type="button"
          aria-label={fill(r.more, { name: l.name })}
          onClick={() => step(1)}
          className="flex h-full w-8 items-center justify-center text-text-secondary focus-visible:outline-2 focus-visible:outline-accent-default"
        >
          <Icon icon={Plus} />
        </button>
      </span>
    );
  };
  const left = (l: SaleLine) =>
    quantityOf(l.quantity, l.base_unit, t, language, locale);
  return (
    <Modal
      title={fill(r.title, { n: String(o.number) })}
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
              { label: r.product },
              { label: r.left, align: "right" },
              { label: r.giveBack },
              { label: r.sum, align: "right" },
              { label: r.goods },
            ]}
          >
            {lines.map((l, i) => (
              <TableRow key={l.id}>
                <TableCell>{l.name}</TableCell>
                <TableCell align="right">{left(l)}</TableCell>
                <TableCell>{field(l, i)}</TableCell>
                <TableCell align="right">
                  {plain(centsOf(l, i) / 100)}
                </TableCell>
                <TableCell>{goods(l, i)}</TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col divide-y divide-border-default md:hidden">
          {lines.map((l, i) => (
            <li key={l.id} className="flex flex-col gap-2 py-3">
              <span className="flex justify-between gap-3 text-body-strong text-text-primary">
                <span>{l.name}</span>
                <span className="tabular-nums">
                  {plain(centsOf(l, i) / 100)}
                </span>
              </span>
              <span className="flex items-center gap-3">
                {stepper(l, i)}
                <span className="flex-1 text-small text-text-muted">
                  {fill(r.of, { quantity: left(l) })}
                </span>
                {goods(l, i)}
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
        <div className="flex flex-col gap-1">
          <span className="text-body-strong text-text-primary">{r.method}</span>
          <div className="*:w-full *:*:flex-1">
            <Segmented
              label={r.method}
              options={(["cash", "card", "transfer"] as const).map((v) => ({
                value: v,
                label: t.sales.new.payments[v],
              }))}
              value={method}
              onChange={setMethod}
            />
          </div>
        </div>
        <Input
          label={r.reason}
          placeholder={r.optional}
          maxLength={300}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
        />
        <div className="flex justify-between text-h3 text-text-primary md:hidden">
          <span>{r.giveBackTotal}</span>
          <span className="tabular-nums">{sum}</span>
        </div>
        {over !== undefined && (
          <Banner tone="error">{fill(r.invalid, { name: over.name })}</Banner>
        )}
        {refund.error !== null && (
          <Banner tone="error">{message(refund.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** The refund the address names, when it names one and the reader may give back: a dialog over the page. */
export function SaleRefundView({
  orgId,
  point,
}: {
  orgId: string;
  point: SalePoint;
}) {
  const t = useT();
  const [params, setParams] = useSearchParams();
  const orderId = params.get("refund") ?? "";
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
    enabled: orderId !== "" && point.edit,
  });
  if (orderId === "" || !point.edit) {
    return null;
  }
  // Closing goes back to the order.
  const close = () =>
    setParams((p) => {
      p.delete("refund");
      return p;
    });
  // Nothing left to give back: there is nothing to show.
  if (order.data !== undefined && !order.data.refundable) {
    return null;
  }
  if (order.data !== undefined) {
    return (
      <RefundForm
        key={order.data.id}
        orgId={orgId}
        point={point}
        order={order.data}
        onClose={close}
      />
    );
  }
  return (
    <Modal title={t.sales.order.refund} onClose={close}>
      {order.isError ? (
        <ErrorPanel
          title={t.sales.refund.failed}
          onRetry={() => void order.refetch()}
        />
      ) : order.data === undefined ? (
        <SkeletonRows rows={3} />
      ) : null}
    </Modal>
  );
}
