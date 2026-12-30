import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Fragment, type ReactNode, useEffect, useState } from "react";
import { useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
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
import { useAccess } from "../lib/queries";
import {
  decimalOf,
  holdsAt,
  quantityOf,
  stockTabs,
  usePurchasingTab,
  useShipments,
  useStockPoints,
} from "./Stock";

// Purchasing (#1036, the restocking feature), built from the mock-ups: for all the points where the reader
// holds purchasing, a filter narrowing them to one. To decide: the waiting lines grouped by product with the
// sum, a line for each point with what is available there, its limits, how much was asked, by whom and when,
// and beside the product what the points that ship have. A decision is made at a line or for several ticked:
// Ordered at once, Decline with a reason that may be left empty; the quantity is corrected in place before
// it. With view alone there are no steps. No price. See docs/web/stock.md#purchasing.

type ToDecide = components["schemas"]["ToDecide"];
type Line = components["schemas"]["PurchasingLine"];
type Unit = ToDecide["base_unit"];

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
  const [only, setOnly] = useState("");
  const [chosen, setChosen] = useState<string[]>([]);
  const [typed, setTyped] = useState<Record<string, string>>({});
  const [declining, setDeclining] = useState<string[] | null>(null);
  const p = t.stock.purchasing;

  const toDecide = useQuery({
    queryKey: ["orgs", orgId, "purchasing", "to-decide", only],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/purchasing/to-decide",
        {
          params: {
            path: { org_id: orgId },
            query: only === "" ? {} : { point_id: only },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  // The points the filter offers: those whose lines were read without it.
  const [known, setKnown] = useState<{ id: string; name: string }[]>([]);
  const products: readonly ToDecide[] = toDecide.data ?? [];
  useEffect(() => {
    if (only !== "" || toDecide.data === undefined) {
      return;
    }
    const seen = new Map<string, string>();
    for (const d of toDecide.data) {
      for (const l of d.lines) {
        seen.set(l.point_id, l.point_name);
      }
    }
    const next = [...seen].map(([id, name]) => ({ id, name }));
    next.sort((a, b) => a.name.localeCompare(b.name, locale));
    setKnown(next);
  }, [only, toDecide.data, locale]);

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

  // The point tabs are the chosen point's when the filter names one the reader opens in Stock.
  const opened = (points.data ?? []).filter((x) => x.stock || x.inventory);
  const tabsPoint = opened.find((x) => x.id === only) ?? opened[0];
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
        setOnly(e.target.value);
        setChosen([]);
      }}
    >
      <option value="">{p.allPoints}</option>
      {known.map((x) => (
        <option key={x.id} value={x.id}>
          {x.name}
        </option>
      ))}
    </Select>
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
    <section className={anyEdits ? "max-md:pb-36" : undefined}>
      <SectionHeader
        tabs={tabs}
        action={<div className="max-md:hidden">{filter("w-62")}</div>}
      />
      <div className="flex flex-col gap-4">
        <div className="md:hidden">{filter("w-full")}</div>
        <div className="flex flex-col gap-3 md:flex-row md:items-center">
          <Segmented
            label={p.view}
            options={[
              {
                value: "decide" as const,
                label: fill(p.toDecide, { count: String(lines.length) }),
              },
            ]}
            value="decide"
            onChange={() => undefined}
          />
          {anyEdits && (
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
              <Button
                disabled={chosen.length === 0}
                onClick={() => setDeclining(chosen)}
              >
                {p.decline}
              </Button>
            </div>
          )}
        </div>
        {order.error !== null && (
          <Banner tone="error">{message(order.error)}</Banner>
        )}
        {body}
      </div>
      {anyEdits && (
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
          <Button
            large
            className="w-full"
            disabled={chosen.length === 0}
            onClick={() => setDeclining(chosen)}
          >
            {p.decline}
          </Button>
        </div>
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
