import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { useParams } from "react-router";

import { SectionHeader } from "../components/DesignFrame";
import { Banner } from "../components/ui/Banner";
import { BlocksPage } from "../components/ui/BlocksPage";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { ListBlock } from "../components/ui/ListBlock";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import { formatDate } from "../lib/format";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { useAccess } from "../lib/queries";
import {
  message,
  type OrganisationSettings,
  refused,
  useSettings,
  utcToday,
} from "./Settings";
import { SettingsDiscounts } from "./SettingsDiscounts";
import { SettingsEconomics } from "./SettingsEconomics";
import { SettingsTags } from "./SettingsTags";
import { PayTaxes } from "./SettingsTaxes";

// The Settings section built from the mock-ups (the design flag): the organisation's name and its
// vacation norm changed from a date. See docs/web/organisation.md#settings and docs/web/design.md.

/** A `YYYY-MM-DD` day as the interface writes it: `1 Jan 2027`. */
function day(d: string, locale: string): string {
  return formatDate(new Date(`${d}T00:00:00Z`), locale, "UTC");
}

/** The day before a `YYYY-MM-DD` day. */
function dayBefore(d: string): string {
  const t = new Date(`${d}T00:00:00Z`);
  t.setUTCDate(t.getUTCDate() - 1);
  return t.toISOString().slice(0, 10);
}

/** The name changes freely; without settings.edit it is read-only. */
function Name({
  orgId,
  settings,
  edit,
}: {
  orgId: string;
  settings: OrganisationSettings;
  edit: boolean;
}) {
  const queryClient = useQueryClient();
  const [name, setName] = useState(settings.name);
  const t = useT();
  const rename = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.PUT("/v1/orgs/{org_id}/name", {
        params: { path: { org_id: orgId } },
        body: { name: name.trim() },
      });
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["orgs", orgId] });
      // The top bar and the organisation list name it too.
      await queryClient.invalidateQueries({ queryKey: ["me"] });
    },
  });
  return (
    <Card>
      <form
        aria-label={t.settings.name}
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          rename.mutate();
        }}
      >
        <div className="flex flex-col gap-3 md:flex-row md:items-end">
          <Input
            className="flex-1"
            label={t.settings.organisationName}
            locked={!edit}
            hint={edit ? undefined : t.settings.needsRight}
            maxLength={100}
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          {edit && (
            <Button
              variant="primary"
              type="submit"
              className="h-10 self-end md:w-24"
              disabled={rename.isPending || name.trim() === ""}
            >
              {t.settings.save}
            </Button>
          )}
        </div>
        {rename.isError && (
          <Banner tone="error">{message(rename.error)}</Banner>
        )}
        {rename.isSuccess && <Banner tone="success">{t.settings.saved}</Banner>}
      </form>
    </Card>
  );
}

