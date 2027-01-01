import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Minus, Plus } from "lucide-react";
import { type ReactNode, useState } from "react";
import { Link, Navigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Badge, type BadgeTone } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Icon } from "../components/Icon";
import { Drawer, Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { pinnedFilters } from "../components/ui/pinned";
import { Segmented } from "../components/ui/Segmented";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { formatTime } from "../lib/format";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { useMoney } from "../lib/money";
import { useAccess } from "../lib/queries";
import { pointOrderPath } from "../lib/salesOrders";
import {
  decimalOf,
  holdsAt,
  pathOf,
  PointChooser,
  quantityOf,
  seesSalesAt,
  stockTabs,
  usePurchasingTab,
  useShipments,
  useStockPoints,
} from "./Stock";
import { entryOf } from "./StockCounts";

// The Shipments tab of Stock (the shipments feature, #815), built from the mock-ups: what comes to the point — from whom,
// by which request, what, the status, since when, the day needed — and Receive at one ready or on the way. What leaves
// the point is in Sales (#1368). One on the way for more than a day stands first, with a banner. Filters Open, Received,
// Cancelled. A row opens the shipment in a drawer: its lines, never changed, and a link to the order in Sales of the
// sending point for whoever sees it there (#1367). Receive asks what came of each line, filled with what was sent, warns
// that less than sent is refunded and lost to the sender, and with point.prices.view says what the point pays per line
// and in total; a received one shows what came beside what was sent, and its drawer both quantities with the settled sum
// (#888). Times are on the point's clock. See docs/web/stock.md#shipments.

type Shipment = components["schemas"]["Shipment"];
type Unit = components["schemas"]["ShipmentLine"]["base_unit"];
type Line = components["schemas"]["ShipmentLine"];

const STATUSES = ["open", "received", "cancelled"] as const;

// A point never refuses a shipment: not accepted is a guest's.
type Status = Exclude<Shipment["status"], "not_accepted">;

const TONES: Record<Status, BadgeTone> = {
  ready: "info",
  on_the_way: "warning",
  received: "positive",
  cancelled: "neutral",
};

/** Whether a shipment has not ended: it is received here. */
function isOpen(x: Shipment): boolean {
  return x.status === "ready" || x.status === "on_the_way";
}

/** A day of the API (YYYY-MM-DD) as a date. */
function dayOf(day: string): Date {
  return new Date(`${day}T00:00:00Z`);
}

/** `.../points/{point_id}/shipments`: the shipments that come to the chosen point. */
export function StockShipments() {
  const { orgId = "", pointId = "" } = useParams();
  const t = useT();
  const s = t.stock.shipments;
  const locale = useLocale();
  const { language } = useLanguage();
  const queryClient = useQueryClient();
  const points = useStockPoints(orgId);
  const access = useAccess(orgId);
  const edits = holdsAt(access.data, pointId, "point.stock.edit");
  const prices = holdsAt(access.data, pointId, "point.prices.view");
  const [receiving, setReceiving] = useState<Shipment | undefined>();
  const [{ status }, set] = useListView({ status: STATUSES });
  const [opened, setOpened] = useState<string | undefined>();
  const shipments = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", pointId, "shipments", status],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/shipments",
        {
          params: {
            path: { org_id: orgId, point_id: pointId },
            query: { status },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  // The block of the list, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(shipments.data !== undefined, block);
  const refresh = () =>
    queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "stock", "points", pointId],
    });
  const list = points.data ?? [];
  const point = list.find((p) => p.id === pointId);
  const tabs = stockTabs(
    t,
    orgId,
    pointId,
    point,
    useShipments(),
    usePurchasingTab(orgId),
  );
  if (point !== undefined && !point.stock) {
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
  const days = (n: number) => pluralText(language, n, s.days);
  // By which request, and the day it is needed; without one, the order and its day.
  const secondary = (x: Shipment) => {
    const number = String(x.order_number ?? "");
    const needed =
      x.needed_on === undefined ? undefined : shortDay(x.needed_on);
    if (x.request_id !== undefined && needed !== undefined) {
      return fill(s.byRequest, { number, needed });
    }
    return [
      fill(s.orderOf, { number, day: shortDay(x.order_date ?? x.since) }),
      needed === undefined ? undefined : fill(s.forDay, { day: needed }),
    ]
      .filter(Boolean)
      .join(" \u00b7 ");
  };
  // A received one shows what came, with what was sent beside a line where it is less (#888).
  const what = (x: Shipment) =>
    x.lines
      .map((l) =>
        l.accepted !== undefined && Number(l.accepted) < Number(l.quantity)
          ? fill(s.cameOf, {
              name: l.name,
              came: quantity(l.accepted, l.base_unit),
              sent: quantity(l.quantity, l.base_unit),
            })
          : `${l.name} ${quantity(l.accepted ?? l.quantity, l.base_unit)}`,
      )
      .join(", ");
  const statusOf = (x: Shipment) => {
    const at: Status = x.status === "not_accepted" ? "cancelled" : x.status;
    return <Badge tone={TONES[at]}>{s.statuses[at]}</Badge>;
  };
  // Since when it waits, to the minute; one received or cancelled says the day.
  const sinceText = (x: Shipment) => {
    if (!isOpen(x)) {
      return shortDay(x.since);
    }
    const at = new Date(x.since_at);
    const timeZone = shipments.data?.timezone;
    const day = at.toLocaleDateString("sv", { timeZone });
    return `${shortDay(day)}, ${formatTime(at, locale, timeZone)}`;
  };
  const since = (x: Shipment) =>
    x.days_waiting === undefined ? (
      sinceText(x)
    ) : (
      <span className="text-status-missed-text">{sinceText(x)}</span>
    );
  // Receive at one ready or on the way: a forgotten Send does not stop the goods.
  const stepOf = (x: Shipment) =>
    edits && isOpen(x) ? (
      <button
        type="button"
        className="self-start text-small text-accent-text hover:underline"
        onClick={(e) => {
          e.stopPropagation();
          setReceiving(x);
        }}
        onKeyDown={(e) => e.stopPropagation()}
      >
        {s.receive}
      </button>
    ) : null;

  const data = shipments.data?.shipments;
  const waiting = (data ?? []).filter((x) => x.days_waiting !== undefined);
  let body: ReactNode;
  if (shipments.isError) {
    body = (
      <ErrorPanel
        title={s.loadFailed}
        onRetry={() => void shipments.refetch()}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={4} />;
  } else if (data.length === 0) {
    body = <EmptyState title={s.none} help={s.noneHelp} />;
  } else {
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            opensRows
            scrolls
            onBlock={setBlock}
            columns={[
              { label: s.sender },
              { label: s.what },
              { label: s.status },
              { label: s.since },
              { label: "", align: "right" },
            ]}
          >
            {data.map((x) => (
              <TableRow key={x.id} onOpen={() => setOpened(x.id)}>
                <TableCell>
                  <RowTitle title={x.point.name} secondary={secondary(x)} />
                </TableCell>
                <TableCell>{what(x)}</TableCell>
                <TableCell>{statusOf(x)}</TableCell>
                <TableCell>{since(x)}</TableCell>
                <TableCell align="right">{stepOf(x)}</TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {data.map((x) => (
            <li
              key={x.id}
              className="flex flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4"
            >
              <span className="flex items-center justify-between gap-3">
                <button
                  type="button"
                  className="text-left text-body-strong text-text-primary"
                  onClick={() => setOpened(x.id)}
                >
                  {x.point.name}
                </button>
                {statusOf(x)}
              </span>
              <span
                className={`text-caption ${x.days_waiting === undefined ? "text-text-muted" : "text-status-missed-text"}`}
              >
                {[
                  sinceText(x),
                  x.days_waiting === undefined
                    ? undefined
                    : fill(s.forDays, { days: days(x.days_waiting) }),
                  secondary(x),
                ]
                  .filter(Boolean)
                  .join(" \u00b7 ")}
              </span>
              <span className="text-small text-text-primary">{what(x)}</span>
              {stepOf(x)}
            </li>
          ))}
        </ul>
      </>
    );
  }
  const shown = (data ?? []).find((x) => x.id === opened);

  return (
    <section>
      <SectionHeader
        tabs={tabs}
        action={
          list.length > 0 && (
            <div className="max-md:hidden">
              <PointChooser
                orgId={orgId}
                points={list}
                pointId={pointId}
                tab="shipments"
                className="w-62"
              />
            </div>
          )
        }
      />
      <div className="flex flex-col gap-4">
        {list.length > 0 && (
          <div className="md:hidden">
            <PointChooser
              orgId={orgId}
              points={list}
              pointId={pointId}
              tab="shipments"
              className="w-full"
            />
          </div>
        )}
        {waiting.map((x) => (
          <Banner key={x.id} tone="warning">
            {fill(s.waitingIn, {
              name: x.point.name,
              days: days(x.days_waiting ?? 0),
            })}
          </Banner>
        ))}
        <div
          className={`flex flex-col gap-3 md:flex-row md:items-center md:justify-between ${pinnedFilters}`}
        >
          <div className="*:w-full *:*:flex-1 md:*:w-auto">
            <Segmented
              label={s.filter}
              options={[
                { value: "open", label: s.filters.open },
                { value: "received", label: s.filters.received },
                { value: "cancelled", label: s.filters.cancelled },
              ]}
              value={status}
              onChange={(v) => set({ status: v })}
            />
          </div>
        </div>
        {body}
      </div>
      {shown !== undefined && (
        <ShipmentDrawer
          orgId={orgId}
          pointId={pointId}
          shipment={shown}
          prices={prices}
          onClose={() => setOpened(undefined)}
        />
      )}
      {receiving !== undefined && (
        <ReceiveDialog
          orgId={orgId}
          pointId={pointId}
          pointName={point?.name ?? ""}
          shipment={receiving}
          prices={prices}
          onClose={() => setReceiving(undefined)}
          onDone={() => {
            setReceiving(undefined);
            void refresh();
          }}
        />
      )}
    </section>
  );
}

/** A shipment in a drawer: its lines, never changed, and its order. */
function ShipmentDrawer({
  orgId,
  pointId,
  shipment: x,
  prices,
  onClose,
}: {
  orgId: string;
  pointId: string;
  shipment: Shipment;
  prices: boolean;
  onClose: () => void;
}) {
  const t = useT();
  const s = t.stock.shipments;
  const d = s.drawer;
  const locale = useLocale();
  const { language } = useLanguage();
  // A received one is read again for its lines' settled sums, the same at both points (#888).
  const read = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", pointId, "shipment", x.id],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, shipment_id: x.id },
          },
        },
      );
      return data ?? refused(response, error);
    },
    enabled: prices && x.status === "received",
  });
  const full = read.data ?? x;
  const received = x.status === "received";
  const settles = prices && received;
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  // The order is at the sending point.
  const access = useAccess(orgId);
  return (
    <Drawer
      title={fill(s.from, { name: x.point.name })}
      {...(x.order_number !== undefined && {
        context: fill(d.order, { number: String(x.order_number) }),
      })}
      onClose={onClose}
    >
      <div className="flex flex-col gap-5">
        <Table
          columns={[
            { label: d.product },
            { label: d.sent, align: "right" },
            ...(received
              ? [{ label: d.received, align: "right" as const }]
              : []),
            ...(settles ? [{ label: d.sum, align: "right" as const }] : []),
          ]}
        >
          {full.lines.map((l) => (
            <TableRow key={l.product_id}>
              <TableCell>{l.name}</TableCell>
              <TableCell align="right">
                {quantity(l.quantity, l.base_unit)}
              </TableCell>
              {received && (
                <TableCell align="right">
                  {quantity(l.accepted ?? l.quantity, l.base_unit)}
                </TableCell>
              )}
              {settles && (
                <TableCell align="right">{l.settled ?? ""}</TableCell>
              )}
            </TableRow>
          ))}
          {settles && full.settled !== undefined && (
            <tr className="h-13 bg-bg-subtle">
              <td className="px-4 text-body-strong" colSpan={3}>
                {d.total}
              </td>
              <td className="px-4 text-right text-body-strong tabular-nums">
                {full.settled}
              </td>
            </tr>
          )}
        </Table>
        {x.order_id !== undefined && seesSalesAt(access.data, x.point.id) && (
          <Link
            to={pointOrderPath(orgId, x.point.id, x.order_id)}
            className="self-start text-small text-accent-text hover:underline"
          >
            {d.openOrder}
          </Link>
        )}
      </div>
    </Drawer>
  );
}

