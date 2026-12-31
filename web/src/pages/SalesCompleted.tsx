import { useQuery } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { useState } from "react";
import { useSearchParams } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Badge } from "../components/ui/Badge";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { DayPicker } from "../components/ui/PeriodPicker";
import { Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { refused } from "../lib/errors";
import { formatDate, formatTime, isDay } from "../lib/format";
import { todayIn } from "../lib/hours";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { useMoney } from "../lib/money";
import { quantityOf } from "./Stock";

// Completed in Sales (#1133, the sales feature), from the mock-up "sales completed": a day — today by default,
// between arrows, chosen from the calendar — a search by number and filters by type, payment and tag; above the
// list what the day brought for what is shown: the sum less refunds, how many orders, and cash, card and
// transfer apart; then the orders completed that day, the latest first, each row with the number, the time it
// was completed, what, the type, the tags, how it was paid, the sum, and Refunded or Partly refunded. A row opens
// the order (the `order` parameter of the address, which the order's view reads, #1134). With sales.view; the
// tags offered are the till's with sales.edit, else those the day's orders carry. Today is the point's, from
// the answer; times of day are on the point's clock (#1210). See
// docs/web/sales.md#completed.

type SaleOrder = components["schemas"]["SaleOrder"];
type SalePoint = components["schemas"]["SalePoint"];
type Kind = "on_site" | "takeaway" | "shipment";
type Payment = "cash" | "card" | "transfer";

const TYPES: readonly (Kind | "")[] = ["", "on_site", "takeaway", "shipment"];
const PAYMENTS: readonly (Payment | "")[] = ["", "cash", "card", "transfer"];

/** `2026-12-01` moved by n days. */
function shiftDay(day: string, n: number): string {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

/** What an order holds, in a row: `Flat white, 2 × Croissant`, `Beans, 250 g`. */
export function whatText(
  order: SaleOrder,
  quantity: (q: string, unit: "g" | "ml" | "pcs") => string,
): string {
  return order.lines
    .map((l) => {
      if (l.base_unit !== "pcs") {
        return `${l.name}, ${quantity(l.quantity, l.base_unit)}`;
      }
      const n = Number(l.quantity);
      return n === 1 ? l.name : `${n} × ${l.name}`;
    })
    .join(", ");
}

export function SalesCompleted({
  orgId,
  point,
}: {
  orgId: string;
  point: SalePoint;
}) {
  const t = useT();
  const f = t.sales.completed;
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const [, setParams] = useSearchParams();
  // The point's today comes from the first answer, asked for with no date; a day chosen is asked for by date.
  const [today, setToday] = useState<string | undefined>();
  const [view, set] = useListView({
    day: "",
    number: "",
    type: TYPES,
    payment: PAYMENTS,
    tag: "",
  });
  const { number, type: kind, payment, tag } = view;
  const day = isDay(view.day) ? view.day : undefined;
  const setDay = (d: string) => set({ day: d });
  // The name of the tag chosen: the address keeps its id only.
  const [tagName, setTagName] = useState("");
  const [filtersOpen, setFiltersOpen] = useState(false);
  const wanted = /^\d{1,7}$/.test(number.trim())
    ? Number(number.trim())
    : undefined;
  // A number past the largest there can be matches nothing; it is not asked for.
  const beyond = wanted !== undefined && wanted > 1000000;
  const query = {
    ...(day !== undefined && { date: day }),
    ...(wanted !== undefined && wanted >= 1 && !beyond && { number: wanted }),
    ...(kind !== "" && { type: kind }),
    ...(payment !== "" && { payment }),
    ...(tag !== "" && { tag_id: tag }),
  };
  const sales = useQuery({
    queryKey: ["orgs", orgId, "sales", "points", point.id, "completed", query],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points/{point_id}/completed",
        { params: { path: { org_id: orgId, point_id: point.id }, query } },
      );
      return data ?? refused(response, error);
    },
    enabled: !beyond,
  });
  useListPlace(sales.data !== undefined);
  if (today === undefined && day === undefined && sales.data !== undefined) {
    setToday(sales.data.date);
  }
  const shown = day ?? today;
  // Opened at a day of the address, no answer has said the point's today: its clock does.
  const current =
    today ?? (day === undefined ? undefined : todayIn(point.timezone));
  const tillTags = useQuery({
    queryKey: ["orgs", orgId, "sales", "points", point.id, "tags"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points/{point_id}/tags",
        { params: { path: { org_id: orgId, point_id: point.id } } },
      );
      return (data ?? refused(response, error)).tags;
    },
    enabled: point.edit,
  });
  // The tags offered: the till's with sales.edit, else those the day's orders carry; the chosen one stays.
  const carried = [
    ...(sales.data?.orders ?? []).flatMap((o) => o.tags),
    ...(tag === "" ? [] : [{ id: tag, name: tagName || f.columns.tags }]),
  ].filter((g, i, all) => all.findIndex((x) => x.id === g.id) === i);
  const tags =
    point.edit && tillTags.data !== undefined ? tillTags.data : carried;
  const open = (o: SaleOrder) =>
    setParams((p) => {
      p.set("order", o.id);
      return p;
    });
  // An amount without the currency, in the language's number format, as the phone's breakdown shows it.
  const plain = (v: string) =>
    new Intl.NumberFormat(locale, {
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(Number(v));
  const quantity = (q: string, unit: "g" | "ml" | "pcs") =>
    quantityOf(q, unit, t, language, locale);
  const timeOf = (o: SaleOrder) =>
    formatTime(
      new Date(o.completed_at ?? o.created_at),
      locale,
      point.timezone,
    );

  const selects = (
    <>
      <Select
        aria-label={f.columns.type}
        className="md:w-40"
        value={kind}
        onChange={(e) => set({ type: e.target.value as Kind | "" })}
      >
        <option value="">{f.allTypes}</option>
        {(["on_site", "takeaway", "shipment"] as const).map((k) => (
          <option key={k} value={k}>
            {f.types[k]}
          </option>
        ))}
      </Select>
      <Select
        aria-label={f.columns.payment}
        className="md:w-40"
        value={payment}
        onChange={(e) => set({ payment: e.target.value as Payment | "" })}
      >
        <option value="">{f.allPayments}</option>
        {(["cash", "card", "transfer"] as const).map((p) => (
          <option key={p} value={p}>
            {t.sales.new.payments[p]}
          </option>
        ))}
      </Select>
      <Select
        aria-label={f.columns.tags}
        className="md:w-40"
        value={tag}
        onChange={(e) => {
          const id = e.target.value;
          setTagName(tags.find((g) => g.id === id)?.name ?? "");
          set({ tag: id });
        }}
      >
        <option value="">{f.allTags}</option>
        {tags.map((g) => (
          <option key={g.id} value={g.id}>
            {g.name}
          </option>
        ))}
      </Select>
    </>
  );
  const arrow =
    "flex size-9 items-center justify-center rounded-control border border-border-control bg-bg-canvas text-text-secondary hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-accent-default";

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-2 md:flex-row md:flex-wrap md:items-center md:gap-3">
        <div className="flex items-center gap-2">
          <button
            type="button"
            aria-label={f.previousDay}
            className={arrow}
            disabled={shown === undefined}
            onClick={() => shown !== undefined && setDay(shiftDay(shown, -1))}
          >
            <Icon icon={ChevronLeft} />
          </button>
          <div className="relative flex h-9 flex-1 items-center rounded-control border border-border-control bg-bg-canvas md:w-37 md:flex-none">
            {shown !== undefined && current !== undefined && (
              <DayPicker
                day={shown}
                label={formatDate(
                  new Date(`${shown}T00:00:00Z`),
                  locale,
                  "UTC",
                )}
                today={current}
                onChoose={setDay}
              />
            )}
          </div>
          <button
            type="button"
            aria-label={f.nextDay}
            className={arrow}
            disabled={shown === undefined}
            onClick={() => shown !== undefined && setDay(shiftDay(shown, 1))}
          >
            <Icon icon={ChevronRight} />
          </button>
        </div>
        <div className="flex gap-2 md:contents">
          <input
            type="text"
            inputMode="numeric"
            aria-label={f.number}
            placeholder={f.number}
            value={number}
            onChange={(e) => set({ number: e.target.value })}
            className="h-9 min-w-0 flex-1 rounded-control border border-border-control bg-bg-canvas px-3 text-body text-text-primary placeholder:text-text-muted focus:border-accent-default focus:outline-none md:w-44 md:flex-none"
          />
          <Button className="md:hidden" onClick={() => setFiltersOpen(true)}>
            {f.filters}
          </Button>
        </div>
        <div className="hidden md:contents">{selects}</div>
      </div>
      {filtersOpen && (
        <Modal
          kind="confirm"
          title={f.filters}
          onClose={() => setFiltersOpen(false)}
          footer={
            <Button variant="primary" onClick={() => setFiltersOpen(false)}>
              {f.done}
            </Button>
          }
        >
          <div className="flex flex-col gap-3">{selects}</div>
        </Modal>
      )}
      {sales.isError ? (
        <ErrorPanel title={f.failed} onRetry={() => void sales.refetch()} />
      ) : beyond ? (
        <EmptyState title={f.empty} help={null} />
      ) : sales.data === undefined ? (
        <SkeletonRows rows={6} />
      ) : (
        <>
          <section
            aria-label={f.sales}
            className="rounded-large-card border border-border-default bg-bg-canvas p-4 md:px-5"
          >
            <dl className="hidden grid-cols-5 gap-4 md:grid">
              {(
                [
                  [f.sales, money(sales.data.sum)],
                  [f.orders, String(sales.data.count)],
                  [t.sales.new.payments.cash, money(sales.data.cash)],
                  [t.sales.new.payments.card, money(sales.data.card)],
                  [t.sales.new.payments.transfer, money(sales.data.transfer)],
                ] as const
              ).map(([label, value]) => (
                <div key={label} className="flex flex-col gap-1">
                  <dt className="text-caption text-text-muted">{label}</dt>
                  <dd className="text-h3 tabular-nums text-text-primary">
                    {value}
                  </dd>
                </div>
              ))}
            </dl>
            <div className="flex flex-col gap-3 md:hidden">
              <div className="flex items-baseline justify-between gap-4">
                <span className="text-h1 tabular-nums text-text-primary">
                  {money(sales.data.sum)}
                </span>
                <span className="text-small text-text-secondary">
                  {fill(f.ordersCount, { n: String(sales.data.count) })}
                </span>
              </div>
              <dl className="grid grid-cols-3 gap-2">
                {(["cash", "card", "transfer"] as const).map((p) => (
                  <div key={p} className="flex flex-col gap-0.5">
                    <dt className="text-caption text-text-muted">
                      {t.sales.new.payments[p]}
                    </dt>
                    <dd className="text-body tabular-nums text-text-primary">
                      {plain(sales.data[p])}
                    </dd>
                  </div>
                ))}
              </dl>
            </div>
          </section>
          {sales.data.orders.length === 0 ? (
            <EmptyState title={f.empty} help={null} />
          ) : (
            <>
              <div className="hidden md:block">
                <Table
                  opensRows
                  columns={[
                    { label: f.columns.number },
                    { label: f.columns.time },
                    { label: f.columns.what },
                    { label: f.columns.type },
                    { label: f.columns.tags },
                    { label: f.columns.payment },
                    { label: f.columns.sum, align: "right" },
                    { label: "" },
                  ]}
                >
                  {sales.data.orders.map((o) => (
                    <TableRow key={o.id} onOpen={() => open(o)}>
                      <TableCell>
                        <span className="text-body-strong">{o.number}</span>
                      </TableCell>
                      <TableCell>{timeOf(o)}</TableCell>
                      <TableCell>{whatText(o, quantity)}</TableCell>
                      <TableCell>{f.types[o.type]}</TableCell>
                      <TableCell>
                        <span className="flex flex-wrap gap-1">
                          {o.tags.map((g) => (
                            <Badge key={g.id}>{g.name}</Badge>
                          ))}
                        </span>
                      </TableCell>
                      <TableCell>
                        {o.payment_method === undefined
                          ? ""
                          : t.sales.new.payments[o.payment_method]}
                      </TableCell>
                      <TableCell align="right">{money(o.total)}</TableCell>
                      <TableCell>
                        {o.refunded !== undefined && (
                          <Badge
                            tone={
                              o.refunded === "refunded" ? "neutral" : "warning"
                            }
                          >
                            {f.refunded[o.refunded]}
                          </Badge>
                        )}
                      </TableCell>
                    </TableRow>
                  ))}
                </Table>
              </div>
              <ul className="flex flex-col gap-2 md:hidden">
                {sales.data.orders.map((o) => (
                  <li key={o.id}>
                    <button
                      type="button"
                      aria-label={fill(f.open, { n: String(o.number) })}
                      onClick={() => open(o)}
                      className="flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas px-4 py-3 text-left focus-visible:outline-2 focus-visible:outline-accent-default"
                    >
                      <span className="flex w-full items-baseline justify-between gap-2">
                        <span className="text-caption text-text-secondary tabular-nums">
                          {o.number} · {timeOf(o)}
                        </span>
                        <span className="text-body-strong tabular-nums text-text-primary">
                          {money(o.total)}
                        </span>
                      </span>
                      <span className="text-body-strong text-text-primary">
                        {whatText(o, quantity)}
                      </span>
                      <span className="flex w-full items-center justify-between gap-2">
                        <span className="text-caption text-text-muted">
                          {[
                            f.types[o.type],
                            o.payment_method === undefined
                              ? ""
                              : t.sales.new.payments[o.payment_method],
                          ]
                            .filter((x) => x !== "")
                            .join(" · ")}
                        </span>
                        {o.refunded !== undefined && (
                          <Badge
                            tone={
                              o.refunded === "refunded" ? "neutral" : "warning"
                            }
                          >
                            {f.refunded[o.refunded]}
                          </Badge>
                        )}
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
            </>
          )}
        </>
      )}
    </div>
  );
}
