import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Minus, Plus, Search } from "lucide-react";
import { type ReactNode, useRef, useState } from "react";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { LargeWindow, Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { PeriodPopover } from "../components/ui/PeriodPicker";
import { pinnedFilters } from "../components/ui/pinned";
import { Segmented } from "../components/ui/Segmented";
import { named, Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { useMoney } from "../lib/money";
import { useForPoint, useRefreshPointOrders } from "./pointOrders";
import { decimalOf, quantityOf } from "./Stock";

// New order in Sales (#1129, the sales feature), from the mock-ups "sales new order" and "sales the order before
// payment": the till, in a window over the tab it was opened from, 24 px from every edge, a full page on a
// phone, with the name of the point in its title. The products with an external price at the point as tiles with
// the name and the price, a search by name and the categories in a row above; a tap adds one, the next one more, and a product sold by
// weight or volume asks its quantity. The order stands at the right — on a phone a bar at the bottom with how
// many and the sum opens it as a page: the type at its top, the first the point works with chosen; each line with
// its name, the quantity with minus and plus, and its sum; what is to pay; the payment, none chosen, which Take
// payment and Paid and completed wait for. After writing the window closes and the page names the number; refused,
// it stays with everything in it and says why. Closed by the cross or Escape with products in it, it asks whether to
// drop the order. No explanations stand here. A line's discount opens the list, and Discount on the order gives
// one to every line, in place of theirs; a line with one shows its name, the old sum struck through and the new one, counted as the
// server counts it. Any number of tags from the list, and a comment (#1130). Delivery, at a point with
// Shipment on, adds a name, a telephone, an address, the day — tomorrow until changed — and the delivery price,
// which is in what is to pay; it has Take payment and no Paid and completed (#1131). See
// docs/web/sales.md#new-order.
//
// For a point, at a point with Shipment on (#1367), is an order for another point without a request: it asks which point
// and for which day, its tiles are what is kept in stock with how much is available in place of the price, and it has no
// discounts, tags and payment; Open the order, or Open and complete in one act. Changing the type to it or from it keeps
// the products offered there too and names those that are not.

type SalePoint = components["schemas"]["SalePoint"];
type SaleProduct = components["schemas"]["SaleProduct"];
type Kind = "on_site" | "takeaway" | "shipment" | "point";
/** A product as a tile: with its price for a guest, with what is available for a point. */
type Tile = Omit<SaleProduct, "price"> & { price?: string; available?: string };
/** The order just written, for the message: its number, and whether it is paid, open or completed. */
export type Written = { number: number; how: "paid" | "opened" | "completed" };
/** A delivery's guest, day and price as typed. */
type Guest = {
  name: string;
  phone: string;
  address: string;
  neededOn: string;
  price: string;
};
type Payment = "" | "cash" | "card" | "transfer";
type SaleDiscount = components["schemas"]["SaleDiscount"];
type SaleTag = components["schemas"]["SaleTag"];
/** A line of the order: the product and its quantity, in pieces or in kg / l as typed, and its discount. */
type Line = { product: string; quantity: string; discount?: string };
/** A line's sum in whole cents before its discount, and after it. */
export type Priced = { gross: number; total: number };

/** The types of a new order here, in their order: On site, Takeaway, and with Shipment on Delivery and For a point. */
export function saleKinds(point: SalePoint): Kind[] {
  const kinds: Kind[] = [];
  if (point.on_site) {
    kinds.push("on_site");
  }
  if (point.takeaway) {
    kinds.push("takeaway");
  }
  if (point.shipment) {
    kinds.push("shipment", "point");
  }
  return kinds;
}

/** Tomorrow on the point's clock (#1210), as the API takes a day: a delivery's day until changed. */
function tomorrow(timeZone: string): string {
  const d = new Date(
    `${new Date().toLocaleDateString("sv", { timeZone })}T00:00:00Z`,
  );
  d.setUTCDate(d.getUTCDate() + 1);
  return d.toISOString().slice(0, 10);
}

/** An empty delivery. */
function noGuest(timeZone: string): Guest {
  return {
    name: "",
    phone: "",
    address: "",
    neededOn: tomorrow(timeZone),
    price: "",
  };
}

/** Whether a delivery is filled in as the API takes it: a name, a telephone, an address, a day and a price. */
export function guestReady(g: Guest): boolean {
  const price = g.price.trim().replace(",", ".");
  return (
    [
      [g.name, 100],
      [g.phone, 30],
      [g.address, 300],
    ].every(([v, max]) => {
      const n = String(v).trim().length;
      return n > 0 && n <= Number(max);
    }) &&
    g.neededOn !== "" &&
    /^\d+([.]\d{1,2})?$/.test(price)
  );
}

/** A line's sum in whole cents: the price of a kilogram, litre or piece times the quantity, rounded half up as the server does. */
export function lineCents(price: string, quantity: string): number {
  const q = decimalOf(quantity, 4) ?? 0;
  return Math.floor(
    (Math.round(Number(price) * 100) * Math.round(q * 10000) + 5000) / 10000,
  );
}

/**
 * The lines' sums as the server counts them (docs/operations/selling/order.md#lines), in whole cents: each line's
 * gross rounded half up; a percentage takes off its share of the gross, rounded; a sum takes off up to the line's
 * gross. A discount on the order replaces the lines' own: a percentage on every line, a sum shared by the lines'
 * grosses, the last taking what is left. A total never goes below zero.
 */
export function priceOrder(
  lines: readonly {
    price: string;
    quantity: string;
    discount?: SaleDiscount;
  }[],
  whole?: SaleDiscount,
): Priced[] {
  // The gross in hundredths of a cent, exact.
  const g = lines.map(
    (l) =>
      BigInt(Math.round(Number(l.price) * 100)) *
      BigInt(Math.round((decimalOf(l.quantity, 4) ?? 0) * 10000)),
  );
  const grossCents = g.map((x) => (x + 5000n) / 10000n);
  const cents = (d: SaleDiscount) => BigInt(Math.round(Number(d.value) * 100));
  const percentOff = (gross: bigint, d: SaleDiscount) =>
    (gross * cents(d) + 50000000n) / 100000000n;
  const least = (a: bigint, b: bigint) => (a < b ? a : b);
  let off: bigint[];
  if (whole !== undefined && whole.kind === "percent") {
    off = g.map((x) => percentOff(x, whole));
  } else if (whole !== undefined) {
    const sum = grossCents.reduce((a, b) => a + b, 0n);
    const v = least(cents(whole), sum);
    let left = v;
    off = grossCents.map((gross, i) => {
      const share =
        i < lines.length - 1 && sum > 0n
          ? (2n * v * gross + sum) / (2n * sum)
          : left;
      const o = least(share, gross);
      left -= o;
      return o;
    });
  } else {
    off = lines.map((l, i) => {
      const d = l.discount;
      const gross = g[i] ?? 0n;
      if (d === undefined) {
        return 0n;
      }
      return d.kind === "percent"
        ? percentOff(gross, d)
        : least(cents(d), grossCents[i] ?? 0n);
    });
  }
  return g.map((x, i) => {
    const rest = x - (off[i] ?? 0n) * 10000n;
    return {
      gross: Number(grossCents[i] ?? 0n),
      total: rest <= 0n ? 0 : Number((rest + 5000n) / 10000n),
    };
  });
}

/** Whole cents as the API writes an amount. */
function amountOf(cents: number): string {
  return (cents / 100).toFixed(2);
}

function useSaleProducts(orgId: string, pointId: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "sales", "points", pointId, "products"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points/{point_id}/products",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      return (data ?? refused(response, error)).products;
    },
  });
}