/** A quantity typed in kg, l or pieces, in the base unit as the API reads it; undefined when not a number. */
function baseOf(typed: string, unit: Unit): string | undefined {
  const v = decimalOf(typed, unit === "pcs" ? 4 : 7);
  if (v === undefined) {
    return undefined;
  }
  const base = unit === "pcs" ? v : v * 1000;
  return String(Math.round(base * 10000) / 10000);
}

/**
 * Receive (#888): what was sent and what came of each line, filled with what was sent. Less than sent is a
 * warning that the rest is refunded and lost to the sender. With point.prices.view each line and the total
 * say what the point pays, following the quantities. See docs/web/stock.md#shipments.
 */
function ReceiveDialog({
  orgId,
  pointId,
  pointName,
  shipment: x,
  prices,
  onClose,
  onDone,
}: {
  orgId: string;
  pointId: string;
  pointName: string;
  shipment: Shipment;
  prices: boolean;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useT();
  const s = t.stock.shipments;
  const v = s.receiving;
  const money = useMoney();
  const locale = useLocale();
  const { language } = useLanguage();
  const [came, setCame] = useState<string[]>(
    x.lines.map((l) => entryOf(l.quantity, l.base_unit, locale)),
  );
  const accepted = x.lines.map((l, i) => baseOf(came[i] ?? "", l.base_unit));
  const valid = accepted.every(
    (a, i) =>
      a !== undefined && Number(a) <= Number(x.lines[i]?.quantity ?? "0"),
  );
  const shipmentAt = (query?: string[]) => async () => {
    const { data, error, response } = await client.GET(
      "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}",
      {
        params: {
          path: { org_id: orgId, point_id: pointId, shipment_id: x.id },
          ...(query !== undefined && { query: { accepted: query } }),
        },
      },
    );
    return data ?? refused(response, error);
  };
  // What the point would pay for what was sent, for the price of one; and for what came, as typed.
  const whole = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", pointId, "shipment", x.id],
    queryFn: shipmentAt(),
    enabled: prices,
  });
  const typedLines = x.lines.map((l, i) => `${l.product_id}:${accepted[i]}`);
  const now = useQuery({
    queryKey: [
      "orgs",
      orgId,
      "stock",
      "points",
      pointId,
      "shipment",
      x.id,
      typedLines,
    ],
    queryFn: shipmentAt(typedLines),
    enabled: prices && valid,
    placeholderData: (previous) => previous,
  });
  const receive = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/receive",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, shipment_id: x.id },
          },
          body: {
            // In the base unit, as the preview asked, so what was sent is never refused.
            lines: x.lines.map((l, i) => ({
              product_id: l.product_id,
              quantity: accepted[i] ?? "0",
              unit: l.base_unit,
            })),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: onDone,
  });
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  const lineOf = (data: Shipment | undefined, l: Line) =>
    data?.lines.find((m) => m.product_id === l.product_id);
  // The price of a kilogram, litre or piece: what the point pays for what was sent, over it.
  const priceOf = (l: Line) => {
    const pays = lineOf(whole.data, l)?.pays;
    const n = Number(l.quantity) / (l.base_unit === "pcs" ? 1 : 1000);
    return pays === undefined || n === 0
      ? undefined
      : (Number(pays) / n).toFixed(2);
  };
  const missing = x.lines.flatMap((l, i) => {
    const a = accepted[i];
    return a !== undefined && Number(a) < Number(l.quantity)
      ? [
          `${l.name} ${quantity(String(Number(l.quantity) - Number(a)), l.base_unit)}`,
        ]
      : [];
  });
  const refunded =
    whole.data?.pays !== undefined && now.data?.pays !== undefined
      ? money((Number(whole.data.pays) - Number(now.data.pays)).toFixed(2))
      : undefined;
  const set = (i: number, value: string) =>
    setCame(came.map((c, j) => (j === i ? value : c)));
  // ±1 kilogram, litre or piece, rounded, never below zero nor above what was sent.
  const step = (i: number, by: number) => {
    const l = x.lines[i];
    if (l === undefined) {
      return;
    }
    const sent = Number(l.quantity) / (l.base_unit === "pcs" ? 1 : 1000);
    const n = Number(decimalOf(came[i] ?? "", 7) ?? 0) + by;
    const capped = Math.min(Math.max(n, 0), sent);
    set(i, String(Math.round(capped * 10000) / 10000));
  };
  return (
    <Modal
      title={fill(s.from, { name: x.point.name })}
      context={fill(x.status === "ready" ? v.readySince : v.onTheWaySince, {
        point: pointName,
        day: new Intl.DateTimeFormat(locale, {
          day: "numeric",
          month: "short",
          timeZone: "UTC",
        }).format(new Date(`${x.since}T00:00:00Z`)),
      })}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {v.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            disabled={!valid || receive.isPending}
            onClick={() => receive.mutate()}
          >
            {s.receive}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <div className="max-md:hidden">
          <Table
            columns={[
              { label: v.product },
              { label: v.sent, align: "right" },
              { label: v.received, align: "right" },
              ...(prices
                ? [
                    { label: v.price, align: "right" as const },
                    { label: v.sum, align: "right" as const },
                  ]
                : []),
            ]}
          >
            {x.lines.map((l, i) => (
              <TableRow key={l.product_id}>
                <TableCell>{l.name}</TableCell>
                <TableCell align="right">
                  {quantity(l.quantity, l.base_unit)}
                </TableCell>
                <TableCell align="right">
                  <input
                    aria-label={fill(v.receivedOf, { name: l.name })}
                    inputMode="decimal"
                    maxLength={20}
                    className="h-9 w-24 rounded-control border border-border-default bg-bg-canvas px-3 text-right text-body tabular-nums"
                    value={came[i] ?? ""}
                    onChange={(e) => set(i, e.target.value)}
                  />
                </TableCell>
                {prices && (
                  <>
                    <TableCell align="right">{priceOf(l) ?? ""}</TableCell>
                    <TableCell align="right">
                      {lineOf(now.data, l)?.pays ?? ""}
                    </TableCell>
                  </>
                )}
              </TableRow>
            ))}
            {prices && now.data?.pays !== undefined && (
              <tr className="h-13 bg-bg-subtle">
                <td className="px-4 text-body-strong" colSpan={4}>
                  {fill(v.costs, { point: pointName })}
                </td>
                <td className="px-4 text-right text-body-strong tabular-nums">
                  {now.data.pays}
                </td>
              </tr>
            )}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {x.lines.map((l, i) => {
            const a = accepted[i];
            const short =
              a !== undefined && Number(a) < Number(l.quantity)
                ? quantity(String(Number(l.quantity) - Number(a)), l.base_unit)
                : undefined;
            return (
              <li
                key={l.product_id}
                className="flex items-center justify-between gap-3 rounded-card border border-border-default p-3"
              >
                <span className="flex flex-col">
                  <span className="text-body-strong text-text-primary">
                    {l.name}
                  </span>
                  <span
                    className={`text-caption ${short === undefined ? "text-text-muted" : "text-status-absence-text"}`}
                  >
                    {[
                      fill(v.sentLine, {
                        quantity: quantity(l.quantity, l.base_unit),
                      }),
                      short === undefined
                        ? undefined
                        : fill(v.missingLine, { quantity: short }),
                      prices ? lineOf(now.data, l)?.pays : undefined,
                    ]
                      .filter(Boolean)
                      .join(" \u00b7 ")}
                  </span>
                </span>
                <span className="flex items-center gap-2">
                  <Button aria-label={v.less} onClick={() => step(i, -1)}>
                    <Icon icon={Minus} />
                  </Button>
                  <Input
                    aria-label={fill(v.receivedOf, { name: l.name })}
                    inputMode="decimal"
                    maxLength={20}
                    className="w-16 text-center"
                    value={came[i] ?? ""}
                    onChange={(e) => set(i, e.target.value)}
                  />
                  <Button aria-label={v.more} onClick={() => step(i, 1)}>
                    <Icon icon={Plus} />
                  </Button>
                </span>
              </li>
            );
          })}
        </ul>
        {prices && now.data?.pays !== undefined && (
          <p className="flex justify-between text-body-strong text-text-primary md:hidden">
            <span>{fill(v.costs, { point: pointName })}</span>
            <span className="tabular-nums">{now.data.pays}</span>
          </p>
        )}
        {[whole.error, now.error].map(
          (e, i) =>
            e !== null && (
              <Banner key={i} tone="error">
                {message(e)}
              </Banner>
            ),
        )}
        {!valid && <Banner tone="error">{v.invalid}</Banner>}
        {valid && missing.length > 0 && (
          <Banner tone="warning">
            <span className="flex flex-col">
              <span>{fill(v.missing, { lines: missing.join(", ") })}</span>
              <span className="text-caption">
                {refunded === undefined
                  ? fill(v.missingHelp, {
                      point: pointName,
                      sender: x.point.name,
                    })
                  : fill(v.missingHelpSum, {
                      point: pointName,
                      sender: x.point.name,
                      sum: refunded,
                    })}
              </span>
            </span>
          </Banner>
        )}
        {receive.error !== null && (
          <Banner tone="error">{message(receive.error)}</Banner>
        )}
        <p className="text-caption text-text-muted max-md:hidden">
          {fill(v.footnote, { point: pointName })}
        </p>
      </div>
    </Modal>
  );
}
