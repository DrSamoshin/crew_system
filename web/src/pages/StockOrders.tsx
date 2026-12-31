import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft } from "lucide-react";
import { type ReactNode, useState } from "react";
import {
  Link,
  Navigate,
  useLocation,
  useNavigate,
  useParams,
} from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Icon } from "../components/Icon";
import { Badge, type BadgeTone } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { BlocksPage } from "../components/ui/BlocksPage";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { pinnedFilters } from "../components/ui/pinned";
import { PinnedAction } from "../components/ui/PinnedAction";
import { Segmented } from "../components/ui/Segmented";
import { named, Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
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
import { backToList, useListPlace, useListView } from "../lib/listView";
import { useIsPhone } from "../lib/phone";
import { useAccess } from "../lib/queries";
import {
  decimalOf,
  hasOrders,
  holdsAt,
  pathOf,
  PointChooser,
  quantityOf,
  stockTabs,
  usePurchasingTab,
  useShipments,
  useStockPoints,
} from "./Stock";
import { entryOf, entryUnit } from "./StockCounts";
import { NewShipOrder } from "./StockNewShipOrder";
import { OrderBadge, ShipOrder } from "./StockShipOrder";

// The Orders tab of Stock (the orders_to_stock feature), built from the mock-ups, at a point that works
// to stock: the list with a filter All / Open / Completed / Cancelled — number, day, who opened it,
// its products one under another with planned and made, the material cost of a completed one with
// point.prices.view, and its status; an order with what it makes and what leaves stock for it,
// following the Made field as it is typed, short ones first with a warning; a new order with the
// day, products, planned and made quantities, and Open the order and Complete the order; Cancel on an
// open order and on a completed one while it is possible. With the shipments feature the tab also opens
// at a point that ships, lists its orders to ship with a filter by type and opens one as ShipOrder (#930).
// See docs/web/stock.md#orders.

type Order = components["schemas"]["Order"];
type OrderSummary = components["schemas"]["OrderSummary"];
type OrderLine = components["schemas"]["OrderLine"];
type Status = Order["status"];
type Filter = "all" | Status;
type Unit = OrderLine["base_unit"];
type Draft = { product: string; planned: string; made: string };
type Kind = "all" | "shipment" | "to_stock";

const KINDS: readonly Kind[] = ["all", "shipment", "to_stock"];

const FILTERS: readonly Filter[] = ["all", "open", "completed", "cancelled"];

const TONES: Record<Status, BadgeTone> = {
  open: "info",
  completed: "positive",
  cancelled: "neutral",
};

/** A day of the API (YYYY-MM-DD) as a date. */
function dayOf(day: string): Date {
  return new Date(`${day}T00:00:00Z`);
}

/** A price or sum in the interface's language, two decimals, a true minus. */
function decimalText(v: string, locale: string): string {
  return new Intl.NumberFormat(locale, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })
    .format(Number(v))
    .replace("-", "\u2212");
}

/** A quantity typed in kg, l or pieces as the API takes it, a comma taken as the point. */
function typed(v: string): string {
  return v.trim().replace(",", ".");
}

function useOrdersAccess(orgId: string, pointId: string) {
  const access = useAccess(orgId);
  return {
    edits: holdsAt(access.data, pointId, "point.stock.edit"),
    prices: holdsAt(access.data, pointId, "point.prices.view"),
  };
}

