import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useId, useState } from "react";

import type { components } from "../api/schema";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import { explain, message, refused } from "../lib/errors";
import { formatDate } from "../lib/format";
import { fill, useLocale, useT } from "../lib/language";
import { useMoney } from "../lib/money";
import type { ProductCard } from "./CatalogueCard";

// The Prices part of a card (the catalogue feature), from the mock-ups: a row for each point the
// reader sees prices at — what the card costs the point and its production price with the minutes
// and the hour of the point, or why there is none, then the internal and the external price with
// their markups — and, with point.prices.edit there, Change, which opens that point's prices. A
// change is a new row from the point's today; the earlier rows are listed in the dialog. The
// figures are the server's. With catalogue_card_clear the internal price is shown only where there
// can be one, or while one that outlived its recipe is in force, which Change only ends (#1249).
// See docs/web/catalogue.md#a-card and docs/operations/catalog/pricing.md.

type PointFigures = ProductCard["points"][number];
type Kind = components["schemas"]["PriceRow"]["kind"];
type PriceRow = components["schemas"]["PriceRow"];

/** The kinds of a price a card may have: external with the Product mark, internal with the Ingredient mark and a recipe. */
export function kindsOf(card: ProductCard): Kind[] {
  const out: Kind[] = [];
  if (card.product.ingredient && card.recipe !== undefined) {
    out.push("internal");
  }
  if (card.product.product) {
    out.push("external");
  }
  return out;
}

/** Whether an internal price in force outlived the recipe it was set with: it may only be ended. */
export function outlived(
  card: ProductCard,
  internalPrice: string | undefined,
): boolean {
  return internalPrice !== undefined && !kindsOf(card).includes("internal");
}

/** A price as typed: empty, or zero or more with up to two decimals, a comma taken for the point. */
export function priceOf(typed: string): string | undefined {
  const v = typed.trim().replace(",", ".");
  if (v === "") {
    return "";
  }
  return /^\d{1,8}(\.\d{1,2})?$/.test(v) ? Number(v).toFixed(2) : undefined;
}

/** The markup of a price over a base in whole percent, half up; none over a base of zero. */
export function markupOf(
  price: string,
  base: string | undefined,
): number | undefined {
  const b = Number(base);
  if (base === undefined || !(b > 0) || price === "") {
    return undefined;
  }
  return Math.round((Number(price) / b - 1) * 100);
}

/** A markup with its sign: `+12`, `-5`, `0`. */
function signed(n: number | string): string {
  return Number(n) > 0 ? `+${Number(n)}` : String(Number(n));
}

/** What a markup goes over at a point: the production price, else the material cost, else what it costs the point. */
function baseOf(f: PointFigures): {
  base?: string;
  over: "production" | "material" | "cost";
} {
  if (f.production_price !== undefined) {
    return { base: f.production_price, over: "production" };
  }
  if (f.material_cost !== undefined) {
    return { base: f.material_cost, over: "material" };
  }
  return f.costs_point === undefined
    ? { over: "cost" }
    : { base: f.costs_point, over: "cost" };
}

/** Which prices a point misses: the ingredients with no price there, named. */
function noPriceOf(f: PointFigures, t: Dictionary): string {
  return f.missing_prices.length === 0
    ? t.catalogue.prices.missing.prices
    : fill(t.catalogue.prices.noPrice, {
        names: f.missing_prices.map((m) => m.name).join(", "),
      });
}

/** Why a point has no production price: every reason the server names, the missing prices named. */
export function missingOf(f: PointFigures, t: Dictionary): string {
  if (f.production_missing.length === 0) {
    return "—";
  }
  return f.production_missing
    .map((r) =>
      r === "prices" ? noPriceOf(f, t) : t.catalogue.prices.missing[r],
    )
    .join(" · ");
}

/**
 * The Prices part: shown while the reader sees prices at some point. `editsAt` says where the
 * reader holds point.prices.edit; `clear` is the catalogue_card_clear feature.
 */