/** A chip of a row of choices: chosen in the accent colour. */
function Chip({
  on,
  onClick,
  children,
}: {
  on: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={`inline-flex h-8 shrink-0 items-center rounded-full border px-4 text-small focus-visible:outline-2 focus-visible:outline-accent-default ${
        on
          ? "border-accent-border bg-accent-subtle text-accent-text"
          : "border-border-control bg-bg-canvas text-text-primary"
      }`}
    >
      {children}
    </button>
  );
}

/** How a discount reads: `20%`, or a sum. */
function useDiscountValue() {
  const money = useMoney();
  return (d: SaleDiscount) =>
    d.kind === "percent" ? `${Number(d.value)}%` : money(d.value);
}

/**
 * A link that opens the list of discounts — under it on a desktop, a bottom sheet on a phone: No discount, then
 * each by name with its value; the one chosen is marked.
 */
function DiscountChooser({
  discounts,
  chosen,
  onChoose,
  label,
  name,
  title,
}: {
  discounts: readonly SaleDiscount[];
  chosen: string | undefined;
  onChoose: (id: string | undefined) => void;
  // What the link says: Discount, Discount on the order, or the chosen one's name and value.
  label: string;
  // The link's accessible name.
  name: string;
  // The sheet's title on a phone: Discount on Brownie, Discount on the order.
  title: string;
}) {
  const t = useT();
  const f = t.sales.new;
  const valueOf = useDiscountValue();
  const [open, setOpen] = useState(false);
  const anchor = useRef<HTMLButtonElement>(null);
  const close = () => {
    setOpen(false);
    anchor.current?.focus();
  };
  const option = (
    id: string | undefined,
    text: string,
    value: string | undefined,
  ) => {
    const on = id === chosen;
    return (
      <button
        key={id ?? ""}
        type="button"
        aria-pressed={on}
        onClick={() => {
          close();
          onChoose(id);
        }}
        className={`flex h-12 w-full items-center justify-between gap-4 rounded-small-card border px-4 text-left text-body focus-visible:outline-2 focus-visible:outline-accent-default md:h-11 md:rounded-control md:border-transparent md:px-3 ${
          on
            ? "border-accent-border bg-accent-subtle text-accent-text"
            : "border-border-default text-text-primary hover:bg-bg-subtle"
        }`}
      >
        <span>{text}</span>
        {value !== undefined && <span className="tabular-nums">{value}</span>}
      </button>
    );
  };
  return (
    <span className="relative">
      <button
        ref={anchor}
        type="button"
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-label={name}
        onClick={() => setOpen((o) => !o)}
        className="text-small text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-accent-default"
      >
        {label}
      </button>
      {open && (
        <PeriodPopover
          title={title}
          anchor={anchor}
          onClose={close}
          footer={null}
          over
        >
          <div className="flex flex-col gap-2 pb-3 md:gap-0.5">
            {option(undefined, f.noDiscount, undefined)}
            {discounts.map((d) => option(d.id, d.name, valueOf(d)))}
          </div>
        </PeriodPopover>
      )}
    </span>
  );
}

