import { useMutation, useQueryClient } from "@tanstack/react-query";
import { X } from "lucide-react";
import { useId, useState } from "react";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { ListBlock } from "../components/ui/ListBlock";
import { Select } from "../components/ui/Select";
import { client } from "../lib/client";
import { fill, useLocale, useT } from "../lib/language";
import { useMoney } from "../lib/money";
import { message, type OrganisationSettings, refused } from "./Settings";

// Taxes on pay in Settings (the pay_taxes feature): the list in force with an example of what
// take-home pay costs, its history, Change from a month and Delete. See
// docs/web/organisation.md#settings and docs/operations/staff/pay-taxes.md.

type PayTaxList = components["schemas"]["PayTaxList"];
type PayTaxRate = components["schemas"]["PayTaxRate"];
type Kind = PayTaxRate["kind"];

/** The take-home of the example: 1000.00, in cents. */
const EXAMPLE_CENTS = 100000;

/** This month as the UTC day's: `2026-12`. An organisation has no timezone. */
export function thisMonth(now = new Date()): string {
  return now.toISOString().slice(0, 7);
}

/** The month after a `YYYY-MM` month. */
export function nextMonth(month: string, by = 1): string {
  const d = new Date(`${month}-01T00:00:00Z`);
  d.setUTCMonth(d.getUTCMonth() + by);
  return d.toISOString().slice(0, 7);
}

/** `January 2026`, `Январь 2026`: the month on its own, capitalised, and the year. */
export function monthLabel(month: string, locale: string): string {
  const name = monthName(month, locale);
  return `${name} ${month.slice(0, 4)}`;
}

function monthName(month: string, locale: string): string {
  const name = new Intl.DateTimeFormat(locale, {
    month: "long",
    timeZone: "UTC",
  }).format(new Date(`${month}-01T00:00:00Z`));
  return `${name.slice(0, 1).toLocaleUpperCase(locale)}${name.slice(1)}`;
}

/** A percent as the interface writes it: `13%`, `0.6%`. */
export function percentText(percent: number, locale: string): string {
  return `${percent.toLocaleString(locale, { maximumFractionDigits: 2 })}%`;
}

/** A percent typed or answered (`13`, `0,6`, `13.00`) in hundredths of a percent; null if unreadable. */
function hundredths(percent: string): number | null {
  const text = percent.trim().replace(",", ".").replace(/%$/, "").trim();
  if (!/^[0-9]{1,3}(\.[0-9]{1,2})?$/.test(text)) {
    return null;
  }
  return Math.round(Number(text) * 100);
}

/**
 * What take-home pay of `cents` costs with the rates, in cents: take-home plus each tax, each
 * take-home × rate / (100 − the withheld rates) rounded half-up to cents, as the server calculates
 * it (docs/operations/staff/pay-taxes.md#the-calculation). Null when a rate is unreadable or the
 * withheld rates reach 100.
 */
export function costOf(cents: number, rates: PayTaxRate[]): number | null {
  const parsed = rates.map((r) => ({ kind: r.kind, h: hundredths(r.percent) }));
  if (parsed.some((r) => r.h === null)) {
    return null;
  }
  const withheld = parsed
    .filter((r) => r.kind === "withheld")
    .reduce((s, r) => s + (r.h ?? 0), 0);
  const left = 10000 - withheld;
  if (left <= 0) {
    return null;
  }
  // Half-up on whole numbers: floor((2 × cents × h + left) / (2 × left)).
  return parsed.reduce(
    (total, r) =>
      total + Math.floor((2 * cents * (r.h ?? 0) + left) / (2 * left)),
    cents,
  );
}

/** The months a change from `month` recalculates: from it to this month or the month before the next change. */
export function recalculated(
  month: string,
  lists: readonly { month: string }[],
  now: string,
): [string, string] | null {
  if (month > now) {
    return null;
  }
  const next = lists
    .map((l) => l.month)
    .filter((m) => m > month)
    .sort()[0];
  const last =
    next !== undefined && nextMonth(next, -1) < now ? nextMonth(next, -1) : now;
  return [month, last];
}

/** `November 2026`, `October and November 2026`, `October 2026 – January 2027`. */
export function monthsText(
  [first, last]: [string, string],
  locale: string,
  and: string,
): string {
  if (first === last) {
    return monthLabel(first, locale);
  }
  const sameYear = first.slice(0, 4) === last.slice(0, 4);
  const firstText = sameYear
    ? monthName(first, locale)
    : monthLabel(first, locale);
  if (nextMonth(first) === last) {
    return fill(and, { first: firstText, last: monthLabel(last, locale) });
  }
  return `${firstText} – ${monthLabel(last, locale)}`;
}

function cents(c: number): string {
  return (c / 100).toFixed(2);
}

/** A line of the dialog: what is being typed. */
type Line = { key: number; name: string; percent: string; kind: Kind };

