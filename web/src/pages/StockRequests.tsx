import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Minus, Plus, X } from "lucide-react";
import { type ReactNode, useState } from "react";
import { Navigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Icon } from "../components/Icon";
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
import { message, refused } from "../lib/errors";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { useAccess } from "../lib/queries";
import { formatDay } from "../lib/format";
import {
  decimalOf,
  holdsAt,
  pathOf,
  PointChooser,
  quantityOf,
  stockTabs,
  SupplyDialog,
  usePurchasingTab,
  useShipments,
  useStockPoints,
} from "./Stock";
import {
  hasLiveOrder,
  type Request,
  RequestBadge,
  requestItems,
  useRequestWhat,
} from "./requestRows";
import { entryOf, entryUnit } from "./StockCounts";
import { RestockingOfPoint } from "./StockRestock";

// The Requests tab of Stock (the shipments feature, #813, #1369), from the mock-up "stock restocking of a point": under
// Restocking what this point asks others for — of whom, for which day, what, and how far it has got — open ones first by
// the day, those received, declined and cancelled behind a switch. Where the order or what came differs from what was
// asked both are shown, and a declined one shows its reason. A press opens a request: while it is new in the form it was
// written in, with Cancel the request inside, confirmed; one made from restocking is only cancelled, and any other is
// only read. New request asks another point that ships. What others ask this point for is in Sales, and nobody writes a
// request for a guest. Writing needs point.stock.edit. See docs/web/stock.md#requests.

type AskedRestockLine = components["schemas"]["AskedRestockLine"];
type RequestLine = components["schemas"]["RequestLine"];
type Unit = RequestLine["base_unit"];
type Draft = { product: string; quantity: string };

const FILTERS = ["open", "closed"] as const;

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