export function CardPrices({
  orgId,
  card,
  editsAt,
  clear = false,
}: {
  orgId: string;
  card: ProductCard;
  editsAt: (pointId: string) => boolean;
  clear?: boolean;
}) {
  const t = useT();
  const money = useMoney();
  const [open, setOpen] = useState<PointFigures | null>(null);
  const kinds = kindsOf(card);
  const showsInternal =
    !clear ||
    kinds.includes("internal") ||
    card.points.some((f) => outlived(card, f.internal_price));
  const changes = (f: PointFigures) =>
    editsAt(f.point_id) &&
    (kinds.length > 0 || (clear && outlived(card, f.internal_price)));
  const empty = (kind: Kind) =>
    !kinds.includes(kind)
      ? "—"
      : kind === "external"
        ? t.catalogue.prices.notSold
        : t.catalogue.prices.atCost;
  const markup = (m: string | undefined) =>
    m === undefined ? "" : fill(t.catalogue.prices.markupOf, { n: signed(m) });
  const minutes = (f: PointFigures) =>
    f.minutes === undefined || f.hour === undefined
      ? undefined
      : fill(t.catalogue.prices.minutesAtHour, {
          minutes: String(Number(f.minutes)),
          hour: money(f.hour),
        });
  const production = (f: PointFigures): ReactNode =>
    f.production_price === undefined ? (
      <span className="text-caption text-text-muted">{missingOf(f, t)}</span>
    ) : (
      <span className="flex flex-col items-end">
        <span>{f.production_price}</span>
        <span className="text-caption text-text-muted">{minutes(f)}</span>
      </span>
    );
  const price = (p: string | undefined, kind: Kind): ReactNode =>
    p ?? <span className="text-caption text-text-muted">{empty(kind)}</span>;

  return (
    <section
      aria-label={t.catalogue.prices.title}
      className="flex flex-col gap-4"
    >
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <h2 className="text-h2 text-text-primary">
          {t.catalogue.prices.title}
        </h2>
        {showsInternal && (
          <p className="text-caption text-text-muted max-md:hidden">
            {t.catalogue.prices.markupNote}
          </p>
        )}
      </div>
      <div className="max-md:hidden">
        <Table
          columns={[
            { label: t.catalogue.prices.point },
            { label: t.catalogue.prices.costsPoint, align: "right" },
            { label: t.catalogue.prices.productionPrice, align: "right" },
            ...(showsInternal
              ? ([
                  { label: t.catalogue.prices.internal, align: "right" },
                  { label: t.catalogue.prices.markup, align: "right" },
                ] as const)
              : []),
            { label: t.catalogue.prices.external, align: "right" },
            { label: t.catalogue.prices.markup, align: "right" },
            { label: "" },
          ]}
        >
          {card.points.map((f) => (
            <TableRow key={f.point_id}>
              <TableCell>{f.point_name}</TableCell>
              <TableCell align="right">{f.costs_point ?? "—"}</TableCell>
              <TableCell align="right">{production(f)}</TableCell>
              {showsInternal && (
                <>
                  <TableCell align="right">
                    {price(f.internal_price, "internal")}
                  </TableCell>
                  <TableCell align="right">
                    {markup(f.internal_markup)}
                  </TableCell>
                </>
              )}
              <TableCell align="right">
                {price(f.external_price, "external")}
              </TableCell>
              <TableCell align="right">{markup(f.external_markup)}</TableCell>
              <TableCell align="right">
                {changes(f) && (
                  <button
                    type="button"
                    aria-label={fill(t.catalogue.prices.changeAt, {
                      point: f.point_name,
                    })}
                    className="text-body text-accent-text hover:underline"
                    onClick={() => setOpen(f)}
                  >
                    {t.catalogue.prices.change}
                  </button>
                )}
              </TableCell>
            </TableRow>
          ))}
        </Table>
      </div>
      <ul className="flex flex-col gap-3 md:hidden">
        {card.points.map((f) => {
          const { base, over } = baseOf(f);
          const baseLabel =
            base === undefined
              ? ""
              : over === "production"
                ? fill(t.catalogue.prices.production, { price: base })
                : fill(t.catalogue.prices.cost, { price: base });
          const lines = (["internal", "external"] as const).filter(
            (k) =>
              (k === "internal" ? f.internal_price : f.external_price) !==
              undefined,
          );
          const body = (
            <>
              <span className="text-body-strong text-text-primary">
                {f.point_name}
              </span>
              <span className="flex justify-between gap-3 text-caption text-text-muted">
                <span>{t.catalogue.prices.productionPrice}</span>
                <span>
                  {f.production_price === undefined
                    ? missingOf(f, t)
                    : `${money(f.production_price)} · ${minutes(f) ?? ""}`}
                </span>
              </span>
              {lines.length === 0 && (!clear || kinds.length > 0) && (
                <span className="text-caption text-text-muted">
                  {kinds.includes("external")
                    ? t.catalogue.prices.notSold
                    : t.catalogue.prices.atCost}
                </span>
              )}
              {lines.map((k) => {
                const p =
                  k === "internal" ? f.internal_price : f.external_price;
                const m =
                  k === "internal" ? f.internal_markup : f.external_markup;
                return (
                  <span key={k} className="flex flex-col gap-0.5">
                    <span className="flex justify-between gap-3">
                      <span className="text-caption text-text-muted">
                        {t.catalogue.prices[k]}
                      </span>
                      <span className="text-body-strong text-text-primary">
                        {money(p)}
                      </span>
                    </span>
                    {baseLabel !== "" && m !== undefined && (
                      <span className="text-right text-caption text-text-muted">
                        {`${baseLabel} · ${markup(m)}`}
                      </span>
                    )}
                  </span>
                );
              })}
            </>
          );
          return (
            <li key={f.point_id}>
              {changes(f) ? (
                <button
                  type="button"
                  aria-label={fill(t.catalogue.prices.changeAt, {
                    point: f.point_name,
                  })}
                  onClick={() => setOpen(f)}
                  className="flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4 text-left hover:bg-bg-subtle"
                >
                  {body}
                </button>
              ) : (
                <div className="flex flex-col gap-1 rounded-card border border-border-default p-4">
                  {body}
                </div>
              )}
            </li>
          );
        })}
      </ul>
      {showsInternal && (
        <>
          <p className="text-caption text-text-muted max-md:hidden">
            {t.catalogue.prices.footNote}
          </p>
          <p className="text-caption text-text-muted md:hidden">
            {t.catalogue.prices.phoneNote}
          </p>
        </>
      )}
      {open !== null && (
        <PriceDialog
          orgId={orgId}
          card={card}
          point={open}
          clear={clear}
          onClose={() => setOpen(null)}
        />
      )}
    </section>
  );
}