/** Change from a month: the whole list to edit, with its month, this one by default. */
function ChangeTaxes({
  orgId,
  lists,
  current,
  onClose,
}: {
  orgId: string;
  lists: PayTaxList[];
  current: PayTaxList | undefined;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const formId = useId();
  const t = useT();
  const locale = useLocale();
  const money = useMoney();
  const now = thisMonth();
  const [month, setMonth] = useState(now);
  const [lines, setLines] = useState<Line[]>(() =>
    (
      current?.rates ?? [{ name: "", percent: "", kind: "withheld" as Kind }]
    ).map((r, i) => ({
      key: i,
      name: r.name,
      kind: r.kind,
      percent: r.percent === "" ? "" : percentText(Number(r.percent), locale),
    })),
  );
  const [nextKey, setNextKey] = useState(lines.length);
  const set = (key: number, change: Partial<Line>) =>
    setLines((ls) => ls.map((l) => (l.key === key ? { ...l, ...change } : l)));
  const rates: PayTaxRate[] = lines.map((l) => ({
    name: l.name.trim(),
    kind: l.kind,
    percent: l.percent.trim().replace(",", ".").replace(/%$/, "").trim(),
  }));
  const cost = lines.length > 0 ? costOf(EXAMPLE_CENTS, rates) : null;
  const months = recalculated(month, lists, now);
  const save = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/pay-tax-lists/{month}",
        {
          params: { path: { org_id: orgId, month } },
          body: { rates },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "settings"],
      });
      onClose();
    },
  });
  return (
    <Modal
      title={t.taxes.change}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.taxes.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={save.isPending || lines.length === 0}
          >
            {t.taxes.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        aria-label={t.taxes.change}
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <Input
          className="md:w-50"
          label={t.taxes.fromFirstDayOf}
          type="month"
          required
          value={month}
          onChange={(e) => setMonth(e.target.value)}
        />
        <ul className="flex flex-col gap-3">
          {lines.map((l, i) => (
            <li
              key={l.key}
              className="grid grid-cols-[1fr_96px] gap-2 md:grid-cols-[1fr_80px_164px_auto] md:items-end"
            >
              <Input
                label={i === 0 ? t.taxes.name : undefined}
                aria-label={t.taxes.name}
                maxLength={100}
                required
                value={l.name}
                onChange={(e) => set(l.key, { name: e.target.value })}
              />
              <Input
                label={i === 0 ? t.taxes.rate : undefined}
                aria-label={t.taxes.rate}
                inputMode="decimal"
                required
                value={l.percent}
                onChange={(e) => set(l.key, { percent: e.target.value })}
              />
              <Select
                label={i === 0 ? t.taxes.whoPays : undefined}
                aria-label={t.taxes.whoPays}
                value={l.kind}
                onChange={(v) => set(l.key, { kind: v as Kind })}
                options={[
                  { value: "withheld", label: t.taxes.withheld },
                  { value: "on_top", label: t.taxes.onTop },
                ]}
              />
              <button
                type="button"
                aria-label={t.taxes.remove}
                className="self-center rounded-control p-1 text-body text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-accent-default md:mb-2 md:self-end md:text-text-secondary md:hover:bg-bg-muted md:hover:no-underline"
                onClick={() =>
                  setLines((ls) => ls.filter((x) => x.key !== l.key))
                }
              >
                {/* On a phone a text link, beside Who pays; from 768 px a cross. */}
                <span className="md:hidden">{t.taxes.removeShort}</span>
                <span className="hidden md:inline">
                  <Icon icon={X} place="text" />
                </span>
              </button>
            </li>
          ))}
        </ul>
        <button
          type="button"
          className="self-start text-body text-accent-text hover:underline"
          onClick={() => {
            setLines((ls) => [
              ...ls,
              { key: nextKey, name: "", percent: "", kind: "withheld" },
            ]);
            setNextKey((k) => k + 1);
          }}
        >
          {t.taxes.addTax}
        </button>
        {cost !== null && (
          <Banner>
            {fill(t.taxes.exampleWillCost, {
              takeHome: money(cents(EXAMPLE_CENTS)),
              total: money(cents(cost)),
            })}
          </Banner>
        )}
        {months !== null && (
          <Banner tone="warning">
            {fill(t.taxes.recalculates, {
              months: monthsText(months, locale, t.taxes.and),
            })}
          </Banner>
        )}
        {save.isError && <Banner tone="error">{message(save.error)}</Banner>}
      </form>
    </Modal>
  );
}

