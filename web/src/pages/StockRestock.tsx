import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { X } from "lucide-react";
import { type FormEvent, useId, useState } from "react";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Badge, type BadgeTone } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { named, Select } from "../components/ui/Select";
import { SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useListPlace } from "../lib/listView";
import { decimalOf, quantityOf } from "./Stock";

// Ask to restock (#1033, the restocking feature), built from the mock-ups: the products offered — what is
// available and what is coming together below the minimum — each with what is available, its limits and the
// quantity up to the upper one, in kilograms, litres or pieces. A line is changed or removed, any ingredient
// added, and a comment written; when a request is still open, the form says the lines are added to it. "Ask"
// sends it; the point says what it needs and not from whom. See docs/web/stock.md#ask-to-restock and
// docs/operations/supply/restocking.md#a-restock-request.

type Balance = components["schemas"]["StockBalance"];
type Unit = Balance["base_unit"];
type Offered = components["schemas"]["OfferedRestock"];
type Card = components["schemas"]["StockCard"];
type AskedLine = components["schemas"]["AskedRestockLine"];

/** The unit a quantity is asked in: kilograms and litres for grams and millilitres, pieces as they are. */
const askUnit = { g: "kg", ml: "l", pcs: "pcs" } as const;
const perAskUnit = (unit: Unit) => (unit === "pcs" ? 1 : 1000);

/** A quantity in the base unit as the field shows it, in the unit it is asked in. */
function fieldOf(base: string, unit: Unit): string {
  return String(Number((Number(base) / perAskUnit(unit)).toFixed(3)));
}

/**
 * Whether the point has a request still open for new lines: one whose lines not withdrawn all wait, and
 * there is one. Read from its open and its closed lines.
 */
export function openRequestOf(
  open: readonly AskedLine[],
  closed: readonly AskedLine[],
): boolean {
  const stopped = new Set(
    [...open, ...closed]
      .filter((l) => l.status !== "waiting" && l.status !== "withdrawn")
      .map((l) => l.restock_id),
  );
  return open.some((l) => l.status === "waiting" && !stopped.has(l.restock_id));
}

type Line = { key: number; productId: string; quantity: string };

