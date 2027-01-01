import { useMutation } from "@tanstack/react-query";
import { useState } from "react";

import type { components } from "../api/schema";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { LargeWindow } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { client } from "../lib/client";
import { codeOf, message, refused } from "../lib/errors";
import { ENGLISH } from "../lib/format";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useForPoint, useRefreshPointOrders } from "./pointOrders";
import { hasLiveOrder, type Request } from "./requestRows";
import type { Written } from "./SalesNew";
import {
  DropDialog,
  ProductTiles,
  QuantityControl,
  QuantityDialog,
} from "./salesTill";
import { quantityOf } from "./Stock";
import { entryOf, entryUnit } from "./StockCounts";

// An order by a request (#1369), from the mock-ups "sales an order by a request": the window New order filled in with
// what another point asked. For whom and the type are fixed; the day and the comment may be corrected, and the products
// changed, taken away, added and replaced. A line that was asked says how much; one taken away stays at the end, struck
// through, with Put back; an added one says Added. Open the order writes the order and accepts the request in one act.
// Closed without it nothing has happened, and it asks before closing when something was changed. When the request was
// changed or cancelled meanwhile nothing is written: the window says so and shows the request as it is now. On a phone
// it opens on the order, and Add a product leads to the tiles. See docs/web/sales.md#an-order-by-a-request.

type SalePoint = components["schemas"]["SalePoint"];
type Unit = components["schemas"]["RequestLine"]["base_unit"];
/** A line of the order: in pieces, or in kg / l as typed. */
type Line = { product: string; quantity: string };
/** A product as the order names it. */
type Product = { id: string; name: string; base_unit: Unit };

/** What was asked, as the lines of an order. */
function linesOf(r: Request): Line[] {
  return r.lines.map((l) => ({
    product: l.product_id,
    quantity: entryOf(l.quantity, l.base_unit, ENGLISH),
  }));
}

/** Whether the request still waits for an answer: new, or accepted with its order cancelled. */
function waits(r: Request): boolean {
  return r.status === "new" || (r.status === "accepted" && !hasLiveOrder(r));
}