/** Asks how much of a product sold by weight or volume, in kilograms or litres. */
function QuantityDialog({
  product,
  quantity,
  onDone,
  onClose,
}: {
  product: Tile;
  quantity: string;
  onDone: (quantity: string) => void;
  onClose: () => void;
}) {
  const t = useT();
  const f = t.sales.new;
  const [value, setValue] = useState(quantity);
  const typed = value.trim().replace(",", ".");
  const n = decimalOf(typed, 4);
  const ok = n !== undefined && n > 0;
  return (
    <Modal
      title={f.quantityTitle}
      context={product.name}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{f.cancel}</Button>
          <Button
            variant="primary"
            disabled={!ok}
            onClick={() => onDone(typed)}
          >
            {f.add}
          </Button>
        </>
      }
    >
      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (ok) {
            onDone(typed);
          }
        }}
      >
        <Input
          label={product.base_unit === "ml" ? f.quantityL : f.quantityKg}
          inputMode="decimal"
          autoFocus
          value={value}
          onChange={(e) => setValue(e.target.value)}
          {...(value.trim() !== "" && !ok && { error: f.quantityWrong })}
        />
      </form>
    </Modal>
  );
}

/** The fields of a delivery: the guest's name and telephone side by side on a desktop, the address, the day and the price. */
function GuestFields({
  guest,
  onGuest,
}: {
  guest: Guest;
  onGuest: (g: Guest) => void;
}) {
  const t = useT();
  const f = t.sales.new;
  const set = (key: keyof Guest) => (e: { target: { value: string } }) =>
    onGuest({ ...guest, [key]: e.target.value });
  return (
    <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
      <Input
        label={f.guestName}
        maxLength={100}
        autoComplete="off"
        value={guest.name}
        onChange={set("name")}
      />
      <Input
        label={f.guestPhone}
        type="tel"
        maxLength={30}
        autoComplete="off"
        value={guest.phone}
        onChange={set("phone")}
      />
      <Input
        label={f.guestAddress}
        className="md:col-span-2"
        maxLength={300}
        autoComplete="off"
        value={guest.address}
        onChange={set("address")}
      />
      <div className="grid grid-cols-2 gap-3 md:col-span-2">
        <Input
          label={f.neededOn}
          type="date"
          value={guest.neededOn}
          onChange={set("neededOn")}
        />
        <Input
          label={f.deliveryPrice}
          inputMode="decimal"
          value={guest.price}
          onChange={set("price")}
        />
      </div>
    </div>
  );
}

/** For which point and for which day, side by side. */
function ForPointFields({
  points,
  chosen,
  onPoint,
  day,
  onDay,
}: {
  points: readonly { id: string; name: string }[];
  chosen: string;
  onPoint: (id: string) => void;
  day: string;
  onDay: (day: string) => void;
}) {
  const t = useT();
  const f = t.sales.new;
  return (
    <div className="grid grid-cols-2 gap-3">
      <Select
        label={f.whichPoint}
        placeholder={f.choosePoint}
        value={chosen}
        onChange={onPoint}
        search
        options={named(points)}
      />
      <Input
        label={f.neededOn}
        type="date"
        value={day}
        onChange={(e) => onDay(e.target.value)}
      />
    </div>
  );
}

/**
 * The order: the type, the lines, what is to pay, the payment and the two buttons. On a desktop what is above
 * To pay scrolls and the payment stays at the bottom; on a phone's page all of it scrolls together.
 */