/** The lines a point asked for: the open ones, or the received, declined and withdrawn ones. */
export function useRestockLines(
  orgId: string,
  pointId: string,
  closed: boolean,
) {
  return useQuery({
    queryKey: [
      "orgs",
      orgId,
      "stock",
      "points",
      pointId,
      "restock-lines",
      closed,
    ],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/restock-lines",
        {
          params: {
            path: { org_id: orgId, point_id: pointId },
            query: { closed },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
}

export function AskToRestockDialog({
  orgId,
  pointId,
  balances,
  onClose,
}: {
  orgId: string;
  pointId: string;
  balances: readonly Balance[];
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const queryClient = useQueryClient();
  const formId = useId();
  const point = { org_id: orgId, point_id: pointId };
  const offer = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", pointId, "restock-offer"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/restock-offer",
        { params: { path: point } },
      );
      return data ?? refused(response, error);
    },
  });
  const directory = useQuery({
    queryKey: ["orgs", orgId, "stock", "directory"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/directory",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const openLines = useRestockLines(orgId, pointId, false);
  const closedLines = useRestockLines(orgId, pointId, true);
  const [rows, setRows] = useState<Line[] | null>(null);
  const [next, setNext] = useState(0);
  const [comment, setComment] = useState("");

  const offered: readonly Offered[] = offer.data ?? [];
  const cards: readonly Card[] = directory.data?.cards ?? [];
  // The offered products fill the form once they are read.
  const shown: Line[] =
    rows ??
    offered.map((o, i) => ({
      key: -1 - i,
      productId: o.product_id,
      quantity: fieldOf(o.quantity, o.base_unit),
    }));
  const update = (change: (all: Line[]) => Line[]) => setRows(change(shown));
  const unitOf = (productId: string): Unit | undefined =>
    cards.find((c) => c.id === productId)?.base_unit ??
    offered.find((o) => o.product_id === productId)?.base_unit;
  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  // What is available and the limits of a product: from the offer, else from the balances.
  const standing = (productId: string, phone: boolean) => {
    const unit = unitOf(productId);
    if (unit === undefined) {
      return "";
    }
    const o = offered.find((x) => x.product_id === productId);
    const b = balances.find((x) => x.product_id === productId);
    const available = quantity(o?.available ?? b?.available ?? "0", unit);
    const limits = o?.limits ?? b?.limits;
    if (limits === undefined) {
      return fill(phone ? t.stock.ask.phoneNoLimits : t.stock.ask.noLimits, {
        available,
      });
    }
    return fill(phone ? t.stock.ask.phoneOfUpTo : t.stock.ask.ofUpTo, {
      available,
      upTo: quantity(limits.up_to, unit),
    });
  };
  const valid =
    shown.length > 0 &&
    shown.every((l) => {
      const q = decimalOf(l.quantity, 3);
      return l.productId !== "" && q !== undefined && q > 0;
    });
  const opened =
    openLines.data !== undefined &&
    closedLines.data !== undefined &&
    openRequestOf(openLines.data, closedLines.data);

  const ask = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/restocks",
        {
          params: { path: point },
          body: {
            lines: shown.map((l) => ({
              product_id: l.productId,
              quantity: l.quantity.trim().replace(",", "."),
              unit: askUnit[unitOf(l.productId) ?? "pcs"],
            })),
            ...(comment.trim() !== "" && { comment: comment.trim() }),
          },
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
  const loading = offer.data === undefined || directory.data === undefined;

  return (
    <Modal
      title={t.stock.ask.title}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {t.stock.ask.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9 max-md:w-full"
            type="submit"
            form={formId}
            disabled={loading || !valid || ask.isPending}
          >
            {t.stock.ask.submit}
          </Button>
        </>
      }
    >
      {offer.isError || directory.isError ? (
        <Banner tone="error">{message(offer.error ?? directory.error)}</Banner>
      ) : loading ? (
        <SkeletonRows rows={4} />
      ) : (
        <form
          id={formId}
          className="flex flex-col gap-5"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            if (valid) {
              ask.mutate();
            }
          }}
        >
          {opened && <Banner tone="info">{t.stock.ask.openNotice}</Banner>}
          <div className="flex flex-col gap-3">
            <div className="grid grid-cols-[1fr_8rem_6rem_1.5rem] gap-3 text-caption max-md:hidden">
              <span className="text-body-strong text-text-primary">
                {t.stock.ask.what}
              </span>
              <span className="text-text-muted">{t.stock.ask.available}</span>
              <span className="text-body-strong text-text-primary">
                {t.stock.ask.howMuch}
              </span>
              <span />
            </div>
            {shown.map((l, i) => {
              const unit = unitOf(l.productId);
              const q = decimalOf(l.quantity, 3);
              const name =
                cards.find((c) => c.id === l.productId)?.name ??
                offered.find((o) => o.product_id === l.productId)?.name ??
                "";
              return (
                <div key={l.key} className="flex flex-col gap-1">
                  <div className="grid grid-cols-[1fr_6rem_1.5rem] items-start gap-3 md:grid-cols-[1fr_8rem_6rem_1.5rem]">
                    <Select
                      aria-label={fill(t.stock.ask.line, { n: String(i + 1) })}
                      placeholder={t.stock.ask.choose}
                      value={l.productId}
                      onChange={(v) =>
                        update((all) =>
                          all.map((x) =>
                            x.key === l.key ? { ...x, productId: v } : x,
                          ),
                        )
                      }
                      search
                      options={named(
                        cards.filter(
                          (c) =>
                            c.id === l.productId ||
                            !shown.some((x) => x.productId === c.id),
                        ),
                      )}
                    />
                    <span className="self-center text-caption text-text-muted max-md:hidden">
                      {standing(l.productId, false)}
                    </span>
                    <div className="flex items-center gap-2">
                      <Input
                        aria-label={fill(t.stock.ask.quantityOf, {
                          name: name === "" ? String(i + 1) : name,
                        })}
                        inputMode="decimal"
                        className="text-right"
                        value={l.quantity}
                        maxLength={20}
                        onChange={(e) =>
                          update((all) =>
                            all.map((x) =>
                              x.key === l.key
                                ? { ...x, quantity: e.target.value }
                                : x,
                            ),
                          )
                        }
                        {...(l.quantity !== "" &&
                          (q === undefined || q <= 0) && {
                            error: t.stock.ask.quantityInvalid,
                          })}
                      />
                      <span className="text-body text-text-secondary">
                        {unit === undefined ? "" : t.stock.ask.units[unit]}
                      </span>
                    </div>
                    <button
                      type="button"
                      aria-label={fill(t.stock.ask.remove, {
                        name: name === "" ? String(i + 1) : name,
                      })}
                      className="mt-2 text-text-muted hover:text-text-primary"
                      onClick={() =>
                        update((all) => all.filter((x) => x.key !== l.key))
                      }
                    >
                      <Icon icon={X} />
                    </button>
                  </div>
                  <span className="text-caption text-text-muted md:hidden">
                    {standing(l.productId, true)}
                  </span>
                </div>
              );
            })}
            <button
              type="button"
              className="self-start text-small text-accent-text"
              onClick={() => {
                update((all) => [
                  ...all,
                  { key: next, productId: "", quantity: "" },
                ]);
                setNext(next + 1);
              }}
            >
              {t.stock.ask.add}
            </button>
          </div>
          <Input
            label={t.stock.ask.comment}
            value={comment}
            maxLength={500}
            onChange={(e) => setComment(e.target.value)}
          />
          <Banner tone="info" title={t.stock.ask.infoTitle}>
            <span>{t.stock.ask.infoText}</span>
          </Banner>
          {ask.error !== null && (
            <Banner tone="error">{message(ask.error)}</Banner>
          )}
        </form>
      )}
    </Modal>
  );
}

/**
 * The Restocking part of a point's Requests (#1034, the restocking feature), built from the mock-ups: the
 * lines the point asked for, with who and when, the quantity and the status — Waiting, Requested from a point
 * with how far it has got, Ordered, Declined with the reason; Withdraw at a waiting line and Receive at an
 * ordered one, with point.stock.edit. Received, declined and withdrawn lines stand behind the switch of the
 * requests below. At the top while there is anything. See docs/web/stock.md#requests.
 */
export function RestockingOfPoint({
  orgId,
  pointId,
  closed,
  edits,
  onReceive,
}: {
  orgId: string;
  pointId: string;
  // The switch of the requests below: the received, declined and withdrawn lines instead of the open ones.
  closed: boolean;
  edits: boolean;
  // Receive at an ordered line opens a supply of its product.
  onReceive: (line: AskedLine) => void;
}) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const queryClient = useQueryClient();
  const lines = useRestockLines(orgId, pointId, closed);
  // Its block, which scrolls on a desktop beside the requests' own.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(lines.data !== undefined, block, "#restocking");
  const [asking, setAsking] = useState(false);
  const withdraw = useMutation({
    mutationFn: async (line: AskedLine) => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/restock-lines/{line_id}/withdraw",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, line_id: line.id },
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "stock", "points", pointId],
      });
    },
  });
  const all = lines.data ?? [];
  if (all.length === 0) {
    return null;
  }
  // What was asked: a corrected quantity is Purchasing's, what the point asked stays.
  const quantity = (l: AskedLine) =>
    quantityOf(l.quantity, l.base_unit, t, language, locale);
  const shortDay = (at: string) =>
    new Intl.DateTimeFormat(locale, { day: "numeric", month: "short" }).format(
      new Date(at),
    );
  const s = t.stock.restocking;
  // How far a requested line has got, read from its request, its order and that order's shipment.
  // On a phone the card's line already names the point: the badge says how far it has got.
  const status = (l: AskedLine, phone = false) => {
    if (l.status === "requested" && l.request !== undefined) {
      const r = l.request;
      const [tone, state]: [BadgeTone, string] =
        r.shipment_status !== undefined
          ? ["info", t.stock.requests.shipmentStatuses[r.shipment_status]]
          : r.status === "accepted" &&
              (r.order_status === "open" || r.order_status === "assembled")
            ? ["positive", t.stock.requests.beingMade]
            : [REQUEST_TONES[r.status], t.stock.requests.statuses[r.status]];
      return (
        <Badge tone={tone}>
          {phone ? state : fill(s.fromPoint, { point: r.point_name, state })}
        </Badge>
      );
    }
    return <Badge tone={LINE_TONES[l.status]}>{s.statuses[l.status]}</Badge>;
  };
  const steps = (l: AskedLine) =>
    !edits ? null : l.status === "waiting" ? (
      <button
        type="button"
        className="text-small text-accent-text hover:underline disabled:text-text-muted"
        disabled={withdraw.isPending}
        onClick={() => withdraw.mutate(l)}
      >
        {s.withdraw}
      </button>
    ) : l.status === "ordered" ? (
      <button
        type="button"
        className="text-small text-accent-text hover:underline"
        onClick={() => onReceive(l)}
      >
        {s.receive}
      </button>
    ) : null;
  const reason = (l: AskedLine) =>
    l.reason === undefined ? null : (
      <span className="text-caption text-text-muted">
        {fill(l.status === "declined" ? s.reason : s.cameBack, {
          reason: l.reason,
        })}
      </span>
    );

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-h3 text-text-primary">{s.title}</h2>
        {edits && !closed && (
          <>
            <Button className="max-md:hidden" onClick={() => setAsking(true)}>
              {t.stock.ask.open}
            </Button>
            <button
              type="button"
              className="text-small text-accent-text md:hidden"
              onClick={() => setAsking(true)}
            >
              {t.stock.ask.open}
            </button>
          </>
        )}
      </div>
      {withdraw.error !== null && (
        <Banner tone="error">{message(withdraw.error)}</Banner>
      )}
      <div className="max-md:hidden">
        <Table
          scrolls
          onBlock={setBlock}
          columns={[
            { label: s.product },
            { label: s.asked, align: "right" },
            { label: s.whenWho },
            { label: s.status },
            { label: "", align: "right" },
          ]}
        >
          {all.map((l) => (
            <TableRow key={l.id}>
              <TableCell>
                <span className="flex flex-col">
                  <span>{l.product_name}</span>
                  {reason(l)}
                </span>
              </TableCell>
              <TableCell align="right">{quantity(l)}</TableCell>
              <TableCell>
                {fill(s.whenWhoLine, {
                  day: shortDay(l.asked_at),
                  who: l.asked_by_name,
                })}
              </TableCell>
              <TableCell>{status(l)}</TableCell>
              <TableCell align="right">{steps(l)}</TableCell>
            </TableRow>
          ))}
        </Table>
      </div>
      <ul className="flex flex-col gap-3 md:hidden">
        {all.map((l) => (
          <li
            key={l.id}
            className="flex flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4"
          >
            <span className="flex items-center justify-between gap-3">
              <span className="text-body-strong text-text-primary">
                {l.product_name}
              </span>
              {status(l, true)}
            </span>
            <span className="text-caption text-text-muted">
              {l.status === "requested" && l.request !== undefined
                ? fill(s.phoneFrom, {
                    quantity: quantity(l),
                    point: l.request.point_name,
                  })
                : fill(s.phoneLine, {
                    quantity: quantity(l),
                    day: shortDay(l.asked_at),
                    who: l.asked_by_name,
                  })}
            </span>
            {reason(l)}
            {steps(l)}
          </li>
        ))}
      </ul>
      <p className="text-caption text-text-muted max-md:hidden">
        {t.stock.ask.infoText}
      </p>
      {asking && (
        <AskToRestockDialog
          orgId={orgId}
          pointId={pointId}
          balances={[]}
          onClose={() => setAsking(false)}
        />
      )}
    </div>
  );
}

export const LINE_TONES: Record<AskedLine["status"], BadgeTone> = {
  waiting: "neutral",
  requested: "positive",
  ordered: "info",
  received: "positive",
  declined: "danger",
  withdrawn: "neutral",
};

export const REQUEST_TONES: Record<
  NonNullable<AskedLine["request"]>["status"],
  BadgeTone
> = {
  new: "info",
  accepted: "positive",
  declined: "danger",
  cancelled: "neutral",
};
