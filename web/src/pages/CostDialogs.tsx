import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useId, useState } from "react";

import type { components } from "../api/schema";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { Segmented } from "../components/ui/Segmented";
import { named, Select } from "../components/ui/Select";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import { formatDate } from "../lib/format";
import { fill, useLocale, useT } from "../lib/language";
import { type Money, useMoney } from "../lib/money";
import { offeredForCorrection, offeredOn, rateOf, useVat } from "../lib/vat";
import { message, refused } from "./Staff";
import { rateText, SumWithVat } from "./SumWithVat";

// Adding a cost and a cost's actions (the costs feature), from the mock-ups: the Add cost dialog —
// one-off or recurring, name, category, point or Shared, amount, the date, and for a recurring one how
// often it repeats and an optional end — saying what a month will cost; and the cost a row opens, with
// Change from a date and End on a date for a recurring one, Correct and Delete for both. Correct and
// Delete say which months they recalculate, as the server answers. A recurring cost of a closed point
// ends by the point's last day: the dialogs ask for that end and name the day. Refusals are shown by
// their codes. See docs/web/costs.md#costs and docs/operations/economics/costs.md.

type Cost = components["schemas"]["Cost"];
type MonthCost = components["schemas"]["MonthCost"];
type NewCost = components["schemas"]["NewCost"];
type CostCategory = components["schemas"]["CostCategory"];
type MonthRun = components["schemas"]["MonthRun"];

/** The value of For for the organisation's own costs. */
const SHARED = "shared";

/** A place a cost may be entered for: a point, with the day it closes, if it does. */
export type Place = { id: string; name: string; closesOn?: string };

/**
 * An item a cost may name (the equipment feature), with where it stands now: a point, or shared when
 * pointId is absent. A cost that names it is charged where it stands.
 */
export type Item = {
  id: string;
  name: string;
  pointId?: string;
  pointName?: string;
};

type Period = "1" | "3" | "6" | "12";
const PERIODS: readonly Period[] = ["1", "3", "6", "12"];

/** The fields of the Add cost and Correct dialogs, as typed. */
type Draft = {
  kind: "one_off" | "recurring";
  name: string;
  categoryId: string;
  // A point's id, SHARED, or empty while nothing can be chosen.
  place: string;
  // The item the cost names, or empty for none (the equipment feature).
  item: string;
  period: Period;
  amount: string;
  // The VAT rate as typed; null while it is the one offered (the vat feature).
  vat: string | null;
  startsOn: string;
  endsOn: string;
};

const AMOUNT = /^[0-9]{1,10}(\.[0-9]{1,2})?$/;

/** An amount as typed, with a comma or a point, with two decimals; undefined when it is not one. */
export function amountOf(typed: string): string | undefined {
  const a = typed.trim().replace(",", ".");
  if (!AMOUNT.test(a)) {
    return undefined;
  }
  const [whole = "0", part = ""] = a.split(".");
  return `${whole}.${part.padEnd(2, "0")}`;
}

/** The day after a `YYYY-MM-DD` day. */
function dayAfter(d: string): string {
  const next = new Date(`${d}T00:00:00Z`);
  next.setUTCDate(next.getUTCDate() + 1);
  return next.toISOString().slice(0, 10);
}

/** The day before a `YYYY-MM-DD` day. */
function dayBefore(d: string): string {
  const prev = new Date(`${d}T00:00:00Z`);
  prev.setUTCDate(prev.getUTCDate() - 1);
  return prev.toISOString().slice(0, 10);
}

/**
 * The last day of a closed point, the day before its closing date: a recurring cost of it ends by
 * then (docs/operations/economics/costs.md#closing-a-point). Undefined for a point not closed.
 */
function lastDayOf(place: Place | undefined): string | undefined {
  return place?.closesOn === undefined ? undefined : dayBefore(place.closesOn);
}

/** The earlier of two `YYYY-MM-DD` days, either of which may be missing. */
function earlier(a?: string, b?: string): string | undefined {
  if (a === undefined) {
    return b;
  }
  return b === undefined || a < b ? a : b;
}

/** `18 Dec 2026`, `18 дек. 2026`. */
function dayText(d: string, locale: string): string {
  return formatDate(new Date(`${d}T00:00:00Z`), locale, "UTC");
}