function OrderPanel({
  kinds,
  kind,
  onKind,
  lines,
  products,
  onLess,
  onMore,
  onAsk,
  priced,
  discounts,
  orderDiscount,
  onLineDiscount,
  onOrderDiscount,
  tags,
  chosenTags,
  onTags,
  comment,
  onComment,
  guest,
  forPoint,
  left,
  total,
  payment,
  onPayment,
  error,
  actions,
}: {
  kinds: Kind[];
  kind: Kind | undefined;
  onKind: (k: Kind) => void;
  lines: Line[];
  products: readonly Tile[];
  onLess: (product: string) => void;
  onMore: (product: string) => void;
  onAsk: (product: string) => void;
  priced: Priced[];
  discounts: readonly SaleDiscount[];
  orderDiscount: string | undefined;
  onLineDiscount: (product: string, id: string | undefined) => void;
  onOrderDiscount: (id: string | undefined) => void;
  tags: readonly SaleTag[];
  chosenTags: readonly string[];
  onTags: (ids: string[]) => void;
  comment: string;
  onComment: (comment: string) => void;
  // A delivery's name, telephone, address, day and price, above the tags.
  guest?: ReactNode;
  // Which point and day, above the lines: an order for a point has no discounts, tags and payment.
  forPoint?: ReactNode;
  // Names the products that are not offered with this type.
  left?: string;
  total: number;
  payment: Payment;
  onPayment: (p: Payment) => void;
  error: unknown;
  // Take payment and Paid and completed, below the payment; none on a phone, where they are pinned to the bottom.
  actions?: ReactNode;
}) {
  const t = useT();
  const f = t.sales.new;
  const money = useMoney();
  const locale = useLocale();
  const { language } = useLanguage();
  const valueOf = useDiscountValue();
  const discountOf = (id: string | undefined) =>
    id === undefined ? undefined : discounts.find((d) => d.id === id);
  const whole = discountOf(orderDiscount);
  return (
    <div className="flex min-h-0 flex-col gap-4 md:flex-1">
      {/* The margin and the padding keep the outline of a focused field from being cut. */}
      <div className="flex flex-col gap-4 md:-m-1 md:flex-1 md:overflow-y-auto md:p-1">
        {kinds.length > 0 && kind !== undefined && (
          <div className="*:w-full *:*:flex-1">
            <Segmented
              label={f.type}
              options={kinds.map((k) => ({ value: k, label: f.types[k] }))}
              value={kind}
              onChange={onKind}
            />
          </div>
        )}
        {forPoint}
        {left !== undefined && <Banner tone="warning">{left}</Banner>}
        {lines.length === 0 ? (
          <p className="text-small text-text-muted">{f.empty}</p>
        ) : (
          <ul className="flex flex-col divide-y divide-border-default">
            {lines.map((l, i) => {
              const p = products.find((x) => x.id === l.product);
              if (p === undefined) {
                return null;
              }
              const pieces = p.base_unit === "pcs";
              const amount = quantityOf(
                String(Number(l.quantity) * (pieces ? 1 : 1000)),
                p.base_unit,
                t,
                language,
                locale,
              );
              const sum = priced[i] ?? { gross: 0, total: 0 };
              // The order's discount stands in place of the line's own.
              const d = whole ?? discountOf(l.discount);
              const named =
                d === undefined
                  ? undefined
                  : fill(f.discountName, { name: d.name, value: valueOf(d) });
              return (
                <li key={l.product} className="flex flex-col gap-2 py-3">
                  <div className="flex items-baseline justify-between gap-4">
                    <span className="text-body-strong text-text-primary">
                      {p.name}
                    </span>
                    <span className="text-body-strong tabular-nums text-text-primary">
                      {forPoint === undefined
                        ? money(amountOf(sum.total))
                        : amount}
                    </span>
                  </div>
                  <div className="flex items-center justify-between gap-3">
                    <div className="flex items-center gap-3">
                      <div className="inline-flex h-8 w-fit items-center rounded-control border border-border-control">
                        <button
                          type="button"
                          aria-label={`${f.less}: ${p.name}`}
                          onClick={() => onLess(l.product)}
                          className="flex h-full w-8 items-center justify-center text-text-secondary focus-visible:outline-2 focus-visible:outline-accent-default"
                        >
                          <Icon icon={Minus} />
                        </button>
                        {pieces ? (
                          <span className="min-w-8 px-1 text-center text-small tabular-nums text-text-primary">
                            {l.quantity}
                          </span>
                        ) : (
                          <button
                            type="button"
                            aria-label={`${f.changeQuantity}: ${p.name}`}
                            onClick={() => onAsk(l.product)}
                            className="px-2 text-small tabular-nums text-text-primary focus-visible:outline-2 focus-visible:outline-accent-default"
                          >
                            {amount}
                          </button>
                        )}
                        <button
                          type="button"
                          aria-label={`${f.more}: ${p.name}`}
                          onClick={() =>
                            pieces ? onMore(l.product) : onAsk(l.product)
                          }
                          className="flex h-full w-8 items-center justify-center text-text-secondary focus-visible:outline-2 focus-visible:outline-accent-default"
                        >
                          <Icon icon={Plus} />
                        </button>
                      </div>
                      {forPoint !== undefined ? null : whole !== undefined ? (
                        <span className="text-small text-accent-text">
                          {named}
                        </span>
                      ) : (
                        <DiscountChooser
                          discounts={discounts}
                          chosen={l.discount}
                          onChoose={(id) => onLineDiscount(l.product, id)}
                          label={named ?? f.discount}
                          name={fill(f.discountOf, { name: p.name })}
                          title={fill(f.discountOn, { name: p.name })}
                        />
                      )}
                    </div>
                    {forPoint === undefined && sum.total !== sum.gross && (
                      <s className="text-caption tabular-nums text-text-muted">
                        {money(amountOf(sum.gross))}
                      </s>
                    )}
                  </div>
                </li>
              );
            })}
          </ul>
        )}
        {forPoint === undefined && lines.length > 0 && (
          <div>
            <DiscountChooser
              discounts={discounts}
              chosen={orderDiscount}
              onChoose={onOrderDiscount}
              label={f.orderDiscount}
              name={f.orderDiscount}
              title={f.orderDiscount}
            />
          </div>
        )}
        {guest}
        {forPoint === undefined && tags.length > 0 && (
          <div className="flex flex-col gap-2">
            <span className="text-body-strong text-text-primary">{f.tags}</span>
            <div
              role="group"
              aria-label={f.tags}
              className="flex flex-wrap gap-2"
            >
              {tags.map((g) => {
                const on = chosenTags.includes(g.id);
                return (
                  <Chip
                    key={g.id}
                    on={on}
                    onClick={() =>
                      onTags(
                        on
                          ? chosenTags.filter((x) => x !== g.id)
                          : [...chosenTags, g.id],
                      )
                    }
                  >
                    {g.name}
                  </Chip>
                );
              })}
            </div>
          </div>
        )}
        <Input
          aria-label={f.comment}
          placeholder={f.comment}
          maxLength={500}
          value={comment}
          onChange={(e) => onComment(e.target.value)}
        />
      </div>
      <div className="flex shrink-0 flex-col gap-4 border-t border-border-default pt-4 md:-mx-5 md:px-5">
        {forPoint === undefined && (
          <>
            <div className="flex items-baseline justify-between gap-4">
              <span className="text-h3 text-text-primary">{f.toPay}</span>
              <span className="text-h1 tabular-nums text-text-primary">
                {money(amountOf(total))}
              </span>
            </div>
            <div className="*:w-full *:*:flex-1">
              <Segmented<Payment>
                label={f.payment}
                options={(["cash", "card", "transfer"] as const).map((v) => ({
                  value: v,
                  label: f.payments[v],
                }))}
                value={payment}
                onChange={onPayment}
              />
            </div>
          </>
        )}
        {error !== null && error !== undefined && (
          <Banner tone="error">{message(error)}</Banner>
        )}
        {actions}
      </div>
    </div>
  );
}

