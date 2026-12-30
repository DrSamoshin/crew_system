import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { X } from "lucide-react";
import { type FormEvent, useId, useState } from "react";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { Select } from "../components/ui/Select";
import { SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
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
                      onChange={(e) =>
                        update((all) =>
                          all.map((x) =>
                            x.key === l.key
                              ? { ...x, productId: e.target.value }
                              : x,
                          ),
                        )
                      }
                    >
                      {cards
                        .filter(
                          (c) =>
                            c.id === l.productId ||
                            !shown.some((x) => x.productId === c.id),
                        )
                        .map((c) => (
                          <option key={c.id} value={c.id}>
                            {c.name}
                          </option>
                        ))}
                    </Select>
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
