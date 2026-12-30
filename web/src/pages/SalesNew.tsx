import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Minus, Plus, Search } from "lucide-react";
import { type ReactNode, useState } from "react";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { Segmented } from "../components/ui/Segmented";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useMoney } from "../lib/money";
import { decimalOf, quantityOf } from "./Stock";

// New order in Sales (#1129, the sales feature), from the mock-ups "sales new order" and "sales the order before
// payment": the till. The products with an external price at the point as tiles with the name and the price, a
// search by name and the categories in a row above; a tap adds one, the next one more, and a product sold by
// weight or volume asks its quantity. The order stands at the right — on a phone a bar at the bottom with how
// many and the sum opens it as a page: the type at its top, the first the point works with chosen; each line with
// its name, the quantity with minus and plus, and its sum; what is to pay; the payment, none chosen, which Take
// payment and Paid and completed wait for. After writing the form empties and a message names the number. No
// explanations stand here. Discounts, tags, the comment and Delivery come with their own tasks (#1130, #1131).
// See docs/web/sales.md#new-order.

type SalePoint = components["schemas"]["SalePoint"];
type SaleProduct = components["schemas"]["SaleProduct"];
type Kind = "on_site" | "takeaway";
type Payment = "" | "cash" | "card" | "transfer";
/** A line of the order: the product and its quantity, in pieces or in kg / l as typed. */
type Line = { product: string; quantity: string };

/** The types a point sells here, in their order; Delivery comes with #1131. */
export function saleKinds(point: SalePoint): Kind[] {
  const kinds: Kind[] = [];
  if (point.on_site) {
    kinds.push("on_site");
  }
  if (point.takeaway) {
    kinds.push("takeaway");
  }
  return kinds;
}