/**
 * The prices of a card at one point: what one costs and the production price there, a field for
 * each kind the card may have with its markup as it is typed, from today in the point's timezone,
 * and the earlier rows of each kind. Saving writes each changed kind; an empty one is not sold here,
 * or ships at cost. With `clear`, an internal price that outlived its recipe stands locked with a
 * button that ends it.
 */
export function PriceDialog({
  orgId,
  card,
  point,
  clear = false,
  onClose,
}: {
  orgId: string;
  card: ProductCard;
  point: PointFigures;
  clear?: boolean;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const money = useMoney();
  const formId = useId();
  const queryClient = useQueryClient();
  const p = card.product;
  const prices = useQuery({
    queryKey: ["orgs", orgId, "products", p.id, "prices", point.point_id],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/products/{product_id}/prices/{point_id}",
        {
          params: {
            path: { org_id: orgId, product_id: p.id, point_id: point.point_id },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const onlyEnds = clear && outlived(card, prices.data?.internal?.price);
  const kinds: Kind[] = onlyEnds
    ? ["internal", ...kindsOf(card)]
    : kindsOf(card);
  const [typed, setTyped] = useState<Partial<Record<Kind, string>>>({});
  const current = (k: Kind) =>
    (k === "internal" ? prices.data?.internal : prices.data?.external)?.price ??
    "";
  const value = (k: Kind) => typed[k] ?? current(k);
  const changed = kinds.filter((k) => {
    const v = priceOf(value(k));
    return v !== undefined && v !== current(k);
  });
  const valid = kinds.every((k) => priceOf(value(k)) !== undefined);
  const save = useMutation({
    mutationFn: async () => {
      for (const kind of changed) {
        const v = priceOf(value(kind)) ?? "";
        const { data, error, response } = await client.PUT(
          "/v1/orgs/{org_id}/products/{product_id}/prices/{point_id}",
          {
            params: {
              path: {
                org_id: orgId,
                product_id: p.id,
                point_id: point.point_id,
              },
            },
            body: v === "" ? { kind } : { kind, price: v },
          },
        );
        if (data === undefined) {
          refused(response, error);
        }
      }
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "products"],
      });
      onClose();
    },
    // A kind saved before another was refused is read again, so it is not sent twice.
    onError: () => void prices.refetch(),
  });

  const { base, over } = baseOf(point);
  const hint = (k: Kind) => {
    const v = priceOf(value(k));
    if (v === undefined) {
      return undefined;
    }
    if (v === "") {
      return k === "external"
        ? t.catalogue.prices.emptyExternal
        : t.catalogue.prices.emptyInternal;
    }
    const m = markupOf(v, base);
    if (m === undefined) {
      return undefined;
    }
    const text =
      over === "production"
        ? t.catalogue.prices.overProduction
        : over === "material"
          ? t.catalogue.prices.overMaterial
          : t.catalogue.prices.overCost;
    return fill(text, { n: signed(m) });
  };
  const today =
    prices.data === undefined
      ? ""
      : formatDate(new Date(`${prices.data.today}T00:00:00Z`), locale, "UTC");
  const before = (k: Kind): PriceRow[] =>
    (prices.data?.history ?? []).filter(
      (r) => r.kind === k && r.starts_on !== prices.data?.today,
    );

  return (
    <Modal
      title={fill(t.catalogue.prices.dialogTitle, { point: point.point_name })}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {t.catalogue.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            type="submit"
            form={formId}
            disabled={
              save.isPending ||
              prices.data === undefined ||
              !valid ||
              changed.length === 0
            }
          >
            {t.catalogue.prices.save}
          </Button>
        </>
      }
    >
      {prices.isError ? (
        <Banner tone="error">{t.catalogue.prices.loadFailed}</Banner>
      ) : prices.data === undefined ? (
        <SkeletonRows rows={4} />
      ) : (
        <form
          id={formId}
          className="flex flex-col gap-5"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <div className="flex flex-col gap-2">
            <span className="text-body-strong text-text-primary">
              {fill(t.catalogue.prices.onePiece, {
                name: p.name,
                one: t.catalogue.card.one[p.base_unit],
              })}
            </span>
            <div className="grid grid-cols-2 gap-4 rounded-small-card border border-border-default bg-bg-subtle p-4 max-md:hidden">
              <span className="flex flex-col gap-0.5">
                <span className="text-caption text-text-muted">
                  {t.catalogue.prices.materialCost}
                </span>
                <span className="text-body-strong text-text-primary">
                  {point.material_cost === undefined
                    ? point.missing_prices.length > 0
                      ? noPriceOf(point, t)
                      : "—"
                    : money(point.material_cost)}
                </span>
              </span>
              <span className="flex flex-col gap-0.5">
                <span className="text-caption text-text-muted">
                  {t.catalogue.prices.productionShort}
                </span>
                <span className="text-body-strong text-text-primary">
                  {point.production_price === undefined
                    ? missingOf(point, t)
                    : money(point.production_price)}
                </span>
              </span>
            </div>
            <span className="text-caption text-text-muted md:hidden">
              {fill(t.catalogue.prices.figuresLine, {
                cost:
                  point.material_cost === undefined
                    ? "—"
                    : money(point.material_cost),
                price:
                  point.production_price === undefined
                    ? missingOf(point, t)
                    : money(point.production_price),
              })}
            </span>
          </div>
          <div className="grid gap-4 md:grid-cols-2">
            {kinds.map((k) => {
              const v = priceOf(value(k));
              const h = hint(k);
              if (k === "internal" && onlyEnds) {
                const ends = v === "";
                return (
                  <div key={k} className="flex flex-col items-start gap-2">
                    <Input
                      className="w-full"
                      label={t.catalogue.prices.internal}
                      placeholder={t.catalogue.prices.atCostPlaceholder}
                      value={value(k)}
                      hint={
                        ends
                          ? t.catalogue.prices.emptyInternal
                          : t.catalogue.prices.onlyEnds
                      }
                      locked
                    />
                    <Button
                      onClick={() => {
                        setTyped({
                          ...typed,
                          internal: ends ? current(k) : "",
                        });
                        save.reset();
                      }}
                    >
                      {ends
                        ? t.catalogue.prices.keepInternal
                        : t.catalogue.prices.endInternal}
                    </Button>
                  </div>
                );
              }
              return (
                <Input
                  key={k}
                  label={t.catalogue.prices[k]}
                  inputMode="decimal"
                  placeholder={
                    k === "external"
                      ? t.catalogue.prices.notSoldPlaceholder
                      : t.catalogue.prices.atCostPlaceholder
                  }
                  value={value(k)}
                  onChange={(e) => {
                    setTyped({ ...typed, [k]: e.target.value });
                    save.reset();
                  }}
                  {...(v === undefined
                    ? { error: explain({ code: "price_amount" }) }
                    : h !== undefined && { hint: h })}
                />
              );
            })}
          </div>
          <Banner
            tone="info"
            title={fill(t.catalogue.prices.inForce, { date: today })}
          >
            {t.catalogue.prices.keep}
          </Banner>
          {kinds.map((k) => {
            const rows = before(k);
            if (rows.length === 0) {
              return null;
            }
            return (
              <section key={k} className="flex flex-col gap-2">
                <h3 className="text-body-strong text-text-primary">
                  {t.catalogue.prices.before[k]}
                </h3>
                <Table
                  columns={[
                    { label: t.catalogue.prices.from },
                    { label: t.catalogue.prices.price, align: "right" },
                  ]}
                >
                  {rows.map((r) => (
                    <TableRow key={`${r.kind}-${r.starts_on}`}>
                      <TableCell>
                        {formatDate(
                          new Date(`${r.starts_on}T00:00:00Z`),
                          locale,
                          "UTC",
                        )}
                      </TableCell>
                      <TableCell align="right">
                        {r.price === undefined
                          ? t.catalogue.prices.none
                          : money(r.price)}
                      </TableCell>
                    </TableRow>
                  ))}
                </Table>
              </section>
            );
          })}
          {save.error !== null && (
            <Banner tone="error">{message(save.error)}</Banner>
          )}
        </form>
      )}
    </Modal>
  );
}
