import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";

import type { components } from "../api/schema";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { ListBlock } from "../components/ui/ListBlock";
import { Segmented } from "../components/ui/Segmented";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import { fill, useLocale, useT } from "../lib/language";
import { message, type OrganisationSettings, refused } from "./Settings";
import {
  monthLabel,
  monthsText,
  nextMonth,
  percentText,
  recalculated,
  thisMonth,
} from "./SettingsTaxes";
import { SettingsVat } from "./SettingsVat";

// Tax and Card fee in Settings (the month_economics feature, #1315): what is in force and since when, the history,
// Change from a month and Delete. The two work the same way; a tax also has what it is taken of. See
// docs/web/economics.md#settings and docs/operations/economics/point-economics.md#taxes.

type Base = components["schemas"]["TaxBase"];

/** A tax, or a card fee, which has no base. */
interface Rate {
  id: string;
  month: string;
  rate: string;
  base?: Base;
}

type Kind = "tax" | "card_fee";

/** `5% of the revenue`, `20% of the profit`. */
export function taxText(
  tax: { base: Base; rate: string },
  t: Dictionary,
  locale: string,
): string {
  return fill(
    tax.base === "revenue" ? t.economics.ofRevenue : t.economics.ofProfit,
    { rate: percentText(Number(tax.rate), locale) },
  );
}

/** A rate as the history has it: a tax with what it is taken of, a card fee alone. */
function rateText(r: Rate, t: Dictionary, locale: string): string {
  return r.base === undefined
    ? percentText(Number(r.rate), locale)
    : taxText({ base: r.base, rate: r.rate }, t, locale);
}

/** When an entry of a history was in force, `later` the one after it: `March 2025 – December 2025`, `from January 2027`. */
export function whenText(
  entry: { id: string; month: string },
  later: { month: string } | undefined,
  current: { id: string } | undefined,
  t: Dictionary,
  locale: string,
): string {
  const start = monthLabel(entry.month, locale);
  if (entry.id === current?.id) {
    // The one in force runs until now, even with a later one planned.
    return `${start} – ${t.economics.now}`;
  }
  if (later === undefined) {
    return fill(t.economics.from, { month: start });
  }
  const end = nextMonth(later.month, -1);
  return end === entry.month ? start : `${start} – ${monthLabel(end, locale)}`;
}

/** The latest of the rates before a month: what the months before it keep. */
function before(month: string, rates: Rate[]): Rate | undefined {
  return rates
    .filter((r) => r.month < month)
    .sort((a, b) => b.month.localeCompare(a.month))[0];
}

/** Change from a month: past, present or to come, this one by default. */
function ChangeRate({
  kind,
  orgId,
  rates,
  current,
  onClose,
}: {
  kind: Kind;
  orgId: string;
  rates: Rate[];
  current: Rate | undefined;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const formId = useId();
  const t = useT();
  const locale = useLocale();
  const now = thisMonth();
  const [month, setMonth] = useState(now);
  const [base, setBase] = useState<Base>(current?.base ?? "revenue");
  const [rate, setRate] = useState(
    current === undefined
      ? ""
      : Number(current.rate).toLocaleString(locale, {
          maximumFractionDigits: 2,
        }),
  );
  const title =
    kind === "tax" ? t.economics.changeTax : t.economics.changeCardFee;
  const typed = rate.trim().replace(",", ".").replace(/%$/, "").trim();
  const save = useMutation({
    mutationFn: async () => {
      const params = { path: { org_id: orgId, month } };
      const { data, error, response } =
        kind === "tax"
          ? await client.PUT("/v1/orgs/{org_id}/taxes/{month}", {
              params,
              body: { base, rate: typed },
            })
          : await client.PUT("/v1/orgs/{org_id}/card-fees/{month}", {
              params,
              body: { rate: typed },
            });
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "settings"],
      });
      onClose();
    },
  });
  // The month is empty while it is being typed over.
  const chosen = /^\d{4}-\d{2}$/.test(month);
  const months = chosen ? recalculated(month, rates, now) : null;
  const kept = before(month, rates);
  let keeps =
    kind === "tax" ? t.economics.beforeNoTax : t.economics.beforeNoCardFee;
  if (kept !== undefined && Number(kept.rate) !== 0) {
    keeps = fill(t.economics.before, { what: rateText(kept, t, locale) });
  }
  return (
    <Modal
      title={title}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.economics.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={save.isPending}
          >
            {t.economics.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        aria-label={title}
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        {kind === "tax" && (
          <div className="flex flex-col gap-1">
            <span className="text-body-strong text-text-primary">
              {t.economics.taken}
            </span>
            <div className="*:w-full *:*:flex-1">
              <Segmented
                label={t.economics.taken}
                value={base}
                options={[
                  { value: "revenue", label: t.economics.onRevenue },
                  { value: "profit", label: t.economics.onProfit },
                ]}
                onChange={setBase}
              />
            </div>
          </div>
        )}
        <div className="grid gap-4 md:grid-cols-2">
          <Input
            label={t.economics.rate}
            inputMode="decimal"
            required
            value={rate}
            onChange={(e) => setRate(e.target.value)}
          />
          <Input
            label={t.economics.month}
            type="month"
            required
            value={month}
            onChange={(e) => setMonth(e.target.value)}
          />
        </div>
        {chosen && (
          <Banner
            title={
              months === null
                ? undefined
                : fill(t.economics.recalculates, {
                    months: monthsText(months, locale, t.economics.and),
                  })
            }
          >
            <p>{keeps}</p>
          </Banner>
        )}
        {/* A rate of 0 stops the fee: from then on it is entered by hand again. */}
        {kind === "card_fee" && !(typed !== "" && Number(typed) === 0) && (
          <p className="text-small text-text-secondary">
            {t.economics.notByHand}
          </p>
        )}
        {save.isError && <Banner tone="error">{message(save.error)}</Banner>}
      </form>
    </Modal>
  );
}