/** A line's sum in whole cents: the price of a kilogram, litre or piece times the quantity, rounded half up as the server does. */
export function lineCents(price: string, quantity: string): number {
  const q = decimalOf(quantity, 4) ?? 0;
  return Math.floor(
    (Math.round(Number(price) * 100) * Math.round(q * 10000) + 5000) / 10000,
  );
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

/** Asks how much of a product sold by weight or volume, in kilograms or litres. */
function QuantityDialog({
  product,
  quantity,
  onDone,
  onClose,
}: {
  product: SaleProduct;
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

/** The order: the type, the lines, what is to pay, the payment and the two buttons. */
function OrderPanel({
  kinds,
  kind,
  onKind,
  lines,
  products,
  onLess,
  onMore,
  onAsk,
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
  products: readonly SaleProduct[];
  onLess: (product: string) => void;
  onMore: (product: string) => void;
  onAsk: (product: string) => void;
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
  return (
    <div className="flex flex-col gap-4">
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
      {lines.length === 0 ? (
        <p className="text-small text-text-muted">{f.empty}</p>
      ) : (
        <ul className="flex flex-col divide-y divide-border-default">
          {lines.map((l) => {
            const p = products.find((x) => x.id === l.product);
            if (p === undefined) {
              return null;
            }
            const pieces = p.base_unit === "pcs";
            return (
              <li key={l.product} className="flex flex-col gap-2 py-3">
                <div className="flex items-baseline justify-between gap-4">
                  <span className="text-body-strong text-text-primary">
                    {p.name}
                  </span>
                  <span className="text-body-strong tabular-nums text-text-primary">
                    {money(amountOf(lineCents(p.price, l.quantity)))}
                  </span>
                </div>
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
                      {quantityOf(
                        String(Number(l.quantity) * 1000),
                        p.base_unit,
                        t,
                        language,
                        locale,
                      )}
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
              </li>
            );
          })}
        </ul>
      )}
      <div className="flex flex-col gap-4 border-t border-border-default pt-4">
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
}: {
  orgId: string;
  point: SalePoint;
}) {
  const t = useT();
  const f = t.sales.new;
  const money = useMoney();
  const queryClient = useQueryClient();
  const products = useSaleProducts(orgId, point.id);
  const kinds = saleKinds(point);
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("");
  const [lines, setLines] = useState<Line[]>([]);
  const [chosenKind, setKind] = useState<Kind | undefined>();
  const [payment, setPayment] = useState<Payment>("");
  const [asking, setAsking] = useState<string | undefined>();
  const [paid, setPaid] = useState<number | undefined>();
  const [open, setOpen] = useState(false);
  const kind =
    chosenKind !== undefined && kinds.includes(chosenKind)
      ? chosenKind
      : kinds[0];
  const list = products.data ?? [];
  const productOf = (id: string) => list.find((p) => p.id === id);
  const total = lines.reduce((sum, l) => {
    const p = productOf(l.product);
    return sum + (p === undefined ? 0 : lineCents(p.price, l.quantity));
  }, 0);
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
  const tap = (p: SaleProduct) => {
    setPaid(undefined);
    if (p.base_unit === "pcs") {
      more(p.id);
    } else {
      setAsking(p.id);
    }
  };

  const write = useMutation({
    mutationFn: async (complete: boolean) => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/sales/points/{point_id}/orders",
        {
          params: { path: { org_id: orgId, point_id: point.id } },
          body: {
            type: kind ?? "on_site",
            payment_method: payment,
            lines: lines.map((l) => {
              const unit = productOf(l.product)?.base_unit ?? "pcs";
              return {
                product_id: l.product,
                quantity: l.quantity,
                unit: (unit === "g" ? "kg" : unit === "ml" ? "l" : "pcs") as
                  "kg" | "l" | "pcs",
              };
            }),
            ...(complete && { complete: true }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: (order) => {
      // The form empties for the next guest, and a message names the number.
      setLines([]);
      setPayment("");
      setKind(undefined);
      setOpen(false);
      setPaid(order.number);
      void queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "sales", "points", point.id, "orders"],
      });
    },
  });

  if (products.isError) {
    return (
      <ErrorPanel
        title={f.productsFailed}
        onRetry={() => void products.refetch()}
      />
    );
  }
  if (products.data === undefined) {
    return <SkeletonRows rows={6} />;
  }
  const categories = list.reduce<{ id: string; name: string }[]>(
    (out, p) =>
      out.some((c) => c.id === p.category_id)
        ? out
        : [...out, { id: p.category_id, name: p.category_name }],
    [],
  );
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
    payment !== "" &&
    !write.isPending;
  const take = (phone: boolean) => (
    <Button
      variant="primary"
      large={phone}
      disabled={!ready}
      onClick={() => write.mutate(false)}
    >
      {f.takePayment}
    </Button>
  );
  const both = (phone: boolean) => (
    <Button large={phone} disabled={!ready} onClick={() => write.mutate(true)}>
      {f.paidAndCompleted}
    </Button>
  );
  const panel = (phone: boolean) => (
    <OrderPanel
      kinds={kinds}
      kind={kind}
      onKind={setKind}
      lines={lines}
      products={list}
      onLess={less}
      onMore={more}
      onAsk={setAsking}
      total={total}
      payment={payment}
      onPayment={setPayment}
      error={write.error}
      {...(!phone && {
        actions: (
          <div className="grid grid-cols-2 gap-3 *:px-2">
            {both(false)}
            {take(false)}
          </div>
        ),
      })}
    />
  );

  return (
    <div className="flex flex-col gap-4 max-md:pb-20 md:grid md:grid-cols-[minmax(0,1fr)_380px] md:items-start md:gap-6">
      <div className="flex min-w-0 flex-col gap-4">
        {paid !== undefined && (
          <Banner tone="success">{fill(f.paid, { n: String(paid) })}</Banner>
        )}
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
        {list.length === 0 || shown.length === 0 ? (
          <p className="text-small text-text-muted">
            {list.length === 0 ? f.noProducts : f.noMatch}
          </p>
        ) : (
          <ul className="grid grid-cols-2 gap-2 md:grid-cols-[repeat(auto-fill,minmax(160px,1fr))]">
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
                        {money(p.price)}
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
        className="hidden rounded-large-card border border-border-default bg-bg-canvas p-5 md:flex md:flex-col md:gap-4"
      >
        <h2 className="text-h3 text-text-primary">{f.order}</h2>
        {panel(false)}
      </aside>
      {/* On a phone a bar at the bottom shows how many and the sum, and opens the order as a page. */}
      <div className="fixed inset-x-0 bottom-0 border-t border-border-default bg-bg-canvas px-5 py-3 md:hidden">
        <Button
          variant="primary"
          large
          className="w-full"
          disabled={lines.length === 0}
          onClick={() => setOpen(true)}
        >
          {fill(f.toOrder, {
            n: String(count),
            sum: money(amountOf(total)),
          })}
        </Button>
      </div>
      {open && (
        <Modal
          title={f.order}
          onClose={() => setOpen(false)}
          footer={
            <>
              {take(true)}
              {both(true)}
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
    </div>
  );
}
