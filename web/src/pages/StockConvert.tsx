import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useState } from "react";

import type { components } from "../api/schema";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { Select } from "../components/ui/Select";
import { SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useMoney } from "../lib/money";
import { decimalOf, factorOf, quantityOf, unitsOf } from "./Stock";

// Convert (the conversion feature, #999): one ingredient at a point becomes another, built from the
// mock-ups. See docs/web/stock.md#balances and docs/operations/stock/conversion.md.

type Balance = components["schemas"]["StockBalance"];
type Card = components["schemas"]["StockCard"];
type EntryUnit = components["schemas"]["NewConversion"]["from_unit"];

/** A unit of entry as the select shows it: pcs, kg, g, l or ml. */
function unitLabel(u: EntryUnit, t: ReturnType<typeof useT>): string {
  return u === "pcs"
    ? t.catalogue.unitsShort.pcs
    : fill(t.stock.quantity[u], { n: "" }).trim();
}

/** A quantity in base units as typed in a unit of entry: 1000 g in kg is 1. */
function typedIn(base: number, unit: EntryUnit): string {
  return String(Number((base / factorOf(unit)).toFixed(4)));
}

/**
 * Convert, with point.stock.edit: what is taken with how much is available, the quantity, what it
 * becomes, how much comes out — filled in as the API suggests and corrected by hand — and the date,
 * the point's today unless changed. Above what is available the field says so and Convert is disabled.
 * With point.prices.view it says the sum that moves and the price it comes to. "Convert and enter
 * another" keeps it open. Opened from a product, that product is what is taken.
 */