/** Changing the norm asks for the day it applies from: today or later. */
function ChangeNorm({
  orgId,
  settings,
  onClose,
}: {
  orgId: string;
  settings: OrganisationSettings;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const formId = useId();
  const today = utcToday();
  const t = useT();
  const [days, setDays] = useState(
    String(settings.vacation_norm?.days_per_year ?? 24),
  );
  const [from, setFrom] = useState(today);
  const change = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/vacation-norms",
        {
          params: { path: { org_id: orgId } },
          body: { days_per_year: Number(days), starts_on: from },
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
      title={t.settings.changeNorm}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.settings.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={change.isPending}
          >
            {t.settings.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          change.mutate();
        }}
      >
        <div className="grid gap-4 md:grid-cols-2">
          <Input
            label={t.settings.from}
            type="date"
            min={today}
            required
            value={from}
            onChange={(e) => setFrom(e.target.value)}
          />
          <Input
            label={t.settings.daysAYear}
            type="number"
            min={0}
            max={32767}
            required
            value={days}
            onChange={(e) => setDays(e.target.value)}
          />
        </div>
        <p className="text-caption text-text-muted">{t.settings.changeHint}</p>
        {change.isError && (
          <Banner tone="error">{message(change.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/** The norm in force, the planned one, "change from a date" and the history. */
function VacationNorm({
  orgId,
  settings,
  edit,
}: {
  orgId: string;
  settings: OrganisationSettings;
  edit: boolean;
}) {
  const [changing, setChanging] = useState(false);
  const today = utcToday();
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const days = (n: number) => pluralText(language, n, t.settings.days);
  const rows = [...settings.vacation_norms].sort((a, b) =>
    a.starts_on.localeCompare(b.starts_on),
  );
  const planned = rows.filter((n) => n.starts_on > today);
  const past = rows.filter((n) => n.starts_on <= today);
  const current = settings.vacation_norm;
  return (
    <Card
      title={t.settings.vacationNorm}
      action={
        edit && (
          <Button onClick={() => setChanging(true)}>
            {t.settings.changeFromDate}
          </Button>
        )
      }
    >
      {current === undefined ? (
        <p className="text-body text-text-secondary">{t.settings.noNorm}</p>
      ) : (
        <div className="flex flex-col gap-1">
          <p className="text-display text-text-primary">
            {days(current.days_per_year)}
          </p>
          <p className="text-small text-text-secondary">
            {fill(t.settings.inForce, { date: day(current.starts_on, locale) })}
          </p>
        </div>
      )}
      {planned.map((n) => (
        <p
          key={n.id}
          className="rounded-small-card border border-accent-border bg-accent-subtle px-3 py-2.5 text-small text-accent-text"
        >
          {fill(t.settings.planned, {
            date: day(n.starts_on, locale),
            days: days(n.days_per_year),
          })}
        </p>
      ))}
      {past.length > 0 && (
        <div className="flex flex-col gap-2">
          <h4 className="text-micro text-text-muted uppercase">
            {t.settings.history}
          </h4>
          <ListBlock className="flex flex-col gap-1 text-small text-text-secondary">
            {past
              .map((n, i) => {
                const next = past[i + 1];
                const until =
                  next === undefined
                    ? t.settings.now
                    : day(dayBefore(next.starts_on), locale);
                return (
                  <li key={n.id}>
                    {day(n.starts_on, locale)} – {until} ·{" "}
                    {days(n.days_per_year)}
                  </li>
                );
              })
              .reverse()}
          </ListBlock>
        </div>
      )}
      <p className="text-caption text-text-muted">{t.settings.newNormHint}</p>
      {changing && (
        <ChangeNorm
          orgId={orgId}
          settings={settings}
          onClose={() => setChanging(false)}
        />
      )}
    </Card>
  );
}

/**
 * `/orgs/{org_id}/settings` from the mock-ups: the organisation's name and its vacation norm —
 * settings.view to see, settings.edit to change; without it the values are read-only and no
 * action is shown. With payTaxes (the pay_taxes feature) also the taxes on pay; with discountsAndTags
 * the lists of discounts and tags; with monthEconomics the tax and the card fee; with vat the
 * VAT. See docs/web/organisation.md#settings.
 */
export function DesignSettings({
  payTaxes = false,
  discountsAndTags = false,
  monthEconomics = false,
  vat = false,
}: {
  payTaxes?: boolean;
  // The discounts_and_tags feature: the lists of discounts (#1113) and tags (#1114).
  discountsAndTags?: boolean;
  // The month_economics feature: the tax and the card fee (#1315).
  monthEconomics?: boolean;
  // The vat feature: whether the organisation pays VAT (#1319).
  vat?: boolean;
}) {
  const { orgId = "" } = useParams();
  const access = useAccess(orgId);
  const held = (r: string) =>
    access.data?.rights.some((e) => e.right === r) ?? false;
  const view = held("org.settings.view");
  const edit = held("org.settings.edit");
  const settings = useSettings(orgId, view);
  const t = useT();

  if (!view) {
    return (
      <p className="text-body text-text-secondary">{t.settings.noRight}</p>
    );
  }
  let body;
  if (settings.isError) {
    body = (
      <ErrorPanel
        title={t.settings.loadFailed}
        onRetry={() => void settings.refetch()}
      />
    );
  } else if (settings.data === undefined) {
    body = <SkeletonRows rows={2} />;
  } else {
    body = (
      <>
        <Name
          key={settings.data.name}
          edit={edit}
          orgId={orgId}
          settings={settings.data}
        />
        <VacationNorm edit={edit} orgId={orgId} settings={settings.data} />
        {payTaxes && (
          <PayTaxes edit={edit} orgId={orgId} settings={settings.data} />
        )}
        {discountsAndTags && <SettingsDiscounts edit={edit} orgId={orgId} />}
        {discountsAndTags && <SettingsTags edit={edit} orgId={orgId} />}
        {(monthEconomics || vat) && (
          <SettingsEconomics
            monthEconomics={monthEconomics}
            vat={vat}
            edit={edit}
            orgId={orgId}
            settings={settings.data}
          />
        )}
        <p className="text-caption text-text-muted">
          {t.settings.deactivatedByCrew}
        </p>
      </>
    );
  }
  return (
    <BlocksPage className="max-w-2xl">
      <SectionHeader subtitle={settings.data?.name} />
      <div className="flex flex-col gap-6">{body}</div>
    </BlocksPage>
  );
}
