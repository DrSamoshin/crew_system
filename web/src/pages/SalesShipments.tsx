import { useMutation, useQuery } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { Link } from "react-router";

import type { components } from "../api/schema";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Drawer, Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { formatDay, formatTime } from "../lib/format";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { useListPlace } from "../lib/listView";
import { shipmentsKey, shipmentsPath } from "../lib/salesOrders";
import { useRefreshPointOrders } from "./pointOrders";
import { dayMonth } from "./SalesInProgress";
import { quantityOf } from "./Stock";

// Shipments in Sales (#1368), from the mock-up "sales shipments": what leaves the point for guests and for other points
// and has not ended. A row says to whom, by which order, for which day, what, the status, since when and the next step:
// Send for a ready one; on the way, Delivered and Not accepted — confirmed — for a guest's, while one to a point waits
// until that point receives it. One on the way for more than a day stands first, with a banner; the order of the rest is
// the answer's. None is made here. A row opens the shipment in a drawer: its lines, never changed, a link to the order
// and Cancel, confirmed; a guest's name, telephone, address and comment are corrected there until it leaves. Writing
// needs sales.edit at the point; times are on the point's clock. See docs/web/sales.md#shipments.

type Shipment = components["schemas"]["Shipment"];
type SalePoint = components["schemas"]["SalePoint"];
type Unit = components["schemas"]["ShipmentLine"]["base_unit"];
type Confirm = "cancel" | "notAccepted";

/** What leaves the point and has not ended; the tab says how many there are. */
export function useSaleShipments(orgId: string, pointId: string) {
  return useQuery({
    queryKey: shipmentsKey(orgId, pointId),
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points/{point_id}/shipments",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      return (data ?? refused(response, error)).shipments;
    },
    enabled: pointId !== "",
  });
}

/** To whom a shipment goes: the guest or the receiving point. */
function whomOf(x: Shipment): string {
  return (x.customer === "guest" ? x.guest_name : x.customer_point?.name) ?? "";
}

