import { useMutation } from "@tanstack/react-query";
import { ChevronLeft, X } from "lucide-react";
import { useState } from "react";
import { Link, Navigate, useNavigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Icon } from "../components/Icon";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { BlocksPage } from "../components/ui/BlocksPage";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { PinnedAction } from "../components/ui/PinnedAction";
import { named, Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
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
import { useMoney } from "../lib/money";
import { guestOrderPath, shipmentsPath } from "../lib/salesOrders";
import {
  completePointOrder,
  missingOf,
  requestText,
  useForPoint,
  usePointOrder,
  useRefreshPointOrders,
} from "./pointOrders";
import { useSalePoints } from "./Sales";
import { decimalOf, quantityOf } from "./Stock";
import { entryOf, entryUnit } from "./StockCounts";

// An order for another point in Sales (#1367), from the mock-ups "sales an order for a point": a page of its own while
// it is open — for whom and for which day at the top, both changed there; each line what was asked when it came from a
// request and the quantity; a product is added and taken away. Nothing says what is taken from stock and what is made;
// only a product without a recipe that is not all there says so, in red, and is named beside Complete, which works all
// the same (#1387). What is short of ingredients is a warning. With prices.view it says the sum at internal prices. Cancel is confirmed. Writing needs
// sales.edit at the point. Once it is not open it stands in Shipments until its shipment ends (#1368), then in
// Completed (SalesPointEnded.tsx).
// See docs/web/sales.md#an-order-for-a-point.

type Order = components["schemas"]["Order"];
type OrderLine = components["schemas"]["OrderLine"];
type SalePoint = components["schemas"]["SalePoint"];
type Unit = OrderLine["base_unit"];
type Draft = { product: string; quantity: string };

/** A day of the API (YYYY-MM-DD) as a date. */
function dayOf(day: string): Date {
  return new Date(`${day}T00:00:00Z`);
}

/** A typed decimal, with a comma as a point. */
function typed(v: string): string {
  return v.trim().replace(",", ".");
}

/** The day on the point's clock that an order which is not open stands on in Completed. */
function endedOn(order: Order, timeZone: string): string | undefined {
  const at = order.completed_at ?? order.cancelled_at;
  return at === undefined
    ? undefined
    : new Date(at).toLocaleDateString("sv", { timeZone });
}

/** `/orgs/{org_id}/points/{point_id}/sales/orders/{order_id}`: an order for another point while it is open. */
export function SalesPointOrder() {
  const { orgId = "", pointId = "", orderId = "" } = useParams();
  const t = useT();
  const points = useSalePoints(orgId);
  const point = points.data?.find((p) => p.id === pointId);
  const order = usePointOrder(orgId, pointId, orderId);
  if (points.data !== undefined && point === undefined) {
    return <Navigate to={`/orgs/${orgId}/sales`} replace />;
  }
  // A failed reading again keeps the page, and what is typed in it.
  if (
    (points.isError && points.data === undefined) ||
    (order.isError && order.data === undefined)
  ) {
    return (
      <section>
        <SectionHeader />
        <ErrorPanel
          title={t.sales.order.failed}
          onRetry={() =>
            void (points.isError ? points.refetch() : order.refetch())
          }
        />
      </section>
    );
  }
  if (point === undefined || order.data === undefined) {
    return (
      <section>
        <SectionHeader />
        <SkeletonRows rows={6} />
      </section>
    );
  }
  const o = order.data;
  if (o.customer === "guest") {
    return <Navigate to={guestOrderPath(orgId, pointId, o.id)} replace />;
  }
  if (o.shipment_status === "ready" || o.shipment_status === "on_the_way") {
    return (
      <Navigate
        to={`${shipmentsPath(orgId, pointId)}?point_order=${o.id}`}
        replace
      />
    );
  }
  if (o.status !== "open") {
    const day = endedOn(o, point.timezone);
    return (
      <Navigate
        to={`/orgs/${orgId}/points/${pointId}/sales/completed?${new URLSearchParams(
          {
            ...(day !== undefined && { day }),
            point_order: o.id,
          },
        ).toString()}`}
        replace
      />
    );
  }
  return <OpenOrder key={o.id} orgId={orgId} point={point} order={o} />;
}

function OpenOrder({
  orgId,
  point,
  order: o,
}: {
  orgId: string;
  point: SalePoint;
  order: Order;
}) {
  const t = useT();
  const f = t.sales.pointOrder;
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const navigate = useNavigate();
  const refresh = useRefreshPointOrders(orgId, point.id);
  const edit = point.edit;
  const from = useForPoint(orgId, point.id, edit);
  // The lines being typed; undefined while they are as they are saved.
  const [drafts, setDrafts] = useState<Draft[] | undefined>();
  const [adding, setAdding] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const list = `/orgs/${orgId}/points/${point.id}/sales`;
  const saved: Draft[] = o.lines.map((l) => ({
    product: l.product_id,
    quantity: entryOf(l.planned, l.base_unit, locale),
  }));
  const lines = drafts ?? saved;
  const lineOf = (product: string) =>
    o.lines.find((l) => l.product_id === product);
  const cards = from.data?.products ?? [];
  const cardOf = (product: string) => cards.find((c) => c.id === product);
  const unitOf = (product: string): Unit =>
    lineOf(product)?.base_unit ?? cardOf(product)?.base_unit ?? "pcs";
  const nameOf = (product: string) =>
    lineOf(product)?.name ?? cardOf(product)?.name ?? "";
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  const path = { org_id: orgId, point_id: point.id, order_id: o.id };

  const change = useMutation({
    mutationFn: async (to: {
      customerPointId?: string;
      neededOn?: string;
      comment?: string;
      lines?: Draft[];
    }) => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}",
        {
          params: { path },
          body: {
            type: "shipment",
            // A change of the day or the point sends the lines as they are saved, not those being typed.
            lines: (to.lines ?? saved).map((d) => ({
              product_id: d.product,
              quantity: typed(d.quantity),
              unit: entryUnit(unitOf(d.product)),
            })),
            ...((to.neededOn ?? o.needed_on) !== undefined && {
              needed_on: to.neededOn ?? o.needed_on,
            }),
            ...((to.customerPointId ?? o.customer_point_id) !== undefined && {
              customer_point_id: to.customerPointId ?? o.customer_point_id,
            }),
            ...((to.comment ?? o.comment ?? "") !== "" && {
              comment: to.comment ?? o.comment,
            }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async (_, to) => {
      await refresh();
      if (to.lines !== undefined) {
        setDrafts(undefined);
        setAdding(false);
      }
    },
  });
  // Completed or cancelled it is not in progress any more: the page goes back to what is.
  const leave = () => {
    void navigate(list);
    void refresh();
  };
  const complete = useMutation({
    mutationFn: () => completePointOrder(orgId, point.id, o.id),
    onSuccess: leave,
  });
  const cancel = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/cancel",
        { params: { path } },
      );
      return data ?? refused(response, error);
    },
    onSuccess: leave,
  });

  const missing = missingOf(o);
  const short = o.ingredients.filter((i) => i.short);
  const valid =
    lines.length > 0 &&
    lines.every((d) => Number(decimalOf(d.quantity, 4) ?? 0) > 0);
  const unsaved = drafts !== undefined;
  // What is missing is a warning beside the button, which works all the same.
  const warning = (className: string) =>
    missing.length > 0 && (
      <p className={`text-small text-status-missed-text ${className}`}>
        {fill(f.missing, { names: missing.join(", ") })}
      </p>
    );
  const set = (i: number, v: string) =>
    setDrafts(lines.map((d, j) => (j === i ? { ...d, quantity: v } : d)));
  const remove = (i: number) => setDrafts(lines.filter((_, j) => j !== i));
  const offered = cards.filter((c) => !lines.some((d) => d.product === c.id));
  const toBuy = (l: OrderLine | undefined) =>
    l !== undefined && Number(l.missing ?? "0") > 0 ? (
      <span className="text-small text-status-missed-text">
        {fill(f.toBuy, { quantity: quantity(l.missing ?? "0", l.base_unit) })}
      </span>
    ) : undefined;
  const removeButton = (d: Draft, i: number) =>
    edit &&
    lines.length > 1 && (
      <button
        type="button"
        aria-label={fill(f.remove, { name: nameOf(d.product) })}
        className="text-text-muted hover:text-text-primary focus-visible:outline-2 focus-visible:outline-accent-default"
        onClick={() => remove(i)}
      >
        <Icon icon={X} />
      </button>
    );
  const field = (d: Draft, i: number, size: string) => (
    <input
      aria-label={fill(f.quantityOf, { name: nameOf(d.product) })}
      inputMode="decimal"
      maxLength={20}
      className={`${size} w-28 rounded-control border border-border-default bg-bg-canvas px-3 text-right text-body tabular-nums`}
      value={d.quantity}
      onChange={(e) => set(i, e.target.value)}
    />
  );
  const busy = complete.isPending || change.isPending || cancel.isPending;
  const completeButton = (large: boolean) => (
    <Button
      variant="primary"
      large={large}
      className={large ? "w-full" : "max-md:hidden"}
      disabled={unsaved || busy}
      onClick={() => complete.mutate()}
    >
      {f.complete}
    </Button>
  );
  const cancelButton = (large: boolean) => (
    <Button
      large={large}
      className={large ? "w-full" : "max-md:hidden"}
      disabled={busy}
      onClick={() => setCancelling(true)}
    >
      {f.cancel}
    </Button>
  );

  return (
    <BlocksPage
      className={`flex flex-col gap-6 ${!edit ? "" : missing.length > 0 ? "max-md:pb-48" : "max-md:pb-36"}`}
    >
      <div className="flex items-start justify-between gap-4 max-md:flex-col">
        <div className="flex flex-col gap-1">
          <Link
            to={list}
            className="inline-flex items-center gap-1 self-start text-small text-accent-text"
          >
            <Icon icon={ChevronLeft} />
            {t.sales.tabs.inProgress}
          </Link>
          <h1 className="flex items-center gap-3 text-h1 text-text-primary">
            {fill(f.title, {
              n: String(o.number),
              who: o.customer_point_name ?? "",
            })}
            <Badge tone="info">{f.open}</Badge>
          </h1>
          <p className="text-small text-text-secondary">
            {[
              point.name,
              !edit && o.needed_on !== undefined
                ? fill(f.forDay, {
                    day: formatDate(dayOf(o.needed_on), locale, "UTC"),
                  })
                : undefined,
              requestText(o, f),
            ]
              .filter((x) => x !== undefined)
              .join(" · ")}
          </p>
          {!edit && o.comment !== undefined && o.comment !== "" && (
            <p className="text-small text-text-secondary">{o.comment}</p>
          )}
        </div>
        {edit && (
          <div className="flex flex-wrap items-center gap-3">
            {cancelButton(false)}
            <Input
              key={o.needed_on}
              aria-label={f.day}
              type="date"
              className="w-40"
              defaultValue={o.needed_on ?? ""}
              disabled={busy}
              // Saved on leaving the field: a day typed by hand passes through other valid days.
              onBlur={(e) => {
                const day = e.target.value;
                const field = e.target;
                if (day !== "" && day !== o.needed_on) {
                  change.mutate(
                    { neededOn: day },
                    // Refused, the field says the day the order has.
                    { onError: () => (field.value = o.needed_on ?? "") },
                  );
                }
              }}
            />
            <Select
              aria-label={f.whichPoint}
              className="w-40"
              value={o.customer_point_id ?? ""}
              placeholder={o.customer_point_name ?? ""}
              disabled={busy}
              onChange={(v) => change.mutate({ customerPointId: v })}
              search
              options={named(from.data?.points ?? [])}
            />
            {completeButton(false)}
          </div>
        )}
      </div>
      {edit && warning("text-right max-md:hidden")}
      {edit && unsaved && (
        <p className="text-small text-status-missed-text">{f.saveFirst}</p>
      )}
      {[change.error, complete.error].map(
        (e, i) =>
          e !== null && (
            <Banner key={i} tone="error">
              {message(e)}
            </Banner>
          ),
      )}

      <div className="flex flex-col gap-3">
        <h2 className="text-h3 text-text-primary">{f.what}</h2>
        <div className="max-md:hidden">
          <Table
            scrolls
            columns={[
              { label: f.product },
              { label: f.asked, align: "right" },
              { label: f.inTheOrder, align: "right" },
              { label: "" },
              ...(edit ? [{ label: "" }] : []),
            ]}
          >
            {lines.map((d, i) => {
              const l = lineOf(d.product);
              const unit = unitOf(d.product);
              return (
                <TableRow key={d.product}>
                  <TableCell>{nameOf(d.product)}</TableCell>
                  <TableCell align="right">
                    {l?.asked === undefined ? "" : quantity(l.asked, unit)}
                  </TableCell>
                  <TableCell align="right">
                    {edit ? (
                      <span className="inline-flex items-center gap-2">
                        {field(d, i, "h-9")}
                        {unit !== "pcs" && (
                          <span className="text-small text-text-secondary">
                            {f.units[entryUnit(unit)]}
                          </span>
                        )}
                      </span>
                    ) : (
                      quantity(l?.planned ?? "0", unit)
                    )}
                  </TableCell>
                  <TableCell>{toBuy(l)}</TableCell>
                  {edit && (
                    <TableCell align="right">{removeButton(d, i)}</TableCell>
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
                  <span className="flex items-center gap-3">
                    {l?.asked !== undefined && (
                      <span className="text-caption text-text-muted">
                        {fill(f.askedLine, {
                          quantity: quantity(l.asked, unit),
                        })}
                      </span>
                    )}
                    {removeButton(d, i)}
                  </span>
                </span>
                <span className="flex items-end justify-between gap-3">
                  <span className="flex flex-col gap-1">
                    <span className="text-caption text-text-muted">
                      {f.inTheOrder}
                      {unit !== "pcs" && `, ${f.units[entryUnit(unit)]}`}
                    </span>
                    {edit ? (
                      field(d, i, "h-11")
                    ) : (
                      <span className="text-body tabular-nums">
                        {quantity(l?.planned ?? "0", unit)}
                      </span>
                    )}
                  </span>
                  <span className="flex min-h-11 items-center">{toBuy(l)}</span>
                </span>
              </li>
            );
          })}
        </ul>
        {edit &&
          (adding ? (
            <Select
              aria-label={f.addProduct}
              className="w-62"
              placeholder={f.choose}
              value=""
              onChange={(product) => {
                setDrafts([...lines, { product, quantity: "" }]);
                setAdding(false);
              }}
              search
              options={named(offered)}
            />
          ) : (
            <button
              type="button"
              className="self-start text-small text-accent-text"
              onClick={() => setAdding(true)}
            >
              {f.addProduct}
            </button>
          ))}
        {drafts !== undefined && (
          <div className="flex gap-3">
            <Button
              onClick={() => {
                setDrafts(undefined);
                setAdding(false);
              }}
            >
              {f.discard}
            </Button>
            <Button
              variant="primary"
              disabled={!valid || busy}
              onClick={() => change.mutate({ lines })}
            >
              {f.save}
            </Button>
          </div>
        )}
      </div>

      {edit && (
        <Input
          key={`comment ${o.comment ?? ""}`}
          label={t.sales.order.comment}
          maxLength={500}
          defaultValue={o.comment ?? ""}
          disabled={busy}
          onBlur={(e) => {
            const comment = e.target.value.trim();
            if (comment !== (o.comment ?? "")) {
              change.mutate({ comment });
            }
          }}
        />
      )}
      {short.length > 0 && (
        <Banner tone="warning">
          {fill(pluralText(language, short.length, f.short), {
            names: short.map((i) => i.name).join(", "),
          })}
        </Banner>
      )}
      {o.brings !== undefined && (
        <Banner tone="info">{fill(f.brings, { sum: money(o.brings) })}</Banner>
      )}

      {edit && (
        <PinnedAction>
          <div className="flex flex-col gap-3">
            {/* Two lines at most, as the page keeps room for them; each line says it too. */}
            {warning("line-clamp-2")}
            {completeButton(true)}
            {cancelButton(true)}
          </div>
        </PinnedAction>
      )}
      {cancelling && (
        <Modal
          kind="confirm"
          title={fill(f.cancelTitle, { n: String(o.number) })}
          onClose={() => setCancelling(false)}
          footer={
            <>
              <Button onClick={() => setCancelling(false)}>{f.keep}</Button>
              <Button
                variant="danger"
                disabled={cancel.isPending}
                onClick={() => cancel.mutate()}
              >
                {f.cancelConfirm}
              </Button>
            </>
          }
        >
          <div className="flex flex-col gap-3">
            <p className="text-body text-text-secondary">{f.cancelText}</p>
            {cancel.error !== null && (
              <Banner tone="error">{message(cancel.error)}</Banner>
            )}
          </div>
        </Modal>
      )}
    </BlocksPage>
  );
}
