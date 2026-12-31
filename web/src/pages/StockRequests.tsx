import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Minus, Plus, X } from "lucide-react";
import { type ReactNode, useState } from "react";
import { Link, Navigate, useParams } from "react-router";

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
import { Segmented } from "../components/ui/Segmented";
import { named, Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { CodedError, message, refused } from "../lib/errors";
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
import {
  decimalOf,
  hasOrders,
  holdsAt,
  pathOf,
  PointChooser,
  quantityOf,
  stockTabs,
  SupplyDialog,
  usePurchasingTab,
  useSalesInStock,
  useShipments,
  useStockPoints,
} from "./Stock";
import { entryOf, entryUnit } from "./StockCounts";
import { RestockingOfPoint } from "./StockRestock";

// The Requests tab of Stock (the shipments feature, #813), built from the mock-ups: at a point that
// works to stock or ships, To make for a chosen day — from the open orders (#928), each product with what is ordered,
// for whom, in which orders, each opening its order, what is from stock, what is to make and what of a product
// without a recipe is to buy; it opens the orders and starts none. Then the requests
// to the point and from it, open first, received, not accepted, declined and cancelled behind a switch, each
// with its next step: Accept and Decline while new, Open the order once accepted (#924, #931), Open an order and
// Decline once its order was cancelled, Change and Cancel on one's own new request. An accepted one says how far
// its order has got: being made, then its shipment's status. New request asks another point for goods.
// With the sales feature (#1136) a guest's request is written down and acted on with point.sales.edit, with its
// payment — not paid yet, cash, card or transfer; Accept of an unpaid one asks how it was paid, and a paid one has
// no Decline, no Change and no Cancel. See docs/web/stock.md#requests.

type AskedRestockLine = components["schemas"]["AskedRestockLine"];
type Request = components["schemas"]["Request"];
type RequestLine = components["schemas"]["RequestLine"];
type ToMakeProduct = components["schemas"]["ToMakeProduct"];
type Status = Request["status"];
type Unit = RequestLine["base_unit"];
type Draft = { product: string; quantity: string };

const FILTERS = ["open", "closed"] as const;

const TONES: Record<Status, BadgeTone> = {
  new: "info",
  accepted: "positive",
  declined: "danger",
  cancelled: "neutral",
};

/** A day of the API (YYYY-MM-DD) as a date. */
function dayOf(day: string): Date {
  return new Date(`${day}T00:00:00Z`);
}

/** A day n days after today on this device, as the API takes it. */
function dayFromToday(n: number): string {
  const d = new Date();
  d.setDate(d.getDate() + n);
  return d.toLocaleDateString("sv");
}

/** A quantity typed in kg, l or pieces as the API takes it, a comma taken as the point. */
function typed(v: string): string {
  return v.trim().replace(",", ".");
}

function useRequestsAccess(orgId: string, pointId: string) {
  const access = useAccess(orgId);
  return {
    edits: holdsAt(access.data, pointId, "point.stock.edit"),
    // With the sales feature a guest's request needs point.sales.edit (#1136).
    sells: (id: string) => holdsAt(access.data, id, "point.sales.edit"),
    sellsAnywhere:
      (access.data?.rights ?? []).some((r) => r.right === "point.sales.edit") ||
      (access.data?.points ?? []).some((a) =>
        a.rights.includes("point.sales.edit"),
      ),
  };
}

/** The stock directory: the organisation's shown ingredients and its points not closed today. */
function useDirectory(orgId: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "stock", "directory"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/directory",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
}

/** `.../points/{point_id}/requests`: To make and the requests of the chosen point. */
export function StockRequests({
  restocking = false,
}: {
  // The restocking feature: the lines the point asked for, at the top (#1034).
  restocking?: boolean;
}) {
  const { orgId = "", pointId = "" } = useParams();
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const queryClient = useQueryClient();
  const points = useStockPoints(orgId);
  const { edits, sells, sellsAnywhere } = useRequestsAccess(orgId, pointId);
  const sales = useSalesInStock();
  // Who writes a request here: point.stock.edit, or with the sales feature a guest's with point.sales.edit.
  const asks = edits || (sales && sellsAnywhere);
  const [accepting, setAccepting] = useState<Request | undefined>();
  const [{ status: filter }, set] = useListView({ status: FILTERS });
  const [asking, setAsking] = useState(false);
  const [changing, setChanging] = useState<Request | undefined>();
  const [declining, setDeclining] = useState<Request | undefined>();
  const [cancelling, setCancelling] = useState<Request | undefined>();
  const [receiving, setReceiving] = useState<AskedRestockLine | undefined>();
  // The point's balances, for what is there of a product received (#1034).
  const receivingBalances = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", pointId, "balances"],
    enabled: receiving !== undefined,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/balances",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const requests = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", pointId, "requests", filter],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/requests",
        {
          params: {
            path: { org_id: orgId, point_id: pointId },
            query: filter === "closed" ? { closed: true } : {},
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  // The block of the requests, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(requests.data !== undefined, block);
  const refresh = () =>
    queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "stock", "points", pointId],
    });
  const step = useMutation({
    mutationFn: async ({
      r,
      action,
      method,
    }: {
      r: Request;
      action: "accept" | "order";
      // How an unpaid guest's request was paid, asked on accepting with the sales feature (#1136).
      method?: "cash" | "card" | "transfer";
    }) => {
      const path = { org_id: orgId, point_id: pointId, request_id: r.id };
      const { data, error, response } =
        action === "accept"
          ? await client.POST(
              "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/accept",
              {
                params: { path },
                ...(method !== undefined && {
                  body: { payment_method: method },
                }),
              },
            )
          : await client.POST(
              "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/order",
              { params: { path } },
            );
      return data ?? refused(response, error);
    },
    onSuccess: () => {
      setAccepting(undefined);
      return refresh();
    },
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
      weekday: "short",
      day: "numeric",
      month: "short",
      timeZone: "UTC",
    }).format(dayOf(day));
  const who = (r: Request) =>
    r.direction === "from"
      ? {
          title: r.point.name,
          secondary: t.stock.requests.askedOf,
        }
      : r.customer === "guest"
        ? { title: r.guest_name ?? "", secondary: t.stock.requests.guest }
        : {
            title: r.customer_point?.name ?? "",
            secondary: t.stock.requests.pointCustomer,
          };
  const what = (r: Request) =>
    r.lines
      .map((l) => {
        const asked = `${l.name} ${quantity(l.quantity, l.base_unit)}`;
        return l.came !== undefined && Number(l.came) !== Number(l.quantity)
          ? fill(t.stock.requests.came, {
              asked,
              came: quantity(l.came, l.base_unit),
            })
          : asked;
      })
      .join(", ");
  const note = (r: Request): ReactNode => {
    if (r.status === "declined" && r.decline_reason !== undefined) {
      return (
        <span className="text-caption text-text-muted">
          {fill(t.stock.requests.reason, { reason: r.decline_reason })}
        </span>
      );
    }
    return null;
  };
  const status = (r: Request) => {
    // Accepted, a request follows its order and then the order's shipment (#924).
    if (r.shipment !== undefined) {
      return (
        <Badge tone="info">
          {t.stock.requests.shipmentStatuses[r.shipment.status]}
        </Badge>
      );
    }
    if (
      r.status === "accepted" &&
      (r.order?.status === "open" || r.order?.status === "assembled")
    ) {
      return <Badge tone="positive">{t.stock.requests.beingMade}</Badge>;
    }
    return (
      <Badge tone={TONES[r.status]}>
        {t.stock.requests.statuses[r.status]}
      </Badge>
    );
  };
  const link = (label: string, onClick: () => void) => (
    <button
      type="button"
      className="text-small text-accent-text hover:underline disabled:text-text-muted"
      disabled={step.isPending}
      onClick={onClick}
    >
      {label}
    </button>
  );
  const steps = (r: Request): ReactNode[] => {
    // A request with a live order is followed through its order (#924), opened at the asked point; with the sales
    // feature a guest's opens in Sales (#1155).
    if (r.order !== undefined && r.order.status !== "cancelled") {
      return r.direction === "to"
        ? [
            <Link
              to={
                sales && r.customer === "guest"
                  ? `/orgs/${orgId}/points/${pointId}/sales?order=${r.order.id}`
                  : `/orgs/${orgId}/points/${pointId}/orders/${r.order.id}`
              }
              className="text-small text-accent-text hover:underline"
            >
              {t.stock.requests.openOrder}
            </Link>,
          ]
        : [];
    }
    // With the sales feature a guest's request is Sales': point.sales.edit acts on it (#1136).
    const guestInSales = sales && r.customer === "guest";
    if (guestInSales ? !sells(pointId) : !edits) {
      return [];
    }
    // A paid one is accepted, never declined, changed or cancelled.
    const paid = guestInSales && r.payment_method !== undefined;
    if (r.direction === "to" && r.status === "new") {
      return [
        link(t.stock.requests.accept, () =>
          guestInSales && !paid
            ? setAccepting(r)
            : step.mutate({ r, action: "accept" }),
        ),
        ...(paid
          ? []
          : [link(t.stock.requests.decline, () => setDeclining(r))]),
        // A guest's request, written down here, is changed with the same form while new (#814).
        ...(r.customer === "guest" && !paid
          ? [
              link(t.stock.requests.change, () => setChanging(r)),
              link(t.stock.requests.cancel, () => setCancelling(r)),
            ]
          : []),
      ];
    }
    // An accepted one whose order was cancelled gets a new order or is declined (#924).
    if (r.direction === "to" && r.status === "accepted") {
      return [
        link(t.stock.requests.openAnOrder, () =>
          step.mutate({ r, action: "order" }),
        ),
        ...(paid
          ? []
          : [link(t.stock.requests.decline, () => setDeclining(r))]),
      ];
    }
    if (r.direction === "from" && r.status === "new") {
      return [
        link(t.stock.requests.change, () => setChanging(r)),
        link(t.stock.requests.cancel, () => setCancelling(r)),
      ];
    }
    return [];
  };
  const stepsOf = (r: Request) => {
    const all = steps(r);
    return all.length === 0 ? null : (
      <span className="inline-flex items-center gap-2">
        {all.map((s, i) => (
          <span key={i} className="inline-flex items-center gap-2">
            {i > 0 && <span className="text-text-muted">·</span>}
            {s}
          </span>
        ))}
      </span>
    );
  };
  const newRequest = (wide: boolean) => (
    <Button
      variant="primary"
      large={wide}
      className={wide ? "w-full" : undefined}
      onClick={() => setAsking(true)}
    >
      {t.stock.requests.newRequest}
    </Button>
  );

  const data = requests.data;
  // Received and not accepted ones are closed with the declined and cancelled (#924).
  const isOpen = (r: Request) =>
    (r.status === "new" || r.status === "accepted") &&
    r.shipment?.status !== "received" &&
    r.shipment?.status !== "not_accepted";
  const shown = (data?.requests ?? []).filter((r) =>
    filter === "open" ? isOpen(r) : !isOpen(r),
  );
  let body: ReactNode;
  if (requests.isError) {
    body = (
      <ErrorPanel
        title={t.stock.requests.loadFailed}
        onRetry={() => void requests.refetch()}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={5} />;
  } else if (shown.length === 0) {
    body = (
      <EmptyState
        title={
          filter === "open"
            ? t.stock.requests.none
            : t.stock.requests.noneClosed
        }
        help={t.stock.requests.noneHelp}
      />
    );
  } else {
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            scrolls
            onBlock={setBlock}
            columns={[
              { label: t.stock.requests.from },
              { label: t.stock.requests.for },
              { label: t.stock.requests.what },
              { label: t.stock.requests.status },
              { label: "", align: "right" },
            ]}
          >
            {shown.map((r) => (
              <TableRow key={r.id}>
                <TableCell>
                  <RowTitle {...who(r)} />
                </TableCell>
                <TableCell>{shortDay(r.needed_on)}</TableCell>
                <TableCell>
                  <span className="flex flex-col">
                    <span>{what(r)}</span>
                    {note(r)}
                  </span>
                </TableCell>
                <TableCell>{status(r)}</TableCell>
                <TableCell align="right">{stepsOf(r)}</TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {shown.map((r) => (
            <li
              key={r.id}
              className="flex flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4"
            >
              <span className="flex items-center justify-between gap-3">
                <span className="text-body-strong text-text-primary">
                  {who(r).title}
                </span>
                {status(r)}
              </span>
              <span className="text-caption text-text-muted">
                {r.direction === "to" && r.customer === "point"
                  ? shortDay(r.needed_on)
                  : fill(t.stock.requests.cardLine, {
                      who: who(r).secondary,
                      day: shortDay(r.needed_on),
                    })}
              </span>
              <span className="text-small text-text-primary">{what(r)}</span>
              {note(r)}
              {stepsOf(r)}
            </li>
          ))}
        </ul>
        <p className="text-caption text-text-muted">
          {t.stock.requests.footnote}
        </p>
      </>
    );
  }

  return (
    <BlocksPage className={asks ? "max-md:pb-20" : undefined}>
      <SectionHeader
        tabs={tabs}
        action={
          <div className="flex items-center gap-3 max-md:hidden">
            {list.length > 0 && (
              <PointChooser
                orgId={orgId}
                points={list}
                pointId={pointId}
                tab="requests"
                className="w-62"
              />
            )}
            {asks && newRequest(false)}
          </div>
        }
      />
      <div className="flex flex-col gap-6">
        {list.length > 0 && (
          <div className="md:hidden">
            <PointChooser
              orgId={orgId}
              points={list}
              pointId={pointId}
              tab="requests"
              className="w-full"
            />
          </div>
        )}
        {restocking && (
          <RestockingOfPoint
            orgId={orgId}
            pointId={pointId}
            closed={filter === "closed"}
            edits={edits}
            onReceive={setReceiving}
          />
        )}
        {point !== undefined && hasOrders(point) && (
          <ToMake orgId={orgId} pointId={pointId} />
        )}
        <div className="flex flex-col gap-4">
          <div
            className={`flex flex-col gap-3 md:flex-row md:items-center md:justify-between ${pinnedFilters}`}
          >
            <h2
              className={`text-h3 text-text-primary ${restocking ? "" : "max-md:hidden"}`}
            >
              {t.stock.requests.title}
            </h2>
            <div className="*:w-full *:*:flex-1 md:*:w-auto">
              <Segmented
                label={t.stock.requests.filter}
                options={[
                  { value: "open", label: t.stock.requests.filters.open },
                  { value: "closed", label: t.stock.requests.filters.closed },
                ]}
                value={filter}
                onChange={(status) => set({ status })}
              />
            </div>
          </div>
          {step.error !== null && (
            <Banner tone="error">{message(step.error)}</Banner>
          )}
          {body}
        </div>
      </div>
      {asks && (
        <div className="fixed inset-x-0 bottom-0 z-20 border-t border-border-default bg-bg-canvas px-5 py-4 md:hidden">
          {newRequest(true)}
        </div>
      )}
      {receiving !== undefined && (
        <SupplyDialog
          orgId={orgId}
          pointId={pointId}
          pointName={point?.name ?? ""}
          balances={receivingBalances.data?.products ?? []}
          product={receiving.product_id}
          ordered={{
            lineId: receiving.id,
            // What is left of the order: what was decided less what came by it.
            quantity: String(
              Number(receiving.decided_quantity ?? receiving.quantity) -
                Number(receiving.came),
            ),
            total: receiving.decided_quantity ?? receiving.quantity,
            on: new Intl.DateTimeFormat(locale, {
              day: "numeric",
              month: "short",
            }).format(new Date(receiving.decided_at ?? receiving.asked_at)),
          }}
          onClose={() => setReceiving(undefined)}
        />
      )}
      {(asking || changing !== undefined) && (
        <RequestDialog
          orgId={orgId}
          pointId={pointId}
          pointName={point?.name ?? ""}
          sales={sales}
          forPoint={edits}
          forGuest={(id) => !sales || sells(id)}
          {...(changing !== undefined && { request: changing })}
          onClose={() => {
            setAsking(false);
            setChanging(undefined);
          }}
          onDone={() => {
            setAsking(false);
            setChanging(undefined);
            void refresh();
          }}
        />
      )}
      {accepting !== undefined && (
        <AcceptPaidDialog
          pending={step.isPending}
          error={step.error}
          onClose={() => setAccepting(undefined)}
          onAccept={(method) =>
            step.mutate({ r: accepting, action: "accept", method })
          }
        />
      )}
      {declining !== undefined && (
        <DeclineDialog
          orgId={orgId}
          pointId={pointId}
          request={declining}
          onClose={() => setDeclining(undefined)}
          onDone={() => {
            setDeclining(undefined);
            void refresh();
          }}
        />
      )}
      {cancelling !== undefined && (
        <CancelDialog
          orgId={orgId}
          pointId={pointId}
          request={cancelling}
          onClose={() => setCancelling(undefined)}
          onDone={() => {
            setCancelling(undefined);
            void refresh();
          }}
        />
      )}
    </BlocksPage>
  );
}

/** To make for a chosen day, at a point that works to stock or ships, from its open orders (#928, #931). */
function ToMake({ orgId, pointId }: { orgId: string; pointId: string }) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const days = Array.from({ length: 7 }, (_, i) => dayFromToday(i));
  const [{ day }, set] = useListView({ day: days });
  const plan = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", pointId, "to-make", day],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/to-make",
        {
          params: {
            path: { org_id: orgId, point_id: pointId },
            query: { date: day },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  // Its block, which scrolls on a desktop beside the requests' own.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(plan.data !== undefined, block, "#to-make");
  const [orders, setOrders] = useState(false);
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  const dayLabel = (d: string) =>
    new Intl.DateTimeFormat(locale, {
      weekday: "short",
      day: "numeric",
      month: "short",
      timeZone: "UTC",
    }).format(dayOf(d));
  // The open orders it comes from (#928): each for whom, or to stock, opening its order (#931).
  const byWhom = (p: ToMakeProduct) =>
    p.orders.map((o, i) => (
      <span key={o.order_id}>
        {i > 0 && " · "}
        <Link
          to={`/orgs/${orgId}/points/${pointId}/orders/${o.order_id}`}
          className="text-text-primary hover:text-accent-text hover:underline"
        >
          {fill(t.stock.requests.toMake.byWhomLine, {
            number: String(o.number),
            who:
              o.type === "to_stock"
                ? t.stock.requests.toMake.toStock
                : (o.customer_point?.name ?? o.guest_name ?? ""),
            n: entryOf(o.quantity, p.base_unit, locale),
          })}
        </Link>
      </span>
    ));
  // The orders of the day, for the phone's "For 2 orders".
  const dayOrders = (plan.data?.products ?? []).flatMap((p) => p.orders);
  const orderCount = new Set(dayOrders.map((o) => o.order_id)).size;
  // What is missing of a product without a recipe is bought, not made.
  const left = (p: ToMakeProduct): ReactNode =>
    Number(p.missing) > 0 ? (
      <span className="text-status-absence-text">
        {fill(t.stock.requests.toMake.missing, {
          n: quantity(p.missing, p.base_unit),
        })}
      </span>
    ) : Number(p.to_make) > 0 ? (
      <span className="text-body-strong text-text-primary">
        {quantity(p.to_make, p.base_unit)}
      </span>
    ) : (
      <span className="text-status-positive-text">
        {t.stock.requests.toMake.enough}
      </span>
    );
  const products = plan.data?.products ?? [];
  const chooser = (
    <Select
      aria-label={t.stock.requests.toMake.day}
      className="w-52 max-md:w-full"
      value={day}
      onChange={(v) => set({ day: v })}
      options={days.map((d) => ({
        value: d,
        label: fill(t.stock.requests.toMake.forDay, { day: dayLabel(d) }),
      }))}
    />
  );

  // A point with neither Shipment nor To stock makes nothing: no To make there.
  if (plan.error instanceof CodedError && plan.error.code === "to_make_point") {
    return null;
  }
  let body: ReactNode;
  if (plan.isError) {
    body = (
      <ErrorPanel
        title={t.stock.requests.toMake.loadFailed}
        onRetry={() => void plan.refetch()}
      />
    );
  } else if (plan.data === undefined) {
    body = <SkeletonRows rows={2} />;
  } else if (products.length === 0) {
    body = (
      <p className="text-small text-text-muted">
        {t.stock.requests.toMake.nothing}
      </p>
    );
  } else {
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            scrolls
            onBlock={setBlock}
            columns={[
              { label: t.stock.requests.toMake.product },
              { label: t.stock.requests.toMake.asked, align: "right" },
              { label: t.stock.requests.toMake.byWhom },
              { label: t.stock.requests.toMake.available, align: "right" },
              { label: t.stock.requests.toMake.toMake, align: "right" },
            ]}
          >
            {products.map((p) => (
              <TableRow key={p.product_id}>
                <TableCell>{p.name}</TableCell>
                <TableCell align="right">
                  {quantity(p.quantity, p.base_unit)}
                </TableCell>
                <TableCell>{byWhom(p)}</TableCell>
                <TableCell align="right">
                  {quantity(p.from_stock, p.base_unit)}
                </TableCell>
                <TableCell align="right">{left(p)}</TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {products.map((p) => (
            <li key={p.product_id} className="flex justify-between gap-3">
              <span className="flex flex-col">
                <span className="text-body text-text-primary">{p.name}</span>
                <span className="text-caption text-text-muted">
                  {fill(t.stock.requests.toMake.phoneLine, {
                    asked: quantity(p.quantity, p.base_unit),
                    available: quantity(p.from_stock, p.base_unit),
                  })}
                </span>
              </span>
              {left(p)}
            </li>
          ))}
        </ul>
        {orderCount > 0 && (
          <div className="flex flex-col gap-2 md:hidden">
            <button
              type="button"
              aria-expanded={orders}
              className="self-start text-small text-accent-text"
              onClick={() => setOrders(!orders)}
            >
              {pluralText(
                language,
                orderCount,
                t.stock.requests.toMake.forOrders,
              )}
            </button>
            {orders && (
              <ul className="flex flex-col gap-1 text-small">
                {products.map((p) => (
                  <li key={p.product_id}>
                    {p.name}: {byWhom(p)}
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
        <p className="text-caption text-text-muted max-md:hidden">
          {t.stock.requests.toMake.footnote}
        </p>
      </>
    );
  }
  return (
    <div className="flex flex-col gap-3 max-md:rounded-card max-md:border max-md:border-accent-border max-md:bg-accent-subtle max-md:p-4">
      {/* On a phone the day stays at the top while its products scroll, on the card's own colour. */}
      <div className="flex flex-col gap-3 max-md:sticky max-md:top-0 max-md:z-10 max-md:-mx-3 max-md:-my-2 max-md:bg-accent-subtle max-md:px-3 max-md:py-2 md:flex-row md:items-center md:justify-between">
        <div className="flex flex-col gap-3 md:flex-row md:items-center md:gap-4">
          <h2 className="text-h3 text-text-primary">
            {t.stock.requests.toMake.title}
          </h2>
          {chooser}
        </div>
      </div>
      {body}
    </div>
  );
}

/** Whether lines are ready to be sent: each a product, once, and a quantity above zero. */
function ready(lines: Draft[]): boolean {
  return (
    lines.length > 0 &&
    lines.every(
      (l) => l.product !== "" && Number(decimalOf(l.quantity, 4) ?? 0) > 0,
    ) &&
    new Set(lines.map((l) => l.product)).size === lines.length
  );
}

/**
 * New request, or Change while it is new: who asks — this point, or a guest written down here (#814) — the
 * asked point, the day, products and a comment. For a guest a name, a telephone, an address, the products at
 * the asked point's external prices and the delivery price, and nothing about payment.
 */
function RequestDialog({
  orgId,
  pointId,
  pointName,
  sales = false,
  forPoint = true,
  forGuest = () => true,
  request,
  onClose,
  onDone,
}: {
  orgId: string;
  pointId: string;
  pointName: string;
  // The sales feature: a guest's request with its payment (#1136).
  sales?: boolean;
  // Whether this point asks: point.stock.edit here.
  forPoint?: boolean;
  // Whether a guest's request is written down at a point: with the sales feature point.sales.edit there.
  forGuest?: (pointId: string) => boolean;
  request?: Request;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useT();
  const f = t.stock.requests.form;
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const directory = useDirectory(orgId);
  const [who, setWho] = useState<"point" | "guest">(
    request?.customer ?? (forPoint ? "point" : "guest"),
  );
  // How a guest paid when it is written down, with the sales feature: not yet, or a method (#1136).
  const [payment, setPayment] = useState<"" | "cash" | "card" | "transfer">("");
  const guest = who === "guest";
  // A guest's request is written down at the point that is asked, this one at first (#814).
  const [asked, setAsked] = useState(request?.point.id ?? "");
  const [guestPicked, setGuestPicked] = useState(request?.point.id ?? "");
  const guestAsked =
    guestPicked !== ""
      ? guestPicked
      : (directory.data?.points ?? []).some(
            (p) => p.id === pointId && p.shipment === true && forGuest(p.id),
          )
        ? pointId
        : "";
  const askedId = guest ? guestAsked : asked;
  // What is left here, or for a guest what is available at the asked point.
  const balancesAt = guest ? guestAsked : pointId;
  const balances = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", balancesAt, "balances"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/balances",
        { params: { path: { org_id: orgId, point_id: balancesAt } } },
      );
      return data ?? refused(response, error);
    },
    enabled: balancesAt !== "",
    retry: false,
  });
  // What a guest is offered at the asked point, at its external prices.
  const offered = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", guestAsked, "guest-products"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/guest-products",
        { params: { path: { org_id: orgId, point_id: guestAsked } } },
      );
      return data ?? refused(response, error);
    },
    enabled: guest && guestAsked !== "",
    retry: false,
  });
  const [day, setDay] = useState(request?.needed_on ?? dayFromToday(1));
  const [comment, setComment] = useState(request?.comment ?? "");
  const [name, setName] = useState(request?.guest_name ?? "");
  const [phone, setPhone] = useState(request?.guest_phone ?? "");
  const [address, setAddress] = useState(request?.guest_address ?? "");
  const [delivery, setDelivery] = useState(request?.delivery_price ?? "");
  const [lines, setLines] = useState<Draft[]>(
    request !== undefined
      ? request.lines.map((l) => ({
          product: l.product_id,
          quantity: entryOf(l.quantity, l.base_unit, locale),
        }))
      : [{ product: "", quantity: "" }],
  );
  const guestCards = offered.data?.products ?? [];
  const cards = guest
    ? [
        ...guestCards.map((c) => ({
          id: c.id,
          name: c.name,
          base_unit: c.base_unit,
        })),
        // A line already on the request stays offered, at its own price.
        ...(request?.lines ?? [])
          .filter((l) => !guestCards.some((c) => c.id === l.product_id))
          .map((l) => ({
            id: l.product_id,
            name: l.name,
            base_unit: l.base_unit,
          })),
      ]
    : (directory.data?.cards ?? []);
  const allPoints = directory.data?.points ?? [];
  // Only a point that ships is asked (#972); a guest's request asks this point first when it ships.
  const shipping = allPoints.filter((p) => p.shipment === true);
  const points = shipping.filter((p) => p.id !== pointId);
  const thisShips = shipping.some((p) => p.id === pointId);
  // The points a guest's request is written down at: this one first when it ships, then the others — with the
  // sales feature those where the reader holds point.sales.edit.
  const guestPoints = [
    ...(thisShips ? [{ id: pointId, name: pointName }] : []),
    ...points,
  ].filter((p) => forGuest(p.id));
  const unitOf = (product: string): Unit =>
    cards.find((c) => c.id === product)?.base_unit ??
    request?.lines.find((l) => l.product_id === product)?.base_unit ??
    "pcs";
  // A line already on the request keeps the price it was added at; a new one takes today's (#814).
  const priceOf = (product: string) =>
    request?.lines.find((l) => l.product_id === product)?.unit_price ??
    guestCards.find((c) => c.id === product)?.price;
  const leftHere = (product: string) => {
    const b = balances.data?.products.find((p) => p.product_id === product);
    return quantityOf(
      b?.available ?? "0",
      unitOf(product),
      t,
      language,
      locale,
    );
  };
  const priceText = (product: string) => {
    const price = priceOf(product);
    if (price === undefined) {
      return "";
    }
    const unit = unitOf(product);
    return unit === "pcs"
      ? plain(price)
      : fill(t.stock.perUnit[unit], { price: plain(price) });
  };
  // A line's amount: the price of a kilogram, litre or piece × the quantity typed in them.
  // In whole cents, rounded half up as the server does.
  const amountOf = (l: Draft) => {
    const price = priceOf(l.product);
    const q = decimalOf(l.quantity, 4);
    if (price === undefined || q === undefined) {
      return undefined;
    }
    const cents = Math.round(Number(price) * 100);
    const parts = Math.round(q * 10000);
    return Math.floor((cents * parts + 5000) / 10000);
  };
  const deliveryValue = decimalOf(delivery, 2);
  const totalCents =
    lines.reduce((sum, l) => sum + (amountOf(l) ?? 0), 0) +
    Math.round((deliveryValue ?? 0) * 100);
  const centsText = (cents: number) => (cents / 100).toFixed(2);
  const plain = (v: string) =>
    new Intl.NumberFormat(locale, {
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(Number(v));
  const set = (i: number, change: Partial<Draft>) =>
    setLines(lines.map((l, j) => (j === i ? { ...l, ...change } : l)));
  const step = (i: number, by: number) => {
    const n = Number(decimalOf(lines[i]?.quantity ?? "", 4) ?? 0) + by;
    set(i, { quantity: String(Math.max(n, 0)) });
  };
  const choose = (to: "point" | "guest") => {
    setWho(to);
    setLines([{ product: "", quantity: "" }]);
  };
  const save = useMutation({
    mutationFn: async () => {
      const draft = {
        needed_on: day,
        ...(comment.trim() !== "" && { comment: comment.trim() }),
        lines: lines.map((l) => ({
          product_id: l.product,
          quantity: typed(l.quantity),
          unit: entryUnit(unitOf(l.product)),
        })),
      };
      if (guest) {
        const body = {
          ...draft,
          guest_name: name.trim(),
          guest_phone: phone.trim(),
          guest_address: address.trim(),
          delivery_price: typed(delivery === "" ? "0" : delivery),
          ...(sales &&
            request === undefined &&
            payment !== "" && { payment_method: payment }),
        };
        const path = { org_id: orgId, point_id: guestAsked };
        const { data, error, response } =
          request === undefined
            ? await client.POST(
                "/v1/orgs/{org_id}/stock/points/{point_id}/guest-requests",
                { params: { path }, body },
              )
            : await client.PUT(
                "/v1/orgs/{org_id}/stock/points/{point_id}/guest-requests/{request_id}",
                { params: { path: { ...path, request_id: request.id } }, body },
              );
        return data ?? refused(response, error);
      }
      const path = { org_id: orgId, point_id: pointId };
      const { data, error, response } =
        request === undefined
          ? await client.POST(
              "/v1/orgs/{org_id}/stock/points/{point_id}/requests",
              { params: { path }, body: { ...draft, point_id: asked } },
            )
          : await client.PUT(
              "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}",
              {
                params: { path: { ...path, request_id: request.id } },
                body: draft,
              },
            );
      return data ?? refused(response, error);
    },
    onSuccess: onDone,
  });
  const ok =
    (request !== undefined || askedId !== "") &&
    day !== "" &&
    ready(lines) &&
    (!guest ||
      (name.trim() !== "" &&
        phone.trim() !== "" &&
        address.trim() !== "" &&
        (delivery === "" || deliveryValue !== undefined)));
  const askedName =
    allPoints.find((p) => p.id === askedId)?.name ??
    (askedId === pointId ? pointName : (request?.point.name ?? ""));
  return (
    <Modal
      title={request === undefined ? f.title : f.editTitle}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {f.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            disabled={!ok || save.isPending}
            onClick={() => save.mutate()}
          >
            {request !== undefined ? f.save : guest ? f.create : f.ask}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-5">
        {request === undefined &&
          (!sales || (forPoint && guestPoints.length > 0)) && (
            <div className="*:w-full *:*:flex-1">
              <Segmented
                label={f.whoAsks}
                options={[
                  { value: "point", label: pointName },
                  { value: "guest", label: f.guest },
                ]}
                value={who}
                onChange={choose}
              />
            </div>
          )}
        {guest && (
          <>
            <div className="grid gap-4 md:grid-cols-2">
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
            </div>
            <Input
              label={f.address}
              maxLength={300}
              value={address}
              onChange={(e) => setAddress(e.target.value)}
            />
          </>
        )}
        <div className="grid grid-cols-2 gap-4">
          {request !== undefined ? (
            <Input
              label={f.askedPoint}
              value={request.point.name}
              locked
              readOnly
            />
          ) : guest ? (
            <Select
              label={f.askedPoint}
              placeholder={f.choosePoint}
              value={guestAsked}
              onChange={(v) => {
                setGuestPicked(v);
                setLines([{ product: "", quantity: "" }]);
              }}
              search
              options={named(guestPoints)}
            />
          ) : (
            <Select
              label={f.askedPoint}
              placeholder={f.choosePoint}
              value={asked}
              onChange={setAsked}
              search
              options={named(points)}
            />
          )}
          <Input
            label={f.day}
            type="date"
            value={day}
            onChange={(e) => setDay(e.target.value)}
          />
        </div>
        <div className="flex flex-col gap-3">
          <div className="grid grid-cols-[1fr_auto] gap-3 md:grid-cols-[1fr_6rem_6rem_auto]">
            <span className="text-body-strong text-text-primary">{f.what}</span>
            {!guest && (
              <span className="text-caption text-text-muted max-md:hidden">
                {f.hereNow}
              </span>
            )}
          </div>
          {guest && offered.error !== null && (
            <Banner tone="error">{message(offered.error)}</Banner>
          )}
          {lines.map((l, i) => {
            const amount = amountOf(l);
            return (
              <div
                key={i}
                className="grid grid-cols-[1fr_auto] items-center gap-3 rounded-card border border-border-default p-3 md:grid-cols-[1fr_6rem_6rem_auto] md:border-0 md:p-0"
              >
                <div className="col-span-2 md:col-span-1">
                  <Select
                    aria-label={fill(f.productN, { n: String(i + 1) })}
                    placeholder={f.chooseProduct}
                    value={l.product}
                    onChange={(v) => set(i, { product: v })}
                    search
                    options={named(cards)}
                  />
                </div>
                <span className="text-caption text-text-muted">
                  {l.product !== "" &&
                    (guest ? (
                      <>
                        <span className="md:hidden">
                          {[
                            unitOf(l.product) === "pcs"
                              ? fill(f.eachPhone, {
                                  price: plain(priceOf(l.product) ?? "0"),
                                })
                              : priceText(l.product),
                            balances.data === undefined
                              ? undefined
                              : fill(f.available, {
                                  left: leftHere(l.product),
                                }),
                          ]
                            .filter(Boolean)
                            .join(" \u00b7 ")}
                        </span>
                        <span className="max-md:hidden">
                          {balances.data !== undefined &&
                            fill(f.available, { left: leftHere(l.product) })}
                        </span>
                      </>
                    ) : (
                      <>
                        <span className="md:hidden">
                          {fill(f.leftHere, { left: leftHere(l.product) })}
                        </span>
                        <span className="max-md:hidden">
                          {fill(f.left, { left: leftHere(l.product) })}
                        </span>
                      </>
                    ))}
                </span>
                <div className="flex items-center gap-2">
                  <Button
                    className="md:hidden"
                    aria-label={f.less}
                    onClick={() => step(i, -1)}
                  >
                    <Icon icon={Minus} />
                  </Button>
                  <Input
                    aria-label={fill(f.quantityN, {
                      n: String(i + 1),
                      unit: entryUnit(unitOf(l.product)),
                    })}
                    inputMode="decimal"
                    maxLength={20}
                    className="w-24"
                    value={l.quantity}
                    onChange={(e) => set(i, { quantity: e.target.value })}
                  />
                  <Button
                    className="md:hidden"
                    aria-label={f.more}
                    onClick={() => step(i, 1)}
                  >
                    <Icon icon={Plus} />
                  </Button>
                </div>
                <span className="flex items-center gap-3 max-md:hidden">
                  {guest && l.product !== "" && (
                    <>
                      <span className="text-small text-text-secondary">
                        {fill(f.each, { price: priceText(l.product) })}
                      </span>
                      <span className="text-body-strong tabular-nums">
                        {amount === undefined ? "" : plain(centsText(amount))}
                      </span>
                    </>
                  )}
                  <button
                    type="button"
                    aria-label={fill(f.remove, { n: String(i + 1) })}
                    className="text-text-muted hover:text-text-primary disabled:opacity-40"
                    disabled={lines.length === 1}
                    onClick={() => setLines(lines.filter((_, j) => j !== i))}
                  >
                    <Icon icon={X} />
                  </button>
                </span>
              </div>
            );
          })}
          <button
            type="button"
            className="self-start text-small text-accent-text"
            onClick={() => setLines([...lines, { product: "", quantity: "" }])}
          >
            {f.addProduct}
          </button>
        </div>
        {guest && (
          <>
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
            <div className="flex items-center justify-between gap-4 border-t border-border-default pt-4">
              <span className="text-h3 text-text-primary">{f.total}</span>
              <span className="text-h3 tabular-nums text-text-primary">
                {money(centsText(totalCents))}
              </span>
            </div>
          </>
        )}
        {guest && sales && request === undefined && (
          <div className="flex flex-col gap-1.5">
            <span className="text-small font-semibold text-text-primary">
              {f.payment}
            </span>
            <div className="*:w-full *:*:flex-1">
              <Segmented<"" | "cash" | "card" | "transfer">
                label={f.payment}
                options={[
                  { value: "", label: f.notPaid },
                  { value: "cash", label: f.payments.cash },
                  { value: "card", label: f.payments.card },
                  { value: "transfer", label: f.payments.transfer },
                ]}
                value={payment}
                onChange={setPayment}
              />
            </div>
          </div>
        )}
        <Input
          label={f.comment}
          maxLength={500}
          value={comment}
          onChange={(e) => setComment(e.target.value)}
        />
        {guest && !sales && (
          <Banner tone="info">
            <span className="flex flex-col">
              <span>{f.unpaid}</span>
              <span className="text-caption">
                {fill(f.unpaidHelp, { point: askedName })}
              </span>
            </span>
          </Banner>
        )}
        {save.error !== null && (
          <Banner tone="error">{message(save.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** Accept of an unpaid guest's request with the sales feature asks how it was paid (#1136). */
function AcceptPaidDialog({
  pending,
  error,
  onClose,
  onAccept,
}: {
  pending: boolean;
  error: unknown;
  onClose: () => void;
  onAccept: (method: "cash" | "card" | "transfer") => void;
}) {
  const t = useT();
  const f = t.stock.requests.form;
  const [method, setMethod] = useState<"" | "cash" | "card" | "transfer">("");
  return (
    <Modal
      kind="confirm"
      title={t.stock.requests.acceptPaidTitle}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{f.cancel}</Button>
          <Button
            variant="primary"
            disabled={method === "" || pending}
            onClick={() => method !== "" && onAccept(method)}
          >
            {t.stock.requests.accept}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <div className="*:w-full *:*:flex-1">
          <Segmented<"" | "cash" | "card" | "transfer">
            label={f.payment}
            options={(["cash", "card", "transfer"] as const).map((v) => ({
              value: v,
              label: f.payments[v],
            }))}
            value={method}
            onChange={setMethod}
          />
        </div>
        {error !== null && error !== undefined && (
          <Banner tone="error">{message(error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** Decline, with an optional reason of up to 300 characters. */
function DeclineDialog({
  orgId,
  pointId,
  request,
  onClose,
  onDone,
}: {
  orgId: string;
  pointId: string;
  request: Request;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useT();
  const [reason, setReason] = useState("");
  const decline = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/decline",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, request_id: request.id },
          },
          body: reason.trim() === "" ? {} : { reason: reason.trim() },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: onDone,
  });
  return (
    <Modal
      kind="confirm"
      title={t.stock.requests.declineTitle}
      context={request.customer_point?.name ?? request.guest_name ?? ""}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.stock.requests.keep}</Button>
          <Button
            variant="danger"
            disabled={decline.isPending}
            onClick={() => decline.mutate()}
          >
            {t.stock.requests.decline}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <Input
          label={t.stock.requests.declineReason}
          hint={t.stock.requests.declineHelp}
          maxLength={300}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
        />
        {decline.error !== null && (
          <Banner tone="error">{message(decline.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** Cancel one's own new request, confirmed. */
function CancelDialog({
  orgId,
  pointId,
  request,
  onClose,
  onDone,
}: {
  orgId: string;
  pointId: string;
  request: Request;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useT();
  const cancel = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/cancel",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, request_id: request.id },
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: onDone,
  });
  return (
    <Modal
      kind="confirm"
      title={t.stock.requests.cancelTitle}
      context={request.point.name}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.stock.requests.keep}</Button>
          <Button
            variant="danger"
            disabled={cancel.isPending}
            onClick={() => cancel.mutate()}
          >
            {t.stock.requests.cancelConfirm}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-body text-text-secondary">
          {t.stock.requests.cancelHelp}
        </p>
        {cancel.error !== null && (
          <Banner tone="error">{message(cancel.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}