/** `.../points/{point_id}/requests`: the requests of the chosen point. */
export function StockRequests({
  restocking = false,
}: {
  // The restocking feature: the lines the point asked for, at the top (#1034).
  restocking?: boolean;
}) {
  const { orgId = "", pointId = "" } = useParams();
  const t = useT();
  const locale = useLocale();
  const what = useRequestWhat();
  const queryClient = useQueryClient();
  const points = useStockPoints(orgId);
  const edits = holdsAt(useAccess(orgId).data, pointId, "point.stock.edit");
  const [{ status: filter }, set] = useListView({ status: FILTERS });
  const [asking, setAsking] = useState(false);
  // The request a press opened.
  const [opened, setOpened] = useState<Request | undefined>();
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
  const shortDay = (day: string) => formatDay(dayOf(day), locale, "UTC");
  const secondary = (r: Request) =>
    r.from_restock ? t.stock.requests.fromPurchasing : t.stock.requests.point;
  const reason = (r: Request): ReactNode =>
    r.status === "declined" &&
    r.decline_reason !== undefined && (
      <span className="text-caption text-text-muted">
        {fill(t.stock.requests.reason, { reason: r.decline_reason })}
      </span>
    );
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
  // Received ones are closed with the declined and cancelled (#924).
  const isOpen = (r: Request) =>
    (r.status === "new" || r.status === "accepted") &&
    r.shipment?.status !== "received";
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
            opensRows
            columns={[
              { label: t.stock.requests.to },
              { label: t.stock.requests.for },
              { label: t.stock.requests.what },
              { label: t.stock.requests.status },
            ]}
          >
            {shown.map((r) => (
              <TableRow key={r.id} onOpen={() => setOpened(r)}>
                <TableCell>
                  <RowTitle title={r.point.name} secondary={secondary(r)} />
                </TableCell>
                <TableCell>{shortDay(r.needed_on)}</TableCell>
                <TableCell>
                  <span className="flex flex-col">
                    <span>{what(r)}</span>
                    {reason(r)}
                  </span>
                </TableCell>
                <TableCell>
                  <RequestBadge request={r} />
                </TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {shown.map((r) => (
            <li key={r.id}>
              <button
                type="button"
                aria-label={fill(t.stock.requests.open, { who: r.point.name })}
                onClick={() => setOpened(r)}
                className="flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4 text-left focus-visible:outline-2 focus-visible:outline-accent-default"
              >
                <span className="flex items-center justify-between gap-3">
                  <span className="text-body-strong text-text-primary">
                    {r.point.name}
                  </span>
                  <RequestBadge request={r} />
                </span>
                <span className="text-caption text-text-muted">
                  {fill(t.stock.requests.cardLine, {
                    day: shortDay(r.needed_on),
                    what: what(r),
                  })}
                </span>
                {reason(r)}
              </button>
            </li>
          ))}
        </ul>
      </>
    );
  }

  return (
    <BlocksPage className={edits ? "max-md:pb-20" : undefined}>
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
            {edits && newRequest(false)}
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
          {body}
        </div>
      </div>
      {edits && (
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
      {asking && (
        <RequestDialog
          orgId={orgId}
          pointId={pointId}
          onClose={() => setAsking(false)}
          onDone={() => {
            setAsking(false);
            void refresh();
          }}
        />
      )}
      {opened !== undefined &&
        (edits && opened.status === "new" && !opened.from_restock ? (
          <RequestDialog
            orgId={orgId}
            pointId={pointId}
            request={opened}
            onCancel={() => setCancelling(opened)}
            onClose={() => setOpened(undefined)}
            onDone={() => {
              setOpened(undefined);
              void refresh();
            }}
          />
        ) : (
          <RequestView
            request={opened}
            {...(edits &&
              opened.status === "new" && {
                onCancel: () => setCancelling(opened),
              })}
            onClose={() => setOpened(undefined)}
          />
        ))}
      {cancelling !== undefined && (
        <CancelDialog
          orgId={orgId}
          pointId={pointId}
          request={cancelling}
          onClose={() => setCancelling(undefined)}
          onDone={() => {
            setCancelling(undefined);
            setOpened(undefined);
            void refresh();
          }}
        />
      )}
    </BlocksPage>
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
 * New request, or a request opened while it is new (`request`): which point is asked, of those that ship, the day, the
 * products with what is left here, and a comment; one that is opened has Cancel the request inside.
 */
function RequestDialog({
  orgId,
  pointId,
  request,
  onCancel,
  onClose,
  onDone,
}: {
  orgId: string;
  pointId: string;
  request?: Request;
  onCancel?: () => void;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useT();
  const f = t.stock.requests.form;
  const locale = useLocale();
  const { language } = useLanguage();
  const directory = useDirectory(orgId);
  const [asked, setAsked] = useState("");
  // What is left here.
  const balances = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", pointId, "balances"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/balances",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      return data ?? refused(response, error);
    },
    retry: false,
  });
  const [day, setDay] = useState(request?.needed_on ?? dayFromToday(1));
  const [comment, setComment] = useState(request?.comment ?? "");
  const [lines, setLines] = useState<Draft[]>(
    request !== undefined
      ? request.lines.map((l) => ({
          product: l.product_id,
          quantity: entryOf(l.quantity, l.base_unit, locale),
        }))
      : [{ product: "", quantity: "" }],
  );
  const cards = directory.data?.cards ?? [];
  // Only another point that ships is asked (#972).
  const points = (directory.data?.points ?? []).filter(
    (p) => p.shipment === true && p.id !== pointId,
  );
  const unitOf = (product: string): Unit =>
    cards.find((c) => c.id === product)?.base_unit ??
    request?.lines.find((l) => l.product_id === product)?.base_unit ??
    "pcs";
  const leftHere = (product: string) =>
    quantityOf(
      balances.data?.products.find((p) => p.product_id === product)
        ?.available ?? "0",
      unitOf(product),
      t,
      language,
      locale,
    );
  const set = (i: number, change: Partial<Draft>) =>
    setLines(lines.map((l, j) => (j === i ? { ...l, ...change } : l)));
  const step = (i: number, by: number) => {
    const n = Number(decimalOf(lines[i]?.quantity ?? "", 4) ?? 0) + by;
    set(i, { quantity: String(Math.max(n, 0)) });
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
    (request !== undefined || asked !== "") && day !== "" && ready(lines);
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
            {request !== undefined ? f.save : f.ask}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-5">
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {request !== undefined ? (
            <Input
              label={f.askedPoint}
              value={request.point.name}
              locked
              readOnly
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
            <span className="text-caption text-text-muted max-md:hidden">
              {f.hereNow}
            </span>
          </div>
          {lines.map((l, i) => (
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
                {l.product !== "" && (
                  <>
                    <span className="md:hidden">
                      {fill(f.leftHere, { left: leftHere(l.product) })}
                    </span>
                    <span className="max-md:hidden">
                      {fill(f.left, { left: leftHere(l.product) })}
                    </span>
                  </>
                )}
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
              <button
                type="button"
                aria-label={fill(f.remove, { n: String(i + 1) })}
                className="text-text-muted hover:text-text-primary disabled:opacity-40 max-md:hidden"
                disabled={lines.length === 1}
                onClick={() => setLines(lines.filter((_, j) => j !== i))}
              >
                <Icon icon={X} />
              </button>
            </div>
          ))}
          <button
            type="button"
            className="self-start text-small text-accent-text"
            onClick={() => setLines([...lines, { product: "", quantity: "" }])}
          >
            {f.addProduct}
          </button>
        </div>
        <Input
          label={f.comment}
          maxLength={500}
          value={comment}
          onChange={(e) => setComment(e.target.value)}
        />
        {save.error !== null && (
          <Banner tone="error">{message(save.error)}</Banner>
        )}
        {onCancel !== undefined && <CancelButton onClick={onCancel} />}
      </div>
    </Modal>
  );
}

/** Cancel the request, inside an opened one. */
function CancelButton({ onClick }: { onClick: () => void }) {
  const t = useT();
  return (
    <Button
      variant="danger-outline"
      className="self-start max-md:w-full"
      onClick={onClick}
    >
      {t.stock.requests.cancelConfirm}
    </Button>
  );
}

/**
 * A request that is only read: for which day, the comment, how far it has got, and each product with what was asked and,
 * once it is accepted, what is in the order, and what came. One made from restocking has Cancel the request while new.
 */
function RequestView({
  request: r,
  onCancel,
  onClose,
}: {
  request: Request;
  onCancel?: () => void;
  onClose: () => void;
}) {
  const t = useT();
  const f = t.stock.requests.view;
  const locale = useLocale();
  const { language } = useLanguage();
  const items = requestItems(r);
  const ordered = hasLiveOrder(r);
  const came = items.some((i) => i.came !== undefined);
  const quantity = (q: string | undefined, unit: Unit) =>
    q === undefined ? "\u2014" : quantityOf(q, unit, t, language, locale);
  return (
    <Modal
      title={fill(f.title, { who: r.point.name })}
      context={formatDay(dayOf(r.needed_on), locale, "UTC")}
      onClose={onClose}
      onBack={onClose}
    >
      <div className="flex flex-col gap-4">
        <div className="flex flex-col items-start gap-2">
          <RequestBadge request={r} />
          {r.status === "declined" && r.decline_reason !== undefined && (
            <p className="text-small text-text-secondary">
              {fill(t.stock.requests.reason, { reason: r.decline_reason })}
            </p>
          )}
          {r.comment !== undefined && r.comment !== "" && (
            <p className="text-small text-text-secondary">{r.comment}</p>
          )}
        </div>
        <Table
          columns={[
            { label: f.product },
            { label: f.asked, align: "right" },
            ...(ordered
              ? [{ label: f.inTheOrder, align: "right" as const }]
              : []),
            ...(came ? [{ label: f.came, align: "right" as const }] : []),
          ]}
        >
          {items.map((i) => (
            <TableRow key={i.product}>
              <TableCell>{i.name}</TableCell>
              <TableCell align="right">{quantity(i.asked, i.unit)}</TableCell>
              {ordered && (
                <TableCell align="right">
                  {quantity(i.ordered, i.unit)}
                </TableCell>
              )}
              {came && (
                <TableCell align="right">{quantity(i.came, i.unit)}</TableCell>
              )}
            </TableRow>
          ))}
        </Table>
        {onCancel !== undefined && <CancelButton onClick={onCancel} />}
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