export function SalesRequestOrder({
  orgId,
  point,
  request: first,
  onClose,
  onWritten,
}: {
  orgId: string;
  point: SalePoint;
  request: Request;
  /** The window goes with nothing written. */
  onClose: () => void;
  /** The order is written and the request accepted: the window goes, and the page names the number. */
  onWritten: (written: Written) => void;
}) {
  const t = useT();
  const f = t.sales.new;
  const b = t.sales.byRequest;
  const locale = useLocale();
  const { language } = useLanguage();
  const refresh = useRefreshPointOrders(orgId, point.id);
  const from = useForPoint(orgId, point.id, true);
  // The request as it was last read, and whether it was found changed on writing the order.
  const [request, setRequest] = useState(first);
  const [changedMeanwhile, setChangedMeanwhile] = useState(false);
  const [lines, setLines] = useState(() => linesOf(first));
  const [neededOn, setNeededOn] = useState(first.needed_on);
  const [comment, setComment] = useState(first.comment ?? "");
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("");
  const [asking, setAsking] = useState<string | undefined>();
  // On a phone the tiles, over the order.
  const [adding, setAdding] = useState(false);
  const [dropping, setDropping] = useState(false);

  const askedOf = (product: string) =>
    request.lines.find((l) => l.product_id === product);
  const productOf = (id: string): Product | undefined => {
    const l = askedOf(id);
    return l !== undefined
      ? { id, name: l.name, base_unit: l.base_unit }
      : from.data?.products.find((p) => p.id === id);
  };
  const asAsked = linesOf(request);
  const gone = asAsked.filter(
    (a) => !lines.some((l) => l.product === a.product),
  );
  const changed =
    neededOn !== request.needed_on ||
    comment.trim() !== (request.comment ?? "") ||
    lines.length !== asAsked.length ||
    asAsked.some(
      (a) =>
        Number(lines.find((l) => l.product === a.product)?.quantity) !==
        Number(a.quantity),
    );
  const open = waits(request);

  const put = (product: string, quantity: string) =>
    setLines((ls) =>
      ls.some((l) => l.product === product)
        ? ls.map((l) => (l.product === product ? { product, quantity } : l))
        : [...ls, { product, quantity }],
    );
  const quantityIn = (product: string) =>
    lines.find((l) => l.product === product)?.quantity;
  const more = (product: string) =>
    put(product, String(Number(quantityIn(product) ?? "0") + 1));
  // Minus at one takes the line away, and so it does a line by weight or volume, which is one typed amount.
  const less = (p: Product) => {
    const quantity = Number(quantityIn(p.id) ?? "0");
    if (p.base_unit !== "pcs" || quantity <= 1) {
      setLines((ls) => ls.filter((l) => l.product !== p.id));
    } else {
      put(p.id, String(quantity - 1));
    }
  };

  const write = useMutation({
    // With no connection it fails at once and says so, as New order does.
    networkMode: "always",
    // The order written, or the request as it is now when it was changed or answered meanwhile.
    mutationFn: async (): Promise<{ number: number } | { now: Request }> => {
      const path = {
        org_id: orgId,
        point_id: point.id,
        request_id: request.id,
      };
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/accept",
        {
          params: { path },
          body: {
            request_updated_at: request.updated_at,
            needed_on: neededOn,
            ...(comment.trim() !== "" && { comment: comment.trim() }),
            lines: lines.map((l) => {
              const asked = askedOf(l.product);
              // Left as it was asked, a quantity goes as it was asked, to the last gram.
              return asked !== undefined &&
                entryOf(asked.quantity, asked.base_unit, ENGLISH) === l.quantity
                ? {
                    product_id: l.product,
                    quantity: asked.quantity,
                    unit: asked.base_unit,
                  }
                : {
                    product_id: l.product,
                    quantity: l.quantity,
                    unit: entryUnit(productOf(l.product)?.base_unit ?? "pcs"),
                  };
            }),
          },
        },
      );
      if (data !== undefined) {
        return data;
      }
      const code = codeOf(error)?.code;
      if (code === "request_changed" || code === "request_not_new") {
        const now = await client.GET(
          "/v1/orgs/{org_id}/sales/points/{point_id}/requests/{request_id}",
          { params: { path } },
        );
        if (now.data !== undefined) {
          return { now: now.data };
        }
      }
      return refused(response, error);
    },
    onSuccess: (answer) => {
      // The order and the lists under the window, or what became of the request.
      void refresh();
      if ("now" in answer) {
        setRequest(answer.now);
        setLines(linesOf(answer.now));
        setNeededOn(answer.now.needed_on);
        setComment(answer.now.comment ?? "");
        setChangedMeanwhile(true);
        setAdding(false);
        return;
      }
      onWritten({ number: answer.number, how: "opened" });
    },
  });
  const close = () => {
    // An order being written is not dropped: the answer closes the window or says why not.
    if (write.isPending) {
      return;
    }
    if (open && changed) {
      setDropping(true);
    } else {
      onClose();
    }
  };

  const quantityText = (quantity: string, unit: Unit) =>
    quantityOf(quantity, unit, t, language, locale);
  const askedText = (product: string) => {
    const l = askedOf(product);
    return l === undefined
      ? undefined
      : fill(b.asked, { quantity: quantityText(l.quantity, l.base_unit) });
  };
  const asked = asking === undefined ? undefined : productOf(asking);
  const ready = open && lines.length > 0 && neededOn !== "" && !write.isPending;
  const openOrder = (className?: string) => (
    <Button
      variant="primary"
      large
      {...(className !== undefined && { className })}
      disabled={!ready}
      onClick={() => write.mutate()}
    >
      {f.openOrder}
    </Button>
  );
  const notice = !changedMeanwhile
    ? undefined
    : open
      ? b.changed
      : b.closed[request.status];

  return (
    <>
      <LargeWindow
        title={
          <span className="flex flex-col md:flex-row md:items-baseline md:gap-3">
            <span>{fill(b.title, { who: request.customer_point.name })}</span>{" "}
            <span className="text-small text-text-muted">{point.name}</span>
          </span>
        }
        onClose={close}
        {...(adding && { onBack: () => setAdding(false) })}
        footer={
          adding ? (
            <Button variant="primary" large onClick={() => setAdding(false)}>
              {b.toOrder}
            </Button>
          ) : (
            <>
              {openOrder()}
              {open && (
                <Button large onClick={() => setAdding(true)}>
                  {b.addProduct}
                </Button>
              )}
            </>
          )
        }
      >
        {open && (
          <ProductTiles
            className={adding ? "" : "max-md:hidden"}
            products={from.data?.products}
            search={search}
            onSearch={setSearch}
            category={category}
            onCategory={setCategory}
            byName
            inOrder={quantityIn}
            onTap={(p) =>
              p.base_unit === "pcs" ? more(p.id) : setAsking(p.id)
            }
            nothing={f.nothingInStock}
            failed={from.isError}
            onRetry={() => void from.refetch()}
          />
        )}
        <aside
          aria-label={f.order}
          className={`flex-col px-5 py-4 ${adding ? "hidden md:flex" : "flex"} ${
            open
              ? "md:w-95 md:shrink-0 md:border-l md:border-border-default"
              : "md:flex-1 md:px-6"
          }`}
        >
          {/* The margin and the padding keep the outline of a focused field from being cut. */}
          <div className="flex flex-col gap-4 md:-m-1 md:flex-1 md:overflow-y-auto md:p-1">
            {notice !== undefined && <Banner tone="warning">{notice}</Banner>}
            <div className="flex items-start justify-between gap-3">
              <div className="flex flex-col">
                <span className="text-body-strong text-text-primary">
                  {fill(b.forWhom, { who: request.customer_point.name })}
                </span>
                {request.asked_by_name !== undefined && (
                  <span className="text-small text-text-secondary">
                    {fill(b.askedBy, { who: request.asked_by_name })}
                  </span>
                )}
              </div>
              <Input
                aria-label={f.neededOn}
                type="date"
                className="w-40 shrink-0"
                value={neededOn}
                disabled={!open}
                onChange={(e) => setNeededOn(e.target.value)}
              />
            </div>
            {lines.length === 0 && gone.length === 0 ? (
              <p className="text-small text-text-muted">{f.empty}</p>
            ) : (
              <ul className="flex flex-col divide-y divide-border-default">
                {lines.map((l) => {
                  const p = productOf(l.product);
                  if (p === undefined) {
                    return null;
                  }
                  return (
                    <li key={l.product} className="flex flex-col gap-2 py-3">
                      <div className="flex items-baseline justify-between gap-4">
                        <span className="text-body-strong text-text-primary">
                          {p.name}
                        </span>
                        <span className="text-body-strong tabular-nums text-text-primary">
                          {quantityText(
                            String(
                              Number(l.quantity) *
                                (p.base_unit === "pcs" ? 1 : 1000),
                            ),
                            p.base_unit,
                          )}
                        </span>
                      </div>
                      {open && (
                        <div className="flex items-center gap-3">
                          <QuantityControl
                            product={p}
                            quantity={l.quantity}
                            onLess={() => less(p)}
                            onMore={() => more(p.id)}
                            onAsk={() => setAsking(p.id)}
                          />
                          {askedText(p.id) === undefined ? (
                            <span className="text-small text-accent-text">
                              {b.added}
                            </span>
                          ) : (
                            <span className="text-small text-text-secondary">
                              {askedText(p.id)}
                            </span>
                          )}
                        </div>
                      )}
                    </li>
                  );
                })}
                {gone.map((a) => {
                  const name = askedOf(a.product)?.name ?? "";
                  return (
                    <li
                      key={a.product}
                      className="flex items-center justify-between gap-4 py-3"
                    >
                      <span className="flex flex-col text-text-muted">
                        <s className="text-body">{name}</s>
                        <span className="text-small">
                          {askedText(a.product)}
                        </span>
                      </span>
                      <button
                        type="button"
                        aria-label={fill(b.putBackOf, { name })}
                        onClick={() => put(a.product, a.quantity)}
                        className="text-small text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-accent-default"
                      >
                        {b.putBack}
                      </button>
                    </li>
                  );
                })}
              </ul>
            )}
            <Input
              aria-label={f.comment}
              placeholder={f.comment}
              maxLength={500}
              value={comment}
              disabled={!open}
              onChange={(e) => setComment(e.target.value)}
            />
            {write.error !== null && (
              <Banner tone="error">{message(write.error)}</Banner>
            )}
          </div>
          <div className="hidden shrink-0 border-t border-border-default pt-4 md:-mx-5 md:flex md:px-5">
            {openOrder("w-full")}
          </div>
        </aside>
      </LargeWindow>
      {asked !== undefined && (
        <QuantityDialog
          product={asked}
          quantity={quantityIn(asked.id) ?? ""}
          onClose={() => setAsking(undefined)}
          onDone={(q) => {
            put(asked.id, q);
            setAsking(undefined);
          }}
        />
      )}
      {dropping && (
        <DropDialog onKeep={() => setDropping(false)} onDrop={onClose} />
      )}
    </>
  );
}