export function SalesShipments({
  orgId,
  point,
  shipments,
}: {
  orgId: string;
  point: SalePoint;
  shipments: readonly Shipment[];
}) {
  const t = useT();
  const s = t.sales.shipments;
  const locale = useLocale();
  const { language } = useLanguage();
  const refresh = useRefreshPointOrders(orgId, point.id);
  const [opened, setOpened] = useState<string | undefined>();
  const [confirm, setConfirm] = useState<
    { kind: Confirm; shipment: Shipment } | undefined
  >();
  // The block of the list, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(true, block);
  const step = useMutation({
    mutationFn: async ({
      x,
      action,
    }: {
      x: Shipment;
      action: "send" | "deliver";
    }) => {
      const path = { org_id: orgId, point_id: point.id, shipment_id: x.id };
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

  const today = new Date().toLocaleDateString("sv", {
    timeZone: point.timezone,
  });
  const days = (n: number) => pluralText(language, n, s.days);
  const neededOn = (day: string) =>
    formatDay(new Date(`${day}T00:00:00Z`), locale, "UTC");
  const secondary = (x: Shipment) =>
    [
      x.customer === "guest" ? s.guest : s.point,
      [
        x.order_number === undefined
          ? undefined
          : x.order_date === undefined || x.order_date === today
            ? fill(s.order, { number: String(x.order_number) })
            : fill(s.orderOf, {
                number: String(x.order_number),
                day: dayMonth(x.order_date, locale),
              }),
        x.payment_method === undefined ? undefined : s.paidBy[x.payment_method],
      ]
        .filter(Boolean)
        .join(", "),
    ]
      .filter((part) => part !== "")
      .join(" \u00b7 ");
  const what = (x: Shipment) =>
    x.lines
      .map(
        (l) =>
          `${l.name} ${quantityOf(l.quantity, l.base_unit, t, language, locale)}`,
      )
      .join(", ");
  // Of today only the time, else the day too.
  const since = (x: Shipment) => {
    const at = new Date(x.since_at);
    const day = at.toLocaleDateString("sv", { timeZone: point.timezone });
    const time = formatTime(at, locale, point.timezone);
    return day === today ? time : `${dayMonth(day, locale)}, ${time}`;
  };
  const statusOf = (x: Shipment) => (
    <Badge tone={x.status === "ready" ? "info" : "warning"}>
      {x.status === "ready" ? s.statuses.ready : s.statuses.on_the_way}
    </Badge>
  );
  const button = (label: string, primary: boolean, onClick: () => void) => (
    <Button
      key={label}
      {...(primary && { variant: "primary" as const })}
      className="max-md:flex-1"
      disabled={step.isPending}
      onClick={(e) => {
        e.stopPropagation();
        onClick();
      }}
      onKeyDown={(e) => e.stopPropagation()}
    >
      {label}
    </Button>
  );
  const steps = (x: Shipment): ReactNode[] => {
    if (!point.edit) {
      return [];
    }
    if (x.status === "ready") {
      return [button(s.send, true, () => step.mutate({ x, action: "send" }))];
    }
    return x.customer === "guest"
      ? [
          button(s.notAccepted, false, () =>
            setConfirm({ kind: "notAccepted", shipment: x }),
          ),
          button(s.deliver, true, () => step.mutate({ x, action: "deliver" })),
        ]
      : [];
  };
  // One to a point waits there until that point receives it.
  const waits = (x: Shipment) =>
    x.status === "on_the_way" && x.customer === "point";
  const shown = shipments.find((x) => x.id === opened);

  return (
    <div className="flex flex-col gap-4">
      {shipments
        .filter((x) => x.days_waiting !== undefined)
        .map((x) => (
          <Banner key={x.id} tone="warning">
            {fill(x.customer === "guest" ? s.waitingGuest : s.waitingPoint, {
              name: whomOf(x),
              days: days(x.days_waiting ?? 0),
            })}
          </Banner>
        ))}
      {step.error !== null && (
        <Banner tone="error">{message(step.error)}</Banner>
      )}
      {shipments.length === 0 ? (
        <EmptyState title={s.empty} help={null} />
      ) : (
        <>
          <div className="max-md:hidden">
            <Table
              opensRows
              scrolls
              onBlock={setBlock}
              columns={[
                { label: s.columns.to },
                { label: s.columns.for },
                { label: s.columns.what },
                { label: s.columns.status },
                { label: s.columns.since },
                { label: "", align: "right" },
              ]}
            >
              {shipments.map((x) => (
                <TableRow key={x.id} onOpen={() => setOpened(x.id)}>
                  <TableCell>
                    <RowTitle title={whomOf(x)} secondary={secondary(x)} />
                  </TableCell>
                  <TableCell>
                    {x.needed_on === undefined ? "" : neededOn(x.needed_on)}
                  </TableCell>
                  <TableCell>{what(x)}</TableCell>
                  <TableCell>{statusOf(x)}</TableCell>
                  <TableCell>
                    <span
                      className={
                        x.days_waiting === undefined
                          ? undefined
                          : "text-status-missed-text"
                      }
                    >
                      {since(x)}
                    </span>
                  </TableCell>
                  <TableCell align="right">
                    {waits(x) ? (
                      <span className="text-text-muted">{s.waits}</span>
                    ) : (
                      <span className="inline-flex items-center gap-2">
                        {steps(x)}
                      </span>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </Table>
          </div>
          <ul className="flex flex-col gap-3 md:hidden">
            {shipments.map((x) => {
              const next = steps(x);
              return (
                <li
                  key={x.id}
                  className="flex flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4"
                >
                  <span className="flex items-center justify-between gap-3">
                    <button
                      type="button"
                      className="text-left text-body-strong text-text-primary focus-visible:outline-2 focus-visible:outline-accent-default"
                      onClick={() => setOpened(x.id)}
                    >
                      {whomOf(x)}
                    </button>
                    {statusOf(x)}
                  </span>
                  <span
                    className={`text-caption ${x.days_waiting === undefined ? "text-text-muted" : "text-status-missed-text"}`}
                  >
                    {[
                      secondary(x),
                      x.needed_on === undefined
                        ? undefined
                        : fill(s.forDay, { day: neededOn(x.needed_on) }),
                      fill(s.sinceLine, { when: since(x) }),
                      x.days_waiting === undefined
                        ? undefined
                        : fill(s.forDays, { days: days(x.days_waiting) }),
                    ]
                      .filter(Boolean)
                      .join(" \u00b7 ")}
                  </span>
                  <span className="text-small text-text-secondary">
                    {what(x)}
                  </span>
                  {next.length > 0 && (
                    <span className="mt-1 flex gap-3">{next}</span>
                  )}
                </li>
              );
            })}
          </ul>
        </>
      )}
      {shown !== undefined && (
        <ShipmentDrawer
          key={shown.id}
          orgId={orgId}
          point={point}
          shipment={shown}
          onCancel={() => setConfirm({ kind: "cancel", shipment: shown })}
          onClose={() => setOpened(undefined)}
          onSaved={refresh}
        />
      )}
      {confirm !== undefined && (
        <ConfirmDialog
          orgId={orgId}
          pointId={point.id}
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
    </div>
  );
}

/** A shipment in a drawer: its lines, never changed, its order, Cancel; a guest's details until it leaves. */
function ShipmentDrawer({
  orgId,
  point,
  shipment: x,
  onCancel,
  onClose,
  onSaved,
}: {
  orgId: string;
  point: SalePoint;
  shipment: Shipment;
  onCancel: () => void;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const t = useT();
  const s = t.sales.shipments;
  const d = s.drawer;
  const locale = useLocale();
  const { language } = useLanguage();
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  const [name, setName] = useState(x.guest_name ?? "");
  const [phone, setPhone] = useState(x.guest_phone ?? "");
  const [address, setAddress] = useState(x.guest_address ?? "");
  const [comment, setComment] = useState(x.comment ?? "");
  // A guest's details are corrected while the delivery is ready, not after it left.
  const corrects = point.edit && x.customer === "guest" && x.status === "ready";
  const save = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/stock/points/{point_id}/shipments/{shipment_id}/guest",
        {
          params: {
            path: { org_id: orgId, point_id: point.id, shipment_id: x.id },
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
      title={fill(d.title, { name: whomOf(x) })}
      {...(x.order_number !== undefined && {
        context: fill(d.order, { number: String(x.order_number) }),
      })}
      onClose={onClose}
      {...(point.edit && {
        footer: (
          <>
            <Button variant="danger" onClick={onCancel}>
              {d.cancel}
            </Button>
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
            { label: d.quantity, align: "right" },
          ]}
        >
          {x.lines.map((l) => (
            <TableRow key={l.product_id}>
              <TableCell>{l.name}</TableCell>
              <TableCell align="right">
                {quantity(l.quantity, l.base_unit)}
              </TableCell>
            </TableRow>
          ))}
        </Table>
        {x.order_id !== undefined && (
          <Link
            to={`${shipmentsPath(orgId, point.id)}?${x.customer === "guest" ? "order" : "point_order"}=${x.order_id}`}
            onClick={onClose}
            className="self-start text-small text-accent-text hover:underline"
          >
            {d.openOrder}
          </Link>
        )}
        {x.customer === "guest" ? (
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
        ) : (
          x.comment !== undefined &&
          x.comment !== "" && (
            <div className="flex flex-col gap-1">
              <span className="text-body-strong text-text-primary">
                {d.comment}
              </span>
              <p className="text-body text-text-primary">{x.comment}</p>
            </div>
          )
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
  const s = t.sales.shipments;
  const words = {
    cancel: { title: s.cancelTitle, text: s.cancelText, go: s.cancelConfirm },
    notAccepted: {
      title: s.notAcceptedTitle,
      text: s.notAcceptedText,
      go: s.notAccepted,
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