/** Delete one entered by mistake, confirmed, with the months it recalculates. */
function DeleteRate({
  kind,
  orgId,
  rate,
  rates,
  onClose,
}: {
  kind: Kind;
  orgId: string;
  rate: Rate;
  rates: Rate[];
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const t = useT();
  const locale = useLocale();
  const months = recalculated(rate.month, rates, thisMonth());
  const remove = useMutation({
    mutationFn: async () => {
      const params = { path: { org_id: orgId, month: rate.month } };
      const { error, response } =
        kind === "tax"
          ? await client.DELETE("/v1/orgs/{org_id}/taxes/{month}", { params })
          : await client.DELETE("/v1/orgs/{org_id}/card-fees/{month}", {
              params,
            });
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
      title={fill(
        kind === "tax" ? t.economics.deleteTax : t.economics.deleteCardFee,
        { month: monthLabel(rate.month, locale) },
      )}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.economics.cancel}</Button>
          <Button
            variant="danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            {t.economics.delete}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-body text-text-secondary">
          {t.economics.deleteHint}
        </p>
        {months !== null && (
          <Banner>
            {fill(t.economics.recalculates, {
              months: monthsText(months, locale, t.economics.and),
            })}
          </Banner>
        )}
        {remove.isError && (
          <Banner tone="error">{message(remove.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** The section of the tax or of the card fee. settings.edit changes it from a month and deletes one. */
function RateSection({
  kind,
  orgId,
  rates,
  current,
  edit,
}: {
  kind: Kind;
  orgId: string;
  rates: Rate[];
  current: Rate | undefined;
  edit: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const [changing, setChanging] = useState(false);
  const [deleting, setDeleting] = useState<Rate | undefined>();
  const counted = current !== undefined && Number(current.rate) !== 0;
  let head = kind === "tax" ? t.economics.noTax : t.economics.noCardFee;
  if (counted) {
    head =
      current.base === undefined
        ? fill(t.economics.ofCard, {
            rate: percentText(Number(current.rate), locale),
          })
        : rateText(current, t, locale);
  }
  // The history, the latest first: each until the month before the next one.
  const byMonth = [...rates].sort((a, b) => b.month.localeCompare(a.month));
  return (
    <Card
      title={kind === "tax" ? t.economics.tax : t.economics.cardFee}
      action={
        edit && (
          <Button onClick={() => setChanging(true)}>
            {t.economics.changeFromMonth}
          </Button>
        )
      }
    >
      <div className="flex flex-col gap-1">
        <p
          className={
            counted
              ? "text-display text-text-primary"
              : "text-body text-text-secondary"
          }
        >
          {head}
        </p>
        {current !== undefined && (
          <p className="text-small text-text-secondary">
            {fill(t.economics.inForce, {
              month: monthLabel(current.month, locale),
            })}
          </p>
        )}
      </div>
      {byMonth.length > 0 && (
        <div className="flex flex-col gap-2">
          <h4 className="text-micro text-text-muted uppercase">
            {t.economics.history}
          </h4>
          <ListBlock className="flex flex-col gap-1 text-small text-text-secondary">
            {byMonth.map((r, i) => {
              const when = whenText(r, byMonth[i - 1], current, t, locale);
              return (
                <li
                  key={r.id}
                  className="flex items-center justify-between gap-4"
                >
                  <span>
                    {when} · {rateText(r, t, locale)}
                  </span>
                  {edit && (
                    <button
                      type="button"
                      className="text-small text-accent-text hover:underline"
                      onClick={() => setDeleting(r)}
                    >
                      {t.economics.delete}
                    </button>
                  )}
                </li>
              );
            })}
          </ListBlock>
        </div>
      )}
      {changing && (
        <ChangeRate
          kind={kind}
          orgId={orgId}
          rates={rates}
          current={current}
          onClose={() => setChanging(false)}
        />
      )}
      {deleting !== undefined && (
        <DeleteRate
          kind={kind}
          orgId={orgId}
          rate={deleting}
          rates={rates}
          onClose={() => setDeleting(undefined)}
        />
      )}
    </Card>
  );
}

/** The sections Tax and Card fee, of month_economics, and VAT between them, of vat. */
export function SettingsEconomics({
  orgId,
  settings,
  monthEconomics,
  vat,
  edit,
}: {
  orgId: string;
  settings: OrganisationSettings;
  monthEconomics: boolean;
  vat: boolean;
  edit: boolean;
}) {
  return (
    <>
      {monthEconomics && (
        <RateSection
          kind="tax"
          orgId={orgId}
          rates={settings.taxes ?? []}
          current={settings.tax}
          edit={edit}
        />
      )}
      {vat && (
        <SettingsVat
          orgId={orgId}
          changes={settings.vat_changes ?? []}
          current={settings.vat}
          edit={edit}
        />
      )}
      {monthEconomics && (
        <RateSection
          kind="card_fee"
          orgId={orgId}
          rates={settings.card_fees ?? []}
          current={settings.card_fee}
          edit={edit}
        />
      )}
    </>
  );
}
