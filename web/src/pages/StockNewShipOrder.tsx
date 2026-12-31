import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { X } from "lucide-react";
import { useState } from "react";
import { useNavigate } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Input } from "../components/ui/Input";
import { Segmented } from "../components/ui/Segmented";
import { Select } from "../components/ui/Select";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { CodedError, codeOf, message, refused } from "../lib/errors";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useMoney } from "../lib/money";
import { decimalOf, quantityOf, useSalesInStock } from "./Stock";
import { entryOf, entryUnit } from "./StockCounts";
import { CompleteGuestDialog } from "./StockShipOrder";

// A new order to ship (#816, the shipments feature), from the mock-ups "stock new order for a guest": for
// whom — a point, or a guest with a name, a telephone, an address and the delivery price — the day it is
// needed, a comment, and the products: the quantity, what is available here, how much is from stock — all
// that is available, up to the quantity, until changed — and what is left to make or, of a product without a
// recipe, to buy. A guest's products come at their external prices, with the sum and what is to pay. Open the
// order, or Complete the order, which for a guest asks how it was paid. See docs/web/stock.md#orders.

type Order = components["schemas"]["Order"];
type Unit = components["schemas"]["OrderLine"]["base_unit"];
type Line = { product: string; quantity: string; fromStock?: string };

/** A day n days after today on this device, as the API takes it. */
function dayFromToday(n: number): string {
  const d = new Date();
  d.setDate(d.getDate() + n);
  return d.toLocaleDateString("sv");
}

/** A typed decimal, with a comma as a point. */
function typed(v: string): string {
  return v.trim().replace(",", ".");
}

