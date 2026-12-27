import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, X } from "lucide-react";
import { type FormEvent, useId, useState } from "react";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { Select } from "../components/ui/Select";
import { client } from "../lib/client";
import { fill, useT } from "../lib/language";
import { useMoney } from "../lib/money";
import type { ProductCard } from "./CatalogueCard";
import { message, refused } from "../lib/errors";

// The recipe dialog of a card (the catalogue feature), a page on a phone, from the mock-ups: the
// quantity it is for, the minutes it takes from start to end, then ingredients with a quantity and a
// unit of entry. The material cost of one at the chosen point, and the production price there, are
// recalculated as it is typed from the prices the card answered; an ingredient the saved recipe did
// not have is priced once it is saved. It applies from now. See docs/web/catalogue.md#the-recipe and
// docs/operations/catalog/recipes.md.

type Unit = ProductCard["product"]["base_unit"];
type EntryUnit = components["schemas"]["RecipeLineDraft"]["unit"];
type PointFigures = components["schemas"]["PointFigures"];

/** A row of the dialog: the ingredient chosen, its quantity as typed and its unit of entry. */
interface Row {
  key: number;
  input: string;
  quantity: string;
  unit: EntryUnit;
}

/** The units an ingredient is entered in: its own, or kg for grams and l for millilitres. */
export function entryUnits(base: Unit): EntryUnit[] {
  if (base === "g") {
    return ["kg", "g"];
  }
  return base === "ml" ? ["l", "ml"] : ["pcs"];
}

/** A base unit per a unit of entry: 1000 for kg and l. */
function factorOf(unit: EntryUnit): number {
  return unit === "kg" || unit === "l" ? 1000 : 1;
}

/** A base unit per the unit a price is said in: 1000 for grams and millilitres. */
function priceFactor(base: Unit): number {
  return base === "pcs" ? 1 : 1000;
}

/** A number as typed, a comma taken for the point; NaN when it is not one. */
export function parse(s: string): number {
  const v = s.trim().replace(",", ".");
  return v === "" || !/^\d*\.?\d*$/.test(v) ? Number.NaN : Number(v);
}

/** A quantity in a base unit as the dialog first shows it: from 1000 in kg or l. */
function rowOf(key: number, input: string, quantity: string, base: Unit): Row {
  const n = Number(quantity);
  const [big, small] = entryUnits(base);
  // In kg or l only while that fits the four decimals a quantity is entered with.
  if (
    base !== "pcs" &&
    n >= 1000 &&
    Number.isInteger(Math.round(n * 1e6) / 1e5)
  ) {
    return { key, input, quantity: String(n / 1000), unit: big ?? "kg" };
  }
  return { key, input, quantity: String(n), unit: small ?? big ?? "pcs" };
}

/**
 * The material cost of one kilogram, litre or piece, and the production price, from the rows as
 * typed: each ingredient at the price the card answered for it, per its base unit. `later` names the
 * ingredients the saved recipe did not have, `missing` those without a price at the point.
 */
export function preview(
  rows: { input: string; quantity: string; unit: EntryUnit }[],
  yieldTyped: string,
  minutesTyped: string,
  base: Unit,
  known: Map<string, { name: string; base: Unit; price?: string }>,
  names: Map<string, string>,
  hour?: string,
): { cost?: number; production?: number; missing: string[]; later: string[] } {
  const amount = parse(yieldTyped);
  const missing: string[] = [];
  const later: string[] = [];
  let total = 0;
  for (const r of rows) {
    if (r.input === "") {
      continue;
    }
    const line = known.get(r.input);
    if (line === undefined) {
      later.push(names.get(r.input) ?? "");
      continue;
    }
    if (line.price === undefined) {
      missing.push(line.name);
      continue;
    }
    const q = parse(r.quantity);
    if (Number.isNaN(q)) {
      continue;
    }
    total +=
      q * factorOf(r.unit) * (Number(line.price) / priceFactor(line.base));
  }
  if (!(amount > 0) || missing.length > 0 || later.length > 0) {
    return { missing, later };
  }
  const cost = (total / amount) * priceFactor(base);
  const minutes = parse(minutesTyped);
  if (hour === undefined || Number.isNaN(minutes)) {
    return { cost, missing, later };
  }
  const production =
    cost + ((minutes / amount) * priceFactor(base) * Number(hour)) / 60;
  return { cost, production, missing, later };
}

