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
import { Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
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
import { guestOrderPath, pointOrderPath } from "../lib/salesOrders";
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

// The Shipments tab of Stock (the shipments feature, #815), built from the mock-ups: the shipments of the
// point, in and out — from whom or to whom, by which order, what, the status, since when, the day needed and
// the next step: Send a ready one, Receive one coming here, Delivered and Not accepted — confirmed — for a
// guest's. One on the way for more than a day stands first, with a banner. Filters Open, Received,
// Cancelled — with those not accepted — and In and out, In, Out. None is made here: a shipment appears
// when its order is completed. A row opens the shipment in a drawer: its lines, never changed, a link to
// the order in Sales of the sending point for whoever sees it there (#1367), Cancel, confirmed; a guest's name, telephone, address and comment are
// corrected there until it leaves. Receive asks what came of each line, filled with what was sent, warns
// that less than sent is refunded and lost to the sender, and with point.prices.view says what the point
// pays per line and in total; a received one shows what came beside what was sent, and its drawer both
// quantities with the settled sum (#888). See docs/web/stock.md#shipments.

type Shipment = components["schemas"]["Shipment"];
type Unit = components["schemas"]["ShipmentLine"]["base_unit"];
type Direction = (typeof DIRECTIONS)[number];
type Confirm = "cancel" | "notAccepted";
type Line = components["schemas"]["ShipmentLine"];

const STATUSES = ["open", "received", "cancelled"] as const;
const DIRECTIONS = ["both", "in", "out"] as const;

const TONES: Record<Shipment["status"], BadgeTone> = {
  ready: "info",
  on_the_way: "warning",
  received: "positive",
  cancelled: "neutral",
  not_accepted: "danger",
};

/** A day of the API (YYYY-MM-DD) as a date. */
function dayOf(day: string): Date {
  return new Date(`${day}T00:00:00Z`);
}

/** `.../points/{point_id}/shipments`: the shipments of the chosen point, in and out. */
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
  const [{ status, direction }, set] = useListView({
    status: STATUSES,
    direction: DIRECTIONS,
  });
  const [opened, setOpened] = useState<string | undefined>();
  const [confirm, setConfirm] = useState<
    { kind: Confirm; shipment: Shipment } | undefined
  >();
  const shipments = useQuery({
    queryKey: [
      "orgs",
      orgId,
      "stock",
      "points",
      pointId,
      "shipments",
      status,
      direction,
    ],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/shipments",
        {
          params: {
            path: { org_id: orgId, point_id: pointId },
            query: { status, direction },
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
  const step = useMutation({
    mutationFn: async ({
      x,
      action,
    }: {
      x: Shipment;
      action: "send" | "deliver";
    }) => {
      const path = { org_id: orgId, point_id: pointId, shipment_id: x.id };
      const { data, error, response } =
        action === "send"
          ? await client.POST(
              "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/send",
              { params: { path } },
            )
          : await client.POST(
              "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/deliver",
              { params: { path } },
            );
      return data ?? refused(response, error);
    },
    onSuccess: refresh,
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
  // To or from whom: the receiving point or the guest going out, the sending point coming in.
  const whom = (x: Shipment) =>
    x.direction === "in"
      ? x.point.name
      : x.customer === "guest"
        ? (x.guest_name ?? "")
        : (x.customer_point?.name ?? "");
  const title = (x: Shipment) =>
    fill(x.direction === "in" ? s.from : s.to, { name: whom(x) });
  const secondary = (x: Shipment) =>
    [
      x.direction === "in" ? s.in : s.out,
      x.order_number === undefined
        ? undefined
        : fill(s.orderLine, { number: String(x.order_number) }),
      x.needed_on === undefined
        ? undefined
        : fill(s.forDay, { day: shortDay(x.needed_on) }),
      x.customer === "guest" ? s.delivery : undefined,
      x.payment_method === undefined ? undefined : s.paidBy[x.payment_method],
    ]
      .filter(Boolean)
      .join(" \u00b7 ");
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
  const statusOf = (x: Shipment) => (
    <Badge tone={TONES[x.status]}>
      {x.status === "received" && x.customer === "guest"
        ? s.statuses.delivered
        : s.statuses[x.status]}
    </Badge>
  );
  const since = (x: Shipment) =>
    x.days_waiting === undefined ? (
      shortDay(x.since)
    ) : (
      <span className="text-status-missed-text">{shortDay(x.since)}</span>
    );
  const link = (label: string, onClick: () => void) => (
    <button
      type="button"
      className="text-small text-accent-text hover:underline disabled:text-text-muted"
      disabled={step.isPending}
      onClick={(e) => {
        e.stopPropagation();
        onClick();
      }}
      onKeyDown={(e) => e.stopPropagation()}
    >
      {label}
    </button>
  );
  // The next step: Send a ready one going out, Receive one coming in, Delivered and Not accepted for a guest's.
  const steps = (x: Shipment): ReactNode[] => {
    if (!edits) {
      return [];
    }
    const open = x.status === "ready" || x.status === "on_the_way";
    if (x.direction === "in" && open) {
      return [link(s.receive, () => setReceiving(x))];
    }
    // A guest's delivery on the way is Delivered or Not accepted, the second confirmed.
    if (
      x.direction === "out" &&
      x.customer === "guest" &&
      x.status === "on_the_way"
    ) {
      return [
        link(s.deliver, () => step.mutate({ x, action: "deliver" })),
        link(s.notAccepted, () =>
          setConfirm({ kind: "notAccepted", shipment: x }),
        ),
      ];
    }
    if (x.direction === "out" && x.status === "ready") {
      return [link(s.send, () => step.mutate({ x, action: "send" }))];
    }
    return [];
  };
  const stepsOf = (x: Shipment) => {
    const all = steps(x);
    return all.length === 0 ? null : (
      <span className="inline-flex items-center gap-2">
        {all.map((n, i) => (
          <span key={i} className="inline-flex items-center gap-2">
            {i > 0 && <span className="text-text-muted">·</span>}
            {n}
          </span>
        ))}
      </span>
    );
  };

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
              { label: s.fromTo },
              { label: s.what },
              { label: s.status },
              { label: s.since },
              { label: "", align: "right" },
            ]}
          >
            {data.map((x) => (
              <TableRow key={x.id} onOpen={() => setOpened(x.id)}>
                <TableCell>
                  <RowTitle title={title(x)} secondary={secondary(x)} />
                </TableCell>
                <TableCell>{what(x)}</TableCell>
                <TableCell>{statusOf(x)}</TableCell>
                <TableCell>{since(x)}</TableCell>
                <TableCell align="right">{stepsOf(x)}</TableCell>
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
                  {title(x)}
                </button>
                {statusOf(x)}
              </span>
              <span
                className={`text-caption ${x.days_waiting === undefined ? "text-text-muted" : "text-status-missed-text"}`}
              >
                {[
                  shortDay(x.since),
                  x.days_waiting === undefined
                    ? undefined
                    : fill(s.forDays, { days: days(x.days_waiting) }),
                  x.customer === "guest" && x.order_number !== undefined
                    ? fill(s.orderLine, { number: String(x.order_number) })
                    : undefined,
                  x.customer === "guest" ? s.delivery : undefined,
                  x.needed_on === undefined
                    ? undefined
                    : fill(s.forDay, { day: shortDay(x.needed_on) }),
                ]
                  .filter(Boolean)
                  .join(" \u00b7 ")}
              </span>
              <span className="text-small text-text-primary">{what(x)}</span>
              {stepsOf(x)}
            </li>
          ))}
        </ul>
        <p className="text-caption text-text-muted max-md:hidden">
          {s.footnote}
        </p>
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
            {fill(x.direction === "in" ? s.waitingIn : s.waitingOut, {
              name: whom(x),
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
          <Select
            aria-label={s.direction}
            className="w-52 max-md:hidden"
            value={direction}
            onChange={(v) => set({ direction: v as Direction })}
            options={(["both", "in", "out"] as const).map((d) => ({
              value: d,
              label: s.directions[d],
            }))}
          />
        </div>
        {step.error !== null && (
          <Banner tone="error">{message(step.error)}</Banner>
        )}
        {body}
      </div>
      {shown !== undefined && (
        <ShipmentDrawer
          orgId={orgId}
          pointId={pointId}
          shipment={shown}
          edits={edits}
          prices={prices}
          title={title(shown)}
          onCancel={() => setConfirm({ kind: "cancel", shipment: shown })}
          onClose={() => setOpened(undefined)}
          onSaved={() => void refresh()}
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
      {confirm !== undefined && (
        <ConfirmDialog
          orgId={orgId}
          pointId={pointId}
          kind={confirm.kind}
          shipment={confirm.shipment}
          onClose={() => setConfirm(undefined)}
          onDone={() => {
            setConfirm(undefined);
            setOpened(undefined);
            void refresh();
          }}
        />
      )}
    </section>
  );
}

/** A shipment in a drawer: its lines, never changed, its order, Cancel; a guest's details until it leaves. */
function ShipmentDrawer({
  orgId,
  pointId,
  shipment: x,
  edits,
  prices,
  title,
  onCancel,
  onClose,
  onSaved,
}: {
  orgId: string;
  pointId: string;
  shipment: Shipment;
  edits: boolean;
  prices: boolean;
  title: string;
  onCancel: () => void;
  onClose: () => void;
  onSaved: () => void;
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
    enabled: prices && x.status === "received" && x.customer === "point",
  });
  const full = read.data ?? x;
  const received = x.status === "received";
  const settles = prices && received && x.customer === "point";
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  const [name, setName] = useState(x.guest_name ?? "");
  const [phone, setPhone] = useState(x.guest_phone ?? "");
  const [address, setAddress] = useState(x.guest_address ?? "");
  const [comment, setComment] = useState(x.comment ?? "");
  const out = x.direction === "out";
  // A guest's details are corrected by the sender while the delivery is ready, not after it left.
  const corrects =
    edits && out && x.customer === "guest" && x.status === "ready";
  const cancels =
    edits && out && (x.status === "ready" || x.status === "on_the_way");
  // The order is at the sending point: this one going out, the other coming in.
  const sender = out ? pointId : x.point.id;
  const access = useAccess(orgId);
  const save = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/guest",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, shipment_id: x.id },
          },
          body: {
            name: name.trim(),
            phone: phone.trim(),
            address: address.trim(),
            comment: comment.trim(),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: onSaved,
  });
  const dirty =
    name !== (x.guest_name ?? "") ||
    phone !== (x.guest_phone ?? "") ||
    address !== (x.guest_address ?? "") ||
    comment !== (x.comment ?? "");
  return (
    <Drawer
      title={title}
      {...(x.order_number !== undefined && {
        context: fill(d.order, { number: String(x.order_number) }),
      })}
      onClose={onClose}
      {...((cancels || corrects) && {
        footer: (
          <>
            {cancels && (
              <Button variant="danger" onClick={onCancel}>
                {d.cancel}
              </Button>
            )}
            {corrects && (
              <Button
                variant="primary"
                disabled={
                  !dirty ||
                  save.isPending ||
                  name.trim() === "" ||
                  phone.trim() === "" ||
                  address.trim() === ""
                }
                onClick={() => save.mutate()}
              >
                {d.save}
              </Button>
            )}
          </>
        ),
      })}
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
        {x.order_id !== undefined && seesSalesAt(access.data, sender) && (
          <Link
            to={
              x.customer === "guest"
                ? guestOrderPath(orgId, sender, x.order_id)
                : pointOrderPath(orgId, sender, x.order_id)
            }
            className="self-start text-small text-accent-text hover:underline"
          >
            {d.openOrder}
          </Link>
        )}
        {x.customer === "guest" && (
          <div className="flex flex-col gap-4">
            <h3 className="text-h3 text-text-primary">{d.guest}</h3>
            <Input
              label={d.name}
              maxLength={100}
              value={name}
              disabled={!corrects}
              onChange={(e) => setName(e.target.value)}
            />
            <Input
              label={d.phone}
              type="tel"
              maxLength={30}
              value={phone}
              disabled={!corrects}
              onChange={(e) => setPhone(e.target.value)}
            />
            <Input
              label={d.address}
              maxLength={300}
              value={address}
              disabled={!corrects}
              onChange={(e) => setAddress(e.target.value)}
            />
            <Input
              label={d.comment}
              maxLength={500}
              value={comment}
              disabled={!corrects}
              onChange={(e) => setComment(e.target.value)}
            />
          </div>
        )}
        {save.error !== null && (
          <Banner tone="error">{message(save.error)}</Banner>
        )}
      </div>
    </Drawer>
  );
}

/** Cancel the shipment or Not accepted, confirmed. */
function ConfirmDialog({
  orgId,
  pointId,
  kind,
  shipment: x,
  onClose,
  onDone,
}: {
  orgId: string;
  pointId: string;
  kind: Confirm;
  shipment: Shipment;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useT();
  const s = t.stock.shipments;
  const words = {
    cancel: { title: s.cancelTitle, text: s.cancelText, go: s.cancelConfirm },
    notAccepted: {
      title: s.notAcceptedTitle,
      text: s.notAcceptedText,
      go: s.notAcceptedConfirm,
    },
  }[kind];
  const run = useMutation({
    mutationFn: async () => {
      const path = { org_id: orgId, point_id: pointId, shipment_id: x.id };
      const { data, error, response } =
        kind === "cancel"
          ? await client.POST(
              "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/cancel",
              { params: { path } },
            )
          : await client.POST(
              "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/not-accepted",
              { params: { path } },
            );
      return data ?? refused(response, error);
    },
    onSuccess: onDone,
  });
  return (
    <Modal
      kind="confirm"
      title={words.title}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{s.keep}</Button>
          <Button
            variant="danger"
            disabled={run.isPending}
            onClick={() => run.mutate()}
          >
            {words.go}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-body text-text-secondary">{words.text}</p>
        {run.error !== null && (
          <Banner tone="error">{message(run.error)}</Banner>
        )}
      </div>
    </Modal>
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
