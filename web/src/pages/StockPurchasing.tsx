import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Fragment, type ReactNode, useMemo, useState } from "react";
import { Link, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Badge, type BadgeTone } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { Segmented } from "../components/ui/Segmented";
import { Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { useAccess } from "../lib/queries";
import {
  decimalOf,
  holdsAt,
  quantityOf,
  stockTabs,
  useLimitsTab,
  usePurchasingTab,
  useShipments,
  useStockPoints,
} from "./Stock";
import { LINE_TONES, REQUEST_TONES } from "./StockRestock";

// Purchasing (#1036, the restocking feature), built from the mock-ups: for all the points where the reader
// holds purchasing, a filter narrowing them to one. To decide: the waiting lines grouped by product with the
// sum, a line for each point with what is available there, its limits, how much was asked, by whom and when,
// and beside the product what the points that ship have. A decision is made at a line or for several ticked:
// Ordered at once, Decline with a reason that may be left empty; the quantity is corrected in place before
// it. With view alone there are no steps. Coming (#1038): what is ordered or requested and has not come, by
// point, with since when, and Take back at an ordered line by which nothing came. Done: the received and
// declined lines, the latest first. No price. See docs/web/stock.md#purchasing.

type ToDecide = components["schemas"]["ToDecide"];
type Line = components["schemas"]["PurchasingLine"];
type Unit = ToDecide["base_unit"];

const VIEWS = ["decide", "coming", "done"] as const;

const perField = (unit: Unit) => (unit === "pcs" ? 1 : 1000);

/** A quantity in the base unit as the field shows it: kilograms, litres or pieces. */
function fieldOf(base: string, unit: Unit): string {
  return String(Number((Number(base) / perField(unit)).toFixed(3)));
}

export function StockPurchasing() {
  const { orgId = "" } = useParams();
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const queryClient = useQueryClient();
  const access = useAccess(orgId);
  const points = useStockPoints(orgId);
  const shipments = useShipments();
  const purchasing = usePurchasingTab(orgId);
  const limitsTab = useLimitsTab();
  const [{ point: only, view }, set] = useListView({
    point: "",
    view: VIEWS,
  });
  const [chosen, setChosen] = useState<string[]>([]);
  const [typed, setTyped] = useState<Record<string, string>>({});
  const [declining, setDeclining] = useState<string[] | null>(null);
  const [taking, setTaking] = useState<string[] | null>(null);
  const p = t.stock.purchasing;

  const read = (point: string) => ({
    queryKey: ["orgs", orgId, "purchasing", "to-decide", point],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/purchasing/to-decide",
        {
          params: {
            path: { org_id: orgId },
            query: point === "" ? {} : { point_id: point },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const toDecide = useQuery(read(only));
  // The points the filter offers: those of the lines read without it (the same query while no point is
  // chosen).
  const unfiltered = useQuery(read(""));
  const known = useMemo(() => {
    const seen = new Map<string, string>();
    for (const d of unfiltered.data ?? []) {
      for (const l of d.lines) {
        seen.set(l.point_id, l.point_name);
      }
    }
    return [...seen]
      .map(([id, name]) => ({ id, name }))
      .sort((a, b) => a.name.localeCompare(b.name, locale));
  }, [unfiltered.data, locale]);
  const products: readonly ToDecide[] = toDecide.data ?? [];
  // What is coming is read at once, for its count on the switch, with the filter as the lists are.
  const coming = usePurchasingLines(orgId, "coming", only, true);
  const done = usePurchasingLines(orgId, "done", only, view === "done");

  useListPlace({ decide: toDecide, coming, done }[view].data !== undefined);

  const lines = products.flatMap((d) => d.lines);
  const edits = (l: Line) =>
    holdsAt(access.data, l.point_id, "point.purchasing.edit");
  const anyEdits = lines.some(edits);
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  const fieldValue = (l: Line) =>
    typed[l.id] ?? fieldOf(l.quantity, l.base_unit);
  const valid = (l: Line) => {
    const q = decimalOf(fieldValue(l), 3);
    return q !== undefined && q > 0;
  };
  const shortDay = (at: string) =>
    new Intl.DateTimeFormat(locale, { day: "numeric", month: "short" }).format(
      new Date(at),
    );
  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: ["orgs", orgId] });

  const order = useMutation({
    mutationFn: async (ids: string[]) => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/purchasing/ordered",
        {
          params: { path: { org_id: orgId } },
          body: {
            lines: ids.map((id) => {
              const l = lines.find((x) => x.id === id) as Line;
              const q = decimalOf(fieldValue(l), 3) ?? 0;
              return {
                line_id: id,
                quantity: (q * perField(l.base_unit)).toFixed(4),
              };
            }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      setChosen([]);
      await refresh();
    },
  });

  // The point tabs are the chosen point's when the filter names one the reader opens in Stock; for all
  // points, those of the first where purchasing is held, so that Limits is among them (#1233).
  const opened = points.data ?? [];
  const tabsPoint =
    opened.find((x) => x.id === only) ??
    opened.find((x) => x.purchasing === true) ??
    opened[0];
  const tabs = stockTabs(
    t,
    orgId,
    tabsPoint?.id ?? "",
    tabsPoint,
    shipments,
    purchasing,
  ).filter((tab) => tabsPoint !== undefined || tab.to.endsWith("/purchasing"));

  const filter = (className: string) => (
    <Select
      compact
      aria-label={p.filter}
      className={className}
      value={only}
      onChange={(e) => {
        set({ point: e.target.value });
        setChosen([]);
      }}
    >
      <option value="">{p.allPoints}</option>
      {/* The point of the address stays listed when nothing is left to decide there. */}
      {only !== "" && !known.some((x) => x.id === only) && (
        <option value={only}>
          {opened.find((x) => x.id === only)?.name ?? p.point}
        </option>
      )}
      {known.map((x) => (
        <option key={x.id} value={x.id}>
          {x.name}
        </option>
      ))}
    </Select>
  );
  // Limits (#1039): the limits of one chosen point, opened from here until they are a tab (#1233).
  const limitsLink = (className: string) =>
    limitsTab ? null : (
      <Link
        to={`/orgs/${orgId}/purchasing/limits`}
        className={`inline-flex h-9 items-center justify-center rounded-control border border-border-control bg-bg-canvas px-4 text-body text-text-primary hover:bg-bg-subtle ${className}`}
      >
        {p.limitsOpen}
      </Link>
    );
  const tick = (l: Line) =>
    edits(l) ? (
      <input
        type="checkbox"
        aria-label={fill(p.choose, {
          product: l.product_name,
          point: l.point_name,
        })}
        className="h-4 w-4 accent-accent-default"
        checked={chosen.includes(l.id)}
        onChange={(e) =>
          setChosen(
            e.target.checked
              ? [...chosen, l.id]
              : chosen.filter((id) => id !== l.id),
          )
        }
      />
    ) : null;
  const field = (l: Line) =>
    edits(l) ? (
      <span className="inline-flex items-center gap-2">
        <Input
          aria-label={fill(p.howMuchOf, {
            product: l.product_name,
            point: l.point_name,
          })}
          inputMode="decimal"
          className="w-18 text-right"
          value={fieldValue(l)}
          maxLength={20}
          onChange={(e) => setTyped({ ...typed, [l.id]: e.target.value })}
          {...(!valid(l) && { error: p.quantityInvalid })}
        />
        <span className="text-body text-text-secondary">
          {p.units[l.base_unit]}
        </span>
        {/* What was asked stays seen once the quantity is corrected. */}
        {typed[l.id] !== undefined &&
          typed[l.id] !== fieldOf(l.quantity, l.base_unit) && (
            <span className="text-caption text-text-muted">
              {fill(p.wasAsked, {
                quantity: quantity(l.quantity, l.base_unit),
              })}
            </span>
          )}
      </span>
    ) : (
      quantity(l.quantity, l.base_unit)
    );
  const steps = (l: Line) =>
    edits(l) ? (
      <span className="inline-flex items-center gap-2">
        <button
          type="button"
          className="text-small text-accent-text hover:underline disabled:text-text-muted"
          disabled={order.isPending || !valid(l)}
          onClick={() => order.mutate([l.id])}
        >
          {p.ordered}
        </button>
        <span className="text-text-muted">·</span>
        <button
          type="button"
          className="text-small text-accent-text hover:underline disabled:text-text-muted"
          disabled={!valid(l)}
          onClick={() => setTaking([l.id])}
        >
          {p.fromPoint}
        </button>
        <span className="text-text-muted">·</span>
        <button
          type="button"
          className="text-small text-accent-text hover:underline"
          onClick={() => setDeclining([l.id])}
        >
          {p.decline}
        </button>
      </span>
    ) : null;
  const limits = (l: Line) =>
    l.limits === undefined
      ? p.noLimits
      : fill(p.limits, {
          minimum: quantity(l.limits.minimum, l.base_unit),
          upTo: quantity(l.limits.up_to, l.base_unit),
        });
  const has = (d: ToDecide) => {
    const giving = d.shipping.filter((s) => Number(s.available) > 0);
    return giving.length === 0
      ? p.noPointHas
      : giving
          .map((s) =>
            fill(p.pointHas, {
              point: s.point_name,
              quantity: quantity(s.available, d.base_unit),
            }),
          )
          .join(", ");
  };
  const chosenValid =
    chosen.length > 0 &&
    chosen.every((id) => {
      const l = lines.find((x) => x.id === id);
      return l !== undefined && valid(l);
    });

  let body: ReactNode;
  if (toDecide.isError) {
    body = (
      <ErrorPanel
        title={p.loadFailed}
        onRetry={() => void toDecide.refetch()}
      />
    );
  } else if (toDecide.data === undefined) {
    body = <SkeletonRows rows={6} />;
  } else if (products.length === 0) {
    body = <EmptyState title={p.none} help={p.noneHelp} />;
  } else {
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            columns={[
              { label: p.point },
              { label: p.available, align: "right" },
              { label: p.limitsLabel },
              { label: p.asked },
              { label: p.howMuch },
              { label: "", align: "right" },
            ]}
          >
            {products.map((d) => (
              <Fragment key={d.product_id}>
                <tr className="border-b border-border-default bg-bg-subtle">
                  <td className="px-4 py-2 text-body-strong text-text-primary">
                    {d.name}
                  </td>
                  <td className="px-4 py-2 text-small text-text-secondary">
                    {fill(p.sum, { quantity: quantity(d.sum, d.base_unit) })}
                  </td>
                  <td
                    colSpan={4}
                    className="px-4 py-2 text-small text-text-secondary"
                  >
                    {has(d)}
                  </td>
                </tr>
                {d.lines.map((l) => (
                  <TableRow key={l.id}>
                    <TableCell>
                      <span className="inline-flex items-center gap-3">
                        {tick(l)}
                        {l.point_name}
                      </span>
                    </TableCell>
                    <TableCell align="right">
                      <span className="text-status-missed-text">
                        {quantity(l.available ?? "0", l.base_unit)}
                      </span>
                    </TableCell>
                    <TableCell>{limits(l)}</TableCell>
                    <TableCell>
                      {fill(p.whenWho, {
                        day: shortDay(l.asked_at),
                        who: l.asked_by_name,
                      })}
                    </TableCell>
                    <TableCell>{field(l)}</TableCell>
                    <TableCell align="right">{steps(l)}</TableCell>
                  </TableRow>
                ))}
              </Fragment>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {products.map((d) => (
            <li
              key={d.product_id}
              className="flex flex-col gap-3 rounded-card border border-border-default bg-bg-canvas p-4"
            >
              <span className="flex flex-col gap-0.5">
                <span className="flex items-baseline justify-between gap-3">
                  <span className="text-body-strong text-text-primary">
                    {d.name}
                  </span>
                  <span className="text-small text-text-secondary">
                    {fill(p.sum, { quantity: quantity(d.sum, d.base_unit) })}
                  </span>
                </span>
                <span className="text-caption text-text-muted">{has(d)}</span>
              </span>
              {d.lines.map((l) => (
                <span
                  key={l.id}
                  className="flex items-center justify-between gap-3 border-t border-border-default pt-3"
                >
                  <span className="flex items-start gap-3">
                    {tick(l)}
                    <span className="flex flex-col">
                      <span className="text-body text-text-primary">
                        {l.point_name}
                      </span>
                      <span className="text-caption text-text-muted">
                        {fill(p.phoneLine, {
                          available: quantity(l.available ?? "0", l.base_unit),
                          limits:
                            l.limits === undefined
                              ? p.noLimits
                              : fill(p.phoneLimits, {
                                  minimum: quantity(
                                    l.limits.minimum,
                                    l.base_unit,
                                  ),
                                  upTo: quantity(l.limits.up_to, l.base_unit),
                                }),
                        })}
                      </span>
                    </span>
                  </span>
                  {field(l)}
                </span>
              ))}
            </li>
          ))}
        </ul>
        <p className="text-caption text-text-muted max-md:hidden">
          {p.footnote}
        </p>
      </>
    );
  }

  return (
    <section
      className={anyEdits && view === "decide" ? "max-md:pb-36" : undefined}
    >
      <SectionHeader
        tabs={tabs}
        action={
          <div className="flex items-center gap-3 max-md:hidden">
            {filter("w-62")}
            {limitsLink("w-28")}
          </div>
        }
      />
      <div className="flex flex-col gap-4">
        <div className="flex gap-3 md:hidden">
          {filter("min-w-0 flex-1")}
          {limitsLink("w-25")}
        </div>
        <div className="flex flex-col gap-3 md:flex-row md:items-center">
          <Segmented
            label={p.view}
            options={[
              {
                value: "decide" as const,
                label: fill(p.toDecide, { count: String(lines.length) }),
              },
              {
                value: "coming" as const,
                label: fill(p.comingView, {
                  count: String(coming.data?.length ?? 0),
                }),
              },
              { value: "done" as const, label: p.doneView },
            ]}
            value={view}
            onChange={(v) => set({ view: v })}
          />
          {anyEdits && view === "decide" && (
            <div className="flex items-center gap-3 max-md:hidden md:ml-auto">
              {chosen.length > 0 && (
                <span className="text-small text-text-secondary">
                  {fill(p.chosen, { count: String(chosen.length) })}
                </span>
              )}
              <Button
                variant="primary"
                disabled={!chosenValid || order.isPending}
                onClick={() => order.mutate(chosen)}
              >
                {p.ordered}
              </Button>
              <Button disabled={!chosenValid} onClick={() => setTaking(chosen)}>
                {p.fromPoint}
              </Button>
              <Button
                disabled={chosen.length === 0}
                onClick={() => setDeclining(chosen)}
              >
                {p.decline}
              </Button>
            </div>
          )}
        </div>
        {view === "decide" && order.error !== null && (
          <Banner tone="error">{message(order.error)}</Banner>
        )}
        {view === "decide" ? (
          body
        ) : view === "coming" ? (
          <ComingLines orgId={orgId} lines={coming} edits={edits} />
        ) : (
          <DoneLines lines={done} />
        )}
      </div>
      {anyEdits && view === "decide" && (
        <div className="fixed inset-x-0 bottom-0 z-20 flex flex-col gap-3 border-t border-border-default bg-bg-canvas px-5 py-4 md:hidden">
          <Button
            variant="primary"
            large
            className="w-full"
            disabled={!chosenValid || order.isPending}
            onClick={() => order.mutate(chosen)}
          >
            {fill(p.markOrdered, { count: String(chosen.length) })}
          </Button>
          <div className="grid grid-cols-2 gap-3">
            <Button
              large
              className="w-full"
              disabled={!chosenValid}
              onClick={() => setTaking(chosen)}
            >
              {p.fromPoint}
            </Button>
            <Button
              large
              className="w-full"
              disabled={chosen.length === 0}
              onClick={() => setDeclining(chosen)}
            >
              {p.decline}
            </Button>
          </div>
        </div>
      )}
      {taking !== null && (
        <FromPointDialog
          orgId={orgId}
          products={products}
          taken={taking.map((id) => {
            const l = lines.find((x) => x.id === id) as Line;
            const q = decimalOf(fieldValue(l), 3) ?? 0;
            return { line: l, base: (q * perField(l.base_unit)).toFixed(4) };
          })}
          onClose={() => setTaking(null)}
          onDone={() => {
            setChosen([]);
            setTaking(null);
          }}
        />
      )}
      {declining !== null && (
        <DeclineDialog
          orgId={orgId}
          lineIds={declining}
          onClose={() => setDeclining(null)}
          onDeclined={() => {
            setChosen([]);
            setDeclining(null);
          }}
        />
      )}
    </section>
  );
}

/** Decline: a reason, which may be left empty. */
function DeclineDialog({
  orgId,
  lineIds,
  onClose,
  onDeclined,
}: {
  orgId: string;
  lineIds: string[];
  onClose: () => void;
  onDeclined: () => void;
}) {
  const t = useT();
  const p = t.stock.purchasing;
  const queryClient = useQueryClient();
  const [reason, setReason] = useState("");
  const decline = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/purchasing/declined",
        {
          params: { path: { org_id: orgId } },
          body: {
            line_ids: lineIds,
            ...(reason.trim() !== "" && { reason: reason.trim() }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["orgs", orgId] });
      onDeclined();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={
        lineIds.length === 1
          ? p.declineOne
          : fill(p.declineMany, { count: String(lineIds.length) })
      }
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{p.keep}</Button>
          <Button
            variant="danger"
            disabled={decline.isPending}
            onClick={() => decline.mutate()}
          >
            {p.decline}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <Input
          label={p.reason}
          value={reason}
          maxLength={300}
          hint={p.reasonHelp}
          onChange={(e) => setReason(e.target.value)}
        />
        {decline.error !== null && (
          <Banner tone="error">{message(decline.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** The day after today, as a date field takes it. */
function tomorrow(): string {
  const d = new Date();
  d.setDate(d.getDate() + 1);
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/**
 * From a point (#1037): which point, of those that ship, with what is available there, and the day it is
 * needed. The lines of one asking point become one request to it; it says how many requests it makes.
 * See docs/web/stock.md#purchasing and docs/operations/supply/restocking.md#deciding.
 */
function FromPointDialog({
  orgId,
  products,
  taken,
  onClose,
  onDone,
}: {
  orgId: string;
  products: readonly ToDecide[];
  // The lines taken, each with the quantity decided in the base unit.
  taken: { line: Line; base: string }[];
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const p = t.stock.purchasing;
  const queryClient = useQueryClient();
  const asking = [...new Set(taken.map((x) => x.line.point_id))];
  const askingNames = [...new Set(taken.map((x) => x.line.point_name))];
  // The points that ship, of the products taken, other than an asking one.
  const offered = new Map<string, string>();
  for (const x of taken) {
    const d = products.find((y) => y.product_id === x.line.product_id);
    for (const s of d?.shipping ?? []) {
      if (!asking.includes(s.point_id)) {
        offered.set(s.point_id, s.point_name);
      }
    }
  }
  const options = [...offered].map(([id, name]) => ({ id, name }));
  const [pointId, setPointId] = useState(options[0]?.id ?? "");
  const [day, setDay] = useState(tomorrow());
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  const pointName = offered.get(pointId) ?? "";
  // What is available at the chosen point, of each product taken.
  const availability = taken
    .map((x) => {
      const d = products.find((y) => y.product_id === x.line.product_id);
      const s = d?.shipping.find((y) => y.point_id === pointId);
      if (d === undefined || s === undefined) {
        return undefined;
      }
      const has = quantity(s.available, d.base_unit);
      const text =
        Number(s.available) < Number(x.base)
          ? fill(p.availableRest, { quantity: has })
          : fill(p.availableAll, { quantity: has });
      return taken.length === 1 ? text : `${d.name}: ${text}`;
    })
    .filter((x): x is string => x !== undefined);
  const take = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/purchasing/from-point",
        {
          params: { path: { org_id: orgId } },
          body: {
            point_id: pointId,
            needed_on: day,
            lines: taken.map((x) => ({ line_id: x.line.id, quantity: x.base })),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["orgs", orgId] });
      onDone();
    },
  });
  return (
    <Modal
      title={p.takeTitle}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {p.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9 max-md:w-full"
            disabled={pointId === "" || day === "" || take.isPending}
            onClick={() => take.mutate()}
          >
            {asking.length === 1
              ? p.makeOne
              : fill(p.makeMany, { count: String(asking.length) })}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-5">
        <div className="flex flex-col gap-2">
          <span className="text-body-strong text-text-primary">
            {p.whatTaken}
          </span>
          <ul className="flex flex-col gap-2 rounded-small-card border border-border-default bg-bg-subtle px-4 py-3">
            {taken.map((x) => (
              <li
                key={x.line.id}
                className="flex items-baseline justify-between gap-3"
              >
                <span className="flex flex-col">
                  <span className="text-body text-text-primary">
                    {x.line.product_name}
                  </span>
                  <span className="text-caption text-text-muted">
                    {fill(p.forPoint, { point: x.line.point_name })}
                  </span>
                </span>
                <span className="text-body text-text-primary">
                  {quantity(x.base, x.line.base_unit)}
                </span>
              </li>
            ))}
          </ul>
        </div>
        {options.length === 0 ? (
          <Banner tone="warning">{p.noShipping}</Banner>
        ) : (
          <Select
            label={p.whichPoint}
            value={pointId}
            onChange={(e) => setPointId(e.target.value)}
            {...(availability.length > 0 && {
              hint: availability.join(" · "),
            })}
          >
            {options.map((o) => (
              <option key={o.id} value={o.id}>
                {o.name}
              </option>
            ))}
          </Select>
        )}
        <Input
          label={p.neededOn}
          type="date"
          value={day}
          onChange={(e) => setDay(e.target.value)}
        />
        {pointName !== "" && (
          <Banner
            tone="info"
            title={
              asking.length === 1
                ? fill(p.oneRequest, { point: pointName })
                : fill(p.manyRequests, {
                    count: String(asking.length),
                    point: pointName,
                  })
            }
          >
            <span>{fill(p.askedBy, { points: askingNames.join(", ") })}</span>
          </Banner>
        )}
        {take.error !== null && (
          <Banner tone="error">{message(take.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** The lines coming or done, of every point the reader holds purchasing at, or of the one filtered. */
function usePurchasingLines(
  orgId: string,
  which: "coming" | "done",
  point: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: ["orgs", orgId, "purchasing", which, point],
    enabled,
    queryFn: async () => {
      const params = {
        path: { org_id: orgId },
        query: point === "" ? {} : { point_id: point },
      };
      const { data, error, response } =
        which === "coming"
          ? await client.GET("/v1/orgs/{org_id}/purchasing/coming", { params })
          : await client.GET("/v1/orgs/{org_id}/purchasing/done", { params });
      return data ?? refused(response, error);
    },
  });
}

type LinesQuery = ReturnType<typeof usePurchasingLines>;

function useLineText() {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  const shortDay = (at: string) =>
    new Intl.DateTimeFormat(locale, { day: "numeric", month: "short" }).format(
      new Date(at),
    );
  // How a line stands: a requested one by how far its request has got, from which point; else its status.
  const status = (l: Line) => {
    const s = t.stock.restocking;
    if (l.status === "requested" && l.request_status !== undefined) {
      const [tone, state]: [BadgeTone, string] =
        l.shipment_status !== undefined
          ? ["info", t.stock.requests.shipmentStatuses[l.shipment_status]]
          : l.request_status === "accepted" &&
              (l.order_status === "open" || l.order_status === "assembled")
            ? ["positive", t.stock.requests.beingMade]
            : [
                REQUEST_TONES[l.request_status],
                t.stock.requests.statuses[l.request_status],
              ];
      return (
        <Badge tone={tone}>
          {fill(s.fromPoint, { point: l.request_point_name ?? "", state })}
        </Badge>
      );
    }
    return <Badge tone={LINE_TONES[l.status]}>{s.statuses[l.status]}</Badge>;
  };
  return { t, quantity, shortDay, status };
}

/** Coming: by point, what has not come with since when; Take back at an ordered line by which nothing came. */
function ComingLines({
  orgId,
  lines,
  edits,
}: {
  orgId: string;
  lines: LinesQuery;
  edits: (l: Line) => boolean;
}) {
  const { t, quantity, shortDay, status } = useLineText();
  const locale = useLocale();
  const p = t.stock.purchasing;
  const queryClient = useQueryClient();
  const takeBack = useMutation({
    mutationFn: async (id: string) => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/purchasing/lines/{line_id}/take-back",
        { params: { path: { org_id: orgId, line_id: id } } },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["orgs", orgId] });
    },
  });
  if (lines.isError) {
    return (
      <ErrorPanel title={p.loadFailed} onRetry={() => void lines.refetch()} />
    );
  }
  if (lines.data === undefined) {
    return <SkeletonRows rows={6} />;
  }
  if (lines.data.length === 0) {
    return <EmptyState title={p.noneComing} help={p.noneComingHelp} />;
  }
  const byPoint = new Map<string, Line[]>();
  for (const l of lines.data) {
    byPoint.set(l.point_id, [...(byPoint.get(l.point_id) ?? []), l]);
  }
  const groups = [...byPoint.values()].sort((a, b) =>
    (a[0] as Line).point_name.localeCompare((b[0] as Line).point_name, locale),
  );
  // An ordered line by which nothing came yet: what has not come is all that was ordered.
  const takesBack = (l: Line) =>
    edits(l) &&
    l.status === "ordered" &&
    Number(l.quantity) === Number(l.decided_quantity ?? l.quantity);
  const left = (l: Line) => (
    <span className="flex flex-col items-end">
      <span>{quantity(l.quantity, l.base_unit)}</span>
      {l.decided_quantity !== undefined &&
        Number(l.decided_quantity) !== Number(l.quantity) && (
          <span className="text-caption text-text-muted">
            {fill(p.ofDecided, {
              quantity: quantity(l.decided_quantity, l.base_unit),
            })}
          </span>
        )}
    </span>
  );
  const step = (l: Line) =>
    takesBack(l) ? (
      <button
        type="button"
        className="text-small text-accent-text hover:underline disabled:text-text-muted"
        disabled={takeBack.isPending}
        onClick={() => takeBack.mutate(l.id)}
      >
        {p.takeBack}
      </button>
    ) : null;
  const since = (l: Line) => shortDay(l.decided_at ?? l.asked_at);
  return (
    <div className="flex flex-col gap-4">
      {takeBack.error !== null && (
        <Banner tone="error">{message(takeBack.error)}</Banner>
      )}
      <div className="max-md:hidden">
        <Table
          columns={[
            { label: p.product },
            { label: p.quantity, align: "right" },
            { label: p.how },
            { label: p.since },
            { label: "", align: "right" },
          ]}
        >
          {groups.map((g) => (
            <Fragment key={(g[0] as Line).point_id}>
              <tr className="border-b border-border-default bg-bg-subtle">
                <td
                  colSpan={5}
                  className="px-4 py-2 text-body-strong text-text-primary"
                >
                  {(g[0] as Line).point_name}
                </td>
              </tr>
              {g.map((l) => (
                <TableRow key={l.id}>
                  <TableCell>{l.product_name}</TableCell>
                  <TableCell align="right">{left(l)}</TableCell>
                  <TableCell>{status(l)}</TableCell>
                  <TableCell>{since(l)}</TableCell>
                  <TableCell align="right">{step(l)}</TableCell>
                </TableRow>
              ))}
            </Fragment>
          ))}
        </Table>
      </div>
      <ul className="flex flex-col gap-3 md:hidden">
        {groups.map((g) => (
          <li
            key={(g[0] as Line).point_id}
            className="flex flex-col gap-3 rounded-card border border-border-default bg-bg-canvas p-4"
          >
            <span className="text-body-strong text-text-primary">
              {(g[0] as Line).point_name}
            </span>
            {g.map((l) => (
              <span
                key={l.id}
                className="flex items-start justify-between gap-3 border-t border-border-default pt-3"
              >
                <span className="flex flex-col gap-1">
                  <span className="text-body text-text-primary">
                    {l.product_name}
                  </span>
                  <span className="text-caption text-text-muted">
                    {fill(p.phoneComing, {
                      quantity: quantity(l.quantity, l.base_unit),
                      day: since(l),
                    })}
                  </span>
                  {step(l)}
                </span>
                {status(l)}
              </span>
            ))}
          </li>
        ))}
      </ul>
    </div>
  );
}

/**
 * Done: the received and declined lines, the latest closed first, in the order the server gives them. No day
 * is shown: the line carries when it was decided, not when it was closed.
 */
function DoneLines({ lines }: { lines: LinesQuery }) {
  const { t, quantity, status } = useLineText();
  const p = t.stock.purchasing;
  if (lines.isError) {
    return (
      <ErrorPanel title={p.loadFailed} onRetry={() => void lines.refetch()} />
    );
  }
  if (lines.data === undefined) {
    return <SkeletonRows rows={6} />;
  }
  if (lines.data.length === 0) {
    return <EmptyState title={p.noneDone} help={p.noneDoneHelp} />;
  }
  const how = (l: Line) =>
    quantity(l.decided_quantity ?? l.quantity, l.base_unit);
  const reason = (l: Line) =>
    l.reason === undefined ? null : (
      <span className="text-caption text-text-muted">{l.reason}</span>
    );
  return (
    <>
      <div className="max-md:hidden">
        <Table
          columns={[
            { label: p.product },
            { label: p.point },
            { label: p.quantity, align: "right" },
            { label: p.status },
          ]}
        >
          {lines.data.map((l) => (
            <TableRow key={l.id}>
              <TableCell>
                <span className="flex flex-col">
                  <span>{l.product_name}</span>
                  {l.status === "declined" && reason(l)}
                </span>
              </TableCell>
              <TableCell>{l.point_name}</TableCell>
              <TableCell align="right">{how(l)}</TableCell>
              <TableCell>{status(l)}</TableCell>
            </TableRow>
          ))}
        </Table>
      </div>
      <ul className="flex flex-col gap-3 md:hidden">
        {lines.data.map((l) => (
          <li
            key={l.id}
            className="flex items-start justify-between gap-3 rounded-card border border-border-default bg-bg-canvas p-4"
          >
            <span className="flex flex-col gap-1">
              <span className="text-body text-text-primary">
                {l.product_name}
              </span>
              <span className="text-caption text-text-muted">
                {fill(p.phoneDone, {
                  point: l.point_name,
                  quantity: how(l),
                })}
              </span>
              {l.status === "declined" && reason(l)}
            </span>
            {status(l)}
          </li>
        ))}
      </ul>
    </>
  );
}