export function RecipeDialog({
  orgId,
  card,
  point,
  onClose,
}: {
  orgId: string;
  card: ProductCard;
  // The point the card's recipe is priced at, with its hour; none without prices.view.
  point: PointFigures | undefined;
  onClose: () => void;
}) {
  const t = useT();
  const money = useMoney();
  const formId = useId();
  const queryClient = useQueryClient();
  const p = card.product;
  const lines = card.recipe?.lines ?? [];
  const [amount, setAmount] = useState(
    p.recipe_yield === undefined ? "" : String(Number(p.recipe_yield)),
  );
  const [minutes, setMinutes] = useState(
    card.recipe_minutes === undefined
      ? ""
      : String(Number(card.recipe_minutes)),
  );
  const [rows, setRows] = useState<Row[]>(() =>
    lines.length === 0
      ? [{ key: 0, input: "", quantity: "", unit: "g" }]
      : lines.map((l, i) =>
          rowOf(i, l.input_product_id, l.quantity, l.base_unit),
        ),
  );
  const [next, setNext] = useState(rows.length);

  const ingredients = useQuery({
    queryKey: ["orgs", orgId, "products", { kind: "ingredients" }],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/products",
        {
          params: {
            path: { org_id: orgId },
            query: { kind: "ingredients" },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const offered = (ingredients.data ?? []).filter((c) => c.id !== p.id);
  const baseOf = new Map<string, Unit>(offered.map((c) => [c.id, c.base_unit]));
  const names = new Map<string, string>(offered.map((c) => [c.id, c.name]));
  for (const l of lines) {
    baseOf.set(l.input_product_id, l.base_unit);
    names.set(l.input_product_id, l.input_name);
  }
  // The prices the card answered for its lines at the point.
  const known = new Map(
    point === undefined
      ? []
      : lines.map((l) => [
          l.input_product_id,
          {
            name: l.input_name,
            base: l.base_unit,
            ...(l.price !== undefined && { price: l.price }),
          },
        ]),
  );

  const save = useMutation({
    mutationFn: async () => {
      const body = {
        yield: amount.trim().replace(",", "."),
        ...(minutes.trim() !== "" && {
          minutes: minutes.trim().replace(",", "."),
        }),
        lines: rows
          .filter((r) => r.input !== "")
          .map((r) => ({
            input_product_id: r.input,
            quantity: r.quantity.trim().replace(",", "."),
            unit: r.unit,
          })),
      };
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/products/{product_id}/recipe",
        { params: { path: { org_id: orgId, product_id: p.id } }, body },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "products"],
      });
      onClose();
    },
  });

  const set = (key: number, change: Partial<Row>) => {
    setRows(rows.map((r) => (r.key === key ? { ...r, ...change } : r)));
    save.reset();
  };
  const chosen = rows.filter((r) => r.input !== "");
  // Removing every line would remove the recipe, which ends the internal price: not done here.
  const ready =
    parse(amount) > 0 &&
    chosen.length > 0 &&
    chosen.every((r) => parse(r.quantity) > 0) &&
    (minutes.trim() === "" || !Number.isNaN(parse(minutes)));
  const figures = preview(
    rows,
    amount,
    minutes,
    p.base_unit,
    known,
    names,
    point?.hour,
  );
  const one = t.catalogue.card.one[p.base_unit];
  const unitLabel = t.catalogue.card.entry[p.base_unit];
  const yieldLabel = fill(t.catalogue.card.forYield, {
    amount: `${amount.trim() === "" ? "…" : amount.trim()} ${unitLabel}`,
  });

  let previewTitle: string | undefined;
  if (point !== undefined) {
    if (figures.missing.length > 0) {
      previewTitle = fill(t.catalogue.card.previewMissing, {
        point: point.point_name,
        names: figures.missing.join(", "),
      });
    } else if (figures.later.length > 0) {
      previewTitle = fill(t.catalogue.card.previewLater, {
        names: figures.later.join(", "),
      });
    } else if (figures.cost !== undefined) {
      previewTitle =
        fill(t.catalogue.card.preview, {
          one,
          point: point.point_name,
          cost: money(figures.cost.toFixed(2)),
        }) +
        (figures.production === undefined
          ? ""
          : fill(t.catalogue.card.previewProduction, {
              price: money(figures.production.toFixed(2)),
            }));
    }
  }

  return (
    <Modal
      title={fill(t.catalogue.card.dialogTitle, { name: p.name })}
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
            disabled={save.isPending || !ready}
          >
            {t.catalogue.card.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-5"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <div className="grid grid-cols-2 items-end gap-4 md:grid-cols-[1fr_1fr_auto]">
          <div className="relative">
            <Input
              label={t.catalogue.card.recipeIsFor}
              inputMode="decimal"
              value={amount}
              required
              onChange={(e) => {
                setAmount(e.target.value);
                save.reset();
              }}
            />
            <span className="pointer-events-none absolute right-3 bottom-2.5 text-body text-text-muted">
              {unitLabel}
            </span>
          </div>
          <div className="relative">
            <Input
              label={t.catalogue.card.takes}
              inputMode="decimal"
              value={minutes}
              onChange={(e) => {
                setMinutes(e.target.value);
                save.reset();
              }}
            />
            <span className="pointer-events-none absolute right-3 bottom-2.5 text-body text-text-muted">
              {t.catalogue.card.min}
            </span>
          </div>
          <p className="pb-2.5 text-caption text-text-muted max-md:hidden">
            {t.catalogue.card.ovenIncluded}
          </p>
        </div>
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-2 flex w-full text-body-strong text-text-primary">
            <span className="flex-1">{t.catalogue.card.ingredients}</span>
            <span className="w-55 max-md:hidden">{yieldLabel}</span>
          </legend>
          {rows.map((r) => {
            const base = baseOf.get(r.input) ?? "g";
            const units = entryUnits(base);
            const name = names.get(r.input) ?? t.catalogue.card.anIngredient;
            return (
              <div key={r.key} className="flex items-center gap-2">
                <Select
                  aria-label={t.catalogue.card.ingredient}
                  className="min-w-0 flex-1"
                  placeholder={t.catalogue.card.chooseIngredient}
                  value={r.input}
                  onChange={(e) => {
                    const input = e.target.value;
                    const b = baseOf.get(input) ?? "g";
                    const [first] = entryUnits(b);
                    set(r.key, {
                      input,
                      unit: entryUnits(b).includes(r.unit)
                        ? r.unit
                        : (first ?? "g"),
                    });
                  }}
                >
                  {offered
                    .filter(
                      (c) =>
                        c.id === r.input || !rows.some((o) => o.input === c.id),
                    )
                    .map((c) => (
                      <option key={c.id} value={c.id}>
                        {c.name}
                      </option>
                    ))}
                  {r.input !== "" && !offered.some((c) => c.id === r.input) && (
                    <option value={r.input}>{name}</option>
                  )}
                </Select>
                <Input
                  aria-label={fill(t.catalogue.card.quantity, { name })}
                  className="w-23"
                  inputMode="decimal"
                  value={r.quantity}
                  onChange={(e) => set(r.key, { quantity: e.target.value })}
                />
                {units.length > 1 ? (
                  <Select
                    aria-label={fill(t.catalogue.card.unitOf, { name })}
                    className="w-17"
                    value={r.unit}
                    onChange={(e) =>
                      set(r.key, { unit: e.target.value as EntryUnit })
                    }
                  >
                    {units.map((u) => (
                      <option key={u} value={u}>
                        {t.catalogue.card.entry[u]}
                      </option>
                    ))}
                  </Select>
                ) : (
                  <span className="w-17 px-3 text-body text-text-muted">
                    {t.catalogue.card.entry.pcs}
                  </span>
                )}
                <button
                  type="button"
                  onClick={() => {
                    setRows(rows.filter((o) => o.key !== r.key));
                    save.reset();
                  }}
                  className="rounded-control p-1 text-text-muted hover:bg-bg-muted"
                >
                  <Icon
                    icon={X}
                    label={fill(t.catalogue.card.remove, { name })}
                  />
                </button>
              </div>
            );
          })}
          <button
            type="button"
            className="inline-flex items-center gap-1 self-start text-body text-accent-text"
            onClick={() => {
              setRows([
                ...rows,
                { key: next, input: "", quantity: "", unit: "g" },
              ]);
              setNext(next + 1);
            }}
          >
            <Icon icon={Plus} />
            {t.catalogue.card.addIngredient}
          </button>
        </fieldset>
        <Banner
          tone="info"
          {...(previewTitle !== undefined && { title: previewTitle })}
        >
          {t.catalogue.card.appliesFromNow}
        </Banner>
        {save.error !== null && (
          <Banner tone="error">{message(save.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}
