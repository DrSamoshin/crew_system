import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useId, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { pinnedFilters } from "../components/ui/pinned";
import { named, Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { Toggle } from "../components/ui/Toggle";
import { client } from "../lib/client";
import { formatDate } from "../lib/format";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { useMoney } from "../lib/money";
import { useAccess } from "../lib/queries";
import { offeredOn, rateOf, useVat } from "../lib/vat";
import { amountOf, monthly, monthYear, type Place } from "./CostDialogs";
import { SHARED } from "./DesignCosts";
import { sum } from "./DesignPayroll";
import { thisMonth } from "./SettingsTaxes";
import { message, refused } from "./Staff";
import { SumWithVat } from "./SumWithVat";

// The Equipment tab of Economics, built from the mock-ups (the equipment feature): the items the
// organisation bought — where each stands, its price, useful life, a month's write-off and what is
// left — filtered by point (Shared among them), the items in use or, with the toggle, those
// out of use alone. With costs.edit
// Add equipment opens its dialog, which says what a month will cost. The figures are the server's.
// See docs/web/costs.md#equipment and docs/web/design.md.

type EquipmentItem = components["schemas"]["EquipmentItem"];
type NewEquipment = components["schemas"]["NewEquipment"];

/** `1 Mar 2025`, `1 мар. 2025`. */
function day(d: string, locale: string): string {
  return formatDate(new Date(`${d}T00:00:00Z`), locale, "UTC");
}

/** The month before this one, YYYY-MM: the last full month. */
function lastFullMonth(now = new Date()): string {
  const d = new Date(Date.UTC(now.getFullYear(), now.getMonth() - 1, 1));
  return d.toISOString().slice(0, 7);
}

/** `/orgs/{org_id}/equipment` from the mock-ups. See docs/web/costs.md#equipment. */
export function DesignEquipment() {
  const { orgId = "" } = useParams();
  const navigate = useNavigate();
  const [{ point, out_of_use: outOfUse }, set] = useListView({
    point: "",
    out_of_use: false,
  });
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const access = useAccess(orgId);
  const [adding, setAdding] = useState(false);
  // While the organisation pays VAT the totals say that they are with it.
  const withVat = offeredOn(useVat(orgId), thisMonth()) !== undefined;
  const totalLabel = (label: string) =>
    withVat ? fill(t.vat.labelWith, { label }) : label;

  const list = (out: boolean) => ({
    queryKey: ["orgs", orgId, "equipment", out],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/equipment",
        {
          params: {
            path: { org_id: orgId },
            query: out ? { out_of_use: true } : {},
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const items = useQuery(list(outOfUse));

  // The block of the list, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(items.data !== undefined, block);

  // Where the reader reads and edits: org.costs.view and .edit everything, shared items included;
  // the point rights the points they reach (docs/operations/economics/costs.md#rights).
  const rights = access.data?.rights.map((r) => r.right) ?? [];
  const everything = rights.includes("org.costs.view");
  const manages = rights.includes("org.costs.edit");
  const editsSomewhere =
    manages ||
    rights.includes("point.costs.edit") ||
    (access.data?.points ?? []).some((p) =>
      p.rights.includes("point.costs.edit"),
    );
  // The points an item may be added at, with their closing dates.
  const costPoints = useQuery({
    queryKey: ["orgs", orgId, "cost-points"],
    enabled: editsSomewhere,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/cost-points",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const places: Place[] = (costPoints.data ?? [])
    .map((p) => ({
      id: p.id,
      name: p.name,
      ...(p.closes_on !== undefined && { closesOn: p.closes_on }),
    }))
    .sort((a, b) => a.name.localeCompare(b.name, locale));
  const canAdd = places.length > 0 || manages;

  const all = items.data ?? [];
  // The points of the filter: those the items stand at.
  const offered = new Map<string, string>();
  for (const i of all) {
    if (i.point_id !== undefined) {
      offered.set(i.point_id, i.point_name ?? "");
    }
  }
  // A point chosen before the toggle goes on filtering: when nothing shown now stands there, its name
  // comes from the other items.
  const carried =
    point !== "" &&
    point !== SHARED &&
    items.data !== undefined &&
    !offered.has(point);
  const others = useQuery({ ...list(!outOfUse), enabled: carried });
  const carriedName = carried
    ? others.data?.find((i) => i.point_id === point)?.point_name
    : undefined;
  if (carriedName !== undefined) {
    offered.set(point, carriedName);
  }
  const shown = all.filter((i) =>
    point === ""
      ? true
      : point === SHARED
        ? i.point_id === undefined
        : i.point_id === point,
  );
  const whereOf = (i: EquipmentItem) =>
    i.point_id === undefined ? t.equipment.shared : (i.point_name ?? "");
  const lifeOf = (i: EquipmentItem) =>
    fill(pluralText(language, i.useful_life_months, t.equipment.months), {
      count: String(i.useful_life_months),
    });
  const note = fill(t.equipment.note, {
    month: monthYear(lastFullMonth(), locale),
  });

  const filters = (
    <div
      className={`flex flex-wrap items-center justify-between gap-3 ${pinnedFilters}`}
    >
      <Select
        compact
        aria-label={t.equipment.point}
        className="max-md:w-full md:w-56"
        value={point}
        onChange={(v) => set({ point: v })}
        empty={
          everything ? t.equipment.allPointsAndShared : t.equipment.allPoints
        }
        search
        options={[
          ...[...offered]
            .sort(([, a], [, b]) => a.localeCompare(b, locale))
            .map(([id, name]) => ({ value: id, label: name })),
          ...(everything ? [{ value: SHARED, label: t.equipment.shared }] : []),
        ]}
      />
      <Toggle
        checked={outOfUse}
        onChange={(on) => set({ out_of_use: on })}
        label={t.equipment.showOnlyOutOfUse}
      />
    </div>
  );

  let body: ReactNode;
  if (items.isError) {
    body = (
      <ErrorPanel
        title={t.equipment.loadFailed}
        onRetry={() => void items.refetch()}
      />
    );
  } else if (items.data === undefined) {
    body = <SkeletonRows rows={6} />;
  } else if (outOfUse && all.length === 0) {
    body = <EmptyState title={t.equipment.nothingOutOfUse} />;
  } else if (shown.length === 0) {
    body =
      point === "" ? (
        <EmptyState title={t.equipment.none} help={t.equipment.noneHelp} />
      ) : (
        <EmptyState
          title={t.equipment.nothingFound}
          help={t.equipment.nothingFoundHelp}
        />
      );
  } else {
    const monthTotal = sum(shown.map((i) => i.month_write_off));
    body = (
      <>
        <div className="flex flex-col gap-3 max-md:hidden">
          <Table
            opensRows
            scrolls
            onBlock={setBlock}
            columns={[
              { label: t.equipment.equipment },
              { label: t.equipment.where },
              { label: t.equipment.price, align: "right" },
              { label: t.equipment.usefulLife, align: "right" },
              { label: t.equipment.aMonth, align: "right" },
              { label: t.equipment.left, align: "right" },
            ]}
            total={
              <>
                <th
                  scope="row"
                  colSpan={2}
                  className="px-4 text-left text-body-strong"
                >
                  {totalLabel(t.equipment.total)}
                </th>
                <td className="px-4 text-right font-semibold tabular-nums">
                  {money(sum(shown.map((i) => i.price)))}
                </td>
                <td />
                <td className="px-4 text-right font-semibold tabular-nums">
                  {money(monthTotal)}
                </td>
                <td className="px-4 text-right font-semibold tabular-nums">
                  {money(sum(shown.map((i) => i.left)))}
                </td>
                <td />
              </>
            }
          >
            {shown.map((i) => (
              <TableRow
                key={i.id}
                onOpen={() => void navigate(`/orgs/${orgId}/equipment/${i.id}`)}
              >
                <TableCell>
                  <RowTitle
                    title={i.name}
                    secondary={fill(t.equipment.bought, {
                      date: day(i.bought_on, locale),
                    })}
                  />
                </TableCell>
                <TableCell>{whereOf(i)}</TableCell>
                <TableCell align="right">{money(i.price)}</TableCell>
                <TableCell align="right">{lifeOf(i)}</TableCell>
                <TableCell align="right">{money(i.month_write_off)}</TableCell>
                <TableCell align="right">
                  <span className="font-semibold">{money(i.left)}</span>
                </TableCell>
              </TableRow>
            ))}
          </Table>
          <p className="text-caption text-text-muted">{note}</p>
        </div>
        <div className="flex flex-col gap-3 md:hidden">
          <p className="flex items-baseline justify-between gap-3 text-small text-text-secondary">
            <span>{totalLabel(t.equipment.writtenOffAMonth)}</span>
            <span className="text-body-strong text-text-primary tabular-nums">
              {money(monthTotal)}
            </span>
          </p>
          <ul className="flex flex-col gap-3">
            {shown.map((i) => (
              <li key={i.id} aria-label={i.name}>
                <Link
                  to={`/orgs/${orgId}/equipment/${i.id}`}
                  className="flex flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4 hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-accent-default"
                >
                  <span className="flex items-baseline justify-between gap-3">
                    <span className="text-body-strong text-text-primary">
                      {i.name}
                    </span>
                    <span className="text-body-strong text-text-primary tabular-nums">
                      {money(i.month_write_off)}
                    </span>
                  </span>
                  <span className="flex items-baseline justify-between gap-3 text-caption text-text-muted">
                    <span>{whereOf(i)}</span>
                    <span>
                      {fill(t.equipment.leftAmount, { amount: money(i.left) })}
                    </span>
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </div>
      </>
    );
  }

  return (
    <section className={canAdd ? "max-md:pb-20" : undefined}>
      <SectionHeader
        action={
          canAdd && (
            <Button
              variant="primary"
              className="max-md:hidden"
              onClick={() => setAdding(true)}
            >
              {t.equipment.addEquipment}
            </Button>
          )
        }
      />
      <div className="flex flex-col gap-4">
        {filters}
        {body}
      </div>
      {canAdd && (
        <div className="fixed inset-x-0 bottom-0 border-t border-border-default bg-bg-canvas p-4 md:hidden">
          <Button
            variant="primary"
            large
            className="w-full"
            onClick={() => setAdding(true)}
          >
            {t.equipment.addEquipment}
          </Button>
        </div>
      )}
      {adding && (
        <AddEquipment
          orgId={orgId}
          places={places}
          sharedOffered={manages}
          filtered={point}
          onClose={() => setAdding(false)}
        />
      )}
    </section>
  );
}

const LIFE = /^[1-9][0-9]{0,4}$/;

/**
 * Adds an item: name, point or Shared, date bought, price and useful life in months, saying what a
 * month will cost. A point with a closing date, past or still ahead, is not offered, whatever the
 * date bought (docs/operations/economics/costs.md#closing-a-point).
 */
function AddEquipment({
  orgId,
  places,
  sharedOffered,
  filtered,
  onClose,
}: {
  orgId: string;
  places: readonly Place[];
  sharedOffered: boolean;
  filtered: string;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const money = useMoney();
  const formId = useId();
  const queryClient = useQueryClient();
  // A point with a closing date is not offered, whatever the date bought: the item would be left
  // standing at a closed point.
  const open = places.filter((p) => p.closesOn === undefined);
  const start =
    (filtered === SHARED && sharedOffered) ||
    open.some((p) => p.id === filtered)
      ? filtered
      : (open[0]?.id ?? (sharedOffered ? SHARED : ""));
  const [typed, setTyped] = useState({
    name: "",
    place: start,
    boughtOn: "",
    price: "",
    // The VAT rate as typed; null while it is the one offered.
    vat: null as string | null,
    life: "",
  });
  const add = useMutation({
    mutationFn: async (body: NewEquipment) => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/equipment",
        { params: { path: { org_id: orgId } }, body },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "equipment"],
      });
      onClose();
    },
  });
  const draft =
    typed.place === SHARED || open.some((p) => p.id === typed.place)
      ? typed
      : { ...typed, place: "" };
  const set = (next: Partial<typeof typed>) => {
    setTyped({ ...draft, ...next });
    add.reset();
  };
  const price = amountOf(draft.price);
  const offered = offeredOn(useVat(orgId), draft.boughtOn);
  const rate = offered === undefined ? undefined : rateOf(draft.vat ?? offered);
  const life =
    LIFE.test(draft.life.trim()) && Number(draft.life) <= 32767
      ? Number(draft.life)
      : undefined;
  const body: NewEquipment | undefined =
    draft.name.trim() === "" ||
    draft.place === "" ||
    draft.boughtOn === "" ||
    price === undefined ||
    (offered !== undefined && rate === undefined) ||
    life === undefined
      ? undefined
      : {
          name: draft.name.trim(),
          ...(draft.place !== SHARED && { point_id: draft.place }),
          bought_on: draft.boughtOn,
          price,
          ...(rate !== undefined && { vat_rate: rate }),
          useful_life_months: life,
        };
  const placeName =
    draft.place === SHARED
      ? t.equipment.shared
      : (places.find((p) => p.id === draft.place)?.name ?? "");
  const monthText =
    body === undefined
      ? undefined
      : fill(
          draft.place === SHARED
            ? t.equipment.monthShared
            : t.equipment.monthAt,
          {
            amount: money(monthly(body.price, body.useful_life_months)),
            point: placeName,
            month: monthYear(body.bought_on.slice(0, 7), locale),
          },
        );
  return (
    <Modal
      title={t.equipment.addAnItem}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {t.equipment.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            type="submit"
            form={formId}
            disabled={add.isPending || body === undefined}
          >
            {t.equipment.addEquipment}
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
            add.mutate(body);
          }
        }}
      >
        <Input
          label={t.equipment.name}
          required
          maxLength={100}
          value={draft.name}
          onChange={(e) => set({ name: e.target.value })}
        />
        <div className="grid grid-cols-2 gap-4">
          <Select
            label={t.equipment.for}
            placeholder={t.equipment.choosePlace}
            value={draft.place}
            onChange={(v) => set({ place: v })}
            search
            options={[
              ...named(open),
              ...(sharedOffered
                ? [{ value: SHARED, label: t.equipment.shared }]
                : []),
            ]}
          />
          <Input
            label={t.equipment.boughtOn}
            type="date"
            required
            value={draft.boughtOn}
            onChange={(e) => set({ boughtOn: e.target.value })}
          />
        </div>
        <div
          className={
            offered === undefined
              ? "grid grid-cols-2 gap-4"
              : "flex flex-col gap-4"
          }
        >
          <SumWithVat
            label={t.equipment.price}
            required
            value={draft.price}
            error={
              draft.price.trim() !== "" && price === undefined
                ? t.equipment.amountFormat
                : undefined
            }
            onChange={(v) => set({ price: v })}
            offered={offered}
            rate={draft.vat}
            onRate={(vat) => set({ vat })}
            none={t.vat.sellerNone}
          />
          <Input
            label={t.equipment.usefulLifeMonths}
            inputMode="numeric"
            required
            value={draft.life}
            error={
              draft.life.trim() !== "" && life === undefined
                ? t.equipment.usefulLifeFormat
                : undefined
            }
            onChange={(e) => set({ life: e.target.value })}
          />
        </div>
        {monthText !== undefined && <Banner tone="info">{monthText}</Banner>}
        {add.error !== null && (
          <Banner tone="error">{message(add.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}
