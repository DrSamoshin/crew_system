import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft } from "lucide-react";
import { type FormEvent, type ReactNode, useId, useState } from "react";
import { Link, useParams } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { BlocksPage } from "../components/ui/BlocksPage";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { formatDate } from "../lib/format";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { backToList } from "../lib/listView";
import { useMoney } from "../lib/money";
import { useAccess } from "../lib/queries";
import { guestOrderPath, pointOrderPath } from "../lib/salesOrders";
import { rateOf } from "../lib/vat";
import {
  decimalOf,
  holdsAt,
  quantityOf,
  seesSalesAt,
  SupplyDialog,
  useShipments,
  useStockPoints,
} from "./Stock";
import { ConvertDialog } from "./StockConvert";
import { SumWithVat } from "./SumWithVat";

// A product at a point (the stock feature), built from the mock-ups: on hand, reserved, available,
// the sum at cost and the last count; its batches with their prices and since when each is there —
// with point.prices.edit a batch's price is changed there; and what came and went, newest first,
// each with what was on hand after it — with point.stock.edit a supply is cancelled there,
// confirmed, while the product was not counted since; a cancelled supply stays, marked. Prices and
// sums come only with point.prices.view. With the shipments feature "Reserved by" stands first: the open
// orders that reserve it, for whom, whether each takes it or makes something of it, since when and how much,
// an order to stock opening on the Orders tab, one to ship in Sales (#865, #1367); absent when nothing is reserved.
// With the stock_limits feature its minimum and upper figure stand under the name, "not set" without
// them, and with point.purchasing.edit Change opens the two fields (#1018).
// See docs/web/stock.md#balances, docs/web/stock.md#limits-of-a-product and
// docs/operations/supply/supply.md#a-mistake-in-a-supply.

type ProductStock = components["schemas"]["ProductStock"];
type Batch = components["schemas"]["StockBatch"];
type Movement = components["schemas"]["StockMovement"];
type Reserving = components["schemas"]["ReservingOrder"];
type Unit = ProductStock["balance"]["base_unit"];

/** A price or sum in the interface's language, two decimals, a true minus, a plus when asked. */
function decimalText(v: string, locale: string, signed = false): string {
  return new Intl.NumberFormat(locale, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
    ...(signed && { signDisplay: "exceptZero" as const }),
  })
    .format(Number(v))
    .replace("-", "\u2212");
}

/** A day of the API (YYYY-MM-DD) as a date. */
function dayOf(day: string): Date {
  return new Date(`${day}T00:00:00Z`);
}

