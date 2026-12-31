import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";

import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { ListBlock } from "../components/ui/ListBlock";
import { Segmented } from "../components/ui/Segmented";
import { Select } from "../components/ui/Select";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import { fill, useLocale, useT } from "../lib/language";
import { rateOf, type Vat } from "../lib/vat";
import { message, refused } from "./Settings";
import { whenText } from "./SettingsEconomics";
import { monthLabel, nextMonth, percentText, thisMonth } from "./SettingsTaxes";

// VAT in Settings (the vat feature, #1319): paid or not and since when, the history, Change from a month and Delete, both
// only for a month to come. See docs/web/economics.md#settings and docs/operations/economics/point-economics.md#vat.

/** `Paid, 21% offered`, `Not paid`. */
function vatText(v: Vat | undefined, t: Dictionary, locale: string): string {
  return v?.pays === true
    ? fill(t.vat.paid, { rate: percentText(Number(v.rate), locale) })
    : t.vat.notPaid;
}

/** Reloads the settings and what sums are entered by. */
function useChanged(orgId: string) {
  const queryClient = useQueryClient();
  return async () => {
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "settings"],
    });
    await queryClient.invalidateQueries({ queryKey: ["orgs", orgId, "vat"] });
  };
}

/** Change from a month to come, the next one by default: the current and the past ones are not offered. */
function ChangeVat({
  orgId,
  changes,
  onClose,
}: {
  orgId: string;
  changes: readonly Vat[];
  onClose: () => void;
}) {
  const formId = useId();
  const t = useT();
  const locale = useLocale();
  const changed = useChanged(orgId);
  const now = thisMonth();
  const next = Array.from({ length: 12 }, (_, i) => nextMonth(now, i + 1));
  // A change planned further ahead can be changed too.
  const months = [
    ...new Set([
      ...next,
      ...changes.map((c) => c.month).filter((m) => m > now),
    ]),
  ].sort();
  const [month, setMonth] = useState(nextMonth(now));
  const [pays, setPays] = useState<"yes" | "no">("yes");
  // The changes are the latest first: the last rate offered.
  const last = changes.find((c) => c.pays)?.rate;
  const [rate, setRate] = useState(
    last === undefined
      ? ""
      : Number(last).toLocaleString(locale, { maximumFractionDigits: 2 }),
  );
  const valid = rateOf(rate);
  const save = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/vat/{month}",
        {
          params: { path: { org_id: orgId, month } },
          body:
            pays === "yes"
              ? { pays: true, rate: valid ?? rate }
              : { pays: false },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  return (
    <Modal
      title={t.vat.change}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {t.economics.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            type="submit"
            form={formId}
            disabled={save.isPending || (pays === "yes" && valid === undefined)}
          >
            {t.economics.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        aria-label={t.vat.change}
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <div className="flex flex-col gap-1">
          <span className="text-body-strong text-text-primary">
            {t.vat.organisation}
          </span>
          <div className="*:w-full *:*:flex-1">
            <Segmented
              label={t.vat.organisation}
              value={pays}
              options={[
                { value: "yes", label: t.vat.pays },
                { value: "no", label: t.vat.doesNotPay },
              ]}
              onChange={(v) => {
                setPays(v);
                save.reset();
              }}
            />
          </div>
        </div>
        <div className="grid gap-4 md:grid-cols-2">
          {pays === "yes" && (
            <Input
              label={t.vat.rateOffered}
              inputMode="decimal"
              required
              value={rate}
              error={
                rate.trim() !== "" && valid === undefined
                  ? t.vat.rateFormat
                  : undefined
              }
              onChange={(e) => {
                setRate(e.target.value);
                save.reset();
              }}
            />
          )}
          <Select
            label={t.vat.month}
            value={month}
            onChange={(v) => {
              setMonth(v);
              save.reset();
            }}
            options={months.map((m) => ({
              value: m,
              label: monthLabel(m, locale),
            }))}
          />
        </div>
        <Banner
          title={fill(pays === "yes" ? t.vat.withRate : t.vat.withoutRate, {
            month: monthLabel(month, locale),
          })}
        >
          <p>{t.vat.before}</p>
        </Banner>
        {save.isError && <Banner tone="error">{message(save.error)}</Banner>}
      </form>
    </Modal>
  );
}

/** Delete a change whose month has not begun, confirmed. */
function DeleteVat({
  orgId,
  change,
  onClose,
}: {
  orgId: string;
  change: Vat;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const changed = useChanged(orgId);
  const remove = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/vat/{month}",
        { params: { path: { org_id: orgId, month: change.month } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.vat.deleteTitle, {
        month: monthLabel(change.month, locale),
      })}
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
        <p className="text-body text-text-secondary">{t.vat.deleteHint}</p>
        {remove.isError && (
          <Banner tone="error">{message(remove.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** The section VAT. settings.edit changes it from a month to come and deletes one that has not begun. */
export function SettingsVat({
  orgId,
  changes,
  current,
  edit,
}: {
  orgId: string;
  // Every change, the latest first.
  changes: readonly Vat[];
  // The one in force this month.
  current: Vat | undefined;
  edit: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const [changing, setChanging] = useState(false);
  const [deleting, setDeleting] = useState<Vat | undefined>();
  const now = thisMonth();
  return (
    <Card
      title={t.vat.vat}
      action={
        edit && (
          <Button onClick={() => setChanging(true)}>
            {t.economics.changeFromMonth}
          </Button>
        )
      }
    >
      <div className="flex flex-col gap-1">
        <p className="text-display text-text-primary">
          {vatText(current, t, locale)}
        </p>
        {current !== undefined && (
          <p className="text-small text-text-secondary">
            {fill(t.economics.inForce, {
              month: monthLabel(current.month, locale),
            })}
          </p>
        )}
      </div>
      {changes.length > 0 && (
        <div className="flex flex-col gap-2">
          <h4 className="text-micro text-text-muted uppercase">
            {t.economics.history}
          </h4>
          <ListBlock className="flex flex-col gap-1 text-small text-text-secondary">
            {changes.map((c, i) => (
              <li
                key={c.id}
                className="flex items-center justify-between gap-4"
              >
                <span>
                  {whenText(c, changes[i - 1], current, t, locale)} ·{" "}
                  {vatText(c, t, locale)}
                </span>
                {edit && c.month > now && (
                  <button
                    type="button"
                    className="text-small text-accent-text hover:underline"
                    onClick={() => setDeleting(c)}
                  >
                    {t.economics.delete}
                  </button>
                )}
              </li>
            ))}
          </ListBlock>
        </div>
      )}
      {changing && (
        <ChangeVat
          orgId={orgId}
          changes={changes}
          onClose={() => setChanging(false)}
        />
      )}
      {deleting !== undefined && (
        <DeleteVat
          orgId={orgId}
          change={deleting}
          onClose={() => setDeleting(undefined)}
        />
      )}
    </Card>
  );
}