export function ConvertDialog({
  orgId,
  pointId,
  pointName,
  balances,
  product = "",
  onClose,
}: {
  orgId: string;
  pointId: string;
  pointName: string;
  balances: readonly Balance[];
  // What is taken at first, on the page of a product.
  product?: string;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const queryClient = useQueryClient();
  const formId = useId();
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
  const [fromId, setFromId] = useState(product);
  const [amount, setAmount] = useState("");
  const [fromUnit, setFromUnit] = useState<EntryUnit | "">("");
  const [toId, setToId] = useState("");
  // How much comes out as typed; empty while the suggestion stands.
  const [out, setOut] = useState("");
  const [outTyped, setOutTyped] = useState(false);
  const [toUnit, setToUnit] = useState<EntryUnit | "">("");
  const [date, setDate] = useState("");
  const [converted, setConverted] = useState("");

  const cards: Card[] = directory.data?.cards ?? [];
  const from = cards.find((c) => c.id === fromId);
  const to = cards.find((c) => c.id === toId && c.id !== fromId);
  const fromUnits = from === undefined ? [] : unitsOf(from.base_unit);
  const toUnits = to === undefined ? [] : unitsOf(to.base_unit);
  const chosenFrom: EntryUnit | undefined =
    fromUnit !== "" && fromUnits.includes(fromUnit) ? fromUnit : fromUnits[0];
  // What comes out is entered in its base unit by default: 1000 g, as the mock-ups show.
  const chosenTo: EntryUnit | undefined =
    toUnit !== "" && toUnits.includes(toUnit)
      ? toUnit
      : (toUnits[toUnits.length - 1] ?? undefined);
  const q = decimalOf(amount, 4);
  const typedOut = decimalOf(out, 4);

  const preview = useQuery({
    queryKey: [
      "orgs",
      orgId,
      "stock",
      "points",
      pointId,
      "conversions",
      "preview",
      fromId,
      q,
      chosenFrom,
      to?.id,
      outTyped ? typedOut : undefined,
      chosenTo,
    ],
    enabled: from !== undefined,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/conversions/preview",
        {
          params: {
            path: { org_id: orgId, point_id: pointId },
            query: {
              from: fromId,
              ...(q !== undefined &&
                q > 0 &&
                chosenFrom !== undefined && {
                  quantity: String(q),
                  unit: chosenFrom,
                }),
              ...(to !== undefined && { to: to.id }),
              ...(outTyped &&
                typedOut !== undefined &&
                typedOut > 0 &&
                chosenTo !== undefined && {
                  to_quantity: String(typedOut),
                  to_unit: chosenTo,
                }),
            },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const p = preview.data;
  const suggestion =
    !outTyped && p?.comes_out !== undefined && chosenTo !== undefined
      ? typedIn(Number(p.comes_out), chosenTo)
      : undefined;
  const shownOut = outTyped ? out : (suggestion ?? "");
  const outQuantity = decimalOf(shownOut, 4);
  const taken =
    q !== undefined && chosenFrom !== undefined
      ? q * factorOf(chosenFrom)
      : undefined;
  const tooMuch =
    p !== undefined && taken !== undefined && taken > Number(p.available);
  const valid =
    from !== undefined &&
    to !== undefined &&
    chosenFrom !== undefined &&
    chosenTo !== undefined &&
    q !== undefined &&
    q > 0 &&
    outQuantity !== undefined &&
    outQuantity > 0 &&
    !tooMuch;
  // What is inside one pack, said under how much comes out when the suggestion is from it.
  const inside =
    from?.base_unit === "pcs" &&
    to !== undefined &&
    to.base_unit !== "pcs" &&
    p?.comes_out !== undefined &&
    q !== undefined &&
    taken !== undefined &&
    taken > 0
      ? fill(t.stock.convert.inside, {
          // In grams or millilitres as the card says it, 1000 g, as the mock-ups show.
          quantity: fill(t.stock.quantity[to.base_unit === "ml" ? "ml" : "g"], {
            n: new Intl.NumberFormat(locale, {
              maximumFractionDigits: 4,
              useGrouping: false,
            }).format(Number(p.comes_out) / taken),
          }),
        })
      : undefined;
  const toBalance = balances.find((b) => b.product_id === to?.id);

  const save = useMutation({
    // `next` keeps the form open for another conversion.
    mutationFn: async (next: boolean) => {
      if (
        from === undefined ||
        to === undefined ||
        chosenFrom === undefined ||
        chosenTo === undefined
      ) {
        return next;
      }
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/conversions",
        {
          params: { path: { org_id: orgId, point_id: pointId } },
          body: {
            from_product_id: from.id,
            from_quantity: amount.trim().replace(",", "."),
            from_unit: chosenFrom,
            to_product_id: to.id,
            to_quantity: shownOut.trim().replace(",", "."),
            to_unit: chosenTo,
            ...(date !== "" && { date }),
          },
        },
      );
      if (data === undefined) {
        refused(response, error);
      }
      return next;
    },
    onSuccess: async (next) => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "stock", "points", pointId],
      });
      if (next) {
        setConverted(from?.name ?? "");
        setFromId("");
        setAmount("");
        setFromUnit("");
        setToId("");
        setOut("");
        setOutTyped(false);
        setToUnit("");
        return;
      }
      onClose();
    },
  });
  const submit = (next: boolean) => {
    setConverted("");
    save.mutate(next);
  };

  return (
    <Modal
      title={t.stock.convert.title}
      onClose={onClose}
      footer={
        <div className="flex w-full flex-col gap-3 md:flex-row md:justify-end">
          <Button className="max-md:hidden" onClick={onClose}>
            {t.stock.convert.cancel}
          </Button>
          <Button
            large
            className="md:h-9"
            disabled={!valid || save.isPending}
            onClick={() => submit(true)}
          >
            {t.stock.convert.submitAnother}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9 max-md:order-first"
            type="submit"
            form={formId}
            disabled={!valid || save.isPending}
          >
            {t.stock.convert.submit}
          </Button>
        </div>
      }
    >
      {directory.isError ? (
        <Banner tone="error">{message(directory.error)}</Banner>
      ) : directory.data === undefined ? (
        <SkeletonRows rows={4} />
      ) : (
        <form
          id={formId}
          className="flex flex-col gap-5"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            if (valid) {
              submit(false);
            }
          }}
        >
          {converted !== "" && (
            <Banner tone="success">
              {fill(t.stock.convert.done, { name: converted })}
            </Banner>
          )}
          <Select
            label={t.stock.convert.from}
            placeholder={t.stock.convert.choose}
            value={fromId}
            onChange={(e) => {
              setFromId(e.target.value);
              setOutTyped(false);
              setOut("");
            }}
            {...(from !== undefined &&
              p !== undefined && {
                hint: fill(t.stock.convert.available, {
                  quantity: quantityOf(
                    p.available,
                    from.base_unit,
                    t,
                    language,
                    locale,
                  ),
                  point: pointName,
                }),
              })}
          >
            {cards.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </Select>
          <div className="grid grid-cols-[1fr_9rem] items-start gap-3">
            <Input
              label={t.stock.convert.quantity}
              inputMode="decimal"
              value={amount}
              maxLength={20}
              onChange={(e) => {
                setAmount(e.target.value);
                setOutTyped(false);
                setOut("");
              }}
              {...(amount !== "" && (q === undefined || q <= 0)
                ? { error: t.stock.supply.quantityInvalid }
                : tooMuch &&
                  p !== undefined &&
                  from !== undefined && {
                    error: fill(t.stock.convert.tooMuch, {
                      quantity: quantityOf(
                        p.available,
                        from.base_unit,
                        t,
                        language,
                        locale,
                      ),
                    }),
                  })}
            />
            <Select
              aria-label={t.stock.convert.unit}
              // Level with the field under its label, whatever note stands below the field.
              className="mt-6"
              value={chosenFrom ?? ""}
              disabled={from === undefined}
              onChange={(e) => setFromUnit(e.target.value as EntryUnit)}
            >
              {fromUnits.map((u) => (
                <option key={u} value={u}>
                  {unitLabel(u, t)}
                </option>
              ))}
            </Select>
          </div>
          <Select
            label={t.stock.convert.to}
            placeholder={t.stock.convert.choose}
            value={to?.id ?? ""}
            onChange={(e) => {
              setToId(e.target.value);
              setOutTyped(false);
              setOut("");
              setToUnit("");
            }}
            {...(to !== undefined && {
              hint: fill(t.stock.supply.now, {
                quantity: quantityOf(
                  toBalance?.on_hand ?? "0",
                  to.base_unit,
                  t,
                  language,
                  locale,
                ),
                point: pointName,
              }),
            })}
          >
            {cards
              .filter((c) => c.id !== fromId)
              .map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
          </Select>
          <div className="grid grid-cols-[1fr_9rem] items-start gap-3">
            <Input
              label={t.stock.convert.comesOut}
              inputMode="decimal"
              value={shownOut}
              maxLength={20}
              onChange={(e) => {
                setOut(e.target.value);
                setOutTyped(true);
              }}
              {...(shownOut !== "" &&
              (outQuantity === undefined || outQuantity <= 0)
                ? { error: t.stock.supply.quantityInvalid }
                : inside !== undefined && !outTyped && { hint: inside })}
            />
            <Select
              aria-label={t.stock.convert.comesOutUnit}
              className="mt-6"
              value={chosenTo ?? ""}
              disabled={to === undefined}
              onChange={(e) => {
                // A suggestion follows the unit; a typed figure keeps its number.
                setToUnit(e.target.value as EntryUnit);
              }}
            >
              {toUnits.map((u) => (
                <option key={u} value={u}>
                  {unitLabel(u, t)}
                </option>
              ))}
            </Select>
          </div>
          <Input
            label={t.stock.convert.date}
            type="date"
            value={date}
            hint={t.stock.supply.dateHelp}
            onChange={(e) => setDate(e.target.value)}
          />
          {p?.amount !== undefined && (
            <Banner
              tone="info"
              title={fill(t.stock.convert.moves, {
                sum: money(Number(p.amount).toFixed(2)),
              })}
            >
              {p.price !== undefined && to !== undefined
                ? `${fill(t.stock.supply.comesTo[to.base_unit], { price: money(Number(p.price).toFixed(2)) })} ${t.stock.convert.notUsed}`
                : t.stock.convert.notUsed}
            </Banner>
          )}
          {save.error !== null && (
            <Banner tone="error">{message(save.error)}</Banner>
          )}
        </form>
      )}
    </Modal>
  );
}