/** What a dialog says of a closed point's recurring cost: it ends by the point's last day. */
function endsByText(
  place: Place,
  last: string,
  t: Dictionary,
  locale: string,
): string {
  return fill(t.costs.endsBy, {
    point: place.name,
    day: dayText(last, locale),
  });
}

/** An amount in cents, as an integer. */
function centsOf(amount: string): number {
  const [whole = "0", part = ""] = amount.split(".");
  return Number(whole) * 100 + Number(part.padEnd(2, "0"));
}

/**
 * What a full month of a recurring cost comes to: its amount spread evenly over the months of its
 * period, rounded half-up to cents (docs/operations/economics/costs.md#one-concept-two-kinds).
 */
export function monthly(amount: string, period: number): string {
  const cents = centsOf(amount);
  const q = Math.floor(cents / period);
  const r = cents % period;
  const rounded = 2 * r >= period ? q + 1 : q;
  return (rounded / 100).toFixed(2);
}

/** `January 2027`, `январь 2027`. */
export function monthYear(month: string, locale: string): string {
  const name = new Intl.DateTimeFormat(locale, {
    month: "long",
    timeZone: "UTC",
  }).format(new Date(`${month}-01T00:00:00Z`));
  return `${name} ${month.slice(0, 4)}`;
}

/** The runs of months a change recalculates: `January 2026 – November 2026, March 2027 on`. */
export function monthsText(
  runs: readonly MonthRun[],
  t: Dictionary,
  locale: string,
): string {
  return runs
    .map((r) => {
      const from = monthYear(r.from, locale);
      if (r.to === undefined) {
        return fill(t.costs.onward, { from });
      }
      return r.to === r.from
        ? from
        : fill(t.costs.run, { from, to: monthYear(r.to, locale) });
    })
    .join(", ");
}

/** The cost as the API takes it, with its VAT rate while one is offered; undefined while something is missing. */
function bodyOf(d: Draft, offered?: string): NewCost | undefined {
  const amount = amountOf(d.amount);
  const rate = offered === undefined ? undefined : rateOf(d.vat ?? offered);
  if (
    d.name.trim() === "" ||
    d.categoryId === "" ||
    d.place === "" ||
    amount === undefined ||
    d.startsOn === "" ||
    (offered !== undefined && rate === undefined)
  ) {
    return undefined;
  }
  return {
    name: d.name.trim(),
    category_id: d.categoryId,
    // A cost that names an item has no point of its own: it is charged where the item stands.
    ...(d.item !== ""
      ? { equipment_id: d.item }
      : d.place !== SHARED && { point_id: d.place }),
    kind: d.kind,
    amount,
    ...(rate !== undefined && { vat_rate: rate }),
    starts_on: d.startsOn,
    ...(d.kind === "recurring" && {
      period_months: Number(d.period) as 1 | 3 | 6 | 12,
      ...(d.endsOn !== "" && { ends_on: d.endsOn }),
    }),
  };
}

function draftOf(c: Cost, locale: string): Draft {
  const period = String(c.period_months ?? 1);
  return {
    kind: c.kind,
    name: c.name,
    categoryId: c.category_id,
    place: c.point_id ?? SHARED,
    item: c.equipment_id ?? "",
    period: (PERIODS as readonly string[]).includes(period)
      ? (period as Period)
      : "1",
    amount: c.amount,
    vat: c.vat_rate === undefined ? null : rateText(c.vat_rate, locale),
    startsOn: c.starts_on,
    endsOn: c.ends_on ?? "",
  };
}

/** What the dialog says a month will cost: `€80.00 a month at Pilies 4 from January 2027`. */
function monthNote(
  d: Draft,
  placeName: string,
  t: Dictionary,
  locale: string,
  money: Money,
): string | undefined {
  const amount = amountOf(d.amount);
  if (amount === undefined || d.startsOn === "" || d.place === "") {
    return undefined;
  }
  const month = monthYear(d.startsOn.slice(0, 7), locale);
  const shared = d.place === SHARED;
  if (d.kind === "one_off") {
    return fill(shared ? t.costs.onceShared : t.costs.onceAt, {
      amount: money(amount),
      month,
      point: placeName,
    });
  }
  return fill(shared ? t.costs.monthShared : t.costs.monthAt, {
    amount: money(monthly(amount, Number(d.period))),
    month,
    point: placeName,
  });
}