export function NewShipOrder({
  orgId,
  pointId,
}: {
  orgId: string;
  pointId: string;
}) {
  const t = useT();
  const f = t.stock.orders.newShip;
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  // With the sales feature a new order here is for a point: guests' orders are in Sales (#1136).
  const sales = useSalesInStock();
  const [who, setWho] = useState<"point" | "guest">("point");
  const guest = who === "guest";
  const [customer, setCustomer] = useState("");
  const [name, setName] = useState("");
  const [phone, setPhone] = useState("");
  const [address, setAddress] = useState("");
  const [delivery, setDelivery] = useState("");
  const [day, setDay] = useState(dayFromToday(1));
  const [comment, setComment] = useState("");
  const [lines, setLines] = useState<Line[]>([{ product: "", quantity: "" }]);
  const [paying, setPaying] = useState<Order | undefined>();
  const directory = useQuery({
    queryKey: ["orgs", orgId, "stock", "directory"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/directory",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  // What a guest is offered here, at the point's external prices.
  const offered = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", pointId, "guest-products"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/guest-products",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      return data ?? refused(response, error);
    },
    enabled: guest,
  });
  const balances = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", pointId, "balances"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/balances",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const cards = directory.data?.cards ?? [];
  const guestCards = offered.data?.products ?? [];
  const options = guest
    ? guestCards
    : cards.map((c) => ({ id: c.id, name: c.name, base_unit: c.base_unit }));
  const points = (directory.data?.points ?? []).filter((p) => p.id !== pointId);
  const unitOf = (product: string): Unit =>
    options.find((c) => c.id === product)?.base_unit ?? "pcs";
  const quantity = (q: number, unit: Unit) =>
    quantityOf(String(q), unit, t, language, locale);
  // In the base unit: what is available here, and what is typed in kg, l or pieces.
  const availableOf = (product: string) =>
    Number(
      balances.data?.products.find((b) => b.product_id === product)
        ?.available ?? "0",
    );
  const base = (v: string, unit: Unit) => {
    const n = decimalOf(v, 4);
    return n === undefined ? undefined : unit === "pcs" ? n : n * 1000;
  };
  const fromStockOf = (l: Line): string => {
    if (l.fromStock !== undefined) {
      return l.fromStock;
    }
    const unit = unitOf(l.product);
    const q = base(l.quantity, unit) ?? 0;
    return entryOf(
      String(Math.max(Math.min(availableOf(l.product), q), 0)),
      unit,
      locale,
    );
  };
  const priceOf = (product: string) =>
    guestCards.find((c) => c.id === product)?.price;
  // A line's sum in whole cents, rounded half up as the server does.
  const centsOf = (l: Line) => {
    const price = priceOf(l.product);
    const q = decimalOf(l.quantity, 4);
    if (price === undefined || q === undefined) {
      return undefined;
    }
    return Math.floor(
      (Math.round(Number(price) * 100) * Math.round(q * 10000) + 5000) / 10000,
    );
  };
  const deliveryValue = decimalOf(delivery, 2);
  const toPay =
    lines.reduce((sum, l) => sum + (centsOf(l) ?? 0), 0) +
    Math.round((deliveryValue ?? 0) * 100);
  const plain = (v: string) =>
    new Intl.NumberFormat(locale, {
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(Number(v));
  // What is left to make, or of a product without a recipe what is missing, to buy.
  const left = (l: Line) => {
    if (l.product === "") {
      return "";
    }
    const unit = unitOf(l.product);
    const rest =
      (base(l.quantity, unit) ?? 0) - (base(fromStockOf(l), unit) ?? 0);
    if (rest <= 0) {
      return <span className="text-status-positive-text">{f.allInStock}</span>;
    }
    const recipe = cards.find((c) => c.id === l.product)?.recipe === true;
    return recipe ? (
      <span className="text-body-strong">{quantity(rest, unit)}</span>
    ) : (
      <span className="text-status-missed-text">
        {fill(t.stock.orders.ship.toBuy, { quantity: quantity(rest, unit) })}
      </span>
    );
  };
  const set = (i: number, change: Partial<Line>) =>
    setLines(lines.map((l, j) => (j === i ? { ...l, ...change } : l)));
  const choose = (to: "point" | "guest") => {
    setWho(to);
    setLines([{ product: "", quantity: "" }]);
  };
  const refresh = () =>
    queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "stock", "points", pointId],
    });
  const opened = (o: Order) =>
    navigate(`/orgs/${orgId}/points/${pointId}/orders/${o.id}`);
  const create = useMutation({
    mutationFn: async (completing: boolean) => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders",
        {
          params: { path: { org_id: orgId, point_id: pointId } },
          body: {
            type: "shipment",
            needed_on: day,
            ...(comment.trim() !== "" && { comment: comment.trim() }),
            ...(guest
              ? {
                  guest: {
                    name: name.trim(),
                    phone: phone.trim(),
                    address: address.trim(),
                    delivery_price: typed(delivery === "" ? "0" : delivery),
                  },
                }
              : { customer_point_id: customer }),
            lines: lines.map((l) => ({
              product_id: l.product,
              quantity: typed(l.quantity),
              unit: entryUnit(unitOf(l.product)),
              ...(l.fromStock !== undefined && {
                from_stock: typed(l.fromStock),
              }),
            })),
          },
        },
      );
      const o = data ?? refused(response, error);
      // A point's order completes at once; a guest's asks how it was paid first. A refusal of completing
      // leaves it open, and its page says why.
      if (completing && !guest) {
        const done = await client.POST(
          "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/complete",
          {
            params: {
              path: { org_id: orgId, point_id: pointId, order_id: o.id },
            },
            body: {},
          },
        );
        if (done.data === undefined) {
          return {
            o,
            completing,
            refusal: message(
              codeOf(done.error) === undefined
                ? new Error(t.stock.orders.newShip.notCompleted)
                : new CodedError(
                    codeOf(done.error)?.code ?? "",
                    codeOf(done.error)?.params ?? {},
                  ),
            ),
          };
        }
      }
      return { o, completing, refusal: undefined };
    },
    onSuccess: async ({ o, completing, refusal }) => {
      await refresh();
      if (completing && guest) {
        setPaying(o);
        return;
      }
      navigate(`/orgs/${orgId}/points/${pointId}/orders/${o.id}`, {
        ...(refusal !== undefined && { state: { refused: refusal } }),
      });
    },
  });
  const valid =
    day !== "" &&
    lines.length > 0 &&
    lines.every(
      (l) =>
        l.product !== "" &&
        Number(decimalOf(l.quantity, 4) ?? 0) > 0 &&
        decimalOf(fromStockOf(l), 4) !== undefined,
    ) &&
    new Set(lines.map((l) => l.product)).size === lines.length &&
    (guest
      ? name.trim() !== "" &&
        phone.trim() !== "" &&
        address.trim() !== "" &&
        (delivery === "" || deliveryValue !== undefined)
      : customer !== "");
  // Complete waits, with the reason, while a product without a recipe is missing or more is taken from
  // stock than is there or than the quantity (#816, as on an open order).
  const missing = lines.filter((l) => {
    if (l.product === "") {
      return false;
    }
    const unit = unitOf(l.product);
    const rest =
      (base(l.quantity, unit) ?? 0) - (base(fromStockOf(l), unit) ?? 0);
    return rest > 0 && cards.find((c) => c.id === l.product)?.recipe !== true;
  });
  const over = lines.filter((l) => {
    if (l.product === "") {
      return false;
    }
    const unit = unitOf(l.product);
    const from = base(fromStockOf(l), unit) ?? 0;
    return (
      from > availableOf(l.product) || from > (base(l.quantity, unit) ?? 0)
    );
  });
  const nameOf = (product: string) =>
    options.find((c) => c.id === product)?.name ?? "";
  const reason =
    over.length > 0
      ? fill(f.overReason, {
          names: over.map((l) => nameOf(l.product)).join(", "),
        })
      : missing.length > 0
        ? fill(t.stock.orders.ship.missingReason, {
            names: missing.map((l) => nameOf(l.product)).join(", "),
          })
        : undefined;
  const field = (
    i: number,
    which: "quantity" | "fromStock",
    label: string,
    value: string,
    wide = false,
  ) => (
    <input
      aria-label={label}
      inputMode="decimal"
      maxLength={20}
      className={`${wide ? "h-11 w-full" : "h-9 w-24"} rounded-control border border-border-default bg-bg-canvas px-3 text-right text-body tabular-nums`}
      value={value}
      onChange={(e) => set(i, { [which]: e.target.value })}
    />
  );
  const productSelect = (i: number, l: Line) => (
    <Select
      aria-label={fill(f.productN, { n: String(i + 1) })}
      placeholder={f.choose}
      value={l.product}
      onChange={(e) =>
        set(i, { product: e.target.value, fromStock: undefined })
      }
    >
      {options.map((c) => (
        <option key={c.id} value={c.id}>
          {c.name}
        </option>
      ))}
    </Select>
  );

  return (
    <div className="flex flex-col gap-6">
      <div className="grid gap-4 md:grid-cols-3">
        {!sales && (
          <div className="flex flex-col gap-1.5">
            <span className="text-small font-semibold text-text-primary">
              {f.forWhom}
            </span>
            <div className="*:w-full *:*:flex-1">
              <Segmented
                label={f.forWhom}
                options={[
                  { value: "point", label: f.aPoint },
                  { value: "guest", label: f.aGuest },
                ]}
                value={who}
                onChange={choose}
              />
            </div>
          </div>
        )}
        {!guest && (
          <Select
            label={f.point}
            placeholder={f.choosePoint}
            value={customer}
            onChange={(e) => setCustomer(e.target.value)}
          >
            {points.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </Select>
        )}
        <Input
          label={f.neededOn}
          type="date"
          value={day}
          onChange={(e) => setDay(e.target.value)}
        />
      </div>
      {guest && (
        <div className="grid gap-4 md:grid-cols-3">
          <Input
            label={f.name}
            maxLength={100}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <Input
            label={f.phone}
            type="tel"
            maxLength={30}
            value={phone}
            onChange={(e) => setPhone(e.target.value)}
          />
          <Input
            label={f.comment}
            maxLength={500}
            value={comment}
            onChange={(e) => setComment(e.target.value)}
          />
          <div className="md:col-span-2">
            <Input
              label={f.address}
              maxLength={300}
              value={address}
              onChange={(e) => setAddress(e.target.value)}
            />
          </div>
        </div>
      )}
      {!guest && (
        <Input
          label={f.comment}
          maxLength={500}
          value={comment}
          onChange={(e) => setComment(e.target.value)}
        />
      )}

      <div className="flex flex-col gap-3">
        <h2 className="text-h3 text-text-primary">
          {t.stock.orders.ship.whatIsInTheOrder}
        </h2>
        {guest && offered.error !== null && (
          <Banner tone="error">{message(offered.error)}</Banner>
        )}
        <div className="max-md:hidden">
          <Table
            columns={[
              { label: f.product },
              { label: f.quantity, align: "right" },
              { label: f.available, align: "right" },
              { label: f.fromStock, align: "right" },
              { label: f.toMake, align: "right" },
              ...(guest
                ? [
                    { label: f.price, align: "right" as const },
                    { label: f.sum, align: "right" as const },
                  ]
                : []),
              { label: "" },
            ]}
          >
            {lines.map((l, i) => {
              const unit = unitOf(l.product);
              const cents = centsOf(l);
              return (
                <TableRow key={i}>
                  <TableCell>{productSelect(i, l)}</TableCell>
                  <TableCell align="right">
                    {field(
                      i,
                      "quantity",
                      fill(f.quantityOf, { n: String(i + 1) }),
                      l.quantity,
                    )}
                  </TableCell>
                  <TableCell align="right">
                    {l.product === ""
                      ? ""
                      : quantity(availableOf(l.product), unit)}
                  </TableCell>
                  <TableCell align="right">
                    {field(
                      i,
                      "fromStock",
                      fill(f.fromStockOf, { n: String(i + 1) }),
                      l.product === "" ? "" : fromStockOf(l),
                    )}
                  </TableCell>
                  <TableCell align="right">{left(l)}</TableCell>
                  {guest && (
                    <>
                      <TableCell align="right">
                        {priceOf(l.product) === undefined
                          ? ""
                          : plain(priceOf(l.product) ?? "0")}
                      </TableCell>
                      <TableCell align="right">
                        {cents === undefined ? "" : plain(String(cents / 100))}
                      </TableCell>
                    </>
                  )}
                  <TableCell align="right">
                    <button
                      type="button"
                      aria-label={fill(f.remove, { n: String(i + 1) })}
                      className="text-text-muted hover:text-text-primary disabled:opacity-40"
                      disabled={lines.length === 1}
                      onClick={() => setLines(lines.filter((_, j) => j !== i))}
                    >
                      <Icon icon={X} />
                    </button>
                  </TableCell>
                </TableRow>
              );
            })}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {lines.map((l, i) => {
            const unit = unitOf(l.product);
            const cents = centsOf(l);
            return (
              <li
                key={i}
                className="flex flex-col gap-3 rounded-card border border-border-default bg-bg-canvas p-4"
              >
                <span className="flex items-center justify-between gap-3">
                  <span className="flex-1">{productSelect(i, l)}</span>
                  {guest && cents !== undefined && (
                    <span className="text-body-strong">
                      {money(String(cents / 100))}
                    </span>
                  )}
                </span>
                {l.product !== "" && (
                  <span className="text-right text-caption text-text-muted">
                    {fill(f.availableLine, {
                      quantity: quantity(availableOf(l.product), unit),
                    })}
                  </span>
                )}
                <span className="grid grid-cols-3 items-end gap-3">
                  <label className="flex flex-col gap-1">
                    <span className="text-caption text-text-muted">
                      {f.quantity}
                    </span>
                    {field(
                      i,
                      "quantity",
                      fill(f.quantityOf, { n: String(i + 1) }),
                      l.quantity,
                      true,
                    )}
                  </label>
                  <label className="flex flex-col gap-1">
                    <span className="text-caption text-text-muted">
                      {f.fromStock}
                    </span>
                    {field(
                      i,
                      "fromStock",
                      fill(f.fromStockOf, { n: String(i + 1) }),
                      l.product === "" ? "" : fromStockOf(l),
                      true,
                    )}
                  </label>
                  <span className="flex h-11 items-center justify-end">
                    {left(l)}
                  </span>
                </span>
              </li>
            );
          })}
        </ul>
        <button
          type="button"
          className="self-start text-small text-accent-text"
          onClick={() => setLines([...lines, { product: "", quantity: "" }])}
        >
          {t.stock.orders.ship.addProduct}
        </button>
        {guest && (
          <div className="flex flex-col gap-3 md:ml-auto md:w-86">
            <div className="flex items-center justify-between gap-4">
              <span className="text-body text-text-primary">{f.delivery}</span>
              <Input
                aria-label={f.delivery}
                inputMode="decimal"
                maxLength={12}
                className="w-24 text-right"
                value={delivery}
                onChange={(e) => setDelivery(e.target.value)}
              />
            </div>
            <div className="flex items-center justify-between gap-4 border-t border-border-default pt-3">
              <span className="text-h3 text-text-primary">{f.toPay}</span>
              <span className="text-h3 tabular-nums text-text-primary">
                {money((toPay / 100).toFixed(2))}
              </span>
            </div>
          </div>
        )}
      </div>
      <p className="text-caption text-text-muted">{f.footnote}</p>
      {create.error !== null && (
        <Banner tone="error">{message(create.error)}</Banner>
      )}
      <div className="flex flex-col-reverse gap-3 md:flex-row md:justify-end">
        <Button
          large
          disabled={!valid || create.isPending}
          onClick={() => create.mutate(false)}
        >
          {t.stock.orders.form.open}
        </Button>
        <Button
          variant="primary"
          large
          disabled={!valid || reason !== undefined || create.isPending}
          onClick={() => create.mutate(true)}
        >
          {t.stock.orders.form.complete}
        </Button>
      </div>
      {valid && reason !== undefined && (
        <p className="text-small text-status-missed-text md:text-right">
          {reason}
        </p>
      )}
      {paying !== undefined && (
        <CompleteGuestDialog
          orgId={orgId}
          pointId={pointId}
          order={paying}
          onClose={() => opened(paying)}
          onDone={async () => {
            await refresh();
            opened(paying);
          }}
        />
      )}
    </div>
  );
}