export function StockProduct({
  conversion = false,
  limits = false,
}: {
  // The conversion feature: Convert beside Add a supply, this product taken (#999).
  conversion?: boolean;
  // The stock_limits feature: the product's limits under its name, changed with purchasing.edit (#1018).
  limits?: boolean;
}) {
  const { orgId = "", pointId = "", productId = "" } = useParams();
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const access = useAccess(orgId);
  const points = useStockPoints(orgId);
  const [adding, setAdding] = useState(false);
  const [converting, setConverting] = useState(false);
  const [repricing, setRepricing] = useState<Batch | null>(null);
  const [cancelling, setCancelling] = useState<Movement | null>(null);
  const [unconverting, setUnconverting] = useState<Movement | null>(null);
  const [limiting, setLimiting] = useState(false);
  const stocks = holdsAt(access.data, pointId, "point.stock.edit");
  const converts = conversion && stocks;
  const reprices = holdsAt(access.data, pointId, "point.prices.edit");
  const sets = limits && holdsAt(access.data, pointId, "point.purchasing.edit");
  const shipments = useShipments();
  const product = useQuery({
    queryKey: [
      "orgs",
      orgId,
      "stock",
      "points",
      pointId,
      "products",
      productId,
    ],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, product_id: productId },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const pointName =
    (points.data ?? []).find((p) => p.id === pointId)?.name ?? "";
  // The point's balances, for what is there of the next ingredient of a delivery.
  const balances = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", pointId, "balances"],
    enabled: adding || converting,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/balances",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      return data ?? refused(response, error);
    },
  });

  const back = (
    <Link
      {...backToList(`/orgs/${orgId}/points/${pointId}/stock`)}
      className="inline-flex items-center gap-1 self-start text-small text-accent-text"
    >
      <Icon icon={ChevronLeft} />
      {t.stock.card.back}
    </Link>
  );
  if (product.isError) {
    return (
      <section className="flex flex-col gap-4">
        {back}
        <ErrorPanel
          title={t.stock.card.loadFailed}
          onRetry={() => void product.refetch()}
        />
      </section>
    );
  }
  const data = product.data;
  if (data === undefined) {
    return (
      <section className="flex flex-col gap-4">
        {back}
        <SkeletonRows rows={8} />
      </section>
    );
  }
  const b = data.balance;
  const unit: Unit = b.base_unit;
  const prices = b.sum !== undefined;
  const quantity = (q: string) => quantityOf(q, unit, t, language, locale);
  const signedQuantity = (q: string) =>
    Number(q) > 0 ? `+${quantity(q)}` : quantity(q);
  const perUnit = (price: string) =>
    fill(t.stock.perUnit[unit], { price: decimalText(price, locale) });
  const date = (day: string) => formatDate(dayOf(day), locale, "UTC");
  const shortDay = (day: string) =>
    new Intl.DateTimeFormat(locale, {
      day: "numeric",
      month: "short",
      timeZone: "UTC",
    }).format(dayOf(day));
  const reserved =
    Number(b.reserved) === 0 ? t.stock.card.nothing : quantity(b.reserved);
  // A conversion (#1000) names the product on its other side; its cancellation reads as a supply's does.
  const converted = (m: Movement) => {
    if (m.conversion === undefined) {
      return t.stock.card.convertedBack;
    }
    const said = fill(
      m.type === "converted_out"
        ? t.stock.card.convertedInto
        : t.stock.card.convertedFrom,
      { name: m.conversion.product_name },
    );
    return m.cancelled_at === undefined
      ? said
      : fill(t.stock.card.cancelledLaterOf, { what: said });
  };
  const what = (m: Movement) =>
    conversion && (m.type === "converted_out" || m.type === "converted_in")
      ? converted(m)
      : m.type === "supply" && m.cancelled_at !== undefined
        ? t.stock.card.types.cancelledLater
        : m.type in t.stock.card.types
          ? t.stock.card.types[m.type as keyof typeof t.stock.card.types]
          : m.type;
  const who = (m: Movement) => m.user_name ?? t.stock.card.device;
  // A supply is offered for cancelling unless a count of a later day was applied: a supply is never
  // dated before the last count, so that count came after it. A count of the same day is left to the
  // server, which answers why when it refuses.
  const cancellable = (m: Movement) =>
    stocks &&
    m.type === "supply" &&
    m.cancelled_at === undefined &&
    (data.counted_on === undefined || data.counted_on <= m.occurred_on);
  // A conversion is offered for cancelling while the API says it can be (#1000).
  const unconvertible = (m: Movement) =>
    stocks && conversion && m.conversion?.cancellable === true;
  const cancelOf = (m: Movement) =>
    unconvertible(m) ? () => setUnconverting(m) : () => setCancelling(m);

  // Who reserves it (#865): an order to stock opens on the Orders tab, one to ship in Sales for whoever sees it there
  // (#1367); one of the till does not.
  const reserving = shipments ? (data.reserving ?? []) : [];
  const orderName = (o: Reserving) =>
    o.type === "to_stock"
      ? fill(t.stock.card.orderToStock, { number: String(o.number) })
      : (o.customer_point_name ?? o.guest_name) !== undefined
        ? fill(t.stock.card.orderFor, {
            number: String(o.number),
            who: o.customer_point_name ?? o.guest_name ?? "",
          })
        : fill(t.stock.card.orderN, { number: String(o.number) });
  const forWhat = (o: Reserving) =>
    o.use === "makes"
      ? fill(t.stock.card.makes, { name: o.making ?? "" })
      : t.stock.card.takes;
  const since = (o: Reserving) =>
    new Intl.DateTimeFormat(locale, {
      day: "numeric",
      month: "short",
      hour: "2-digit",
      minute: "2-digit",
    }).format(new Date(o.since));
  const orderPath = (o: Reserving) => {
    if (o.type === "to_stock") {
      return `/orgs/${orgId}/points/${pointId}/orders/${o.order_id}`;
    }
    if (o.type !== "shipment" || !seesSalesAt(access.data, pointId)) {
      return undefined;
    }
    return o.customer === "guest"
      ? guestOrderPath(orgId, pointId, o.order_id)
      : pointOrderPath(orgId, pointId, o.order_id);
  };

  // Its limits (#1018): "minimum 5 kg, up to 15 kg", or not set.
  const limitsText = (phone: boolean) =>
    b.limits === undefined
      ? phone
        ? t.stock.card.limitsNotSetPhone
        : t.stock.card.limitsNotSet
      : fill(phone ? t.stock.card.limitsPhone : t.stock.card.limits, {
          minimum: quantity(b.limits.minimum),
          upTo: quantity(b.limits.up_to),
        });
  const changeLimits = (size: string) =>
    sets && (
      <button
        type="button"
        className={`${size} text-accent-text`}
        onClick={() => setLimiting(true)}
      >
        {t.stock.card.limitsChange}
      </button>
    );

  const figure = (label: string, value: ReactNode) => (
    <div className="flex flex-col gap-0.5">
      <span className="text-caption text-text-muted">{label}</span>
      <span className="text-h3 text-text-primary">{value}</span>
    </div>
  );

  return (
    <BlocksPage
      className={`flex flex-col gap-6 ${converts ? "max-md:pb-36" : stocks ? "max-md:pb-20" : ""}`}
    >
      <div className="flex items-start justify-between gap-4">
        <div className="flex flex-col gap-1">
          {back}
          <h1 className="text-h1 text-text-primary">{b.name}</h1>
          {limits ? (
            <p className="flex flex-wrap items-baseline gap-x-5 text-small text-text-secondary max-md:hidden">
              <span>
                {[b.category_name, pointName, limitsText(false)]
                  .filter(Boolean)
                  .join(" · ")}
              </span>
              {changeLimits("text-small")}
            </p>
          ) : (
            <p className="text-small text-text-secondary max-md:hidden">
              {[b.category_name, pointName].filter(Boolean).join(" · ")}
            </p>
          )}
        </div>
        {stocks && (
          <div className="flex items-center gap-3 max-md:hidden">
            {converts && (
              <Button onClick={() => setConverting(true)}>
                {t.stock.convert.open}
              </Button>
            )}
            <Button variant="primary" onClick={() => setAdding(true)}>
              {t.stock.supply.add}
            </Button>
          </div>
        )}
      </div>

      <div className="flex flex-col gap-3 rounded-card border border-border-default bg-bg-canvas p-5">
        <div className="grid grid-cols-3 gap-4 md:grid-cols-5">
          {figure(
            t.stock.onHand,
            <span
              className={
                Number(b.on_hand) < 0 ? "text-status-missed-text" : undefined
              }
            >
              {quantity(b.on_hand)}
            </span>,
          )}
          {figure(t.stock.reserved, reserved)}
          {figure(t.stock.available, quantity(b.available))}
          {prices && (
            <div className="max-md:hidden">
              {figure(
                // Of the sums here this one alone says that it is with VAT, while the organisation pays it (#1357).
                data.with_vat
                  ? fill(t.vat.labelWith, { label: t.stock.card.atCost })
                  : t.stock.card.atCost,
                money(b.sum),
              )}
            </div>
          )}
          <div className="max-md:hidden">
            {figure(
              t.stock.card.lastCount,
              data.counted_on === undefined
                ? t.stock.card.never
                : date(data.counted_on),
            )}
          </div>
        </div>
        {limits ? (
          <p className="flex items-baseline justify-between gap-3 text-caption text-text-muted md:hidden">
            <span>
              {[
                limitsText(true),
                data.counted_on === undefined
                  ? undefined
                  : fill(t.stock.card.counted, {
                      date: shortDay(data.counted_on),
                    }),
              ]
                .filter(Boolean)
                .join(" · ")}
            </span>
            {changeLimits("text-caption")}
          </p>
        ) : (
          <p className="text-caption text-text-muted md:hidden">
            {[
              pointName,
              data.counted_on === undefined
                ? undefined
                : fill(t.stock.card.counted, {
                    date: shortDay(data.counted_on),
                  }),
            ]
              .filter(Boolean)
              .join(" · ")}
          </p>
        )}
      </div>

      {reserving.length > 0 && (
        <div className="flex flex-col gap-3">
          <h2 className="text-h3 text-text-primary">
            {t.stock.card.reservedBy}
          </h2>
          <div className="max-md:hidden">
            <Table
              scrolls
              columns={[
                { label: t.stock.card.order },
                { label: t.stock.card.forWhat },
                { label: t.stock.card.since },
                { label: t.stock.card.quantity, align: "right" },
                { label: "", align: "right" },
              ]}
            >
              {reserving.map((o) => {
                const path = orderPath(o);
                return (
                  <TableRow key={`${o.order_id}-${o.use}-${o.making ?? ""}`}>
                    <TableCell>{orderName(o)}</TableCell>
                    <TableCell>{forWhat(o)}</TableCell>
                    <TableCell>{since(o)}</TableCell>
                    <TableCell align="right">{quantity(o.quantity)}</TableCell>
                    <TableCell align="right">
                      {path !== undefined && (
                        <Link
                          to={path}
                          aria-label={orderName(o)}
                          className="text-small text-accent-text hover:underline"
                        >
                          {t.stock.card.open}
                        </Link>
                      )}
                    </TableCell>
                  </TableRow>
                );
              })}
            </Table>
          </div>
          <ul className="flex flex-col gap-3 md:hidden">
            {reserving.map((o) => {
              const path = orderPath(o);
              return (
                <li
                  key={`${o.order_id}-${o.use}-${o.making ?? ""}`}
                  className="flex flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4"
                >
                  <span className="flex items-baseline justify-between gap-3">
                    <span className="text-body-strong text-text-primary">
                      {orderName(o)}
                    </span>
                    <span className="text-body text-text-primary">
                      {quantity(o.quantity)}
                    </span>
                  </span>
                  <span className="flex items-baseline justify-between gap-3 text-caption text-text-muted">
                    <span>
                      {fill(t.stock.card.sinceTime, { time: since(o) })}
                    </span>
                    {path === undefined ? (
                      <span>{forWhat(o)}</span>
                    ) : (
                      <Link to={path} className="text-small text-accent-text">
                        {forWhat(o)}
                      </Link>
                    )}
                  </span>
                </li>
              );
            })}
          </ul>
        </div>
      )}

      <div className="flex flex-col gap-3">
        <h2 className="text-h3 text-text-primary">{t.stock.card.byPrice}</h2>
        <div className="max-md:hidden">
          <Table
            scrolls
            columns={[
              { label: t.stock.card.since },
              ...(prices
                ? [{ label: t.stock.card.price, align: "right" as const }]
                : []),
              { label: t.stock.card.quantity, align: "right" },
              ...(prices
                ? [{ label: t.stock.card.atCost, align: "right" as const }]
                : []),
              ...(reprices ? [{ label: "" }] : []),
            ]}
          >
            {data.batches.map((batch) => (
              <TableRow key={batch.id}>
                <TableCell>
                  {formatDate(new Date(batch.since), locale)}
                </TableCell>
                {prices && (
                  <TableCell align="right">
                    {batch.unit_price === undefined
                      ? ""
                      : perUnit(batch.unit_price)}
                  </TableCell>
                )}
                <TableCell align="right">{quantity(batch.quantity)}</TableCell>
                {prices && (
                  <TableCell align="right">
                    {batch.sum === undefined
                      ? ""
                      : decimalText(batch.sum, locale)}
                  </TableCell>
                )}
                {reprices && (
                  <TableCell align="right">
                    <button
                      type="button"
                      className="text-small text-accent-text"
                      onClick={() => setRepricing(batch)}
                    >
                      {t.stock.card.changePrice}
                    </button>
                  </TableCell>
                )}
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {data.batches.map((batch) => (
            <li
              key={batch.id}
              className="flex flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4"
            >
              <span className="flex items-baseline justify-between gap-3">
                <span className="text-body-strong text-text-primary">
                  {prices && batch.unit_price !== undefined
                    ? perUnit(batch.unit_price)
                    : quantity(batch.quantity)}
                </span>
                {prices && (
                  <span className="text-body text-text-primary">
                    {[quantity(batch.quantity), money(batch.sum)]
                      .filter(Boolean)
                      .join(" · ")}
                  </span>
                )}
              </span>
              <span className="flex items-baseline justify-between gap-3 text-caption text-text-muted">
                <span>
                  {fill(t.stock.card.sinceDate, {
                    date: new Intl.DateTimeFormat(locale, {
                      day: "numeric",
                      month: "short",
                    }).format(new Date(batch.since)),
                  })}
                </span>
                {reprices && (
                  <button
                    type="button"
                    className="text-small text-accent-text"
                    onClick={() => setRepricing(batch)}
                  >
                    {t.stock.card.changePrice}
                  </button>
                )}
              </span>
            </li>
          ))}
        </ul>
      </div>

      <div className="flex flex-col gap-3">
        <h2 className="text-h3 text-text-primary">{t.stock.card.moves}</h2>
        {data.movements.length === 0 ? (
          <p className="text-small text-text-muted">{t.stock.card.noMoves}</p>
        ) : (
          <>
            <div className="max-md:hidden">
              <Table
                scrolls
                columns={[
                  { label: t.stock.card.day },
                  { label: t.stock.card.what },
                  { label: t.stock.card.who },
                  { label: t.stock.card.quantity, align: "right" },
                  ...(prices
                    ? [{ label: t.stock.card.atCost, align: "right" as const }]
                    : []),
                  { label: t.stock.card.onHandAfter, align: "right" },
                  { label: "" },
                ]}
              >
                {data.movements.map((m) => {
                  const muted = m.cancelled_at !== undefined;
                  const cell = (text: ReactNode) =>
                    muted ? (
                      <span className="text-text-muted">{text}</span>
                    ) : (
                      text
                    );
                  return (
                    <TableRow key={m.id}>
                      <TableCell>{cell(shortDay(m.occurred_on))}</TableCell>
                      <TableCell>{cell(what(m))}</TableCell>
                      <TableCell>{cell(who(m))}</TableCell>
                      <TableCell align="right">
                        {cell(signedQuantity(m.quantity))}
                      </TableCell>
                      {prices && (
                        <TableCell align="right">
                          {cell(
                            m.amount === undefined
                              ? ""
                              : decimalText(m.amount, locale, true),
                          )}
                        </TableCell>
                      )}
                      <TableCell align="right">
                        {cell(quantity(m.on_hand_after))}
                      </TableCell>
                      <TableCell align="right">
                        {(cancellable(m) || unconvertible(m)) && (
                          <button
                            type="button"
                            className="text-small text-accent-text"
                            onClick={cancelOf(m)}
                          >
                            {t.stock.card.cancel}
                          </button>
                        )}
                        {muted && (
                          <span className="text-caption text-text-muted">
                            {fill(t.stock.card.cancelledBy, {
                              name: m.cancelled_by_name ?? t.stock.card.device,
                              date: formatDate(
                                new Date(m.cancelled_at ?? ""),
                                locale,
                              ),
                            })}
                          </span>
                        )}
                      </TableCell>
                    </TableRow>
                  );
                })}
              </Table>
            </div>
            <ul className="flex flex-col gap-3 md:hidden">
              {data.movements.map((m) => {
                const muted = m.cancelled_at !== undefined;
                return (
                  <li
                    key={m.id}
                    className="flex flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4"
                  >
                    <span className="flex items-baseline justify-between gap-3">
                      <span className="text-body-strong text-text-primary">
                        {what(m)}
                      </span>
                      <span
                        className={`text-body-strong tabular-nums ${muted ? "text-text-muted" : "text-text-primary"}`}
                      >
                        {signedQuantity(m.quantity)}
                      </span>
                    </span>
                    <span className="flex items-baseline justify-between gap-3 text-caption text-text-muted">
                      <span>{`${shortDay(m.occurred_on)} · ${who(m)}`}</span>
                      {cancellable(m) || unconvertible(m) ? (
                        <button
                          type="button"
                          className="text-small text-accent-text"
                          onClick={cancelOf(m)}
                        >
                          {t.stock.card.cancel}
                        </button>
                      ) : muted ? (
                        <span>
                          {fill(t.stock.card.cancelledBy, {
                            name: m.cancelled_by_name ?? t.stock.card.device,
                            date: formatDate(
                              new Date(m.cancelled_at ?? ""),
                              locale,
                            ),
                          })}
                        </span>
                      ) : (
                        <span>
                          {fill(t.stock.card.left, {
                            quantity: quantity(m.on_hand_after),
                          })}
                        </span>
                      )}
                    </span>
                  </li>
                );
              })}
            </ul>
          </>
        )}
        <p className="text-caption text-text-muted max-md:hidden">
          {t.stock.card.footnote}
        </p>
        <p className="text-caption text-text-muted md:hidden">
          {t.stock.card.phoneFootnote}
        </p>
      </div>

      {stocks && (
        <div className="fixed inset-x-0 bottom-0 z-20 flex flex-col gap-3 border-t border-border-default bg-bg-canvas px-5 py-4 md:hidden">
          <Button
            variant="primary"
            large
            className="w-full"
            onClick={() => setAdding(true)}
          >
            {t.stock.supply.add}
          </Button>
          {converts && (
            <Button
              large
              className="w-full"
              onClick={() => setConverting(true)}
            >
              {t.stock.convert.open}
            </Button>
          )}
        </div>
      )}
      {converting && (
        <ConvertDialog
          orgId={orgId}
          pointId={pointId}
          pointName={pointName}
          balances={balances.data?.products ?? [b]}
          product={productId}
          onClose={() => setConverting(false)}
        />
      )}
      {adding && (
        <SupplyDialog
          orgId={orgId}
          pointId={pointId}
          pointName={pointName}
          balances={balances.data?.products ?? [b]}
          product={productId}
          onClose={() => setAdding(false)}
        />
      )}
      {limiting && (
        <LimitsDialog
          orgId={orgId}
          pointId={pointId}
          productId={productId}
          name={b.name}
          unit={unit}
          limits={b.limits}
          onClose={() => setLimiting(false)}
        />
      )}
      {repricing !== null && (
        <PriceDialog
          orgId={orgId}
          pointId={pointId}
          unit={unit}
          batch={repricing}
          onClose={() => setRepricing(null)}
        />
      )}
      {unconverting?.conversion !== undefined && (
        <CancelConversionDialog
          orgId={orgId}
          pointId={pointId}
          conversionId={unconverting.conversion.id}
          onClose={() => setUnconverting(null)}
        />
      )}
      {cancelling !== null && (
        <CancelDialog
          orgId={orgId}
          pointId={pointId}
          quantity={quantity(cancelling.quantity)}
          supply={cancelling}
          onClose={() => setCancelling(null)}
        />
      )}
    </BlocksPage>
  );
}

/** A figure in the base unit as the limits' fields show it: kilograms, litres or pieces. */
function limitField(base: string | undefined, unit: Unit): string {
  if (base === undefined) {
    return "";
  }
  const n = unit === "pcs" ? Number(base) : Number(base) / 1000;
  return String(Number(n.toFixed(4)));
}

/** A figure typed in kilograms, litres or pieces, in the base unit as the API takes it. */
function limitBase(value: number, unit: Unit): string {
  return (unit === "pcs" ? value : value * 1000).toFixed(4);
}

/**
 * The limits of a product at a point (#1018), with point.purchasing.edit: a minimum and the figure a
 * restock brings it up to, in kilograms, litres or pieces. Both or neither: emptying both removes them,
 * one alone says that the other is needed; a refusal of the API is shown as it names it. See
 * docs/web/stock.md#limits-of-a-product and docs/operations/supply/restocking.md#limits.
 */
function LimitsDialog({
  orgId,
  pointId,
  productId,
  name,
  unit,
  limits,
  onClose,
}: {
  orgId: string;
  pointId: string;
  productId: string;
  name: string;
  unit: Unit;
  limits: ProductStock["balance"]["limits"];
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const formId = useId();
  const [minimum, setMinimum] = useState(limitField(limits?.minimum, unit));
  const [upTo, setUpTo] = useState(limitField(limits?.up_to, unit));
  const low = decimalOf(minimum, 3);
  const high = decimalOf(upTo, 3);
  const empty = minimum.trim() === "" && upTo.trim() === "";
  const invalid = (typed: string, value: number | undefined) =>
    typed.trim() !== "" && (value === undefined || value <= 0);
  const missing = (typed: string, other: string) =>
    typed.trim() === "" && other.trim() !== "";
  // The minimum is below the other, said in the fields' own terms before the API is asked.
  const disordered =
    low !== undefined && high !== undefined && low > 0 && high <= low;
  const ready = empty
    ? limits !== undefined
    : low !== undefined &&
      high !== undefined &&
      low > 0 &&
      high > 0 &&
      !disordered;
  const save = useMutation({
    mutationFn: async () => {
      const path = { org_id: orgId, point_id: pointId, product_id: productId };
      if (empty) {
        const { error, response } = await client.DELETE(
          "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}/limits",
          { params: { path } },
        );
        return response.ok ? null : refused(response, error);
      }
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}/limits",
        {
          params: { path },
          body: {
            minimum: limitBase(low ?? 0, unit),
            up_to: limitBase(high ?? 0, unit),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "stock", "points", pointId],
      });
      onClose();
    },
  });
  const error = (typed: string, value: number | undefined, other: string) =>
    invalid(typed, value)
      ? { error: t.stock.card.limitsInvalid }
      : missing(typed, other)
        ? { error: t.stock.card.limitsOtherNeeded }
        : {};
  return (
    <Modal
      title={fill(t.stock.card.limitsTitle, { name })}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {t.stock.card.limitsCancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            type="submit"
            form={formId}
            disabled={!ready || save.isPending}
          >
            {t.stock.card.limitsSave}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          if (ready) {
            save.mutate();
          }
        }}
      >
        <Input
          label={t.stock.card.limitsMinimum[unit]}
          inputMode="decimal"
          value={minimum}
          maxLength={20}
          onChange={(e) => setMinimum(e.target.value)}
          {...error(minimum, low, upTo)}
        />
        <Input
          label={t.stock.card.limitsUpTo[unit]}
          inputMode="decimal"
          value={upTo}
          maxLength={20}
          hint={t.stock.card.limitsHelp}
          onChange={(e) => setUpTo(e.target.value)}
          {...(disordered
            ? { error: t.stock.card.limitsOrder }
            : error(upTo, high, minimum))}
        />
        {save.error !== null && (
          <Banner tone="error">{message(save.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/** Changing a batch's price, with point.prices.edit: for a price entered wrongly. */
function PriceDialog({
  orgId,
  pointId,
  unit,
  batch,
  onClose,
}: {
  orgId: string;
  pointId: string;
  unit: Unit;
  batch: Batch;
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const formId = useId();
  const [price, setPrice] = useState(
    batch.unit_price === undefined ? "" : Number(batch.unit_price).toFixed(2),
  );
  const value = decimalOf(price, 2);
  // The VAT rate as typed, null while it is the batch's own; a batch without one takes none (the vat feature, #1320).
  const [vat, setVat] = useState<string | null>(null);
  const rate =
    batch.vat_rate === undefined ? undefined : rateOf(vat ?? batch.vat_rate);
  const valid =
    value !== undefined && (batch.vat_rate === undefined || rate !== undefined);
  const save = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/stock/points/{point_id}/batches/{batch_id}/price",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, batch_id: batch.id },
          },
          body: {
            price: price.trim().replace(",", "."),
            ...(rate !== undefined && { vat_rate: rate }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "stock", "points", pointId],
      });
      onClose();
    },
  });
  return (
    <Modal
      title={t.stock.card.priceTitle}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {t.stock.card.priceCancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            type="submit"
            form={formId}
            disabled={!valid || save.isPending}
          >
            {t.stock.card.priceSave}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          if (valid) {
            save.mutate();
          }
        }}
      >
        <SumWithVat
          label={t.stock.card.priceLabel[unit]}
          value={price}
          hint={t.stock.card.priceHelp}
          error={
            price !== "" && value === undefined
              ? t.stock.supply.priceInvalid
              : undefined
          }
          onChange={setPrice}
          offered={batch.vat_rate}
          rate={vat}
          onRate={setVat}
          none={t.vat.sellerNone}
        />
        {save.error !== null && (
          <Banner tone="error">{message(save.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/** Cancelling a supply, with point.stock.edit, confirmed; the refusal says why it cannot be. */
function CancelDialog({
  orgId,
  pointId,
  quantity,
  supply,
  onClose,
}: {
  orgId: string;
  pointId: string;
  quantity: string;
  supply: Movement;
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const cancel = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/supplies/{supply_id}/cancel",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, supply_id: supply.id },
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "stock", "points", pointId],
      });
      onClose();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.stock.card.cancelTitle, { quantity })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.stock.card.keep}</Button>
          <Button
            variant="danger"
            disabled={cancel.isPending}
            onClick={() => cancel.mutate()}
          >
            {t.stock.card.cancelConfirm}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-body text-text-secondary">
          {t.stock.card.cancelText}
        </p>
        {cancel.error !== null && (
          <Banner tone="error">{message(cancel.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/**
 * Cancelling a conversion (#1000), confirmed, with point.stock.edit: both movements are written back on
 * its own day at the figures they had; a refusal names what is in the way. See
 * docs/operations/stock/conversion.md#a-mistake.
 */
function CancelConversionDialog({
  orgId,
  pointId,
  conversionId,
  onClose,
}: {
  orgId: string;
  pointId: string;
  conversionId: string;
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const cancel = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/conversions/{conversion_id}/cancel",
        {
          params: {
            path: {
              org_id: orgId,
              point_id: pointId,
              conversion_id: conversionId,
            },
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "stock", "points", pointId],
      });
      onClose();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={t.stock.card.unconvertTitle}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.stock.card.keep}</Button>
          <Button
            variant="danger"
            disabled={cancel.isPending}
            onClick={() => cancel.mutate()}
          >
            {t.stock.card.unconvertConfirm}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-body text-text-secondary">
          {t.stock.card.unconvertText}
        </p>
        {cancel.error !== null && (
          <Banner tone="error">{message(cancel.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}