/** Reloads the month's costs and the categories, whose counts follow the costs. */
function useChanged(orgId: string) {
  const queryClient = useQueryClient();
  return async () => {
    await queryClient.invalidateQueries({ queryKey: ["orgs", orgId, "costs"] });
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "cost-categories"],
    });
    // An item's card lists the costs that name it.
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "equipment"],
    });
  };
}

/**
 * The form of a cost, for adding and for correcting: the places offered are those where the reader
 * edits costs, a closed point only for a date before it closes; the categories are those not hidden,
 * and on a correction the cost's own.
 */
function CostForm({
  title,
  context,
  submit,
  draft: typed,
  setDraft,
  places,
  sharedOffered,
  categories,
  pending,
  error,
  note,
  keep,
  offered,
  items = [],
  itemName,
  onSubmit,
  onClose,
}: {
  title: string;
  context?: string;
  submit: string;
  draft: Draft;
  setDraft: (d: Draft) => void;
  places: readonly Place[];
  sharedOffered: boolean;
  categories: readonly CostCategory[];
  pending: boolean;
  error: unknown;
  // What the change recalculates, on a correction.
  note?: ReactNode;
  // A correction keeps the cost's own point offered, whatever its date.
  keep?: string;
  // The VAT rate offered on the cost's date; undefined when it takes none.
  offered: string | undefined;
  // The items a cost may name (the equipment feature); choosing one sets the point and locks it.
  items?: readonly Item[];
  // The name of a correction's own item, shown when it is not among those offered.
  itemName?: string;
  onSubmit: (body: NewCost) => void;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const money = useMoney();
  const formId = useId();
  // A closed point is not offered for a date on or after its closing date.
  const open = places.filter(
    (p) =>
      p.closesOn === undefined ||
      typed.startsOn === "" ||
      typed.startsOn < p.closesOn ||
      p.id === keep,
  );
  const keepName = (place: string) =>
    place === SHARED
      ? t.costs.shared
      : (places.find((p) => p.id === place)?.name ?? "");
  // The items offered stand where the reader may enter costs, a closed point's only for a date
  // before it closes; an item sets the point where it stands, and a correction's own item stays.
  const offeredItems = items.filter((i) =>
    i.pointId === undefined
      ? sharedOffered
      : open.some((p) => p.id === i.pointId),
  );
  const item = offeredItems.find((i) => i.id === typed.item);
  const itemPlace =
    typed.item === ""
      ? undefined
      : item !== undefined
        ? {
            value: item.pointId ?? SHARED,
            name: item.pointName ?? t.costs.shared,
          }
        : { value: typed.place, name: keepName(typed.place) };
  // A point no longer offered is not left chosen.
  const draft: Draft =
    itemPlace !== undefined
      ? { ...typed, place: itemPlace.value }
      : typed.place === SHARED || open.some((p) => p.id === typed.place)
        ? typed
        : { ...typed, place: "" };
  const set = (next: Partial<Draft>) => setDraft({ ...draft, ...next });
  const chosen = places.find((p) => p.id === draft.place);
  const placeName =
    itemPlace?.name ??
    (draft.place === SHARED ? t.costs.shared : (chosen?.name ?? ""));
  const recurring = draft.kind === "recurring";
  // A recurring cost of a closed point needs an end by the point's last day.
  const last = recurring ? lastDayOf(chosen) : undefined;
  const endTooLate =
    last !== undefined && draft.endsOn !== "" && draft.endsOn > last;
  const body =
    last !== undefined && (draft.endsOn === "" || endTooLate)
      ? undefined
      : bodyOf(draft, offered);
  const endsBy =
    last !== undefined && chosen !== undefined
      ? endsByText(chosen, last, t, locale)
      : undefined;
  const monthText = monthNote(draft, placeName, t, locale, money);
  return (
    <Modal
      title={title}
      context={context}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {t.costs.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            type="submit"
            form={formId}
            disabled={pending || body === undefined}
          >
            {submit}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          if (body !== undefined) {
            onSubmit(body);
          }
        }}
      >
        <div className="*:w-full *:*:flex-1">
          <Segmented
            label={t.costs.kind}
            value={draft.kind}
            onChange={(kind) => set({ kind })}
            options={[
              { value: "one_off", label: t.costs.oneOff },
              { value: "recurring", label: t.costs.recurring },
            ]}
          />
        </div>
        <Input
          label={t.costs.name}
          required
          maxLength={100}
          value={draft.name}
          onChange={(e) => set({ name: e.target.value })}
        />
        <div className="grid grid-cols-2 gap-4">
          <Select
            label={t.costs.category}
            placeholder={t.costs.chooseCategory}
            value={draft.categoryId}
            onChange={(v) => set({ categoryId: v })}
            search
            options={named(categories)}
          />
          {itemPlace !== undefined ? (
            <Select
              label={t.costs.for}
              disabled
              value={itemPlace.value}
              onChange={() => undefined}
              search
              options={[{ value: itemPlace.value, label: itemPlace.name }]}
            />
          ) : (
            <Select
              label={t.costs.for}
              placeholder={t.costs.choosePlace}
              value={draft.place}
              onChange={(v) => set({ place: v })}
              search
              options={[
                ...named(open),
                ...(sharedOffered
                  ? [{ value: SHARED, label: t.costs.shared }]
                  : []),
              ]}
            />
          )}
        </div>
        {(offeredItems.length > 0 || typed.item !== "") && (
          <Select
            label={t.costs.equipment}
            value={draft.item}
            onChange={(v) => set({ item: v })}
            empty={t.costs.noItem}
            search
            options={[
              ...named(offeredItems),
              ...(typed.item !== "" && item === undefined
                ? [
                    {
                      value: typed.item,
                      label: itemName ?? t.costs.itemOfTheCost,
                    },
                  ]
                : []),
            ]}
          />
        )}
        <SumWithVat
          label={t.costs.amount}
          required
          value={draft.amount}
          hint={recurring ? t.costs.amountHint : undefined}
          error={
            draft.amount.trim() !== "" && amountOf(draft.amount) === undefined
              ? t.costs.amountFormat
              : undefined
          }
          onChange={(amount) => set({ amount })}
          offered={offered}
          rate={draft.vat}
          onRate={(vat) => set({ vat })}
          none={t.vat.sellerNone}
        />
        {recurring && (
          <div className="flex flex-col gap-1">
            <span className="text-body-strong text-text-primary">
              {t.costs.repeatsEvery}
            </span>
            <div className="*:w-full *:*:flex-1">
              <Segmented
                label={t.costs.repeatsEvery}
                value={draft.period}
                onChange={(period) => set({ period })}
                options={PERIODS.map((p) => ({
                  value: p,
                  label: t.costs.every[p],
                }))}
              />
            </div>
          </div>
        )}
        {recurring ? (
          <div className="grid grid-cols-2 gap-4">
            <Input
              label={t.costs.starts}
              type="date"
              required
              value={draft.startsOn}
              onChange={(e) => set({ startsOn: e.target.value })}
            />
            <Input
              label={t.costs.ends}
              type="date"
              required={last !== undefined}
              value={draft.endsOn}
              min={draft.startsOn || undefined}
              max={last}
              hint={endTooLate ? undefined : endsBy}
              error={endTooLate ? endsBy : undefined}
              onChange={(e) => set({ endsOn: e.target.value })}
            />
          </div>
        ) : (
          <Input
            label={t.costs.date}
            type="date"
            required
            value={draft.startsOn}
            onChange={(e) => set({ startsOn: e.target.value })}
          />
        )}
        {monthText !== undefined && <Banner tone="info">{monthText}</Banner>}
        {note}
        {error !== null && error !== undefined && (
          <Banner tone="error">{message(error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/** Adds a one-off or recurring cost; For starts at the point the list is filtered to. */
export function AddCost({
  orgId,
  places,
  sharedOffered,
  categories,
  filtered,
  items = [],
  item = "",
  onClose,
}: {
  orgId: string;
  places: readonly Place[];
  sharedOffered: boolean;
  categories: readonly CostCategory[];
  // The point or Shared the list is filtered to, if any.
  filtered: string;
  // The items a cost may name, and the one chosen to start with, as an item's card opens it.
  items?: readonly Item[];
  item?: string;
  onClose: () => void;
}) {
  const t = useT();
  const changed = useChanged(orgId);
  const vat = useVat(orgId);
  const offered = categories.filter((c) => !c.hidden);
  const start =
    (filtered === SHARED && sharedOffered) ||
    places.some((p) => p.id === filtered)
      ? filtered
      : (places[0]?.id ?? (sharedOffered ? SHARED : ""));
  const [draft, setDraft] = useState<Draft>({
    kind: "recurring",
    name: "",
    categoryId: "",
    place: start,
    item,
    period: "1",
    amount: "",
    vat: null,
    startsOn: "",
    endsOn: "",
  });
  const add = useMutation({
    mutationFn: async (body: NewCost) => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/costs",
        { params: { path: { org_id: orgId } }, body },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  return (
    <CostForm
      title={t.costs.addACost}
      submit={t.costs.addCost}
      draft={draft}
      setDraft={(d) => {
        setDraft(d);
        add.reset();
      }}
      places={places}
      sharedOffered={sharedOffered}
      categories={offered}
      offered={offeredOn(vat, draft.startsOn)}
      items={items}
      pending={add.isPending}
      error={add.error}
      onSubmit={(body) => add.mutate(body)}
      onClose={onClose}
    />
  );
}

/** Corrects a mistake in a cost, saying which months the correction recalculates. */
function CorrectCost({
  orgId,
  cost,
  places,
  sharedOffered,
  categories,
  items,
  onDone,
  onClose,
}: {
  orgId: string;
  cost: Cost;
  places: readonly Place[];
  sharedOffered: boolean;
  categories: readonly CostCategory[];
  items: readonly Item[];
  onDone: () => void;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const changed = useChanged(orgId);
  const vat = useVat(orgId);
  const [draft, setDraft] = useState<Draft>(() => draftOf(cost, locale));
  // A hidden category stays on its cost and is kept on a correction; it is offered to no other.
  const listed = categories.filter(
    (c) => !c.hidden || c.id === cost.category_id,
  );
  const offered = listed.some((c) => c.id === cost.category_id)
    ? listed
    : [
        ...listed,
        {
          id: cost.category_id,
          name: cost.category_name,
          hidden: true,
          costs: 0,
        },
      ];
  // The cost's own point stays offered, whatever the reach of the list of points.
  const own =
    cost.point_id === undefined || places.some((p) => p.id === cost.point_id)
      ? places
      : [...places, { id: cost.point_id, name: cost.point_name ?? "" }];
  // The months do not depend on the VAT rate.
  const body = bodyOf(draft);
  const path = { org_id: orgId, cost_id: cost.id };
  const months = useQuery({
    queryKey: ["orgs", orgId, "costs", cost.id, "correction-months", body],
    enabled: body !== undefined,
    queryFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/costs/{cost_id}/correction-months",
        { params: { path }, body: body as NewCost },
      );
      return data ?? refused(response, error);
    },
  });
  const correct = useMutation({
    mutationFn: async (b: NewCost) => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/costs/{cost_id}",
        { params: { path }, body: b },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onDone();
    },
  });
  return (
    <CostForm
      title={fill(t.costs.correctTitle, { name: cost.name })}
      submit={t.costs.correct}
      draft={draft}
      setDraft={(d) => {
        setDraft(d);
        correct.reset();
      }}
      places={own}
      sharedOffered={sharedOffered || cost.point_id === undefined}
      categories={offered}
      pending={correct.isPending}
      error={correct.error}
      keep={cost.point_id}
      offered={
        // A recurring cost with no VAT rate gets none until it is ended and entered anew.
        cost.kind === "recurring" && cost.vat_rate === undefined
          ? undefined
          : offeredForCorrection(
              vat,
              { rate: cost.vat_rate, on: cost.starts_on },
              draft.startsOn,
            )
      }
      items={items}
      {...(cost.equipment_name !== undefined && {
        itemName: cost.equipment_name,
      })}
      note={
        months.isError ? (
          <Banner tone="error">{message(months.error)}</Banner>
        ) : months.data !== undefined && months.data.months.length > 0 ? (
          <Banner tone="warning">
            {fill(t.costs.correctNote, {
              months: monthsText(months.data.months, t, locale),
            })}
          </Banner>
        ) : undefined
      }
      onSubmit={(b) => correct.mutate(b)}
      onClose={onClose}
    />
  );
}

/** Changes a recurring cost's amount from a date: the months before it stay as they are. */
function ChangeCost({
  orgId,
  cost,
  places,
  onDone,
  onClose,
}: {
  orgId: string;
  cost: Cost;
  places: readonly Place[];
  onDone: () => void;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const changed = useChanged(orgId);
  // A closed point's cost changes on a day before it closes, and the new amount ends by its last day.
  const point = places.find((p) => p.id === cost.point_id);
  const last = lastDayOf(point);
  const endsBy =
    point !== undefined && last !== undefined
      ? endsByText(point, last, t, locale)
      : undefined;
  const formId = useId();
  const [from, setFrom] = useState("");
  const [amount, setAmount] = useState(cost.amount);
  const valid = amountOf(amount);
  // A recurring cost with no VAT rate gets none until it is ended and entered anew.
  const vat = useVat(orgId);
  const offered =
    cost.vat_rate === undefined ? undefined : offeredOn(vat, from);
  const [typedRate, setTypedRate] = useState<string | null>(
    cost.vat_rate === undefined ? null : rateText(cost.vat_rate, locale),
  );
  const rate = offered === undefined ? undefined : rateOf(typedRate ?? offered);
  const tooLate = last !== undefined && from !== "" && from > last;
  const change = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/costs/{cost_id}/change",
        {
          params: { path: { org_id: orgId, cost_id: cost.id } },
          body: {
            from,
            amount: valid ?? amount,
            ...(rate !== undefined && { vat_rate: rate }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onDone();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.costs.changeTitle, { name: cost.name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.costs.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={
              change.isPending ||
              from === "" ||
              valid === undefined ||
              (offered !== undefined && rate === undefined) ||
              tooLate
            }
          >
            {t.costs.change}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          change.mutate();
        }}
      >
        <div
          className={
            offered === undefined
              ? "grid grid-cols-2 gap-4"
              : "flex flex-col gap-4"
          }
        >
          <Input
            label={t.costs.from}
            type="date"
            required
            value={from}
            min={dayAfter(cost.starts_on)}
            max={earlier(cost.ends_on, last)}
            error={tooLate ? endsBy : undefined}
            onChange={(e) => {
              setFrom(e.target.value);
              change.reset();
            }}
          />
          <SumWithVat
            label={t.costs.newAmount}
            required
            value={amount}
            hint={t.costs.amountHint}
            onChange={(v) => {
              setAmount(v);
              change.reset();
            }}
            offered={offered}
            rate={typedRate}
            onRate={(v) => {
              setTypedRate(v);
              change.reset();
            }}
            none={t.vat.sellerNone}
          />
        </div>
        <p className="text-small text-text-secondary">{t.costs.changeNote}</p>
        {endsBy !== undefined && !tooLate && (
          <p className="text-small text-text-secondary">{endsBy}</p>
        )}
        {change.isError && (
          <Banner tone="error">{message(change.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/** Ends a recurring cost on a date, its last day. */
function EndCost({
  orgId,
  cost,
  places,
  onDone,
  onClose,
}: {
  orgId: string;
  cost: Cost;
  places: readonly Place[];
  onDone: () => void;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const changed = useChanged(orgId);
  const formId = useId();
  const [on, setOn] = useState(cost.ends_on ?? "");
  // A closed point's cost ends by its last day.
  const point = places.find((p) => p.id === cost.point_id);
  const last = lastDayOf(point);
  const tooLate = last !== undefined && on !== "" && on > last;
  const endsBy =
    point !== undefined && last !== undefined
      ? endsByText(point, last, t, locale)
      : undefined;
  const end = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/costs/{cost_id}/end",
        {
          params: { path: { org_id: orgId, cost_id: cost.id } },
          body: { on },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onDone();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.costs.endTitle, { name: cost.name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.costs.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={end.isPending || on === "" || tooLate}
          >
            {t.costs.end}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          end.mutate();
        }}
      >
        <Input
          label={t.costs.lastDay}
          type="date"
          required
          value={on}
          min={cost.starts_on}
          max={last}
          hint={tooLate ? undefined : endsBy}
          error={tooLate ? endsBy : undefined}
          onChange={(e) => {
            setOn(e.target.value);
            end.reset();
          }}
        />
        {end.isError && <Banner tone="error">{message(end.error)}</Banner>}
      </form>
    </Modal>
  );
}

/** Deletes a cost entered by mistake, saying which months it recalculates. */
function DeleteCost({
  orgId,
  cost,
  onDone,
  onClose,
}: {
  orgId: string;
  cost: Cost;
  onDone: () => void;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const changed = useChanged(orgId);
  const path = { org_id: orgId, cost_id: cost.id };
  const months = useQuery({
    queryKey: ["orgs", orgId, "costs", cost.id, "months"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/costs/{cost_id}/months",
        { params: { path } },
      );
      return data ?? refused(response, error);
    },
  });
  const remove = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/costs/{cost_id}",
        { params: { path } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await changed();
      onDone();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.costs.deleteTitle, { name: cost.name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.costs.cancel}</Button>
          <Button
            variant="danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            {t.costs.action.delete}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        {months.data !== undefined && (
          <p className="text-body text-text-secondary">
            {fill(t.costs.deleteCostText, {
              months: monthsText(months.data.months, t, locale),
            })}
          </p>
        )}
        {remove.isError && (
          <Banner tone="error">{message(remove.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

type CostAction = "change" | "end" | "correct" | "delete";

/**
 * The cost a row opens: what it is, and with costs.edit in its reach its actions — Change from a
 * date and End on a date for a recurring one, Correct and Delete for both.
 */
export function CostWindow({
  orgId,
  row,
  when,
  inMonth,
  withVat = false,
  edits,
  places,
  sharedOffered,
  categories,
  items = [],
  onClose,
}: {
  orgId: string;
  row: MonthCost;
  // When it falls, as the list writes it.
  when: string;
  // The heading of the month's part: `In November`.
  inMonth: string;
  // The organisation pays VAT in the month: the sums say that they are with it.
  withVat?: boolean;
  // Whether the reader holds costs.edit in the cost's reach.
  edits: boolean;
  places: readonly Place[];
  sharedOffered: boolean;
  categories: readonly CostCategory[];
  // The items a cost may name (the equipment feature).
  items?: readonly Item[];
  onClose: () => void;
}) {
  const t = useT();
  const money = useMoney();
  const [action, setAction] = useState<CostAction | null>(null);
  const cost = row.cost;
  const place =
    cost.point_id === undefined ? t.costs.shared : (cost.point_name ?? "");
  const recurring = cost.kind === "recurring";
  const back = () => setAction(null);
  const sumLabel = (label: string) =>
    withVat ? fill(t.vat.labelWith, { label }) : label;
  const fields: [string, string][] = [
    [t.costs.category, cost.category_name],
    [t.costs.for, place],
    [t.costs.when, when],
    [sumLabel(t.costs.amount), money(cost.amount)],
    [sumLabel(inMonth), money(row.in_month)],
  ];
  return (
    <>
      <Modal
        title={cost.name}
        context={`${cost.category_name} · ${place}`}
        onClose={onClose}
        footer={
          edits ? (
            <>
              <Button
                variant="danger-outline"
                onClick={() => setAction("delete")}
              >
                {t.costs.action.delete}
              </Button>
              {recurring && (
                <Button onClick={() => setAction("end")}>
                  {t.costs.endOn}
                </Button>
              )}
              {recurring && (
                <Button onClick={() => setAction("change")}>
                  {t.costs.changeFrom}
                </Button>
              )}
              <Button onClick={() => setAction("correct")}>
                {t.costs.correct}
              </Button>
            </>
          ) : undefined
        }
      >
        <dl className="flex flex-col">
          {fields.map(([label, value]) => (
            <div
              key={label}
              className="flex items-baseline justify-between gap-4 border-b border-border-default py-3 last:border-b-0"
            >
              <dt className="text-small text-text-secondary">{label}</dt>
              <dd className="text-right text-body text-text-primary tabular-nums">
                {value}
              </dd>
            </div>
          ))}
        </dl>
      </Modal>
      {action === "change" && (
        <ChangeCost
          orgId={orgId}
          cost={cost}
          places={places}
          onDone={onClose}
          onClose={back}
        />
      )}
      {action === "end" && (
        <EndCost
          orgId={orgId}
          cost={cost}
          places={places}
          onDone={onClose}
          onClose={back}
        />
      )}
      {action === "delete" && (
        <DeleteCost orgId={orgId} cost={cost} onDone={onClose} onClose={back} />
      )}
      {action === "correct" && (
        <CorrectCost
          orgId={orgId}
          cost={cost}
          places={places}
          sharedOffered={sharedOffered}
          categories={categories}
          items={items}
          onDone={onClose}
          onClose={back}
        />
      )}
    </>
  );
}
