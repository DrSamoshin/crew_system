import { Minus, Plus, Search } from "lucide-react";
import { type ReactNode, useState } from "react";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { pinnedFilters } from "../components/ui/pinned";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useMoney } from "../lib/money";
import { decimalOf, quantityOf } from "./Stock";

// The parts of the window New order (#1129, #1366) that an order by a request (#1369) has too: the products as tiles under
// a search and the categories, the quantity of a line with minus and plus, and the questions how much of a product sold
// by weight or volume, and whether to drop the order. See docs/web/sales.md#new-order.

/** A product as a tile: with its price for a guest, with what is available for a point. */
export type Tile = Omit<components["schemas"]["SaleProduct"], "price"> & {
  price?: string;
  available?: string;
};

/** A chip of a row of choices: chosen in the accent colour. */
export function Chip({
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

/** A line's quantity between minus and plus: pieces as a number, a weight or volume as one typed amount, asked again. */
export function QuantityControl({
  product: p,
  quantity,
  onLess,
  onMore,
  onAsk,
}: {
  product: Pick<Tile, "name" | "base_unit">;
  // In pieces, or in kg / l as typed.
  quantity: string;
  onLess: () => void;
  onMore: () => void;
  onAsk: () => void;
}) {
  const t = useT();
  const f = t.sales.new;
  const locale = useLocale();
  const { language } = useLanguage();
  const pieces = p.base_unit === "pcs";
  return (
    <div className="inline-flex h-8 w-fit items-center rounded-control border border-border-control">
      <button
        type="button"
        aria-label={`${f.less}: ${p.name}`}
        onClick={onLess}
        className="flex h-full w-8 items-center justify-center text-text-secondary focus-visible:outline-2 focus-visible:outline-accent-default"
      >
        <Icon icon={Minus} />
      </button>
      {pieces ? (
        <span className="min-w-8 px-1 text-center text-small tabular-nums text-text-primary">
          {quantity}
        </span>
      ) : (
        <button
          type="button"
          aria-label={`${f.changeQuantity}: ${p.name}`}
          onClick={onAsk}
          className="px-2 text-small tabular-nums text-text-primary focus-visible:outline-2 focus-visible:outline-accent-default"
        >
          {quantityOf(
            String(Number(quantity) * 1000),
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
        onClick={pieces ? onMore : onAsk}
        className="flex h-full w-8 items-center justify-center text-text-secondary focus-visible:outline-2 focus-visible:outline-accent-default"
      >
        <Icon icon={Plus} />
      </button>
    </div>
  );
}

/**
 * What the order is put together from: a search by name and the categories in a row above, and the products as tiles,
 * each with its price or how much is available. On a desktop they scroll under the search and the categories.
 */
export function ProductTiles({
  products,
  search,
  onSearch,
  category,
  onCategory,
  byName,
  inOrder,
  onTap,
  nothing,
  failed,
  onRetry,
  className = "",
}: {
  // None while they are read.
  products: readonly Tile[] | undefined;
  search: string;
  onSearch: (search: string) => void;
  category: string;
  onCategory: (id: string) => void;
  // The categories by name: what is kept in stock comes by name, not by category.
  byName: boolean;
  // How much of a product is in the order; undefined when it is not.
  inOrder: (id: string) => string | undefined;
  onTap: (product: Tile) => void;
  // What stands there when nothing is offered.
  nothing: string;
  failed: boolean;
  onRetry: () => void;
  className?: string;
}) {
  const t = useT();
  const f = t.sales.new;
  const money = useMoney();
  const locale = useLocale();
  const { language } = useLanguage();
  const list = products ?? [];
  const categories = list
    .reduce<{ id: string; name: string }[]>(
      (out, p) =>
        out.some((c) => c.id === p.category_id)
          ? out
          : [...out, { id: p.category_id, name: p.category_name }],
      [],
    )
    .sort((a, b) => (byName ? a.name.localeCompare(b.name) : 0));
  const needle = search.trim().toLocaleLowerCase();
  const shown = list.filter(
    (p) =>
      (category === "" || p.category_id === category) &&
      (needle === "" || p.name.toLocaleLowerCase().includes(needle)),
  );
  // Pieces as a number, as the mock-up writes them: "14 available", "12.4 kg available".
  const availableOf = (p: Tile) =>
    p.base_unit === "pcs"
      ? new Intl.NumberFormat(locale).format(Number(p.available))
      : quantityOf(p.available ?? "0", p.base_unit, t, language, locale);
  return (
    <div
      className={`flex min-w-0 flex-col gap-4 px-5 py-4 md:flex-1 md:px-6 ${className}`}
    >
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
            onChange={(e) => onSearch(e.target.value)}
            className="h-9 w-full rounded-control border border-border-control bg-bg-canvas pl-9 pr-3 text-body text-text-primary placeholder:text-text-muted focus:border-accent-default focus:outline-none"
          />
        </div>
        {categories.length > 0 && (
          <div
            role="group"
            aria-label={f.categories}
            className="flex gap-2 overflow-x-auto md:flex-wrap"
          >
            <Chip on={category === ""} onClick={() => onCategory("")}>
              {f.all}
            </Chip>
            {categories.map((c) => (
              <Chip
                key={c.id}
                on={category === c.id}
                onClick={() => onCategory(c.id)}
              >
                {c.name}
              </Chip>
            ))}
          </div>
        )}
      </div>
      {products === undefined ? (
        failed ? (
          <ErrorPanel title={f.productsFailed} onRetry={onRetry} />
        ) : (
          <SkeletonRows rows={6} />
        )
      ) : shown.length === 0 ? (
        <p className="text-small text-text-muted">
          {list.length > 0 ? f.noMatch : nothing}
        </p>
      ) : (
        <ul
          aria-label={f.products}
          className="grid grid-cols-2 gap-2 md:-m-0.5 md:min-h-0 md:content-start md:overflow-y-auto md:p-0.5 md:grid-cols-[repeat(auto-fill,minmax(160px,1fr))]"
        >
          {shown.map((p) => {
            const quantity = inOrder(p.id);
            return (
              <li key={p.id}>
                <button
                  type="button"
                  onClick={() => onTap(p)}
                  className={`flex h-full w-full flex-col items-start gap-3 rounded-card border px-3.5 py-3 text-left focus-visible:outline-2 focus-visible:outline-accent-default ${
                    quantity === undefined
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
                        : fill(f.available, { quantity: availableOf(p) })}
                    </span>
                    {quantity !== undefined && p.base_unit === "pcs" && (
                      <span className="text-caption text-accent-text">
                        {fill(f.inOrder, { n: quantity })}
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
  );
}

/** Asks how much of a product sold by weight or volume, in kilograms or litres. */
export function QuantityDialog({
  product,
  quantity,
  onDone,
  onClose,
}: {
  product: Pick<Tile, "name" | "base_unit">;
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

/** Asks whether to drop an order that is being put together. */
export function DropDialog({
  onKeep,
  onDrop,
}: {
  onKeep: () => void;
  onDrop: () => void;
}) {
  const t = useT();
  const f = t.sales.new;
  return (
    <Modal
      kind="confirm"
      title={f.dropTitle}
      onClose={onKeep}
      footer={
        <>
          <Button onClick={onKeep}>{f.keep}</Button>
          <Button variant="danger" onClick={onDrop}>
            {f.drop}
          </Button>
        </>
      }
    >
      <p className="text-body text-text-secondary">{f.dropText}</p>
    </Modal>
  );
}