/** Delete a list entered by mistake, confirmed. */
function DeleteList({
  orgId,
  list,
  onClose,
}: {
  orgId: string;
  list: PayTaxList;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const t = useT();
  const locale = useLocale();
  const remove = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/pay-tax-lists/{month}",
        { params: { path: { org_id: orgId, month: list.month } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "settings"],
      });
      onClose();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.taxes.deleteList, {
        month: monthLabel(list.month, locale),
      })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.taxes.cancel}</Button>
          <Button
            variant="danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            {t.taxes.delete}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-body text-text-secondary">{t.taxes.deleteHint}</p>
        {remove.isError && (
          <Banner tone="error">{message(remove.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/**
 * The Taxes on pay section: the list in force — each tax with who pays and its rate, in the order
 * entered — under "Take-home €1,000.00 costs …", its month and the history of every list; with no
 * list, that pay is counted without taxes. settings.edit changes it from a month and deletes a list.
 */
export function PayTaxes({
  orgId,
  settings,
  edit,
}: {
  orgId: string;
  settings: OrganisationSettings;
  edit: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const money = useMoney();
  const [changing, setChanging] = useState(false);
  const [deleting, setDeleting] = useState<PayTaxList | undefined>();
  const lists = settings.pay_tax_lists ?? [];
  const current = settings.pay_tax_list;
  const cost =
    current === undefined ? null : costOf(EXAMPLE_CENTS, current.rates);
  // The history, the latest first: each list until the month before the next one.
  const byMonth = [...lists].sort((a, b) => b.month.localeCompare(a.month));
  const sideTotal = (l: PayTaxList, kind: Kind) =>
    l.rates
      .filter((r) => r.kind === kind)
      .reduce((s, r) => s + (hundredths(r.percent) ?? 0), 0) / 100;
  return (
    <Card
      title={t.taxes.title}
      action={
        edit && (
          <Button onClick={() => setChanging(true)}>
            {t.taxes.changeFromMonth}
          </Button>
        )
      }
    >
      {current === undefined ? (
        <div className="flex flex-col items-start gap-3">
          <p className="text-body text-text-secondary">{t.taxes.none}</p>
          {edit && (
            <Button variant="primary" onClick={() => setChanging(true)}>
              {t.taxes.add}
            </Button>
          )}
        </div>
      ) : (
        <>
          <div className="flex flex-col gap-1">
            {cost !== null && (
              <p className="text-display text-text-primary">
                {fill(t.taxes.example, {
                  takeHome: money(cents(EXAMPLE_CENTS)),
                  total: money(cents(cost)),
                })}
              </p>
            )}
            <p className="text-small text-text-secondary">
              {fill(t.taxes.inForce, {
                month: monthLabel(current.month, locale),
              })}
            </p>
          </div>
          <ListBlock className="flex flex-col border-t border-border-default">
            {current.rates.map((r, i) => (
              <li
                key={i}
                className="grid grid-cols-[1fr_auto] gap-x-4 border-b border-border-default py-2 text-body md:grid-cols-[1fr_1fr_auto]"
              >
                <span className="text-body-strong text-text-primary">
                  {r.name}
                </span>
                <span className="order-3 col-span-2 text-small text-text-secondary md:order-none md:col-span-1 md:text-body">
                  {r.kind === "withheld" ? t.taxes.withheld : t.taxes.onTop}
                </span>
                <span className="text-right text-text-primary tabular-nums">
                  {percentText(Number(r.percent), locale)}
                </span>
              </li>
            ))}
          </ListBlock>
        </>
      )}
      {byMonth.length > 0 && (
        <div className="flex flex-col gap-2">
          <h4 className="text-micro text-text-muted uppercase">
            {t.taxes.history}
          </h4>
          <ListBlock className="flex flex-col gap-1 text-small text-text-secondary">
            {byMonth.map((l, i) => {
              const later = byMonth[i - 1];
              const start = monthLabel(l.month, locale);
              let when: string;
              if (l.id === current?.id) {
                // The list in force runs until now, even with a later one planned.
                when = `${start} – ${t.taxes.now}`;
              } else if (later !== undefined) {
                when = `${start} – ${monthLabel(nextMonth(later.month, -1), locale)}`;
              } else {
                when = fill(t.taxes.from, { month: start });
              }
              return (
                <li
                  key={l.id}
                  className="flex items-center justify-between gap-4"
                >
                  <span>
                    {when} ·{" "}
                    {fill(t.taxes.summary, {
                      withheld: percentText(sideTotal(l, "withheld"), locale),
                      onTop: percentText(sideTotal(l, "on_top"), locale),
                    })}
                  </span>
                  {edit && (
                    <button
                      type="button"
                      className="text-small text-accent-text hover:underline"
                      onClick={() => setDeleting(l)}
                    >
                      {t.taxes.delete}
                    </button>
                  )}
                </li>
              );
            })}
          </ListBlock>
        </div>
      )}
      <p className="text-caption text-text-muted">{t.taxes.newListHint}</p>
      {changing && (
        <ChangeTaxes
          orgId={orgId}
          lists={lists}
          current={current}
          onClose={() => setChanging(false)}
        />
      )}
      {deleting !== undefined && (
        <DeleteList
          orgId={orgId}
          list={deleting}
          onClose={() => setDeleting(undefined)}
        />
      )}
    </Card>
  );
}