/** `.../points/{point_id}/orders`: the orders of the chosen point, to stock and to ship. */
export function StockOrders() {
  const { orgId = "", pointId = "" } = useParams();
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const navigate = useNavigate();
  const points = useStockPoints(orgId);
  const { edits, prices } = useOrdersAccess(orgId, pointId);
  const [{ status: filter, type: kind }, set] = useListView({
    status: FILTERS,
    type: KINDS,
  });
  // With the shipments feature both types are listed, and chosen (#930).
  const shipments = useShipments();
  const orders = useQuery({
    queryKey: [
      "orgs",
      orgId,
      "stock",
      "points",
      pointId,
      "orders",
      filter,
      kind,
    ],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders",
        {
          params: {
            path: { org_id: orgId, point_id: pointId },
            query: {
              ...(filter !== "all" && { status: filter }),
              ...(shipments && kind !== "all" && { type: kind }),
            },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  // The block of the list, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(orders.data !== undefined, block);
  const list = points.data ?? [];
  const point = list.find((p) => p.id === pointId);
  // New order: to stock, or to ship where the point ships (#816, #972).
  const creates =
    edits && (point?.to_stock === true || point?.shipment === true);
  const tabs = stockTabs(
    t,
    orgId,
    pointId,
    point,
    shipments,
    usePurchasingTab(orgId),
  );
  if (point !== undefined && !hasOrders(point)) {
    return <Navigate to={pathOf(orgId, point)} replace />;
  }
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  const shortDay = (day: string) =>
    new Intl.DateTimeFormat(locale, {
      day: "numeric",
      month: "short",
      timeZone: "UTC",
    }).format(dayOf(day));
  // Under the number: for whom an order to ship is, the day and who opened it.
  const secondary = (o: OrderSummary) => {
    const line = fill(t.stock.orders.line, {
      day: shortDay(o.date),
      who: o.created_by_name,
    });
    const to = o.customer_point_name ?? o.guest_name;
    return o.type === "shipment" && to !== undefined
      ? fill(t.stock.orders.forLine, { who: to, line })
      : line;
  };
  const open = (o: OrderSummary) =>
    navigate(`/orgs/${orgId}/points/${pointId}/orders/${o.id}`);
  const stacked = (o: OrderSummary, cell: (l: OrderLine) => string) => (
    <span className="flex flex-col">
      {o.lines.map((l) => (
        <span key={l.product_id}>{cell(l)}</span>
      ))}
    </span>
  );
  const made = (o: OrderSummary, l: OrderLine) =>
    o.status === "open" || l.made === undefined
      ? "\u2014"
      : quantity(l.made, l.base_unit);
  const cost = (o: OrderSummary) =>
    o.status === "completed" && o.material_cost !== undefined
      ? decimalText(o.material_cost, locale)
      : "\u2014";
  const newOrder = (wide: boolean) => (
    <Button
      variant="primary"
      large={wide}
      className={wide ? "w-full" : undefined}
      onClick={() => navigate(`/orgs/${orgId}/points/${pointId}/orders/new`)}
    >
      {t.stock.orders.newOrder}
    </Button>
  );

  const data = orders.data;
  let body: ReactNode;
  if (orders.isError) {
    body = (
      <ErrorPanel
        title={t.stock.orders.loadFailed}
        onRetry={() => void orders.refetch()}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={6} />;
  } else if (data.orders.length === 0) {
    body =
      filter === "all" ? (
        <EmptyState
          title={t.stock.orders.none}
          help={t.stock.orders.noneHelp}
        />
      ) : (
        <EmptyState
          title={t.stock.orders.nothingFound}
          help={t.stock.orders.noneHelp}
        />
      );
  } else {
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            opensRows
            scrolls
            onBlock={setBlock}
            columns={[
              { label: t.stock.orders.order },
              { label: t.stock.orders.what },
              { label: t.stock.orders.planned, align: "right" },
              { label: t.stock.orders.made, align: "right" },
              ...(prices
                ? [
                    {
                      label: t.stock.orders.materialCost,
                      align: "right" as const,
                    },
                  ]
                : []),
              { label: t.stock.orders.status },
            ]}
          >
            {data.orders.map((o) => (
              <TableRow key={o.id} onOpen={() => open(o)}>
                <TableCell>
                  <RowTitle
                    title={fill(t.stock.orders.orderNumber, {
                      number: String(o.number),
                    })}
                    secondary={secondary(o)}
                  />
                </TableCell>
                <TableCell>{stacked(o, (l) => l.name)}</TableCell>
                <TableCell align="right">
                  {stacked(o, (l) => quantity(l.planned, l.base_unit))}
                </TableCell>
                <TableCell align="right">
                  {stacked(o, (l) => made(o, l))}
                </TableCell>
                {prices && <TableCell align="right">{cost(o)}</TableCell>}
                <TableCell>
                  <OrderBadge order={o} />
                </TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {data.orders.map((o) => (
            <li key={o.id}>
              <button
                type="button"
                aria-label={fill(t.stock.orders.opens, {
                  number: String(o.number),
                })}
                onClick={() => open(o)}
                className="flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4 text-left hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-accent-default"
              >
                <span className="flex items-center justify-between gap-3">
                  <span className="text-body-strong text-text-primary">
                    {fill(t.stock.orders.orderNumber, {
                      number: String(o.number),
                    })}
                  </span>
                  <OrderBadge order={o} />
                </span>
                <span className="text-caption text-text-muted">
                  {secondary(o)}
                </span>
                {o.lines.map((l) => (
                  <span
                    key={l.product_id}
                    className="flex justify-between gap-3 text-small text-text-primary"
                  >
                    <span>{l.name}</span>
                    <span className="tabular-nums text-text-muted">
                      {o.status === "open" || l.made === undefined
                        ? fill(t.stock.orders.plannedLine, {
                            planned: quantity(l.planned, l.base_unit),
                          })
                        : fill(t.stock.orders.madeLine, {
                            made: quantity(l.made, l.base_unit),
                            planned: quantity(l.planned, l.base_unit),
                          })}
                    </span>
                  </span>
                ))}
              </button>
            </li>
          ))}
        </ul>
        <p className="text-caption text-text-muted">
          {t.stock.orders.footnote}
        </p>
      </>
    );
  }

  return (
    <section className={creates ? "max-md:pb-20" : undefined}>
      <SectionHeader
        tabs={tabs}
        action={
          <div className="flex items-center gap-3 max-md:hidden">
            {list.length > 0 && (
              <PointChooser
                orgId={orgId}
                points={list}
                pointId={pointId}
                tab="orders"
                className="w-62"
              />
            )}
            {creates && newOrder(false)}
          </div>
        }
      />
      <div className="flex flex-col gap-4">
        {list.length > 0 && (
          <div className="md:hidden">
            <PointChooser
              orgId={orgId}
              points={list}
              pointId={pointId}
              tab="orders"
              className="w-full"
            />
          </div>
        )}
        <div
          className={`flex items-center justify-between gap-3 max-md:flex-col max-md:items-stretch ${pinnedFilters}`}
        >
          <div className="*:w-full *:*:flex-1 md:*:w-auto">
            <Segmented
              label={t.stock.orders.filter}
              options={FILTERS.map((f) => ({
                value: f,
                label: t.stock.orders.filters[f],
              }))}
              value={filter}
              onChange={(status) => set({ status })}
            />
          </div>
          {shipments && (
            <Select
              aria-label={t.stock.orders.kind}
              className="md:w-55"
              value={kind}
              onChange={(v) => set({ type: v as Kind })}
              options={KINDS.map((k) => ({
                value: k,
                label: t.stock.orders.kinds[k],
              }))}
            />
          )}
        </div>
        {body}
      </div>
      {creates && (
        <div className="fixed inset-x-0 bottom-0 z-20 border-t border-border-default bg-bg-canvas px-5 py-4 md:hidden">
          {newOrder(true)}
        </div>
      )}
    </section>
  );
}

/** The cards an order makes: shown ingredients with a recipe, from the stock directory. */
function useMakeable(orgId: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "stock", "directory"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/directory",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
    select: (d) => d.cards.filter((c) => c.recipe === true),
  });
}

/** The lines of an order being written: product, planned and, for completing, made. */
function LinesEditor({
  orgId,
  lines,
  onChange,
  withMade,
}: {
  orgId: string;
  lines: Draft[];
  onChange: (lines: Draft[]) => void;
  withMade: boolean;
}) {
  const t = useT();
  const cards = useMakeable(orgId);
  const options = cards.data ?? [];
  const unitOf = (product: string) =>
    options.find((c) => c.id === product)?.base_unit ?? "pcs";
  const set = (i: number, change: Partial<Draft>) =>
    onChange(lines.map((l, j) => (j === i ? { ...l, ...change } : l)));
  if (cards.data !== undefined && options.length === 0) {
    return <Banner tone="info">{t.stock.orders.form.noProducts}</Banner>;
  }
  return (
    <div className="flex flex-col gap-3">
      {lines.map((l, i) => {
        const bad = l.planned !== "" && !(Number(decimalOf(l.planned, 4)) > 0);
        return (
          <div
            key={i}
            className="grid grid-cols-2 items-end gap-3 md:grid-cols-[1fr_8rem_8rem_auto]"
          >
            <div className="col-span-2 md:col-span-1">
              <Select
                label={t.stock.orders.form.product}
                placeholder={t.stock.orders.form.choose}
                value={l.product}
                onChange={(v) => set(i, { product: v })}
                search
                options={named(options)}
              />
            </div>
            <Input
              label={`${t.stock.orders.form.planned}, ${entryUnit(unitOf(l.product))}`}
              inputMode="decimal"
              maxLength={20}
              value={l.planned}
              onChange={(e) => set(i, { planned: e.target.value })}
              {...(bad && { error: t.stock.orders.form.quantityInvalid })}
            />
            {withMade && (
              <Input
                label={`${t.stock.orders.form.made}, ${entryUnit(unitOf(l.product))}`}
                inputMode="decimal"
                maxLength={20}
                value={l.made}
                onChange={(e) => set(i, { made: e.target.value })}
              />
            )}
            <Button
              className="max-md:col-span-2"
              onClick={() => onChange(lines.filter((_, j) => j !== i))}
              disabled={lines.length === 1}
            >
              {t.stock.orders.form.remove}
            </Button>
          </div>
        );
      })}
      <button
        type="button"
        className="self-start text-small text-accent-text"
        onClick={() =>
          onChange([...lines, { product: "", planned: "", made: "" }])
        }
      >
        {t.stock.orders.form.addProduct}
      </button>
      {withMade && (
        <p className="text-caption text-text-muted">
          {t.stock.orders.form.madeHelp}
        </p>
      )}
    </div>
  );
}

/** Whether lines are ready to be sent: each a product and a planned quantity above zero. */
function ready(lines: Draft[]): boolean {
  return (
    lines.length > 0 &&
    lines.every(
      (l) => l.product !== "" && Number(decimalOf(l.planned, 4) ?? 0) > 0,
    ) &&
    new Set(lines.map((l) => l.product)).size === lines.length
  );
}

function bodyLines(lines: Draft[], unitOf: (product: string) => Unit) {
  return lines.map((l) => ({
    product_id: l.product,
    quantity: typed(l.planned),
    unit: entryUnit(unitOf(l.product)),
  }));
}

/** What Start an order on To make hands to a new order (#813): products and quantities in kg, l or pieces. */
export type StartedLines = { product: string; planned: string }[];

/** `.../orders/new`: a new order, opened or completed at once; started from To make, filled with its lines. */
export function StockNewOrder() {
  const { orgId = "", pointId = "" } = useParams();
  const t = useT();
  const navigate = useNavigate();
  const started = (useLocation().state as { lines?: StartedLines } | null)
    ?.lines;
  const queryClient = useQueryClient();
  const cards = useMakeable(orgId);
  const shipments = useShipments();
  const stockPoint = useStockPoints(orgId).data?.find((p) => p.id === pointId);
  const toStock = stockPoint?.to_stock === true;
  // Whether the point ships: the stock directory answers it with the shipments feature.
  const directory = useQuery({
    queryKey: ["orgs", orgId, "stock", "directory"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/directory",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
    enabled: shipments,
  });
  const ships =
    shipments &&
    directory.data?.points.find((p) => p.id === pointId)?.shipment === true;
  // The type first, of those the point works with (#816); lines started from To make are to stock.
  const [kind, setKind] = useState<"shipment" | "to_stock" | undefined>();
  const chosen =
    kind ??
    (ships && (!toStock || started === undefined) ? "shipment" : "to_stock");
  const [day, setDay] = useState("");
  const [lines, setLines] = useState<Draft[]>(
    started !== undefined && started.length > 0
      ? started.map((l) => ({ ...l, made: "" }))
      : [{ product: "", planned: "", made: "" }],
  );
  const unitOf = (product: string) =>
    (cards.data ?? []).find((c) => c.id === product)?.base_unit ?? "pcs";
  const create = useMutation({
    mutationFn: async (complete: boolean) => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders",
        {
          params: { path: { org_id: orgId, point_id: pointId } },
          body: {
            lines: bodyLines(lines, unitOf),
            ...(day !== "" && { date: day }),
            ...(complete && {
              made: lines.map((l) => ({
                product_id: l.product,
                quantity: typed(l.made === "" ? l.planned : l.made),
                unit: entryUnit(unitOf(l.product)),
              })),
            }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async (o) => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "stock", "points", pointId],
      });
      navigate(`/orgs/${orgId}/points/${pointId}/orders/${o.id}`);
    },
  });
  const ok = ready(lines);
  return (
    <section className="flex flex-col gap-6">
      <Link
        {...backToList(`/orgs/${orgId}/points/${pointId}/orders`)}
        className="inline-flex items-center gap-1 self-start text-small text-accent-text"
      >
        <Icon icon={ChevronLeft} />
        {t.stock.orders.detail.back}
      </Link>
      <div className="flex flex-col gap-1">
        <h1 className="text-h1 text-text-primary">
          {ships ? t.stock.orders.newShip.title : t.stock.orders.form.title}
        </h1>
        {stockPoint !== undefined && (
          <p className="text-small text-text-secondary">{stockPoint.name}</p>
        )}
      </div>
      {ships && (
        <div className="flex max-w-md flex-col gap-1.5">
          <span className="text-small font-semibold text-text-primary">
            {t.stock.orders.handedOver}
          </span>
          <div className="*:w-full *:*:flex-1">
            <Segmented
              label={t.stock.orders.handedOver}
              options={[
                {
                  value: "shipment",
                  label: t.stock.orders.ship.types.shipment,
                },
                ...(toStock
                  ? [
                      {
                        value: "to_stock" as const,
                        label: t.stock.orders.ship.types.to_stock,
                      },
                    ]
                  : []),
              ]}
              value={chosen}
              onChange={setKind}
            />
          </div>
        </div>
      )}
      {chosen === "shipment" ? (
        <NewShipOrder orgId={orgId} pointId={pointId} />
      ) : (
        toStockForm()
      )}
    </section>
  );

  function toStockForm() {
    return (
      <>
        <div className="max-w-xs">
          <Input
            label={t.stock.orders.form.day}
            type="date"
            max={new Date().toLocaleDateString("sv")}
            value={day}
            hint={t.stock.orders.form.dayHelp}
            onChange={(e) => setDay(e.target.value)}
          />
        </div>
        <LinesEditor orgId={orgId} lines={lines} onChange={setLines} withMade />
        <p className="text-caption text-text-muted">
          {t.stock.orders.detail.afterOpening}
        </p>
        {create.error !== null && (
          <Banner tone="error">{message(create.error)}</Banner>
        )}
        <div className="flex flex-col gap-3 md:flex-row md:justify-end">
          <Button
            large
            disabled={!ok || create.isPending}
            onClick={() => create.mutate(false)}
          >
            {t.stock.orders.form.open}
          </Button>
          <Button
            variant="primary"
            large
            disabled={!ok || create.isPending}
            onClick={() => create.mutate(true)}
          >
            {t.stock.orders.form.complete}
          </Button>
        </div>
      </>
    );
  }
}

/** `.../orders/{order_id}`: an order with what it makes and what leaves stock for it. */
export function StockOrder() {
  const { orgId = "", pointId = "", orderId = "" } = useParams();
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const queryClient = useQueryClient();
  const points = useStockPoints(orgId);
  const { edits, prices } = useOrdersAccess(orgId, pointId);
  const [made, setMade] = useState<Record<string, string>>({});
  const [cancelling, setCancelling] = useState(false);
  const [changing, setChanging] = useState(false);
  const phone = useIsPhone();
  // The made quantities typed, in base units, as the order is read for them.
  const [sent, setSent] = useState<Record<string, string>>({});
  const order = useQuery({
    queryKey: [
      "orgs",
      orgId,
      "stock",
      "points",
      pointId,
      "orders",
      orderId,
      sent,
    ],
    placeholderData: (previous) => previous,
    queryFn: async () => {
      const list = Object.entries(sent).map(([id, q]) => `${id}:${q}`);
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, order_id: orderId },
            query: list.length === 0 ? {} : { made: list },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const reload = () =>
    queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "stock", "points", pointId],
    });
  const complete = useMutation({
    mutationFn: async (o: Order) => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/complete",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, order_id: orderId },
          },
          body: {
            made: o.lines.map((l) => ({
              product_id: l.product_id,
              quantity: madeOf(l, locale),
              unit: entryUnit(l.base_unit),
            })),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      setMade({});
      setSent({});
      await reload();
    },
  });
  const cancel = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/cancel",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, order_id: orderId },
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      setCancelling(false);
      await reload();
    },
  });
  // The made field of a line as it stands, in kg, l or pieces.
  const madeOf = (l: OrderLine, loc: string) =>
    typed(made[l.product_id] ?? entryOf(l.planned, l.base_unit, loc));

  const back = (
    <Link
      {...backToList(`/orgs/${orgId}/points/${pointId}/orders`)}
      className="inline-flex items-center gap-1 self-start text-small text-accent-text"
    >
      <Icon icon={ChevronLeft} />
      {t.stock.orders.detail.back}
    </Link>
  );
  if (order.isError) {
    return (
      <section className="flex flex-col gap-4">
        {back}
        <ErrorPanel
          title={t.stock.orders.detail.loadFailed}
          onRetry={() => void order.refetch()}
        />
      </section>
    );
  }
  const o = order.data;
  if (o === undefined) {
    return (
      <section className="flex flex-col gap-4">
        {back}
        <SkeletonRows rows={8} />
      </section>
    );
  }
  // An order to ship has its own page (#930).
  if (o.type === "shipment") {
    return (
      <ShipOrder
        orgId={orgId}
        pointId={pointId}
        order={o}
        edits={edits}
        prices={prices}
        reload={reload}
      />
    );
  }
  const isOpen = o.status === "open";
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  const pointName =
    (points.data ?? []).find((p) => p.id === pointId)?.name ?? "";
  const typeMade = (l: OrderLine, v: string) => {
    setMade({ ...made, [l.product_id]: v });
    const n = decimalOf(v, 4);
    if (n !== undefined) {
      const base = n * (l.base_unit === "pcs" ? 1 : 1000);
      setSent({ ...sent, [l.product_id]: String(Number(base.toFixed(4))) });
    }
  };
  const short = o.ingredients.filter((i) => i.short);
  // A Made field that holds no quantity: marked, and Complete waits for it.
  const invalid = (l: OrderLine) => {
    const v = made[l.product_id];
    return v !== undefined && decimalOf(v, 4) === undefined;
  };
  const canCancel =
    edits && (isOpen || (o.status === "completed" && o.cancellable));

  // On a phone the actions of an open order stay at the bottom, Complete the order first.
  const pinned = phone && edits && isOpen;
  const actions = (
    <>
      {canCancel && (
        <Button
          variant="danger"
          large={pinned}
          onClick={() => setCancelling(true)}
        >
          {t.stock.orders.detail.cancel}
        </Button>
      )}
      {edits && isOpen && (
        <Button
          variant="primary"
          large={pinned}
          disabled={complete.isPending || o.lines.some(invalid)}
          onClick={() => complete.mutate(o)}
        >
          {t.stock.orders.detail.complete}
        </Button>
      )}
    </>
  );

  return (
    <BlocksPage
      className={`flex flex-col gap-6 ${pinned ? "max-md:pb-36" : ""}`}
    >
      <div className="flex items-start justify-between gap-4">
        <div className="flex flex-col gap-1">
          {back}
          <h1 className="flex items-center gap-3 text-h1 text-text-primary">
            {fill(t.stock.orders.detail.title, { number: String(o.number) })}
            <Badge tone={TONES[o.status]}>
              {t.stock.orders.statuses[o.status]}
            </Badge>
          </h1>
          <p className="text-small text-text-secondary">
            {fill(t.stock.orders.detail.subtitle, {
              point: pointName,
              day: formatDate(dayOf(o.date), locale, "UTC"),
              who: o.created_by_name,
            })}
          </p>
          {o.cancelled_at !== undefined && (
            <p className="text-small text-text-muted">
              {fill(t.stock.orders.detail.cancelledBy, {
                who: o.cancelled_by_name ?? "",
                date: formatDate(new Date(o.cancelled_at), locale),
              })}
            </p>
          )}
        </div>
        {!pinned && <div className="flex gap-3">{actions}</div>}
      </div>
      {complete.error !== null && (
        <Banner tone="error">{message(complete.error)}</Banner>
      )}

      <div className="flex flex-col gap-3">
        <h2 className="text-h3 text-text-primary">
          {t.stock.orders.detail.whatIsMade}
        </h2>
        <Table
          scrolls
          columns={[
            { label: t.stock.orders.detail.product },
            { label: t.stock.orders.planned, align: "right" },
            { label: t.stock.orders.made, align: "right" },
            ...(prices
              ? [
                  {
                    label: t.stock.orders.detail.unitCost,
                    align: "right" as const,
                  },
                  {
                    label: t.stock.orders.detail.cost,
                    align: "right" as const,
                  },
                ]
              : []),
          ]}
        >
          {o.lines.map((l) => (
            <TableRow key={l.product_id}>
              <TableCell>{l.name}</TableCell>
              <TableCell align="right">
                {quantity(l.planned, l.base_unit)}
              </TableCell>
              <TableCell align="right">
                {isOpen && edits ? (
                  <span className="inline-flex items-center gap-2">
                    <input
                      aria-label={fill(t.stock.orders.detail.madeLabel, {
                        name: l.name,
                      })}
                      inputMode="decimal"
                      maxLength={20}
                      className="h-9 w-28 rounded-control border border-border-default bg-bg-canvas px-3 text-right text-body tabular-nums"
                      value={
                        made[l.product_id] ??
                        entryOf(l.planned, l.base_unit, locale)
                      }
                      aria-invalid={invalid(l) ? true : undefined}
                      onChange={(e) => typeMade(l, e.target.value)}
                    />
                    <span className="text-small text-text-secondary">
                      {entryUnit(l.base_unit)}
                    </span>
                  </span>
                ) : l.made === undefined ? (
                  "\u2014"
                ) : (
                  quantity(l.made, l.base_unit)
                )}
              </TableCell>
              {prices && (
                <>
                  <TableCell align="right">
                    {l.unit_cost === undefined
                      ? ""
                      : decimalText(l.unit_cost, locale)}
                  </TableCell>
                  <TableCell align="right">
                    {l.cost === undefined ? "" : decimalText(l.cost, locale)}
                  </TableCell>
                </>
              )}
            </TableRow>
          ))}
        </Table>
        {edits && isOpen && (
          <button
            type="button"
            className="self-start text-small text-accent-text"
            onClick={() => setChanging(true)}
          >
            {t.stock.orders.detail.changeProducts}
          </button>
        )}
      </div>

      <div className="flex flex-col gap-3">
        <h2 className="text-h3 text-text-primary">
          {(() => {
            // With one product the title follows its made quantity, as it is typed.
            const only = o.lines.length === 1 ? o.lines[0] : undefined;
            if (only === undefined) {
              return t.stock.orders.detail.leavesFor;
            }
            return fill(t.stock.orders.detail.leavesForMade, {
              quantity: quantity(only.made ?? only.planned, only.base_unit),
            });
          })()}
        </h2>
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
                  {decimalText(o.cost, locale)}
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
              ? [{ label: t.stock.orders.detail.cost, align: "right" as const }]
              : []),
          ]}
        >
          {o.ingredients.map((i) => {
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
                    {i.cost === undefined ? "" : decimalText(i.cost, locale)}
                  </TableCell>
                )}
              </TableRow>
            );
          })}
        </Table>
        {isOpen && short.length > 0 && (
          <Banner tone="warning">
            {fill(
              pluralText(language, short.length, t.stock.orders.detail.short),
              {
                names: short.map((i) => i.name).join(", "),
              },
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

      {pinned && (
        <PinnedAction>
          <div className="flex flex-col-reverse gap-3">{actions}</div>
        </PinnedAction>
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
            <p className="text-body text-text-secondary">
              {isOpen
                ? t.stock.orders.detail.cancelOpen
                : t.stock.orders.detail.cancelCompleted}
            </p>
            {cancel.error !== null && (
              <Banner tone="error">{message(cancel.error)}</Banner>
            )}
          </div>
        </Modal>
      )}
      {changing && (
        <ChangeLines
          orgId={orgId}
          pointId={pointId}
          order={o}
          onClose={() => setChanging(false)}
        />
      )}
    </BlocksPage>
  );
}

/** Changing an open order's products and planned quantities. */
function ChangeLines({
  orgId,
  pointId,
  order,
  onClose,
}: {
  orgId: string;
  pointId: string;
  order: Order;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const queryClient = useQueryClient();
  const cards = useMakeable(orgId);
  const [lines, setLines] = useState<Draft[]>(
    order.lines.map((l) => ({
      product: l.product_id,
      planned: entryOf(l.planned, l.base_unit, locale),
      made: "",
    })),
  );
  const unitOf = (product: string) =>
    (cards.data ?? []).find((c) => c.id === product)?.base_unit ??
    order.lines.find((l) => l.product_id === product)?.base_unit ??
    "pcs";
  const save = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/lines",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, order_id: order.id },
          },
          body: { lines: bodyLines(lines, unitOf) },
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
      title={t.stock.orders.form.editTitle}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {t.stock.orders.form.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            disabled={!ready(lines) || save.isPending}
            onClick={() => save.mutate()}
          >
            {t.stock.orders.form.save}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <LinesEditor
          orgId={orgId}
          lines={lines}
          onChange={setLines}
          withMade={false}
        />
        {save.error !== null && (
          <Banner tone="error">{message(save.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}