export function SalesNewOrder({
  orgId,
  point,
  onClose,
  onWritten,
}: {
  orgId: string;
  point: SalePoint;
  /** The window goes with nothing written. */
  onClose: () => void;
  /** The order is written: the window goes, and the page names its number. */
  onWritten: (written: Written) => void;
}) {
  const t = useT();
  const f = t.sales.new;
  const money = useMoney();
  const locale = useLocale();
  const { language } = useLanguage();
  const queryClient = useQueryClient();
  const sold = useSaleProducts(orgId, point.id);
  const kinds = saleKinds(point);
  const from = useForPoint(orgId, point.id, point.shipment);
  const refreshPointOrders = useRefreshPointOrders(orgId, point.id);
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("");
  // All that was put in, those not offered with the type chosen too: they come back with a type that has them.
  const [entered, setLines] = useState<Line[]>([]);
  const [chosenKind, setKind] = useState<Kind | undefined>();
  const [payment, setPayment] = useState<Payment>("");
  const [asking, setAsking] = useState<string | undefined>();
  // On a phone, the order opened as a page over the products.
  const [open, setOpen] = useState(false);
  const [dropping, setDropping] = useState(false);
  const [orderDiscount, setOrderDiscount] = useState<string | undefined>();
  const [chosenTags, setTags] = useState<string[]>([]);
  const [comment, setComment] = useState("");
  const [guest, setGuest] = useState<Guest>(() => noGuest(point.timezone));
  const [forWhom, setForWhom] = useState("");
  const [neededOn, setNeededOn] = useState(() => tomorrow(point.timezone));
  const discounts = useQuery({
    queryKey: ["orgs", orgId, "sales", "points", point.id, "discounts"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points/{point_id}/discounts",
        { params: { path: { org_id: orgId, point_id: point.id } } },
      );
      return (data ?? refused(response, error)).discounts;
    },
  });
  const tags = useQuery({
    queryKey: ["orgs", orgId, "sales", "points", point.id, "tags"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points/{point_id}/tags",
        { params: { path: { org_id: orgId, point_id: point.id } } },
      );
      return (data ?? refused(response, error)).tags;
    },
  });
  const discountList = discounts.data ?? [];
  const discountOf = (id: string | undefined) =>
    id === undefined ? undefined : discountList.find((d) => d.id === id);
  const kind =
    chosenKind !== undefined && kinds.includes(chosenKind)
      ? chosenKind
      : kinds[0];
  const toPoint = kind === "point";
  const offered: readonly Tile[] | undefined = toPoint
    ? from.data?.products
    : sold.data;
  const list = offered ?? [];
  const lines =
    offered === undefined
      ? entered
      : entered.filter((l) => offered.some((p) => p.id === l.product));
  const everywhere: readonly Tile[] = [
    ...(sold.data ?? []),
    ...(from.data?.products ?? []),
  ];
  // The products put in that are not offered with this type.
  const leftOut = entered
    .filter((l) => offered !== undefined && !lines.includes(l))
    .map((l) => everywhere.find((p) => p.id === l.product)?.name ?? "");
  const chooseKind = (k: Kind) => {
    if ((k === "point") !== toPoint) {
      setCategory("");
    }
    setKind(k);
  };
  const productOf = (id: string) => list.find((p) => p.id === id);
  const priced = priceOrder(
    lines.map((l) => {
      const d = discountOf(l.discount);
      return {
        price: productOf(l.product)?.price ?? "0",
        quantity: l.quantity,
        ...(d !== undefined && { discount: d }),
      };
    }),
    discountOf(orderDiscount),
  );
  const delivering = kind === "shipment";
  // A delivery's price is in what is to pay, never discounted.
  const deliveryCents = delivering
    ? Math.round(
        (decimalOf(guest.price.trim().replace(",", "."), 2) ?? 0) * 100,
      )
    : 0;
  const total = priced.reduce((sum, p) => sum + p.total, 0) + deliveryCents;
  const count = lines.reduce((n, l) => {
    const p = productOf(l.product);
    return n + (p?.base_unit === "pcs" ? Number(l.quantity) : 1);
  }, 0);

  const put = (product: string, quantity: string) =>
    setLines((ls) =>
      ls.some((l) => l.product === product)
        ? ls.map((l) => (l.product === product ? { ...l, quantity } : l))
        : [...ls, { product, quantity }],
    );
  const more = (product: string) => {
    const line = lines.find((l) => l.product === product);
    put(product, String(Number(line?.quantity ?? "0") + 1));
  };
  // Minus at one takes the line away; a line by weight or volume is one typed amount, so minus takes it away too.
  const less = (product: string) => {
    const line = lines.find((l) => l.product === product);
    const p = productOf(product);
    if (line === undefined) {
      return;
    }
    if (p?.base_unit !== "pcs" || Number(line.quantity) <= 1) {
      setLines((ls) => ls.filter((l) => l.product !== product));
      return;
    }
    put(product, String(Number(line.quantity) - 1));
  };
  const tap = (p: Tile) => {
    if (p.base_unit === "pcs") {
      more(p.id);
    } else {
      setAsking(p.id);
    }
  };

  const bodyLines = () =>
    lines.map((l) => {
      const unit = productOf(l.product)?.base_unit ?? "pcs";
      return {
        product_id: l.product,
        quantity: l.quantity,
        unit: (unit === "g" ? "kg" : unit === "ml" ? "l" : "pcs") as
          "kg" | "l" | "pcs",
        ...(!toPoint &&
          orderDiscount === undefined &&
          l.discount !== undefined && { discount_id: l.discount }),
      };
    });
  const write = useMutation({
    // With no connection it fails at once and says so: a paused order would hold the window, and be written later.
    networkMode: "always",
    mutationFn: async (complete: boolean): Promise<{ number: number }> => {
      if (kind === "point") {
        const { data, error, response } = await client.POST(
          "/v1/orgs/{org_id}/stock/points/{point_id}/orders",
          {
            params: { path: { org_id: orgId, point_id: point.id } },
            body: {
              type: "shipment",
              customer_point_id: forWhom,
              needed_on: neededOn,
              lines: bodyLines(),
              ...(comment.trim() !== "" && { comment: comment.trim() }),
              ...(complete && { complete: true }),
            },
          },
        );
        return data ?? refused(response, error);
      }
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/sales/points/{point_id}/orders",
        {
          params: { path: { org_id: orgId, point_id: point.id } },
          body: {
            type: kind ?? "on_site",
            payment_method: payment,
            lines: bodyLines(),
            ...(orderDiscount !== undefined && { discount_id: orderDiscount }),
            ...(chosenTags.length > 0 && { tag_ids: chosenTags }),
            ...(comment.trim() !== "" && { comment: comment.trim() }),
            ...(delivering && {
              delivery: {
                guest_name: guest.name.trim(),
                guest_phone: guest.phone.trim(),
                guest_address: guest.address.trim(),
                needed_on: guest.neededOn,
                delivery_price: guest.price.trim().replace(",", "."),
              },
            }),
            ...(complete && { complete: true }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: () => {
      if (toPoint) {
        void refreshPointOrders();
        return;
      }
      // The tab under the window: the orders in progress, or the day, which the money stands on at once.
      for (const list of ["orders", "completed"]) {
        void queryClient.invalidateQueries({
          queryKey: ["orgs", orgId, "sales", "points", point.id, list],
        });
      }
    },
  });
  const submit = (complete: boolean) =>
    write.mutate(complete, {
      onSuccess: (order) =>
        onWritten({
          number: order.number,
          how: !toPoint ? "paid" : complete ? "completed" : "opened",
        }),
    });
  const close = () => {
    // An order being written is not dropped: the answer closes the window or says why not.
    if (write.isPending) {
      return;
    }
    if (entered.length > 0) {
      setDropping(true);
    } else {
      onClose();
    }
  };
  // Pieces as a number, as the mock-up writes them: "14 available", "12.4 kg available".
  const availableOf = (p: Tile) =>
    p.base_unit === "pcs"
      ? new Intl.NumberFormat(locale).format(Number(p.available))
      : quantityOf(p.available ?? "0", p.base_unit, t, language, locale);
  const title = (
    <span className="flex flex-col md:flex-row md:items-baseline md:gap-3">
      <span>{f.title}</span>{" "}
      <span className="text-small text-text-muted">{point.name}</span>
    </span>
  );

  // While what is kept in stock is read, the window stands with the order in it; only the tiles wait.
  if (sold.data === undefined) {
    return (
      <LargeWindow title={title} onClose={close}>
        <div className="flex-1 px-5 py-4 md:px-6">
          {sold.isError ? (
            <ErrorPanel
              title={f.productsFailed}
              onRetry={() => void sold.refetch()}
            />
          ) : (
            <SkeletonRows rows={6} />
          )}
        </div>
      </LargeWindow>
    );
  }
  const categories = list
    .reduce<{ id: string; name: string }[]>(
      (out, p) =>
        out.some((c) => c.id === p.category_id)
          ? out
          : [...out, { id: p.category_id, name: p.category_name }],
      [],
    )
    // What is kept in stock comes by name, not by category.
    .sort((a, b) => (toPoint ? a.name.localeCompare(b.name) : 0));
  const needle = search.trim().toLocaleLowerCase();
  const shown = list.filter(
    (p) =>
      (category === "" || p.category_id === category) &&
      (needle === "" || p.name.toLocaleLowerCase().includes(needle)),
  );
  const asked = asking === undefined ? undefined : productOf(asking);
  const ready =
    kind !== undefined &&
    lines.length > 0 &&
    (toPoint
      ? offered !== undefined && forWhom !== "" && neededOn !== ""
      : payment !== "" && (!delivering || guestReady(guest))) &&
    !write.isPending;
  const take = (phone: boolean) => (
    <Button
      variant="primary"
      large={phone}
      disabled={!ready}
      onClick={() => submit(false)}
    >
      {toPoint ? f.openOrder : f.takePayment}
    </Button>
  );
  const both = (phone: boolean) => (
    <Button large={phone} disabled={!ready} onClick={() => submit(true)}>
      {toPoint ? f.openAndComplete : f.paidAndCompleted}
    </Button>
  );
  const panel = (phone: boolean) => (
    <OrderPanel
      kinds={kinds}
      kind={kind}
      onKind={chooseKind}
      lines={lines}
      products={list}
      onLess={less}
      onMore={more}
      onAsk={setAsking}
      priced={priced}
      discounts={discountList}
      orderDiscount={orderDiscount}
      onLineDiscount={(product, id) =>
        setLines((ls) =>
          ls.map((l) => {
            if (l.product !== product) {
              return l;
            }
            return {
              product: l.product,
              quantity: l.quantity,
              ...(id !== undefined && { discount: id }),
            };
          }),
        )
      }
      onOrderDiscount={setOrderDiscount}
      tags={tags.data ?? []}
      chosenTags={chosenTags}
      onTags={setTags}
      comment={comment}
      onComment={setComment}
      total={total}
      payment={payment}
      onPayment={setPayment}
      error={write.error}
      {...(leftOut.length > 0 && {
        left: fill(pluralText(language, leftOut.length, f.notOffered), {
          names: leftOut.join(", "),
        }),
      })}
      {...(toPoint && {
        forPoint: (
          <ForPointFields
            points={from.data?.points ?? []}
            chosen={forWhom}
            onPoint={setForWhom}
            day={neededOn}
            onDay={setNeededOn}
          />
        ),
      })}
      {...(delivering && {
        guest: <GuestFields guest={guest} onGuest={setGuest} />,
      })}
      {...(!phone && {
        // A delivery has no Paid and completed: its shipment is made when it is completed.
        actions: delivering ? (
          <div className="grid">{take(false)}</div>
        ) : (
          <div className="grid grid-cols-2 gap-3 *:px-2">
            {both(false)}
            {take(false)}
          </div>
        ),
      })}
    />
  );

  return (
    <>
      <LargeWindow
        title={title}
        onClose={close}
        footer={
          // On a phone a bar at the bottom shows how many and the sum, and opens the order as a page.
          <Button
            variant="primary"
            large
            disabled={lines.length === 0}
            onClick={() => setOpen(true)}
          >
            {toPoint
              ? fill(f.toOrderCount, { n: String(count) })
              : fill(f.toOrder, {
                  n: String(count),
                  sum: money(amountOf(total)),
                })}
          </Button>
        }
      >
        {/* On a desktop the products scroll under the search and the categories, and the order stays in view. */}
        <div className="flex min-w-0 flex-col gap-4 px-5 py-4 md:flex-1 md:px-6">
          <div className={`flex flex-col gap-4 ${pinnedFilters}`}>
            <div className="relative">
              <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-text-muted">
                <Icon icon={Search} />
              </span>
              <input
                type="search"
                aria-label={f.search}
                placeholder={f.search}
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                className="h-9 w-full rounded-control border border-border-control bg-bg-canvas pl-9 pr-3 text-body text-text-primary placeholder:text-text-muted focus:border-accent-default focus:outline-none"
              />
            </div>
            {categories.length > 0 && (
              <div
                role="group"
                aria-label={f.categories}
                className="flex gap-2 overflow-x-auto md:flex-wrap"
              >
                <Chip on={category === ""} onClick={() => setCategory("")}>
                  {f.all}
                </Chip>
                {categories.map((c) => (
                  <Chip
                    key={c.id}
                    on={category === c.id}
                    onClick={() => setCategory(c.id)}
                  >
                    {c.name}
                  </Chip>
                ))}
              </div>
            )}
          </div>
          {offered === undefined ? (
            from.isError ? (
              <ErrorPanel
                title={f.productsFailed}
                onRetry={() => void from.refetch()}
              />
            ) : (
              <SkeletonRows rows={6} />
            )
          ) : list.length === 0 || shown.length === 0 ? (
            <p className="text-small text-text-muted">
              {list.length > 0
                ? f.noMatch
                : toPoint
                  ? f.nothingInStock
                  : f.noProducts}
            </p>
          ) : (
            <ul
              aria-label={f.products}
              className="grid grid-cols-2 gap-2 md:-m-0.5 md:min-h-0 md:content-start md:overflow-y-auto md:p-0.5 md:grid-cols-[repeat(auto-fill,minmax(160px,1fr))]"
            >
              {shown.map((p) => {
                const line = lines.find((l) => l.product === p.id);
                return (
                  <li key={p.id}>
                    <button
                      type="button"
                      onClick={() => tap(p)}
                      className={`flex h-full w-full flex-col items-start gap-3 rounded-card border px-3.5 py-3 text-left focus-visible:outline-2 focus-visible:outline-accent-default ${
                        line === undefined
                          ? "border-border-default bg-bg-canvas"
                          : "border-accent-border bg-accent-subtle"
                      }`}
                    >
                      <span className="text-body-strong text-text-primary">
                        {p.name}
                      </span>
                      <span className="flex w-full items-baseline justify-between gap-2">
                        <span className="text-small tabular-nums text-text-secondary">
                          {p.available === undefined
                            ? money(p.price)
                            : fill(f.available, {
                                quantity: availableOf(p),
                              })}
                        </span>
                        {line !== undefined && p.base_unit === "pcs" && (
                          <span className="text-caption text-accent-text">
                            {fill(f.inOrder, { n: line.quantity })}
                          </span>
                        )}
                      </span>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
        <aside
          aria-label={f.order}
          className="hidden w-95 shrink-0 border-l border-border-default px-5 py-4 md:flex md:flex-col"
        >
          {panel(false)}
        </aside>
      </LargeWindow>
      {open && (
        <Modal
          title={f.order}
          onClose={() => setOpen(false)}
          footer={
            <>
              {take(true)}
              {!delivering && both(true)}
            </>
          }
        >
          {panel(true)}
        </Modal>
      )}
      {asked !== undefined && (
        <QuantityDialog
          product={asked}
          quantity={lines.find((l) => l.product === asked.id)?.quantity ?? ""}
          onClose={() => setAsking(undefined)}
          onDone={(q) => {
            put(asked.id, q);
            setAsking(undefined);
          }}
        />
      )}
      {dropping && (
        <Modal
          kind="confirm"
          title={f.dropTitle}
          onClose={() => setDropping(false)}
          footer={
            <>
              <Button onClick={() => setDropping(false)}>{f.keep}</Button>
              <Button variant="danger" onClick={onClose}>
                {f.drop}
              </Button>
            </>
          }
        >
          <p className="text-body text-text-secondary">{f.dropText}</p>
        </Modal>
      )}
    </>
  );
}
