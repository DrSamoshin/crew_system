import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft } from "lucide-react";
import { type FormEvent, type ReactNode, useId, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { Segmented } from "../components/ui/Segmented";
import { named, Select } from "../components/ui/Select";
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
import { backToList } from "../lib/listView";
import { useMoney } from "../lib/money";
import { useAccess } from "../lib/queries";
import { offeredOn, rateOf, useVat, vatIn } from "../lib/vat";
import { AddCost, amountOf, monthYear, type Place } from "./CostDialogs";
import { monthName, SHARED, whenOf } from "./DesignCosts";
import { sum } from "./DesignPayroll";
import { rightsOf } from "./EmployeeCard";
import { EditItem } from "./EquipmentEdit";
import { thisMonth } from "./SettingsTaxes";
import { message, refused } from "./Staff";
import { SumWithVat } from "./SumWithVat";

// The card of an item (the equipment feature), built from the mock-ups: the write-off — price, a
// month's part, written off, left, until when; the maintenance — the costs that name the item, with
// Add cost; where it stands and stood, with Move; and Take out of use, or Delete while no cost names
// it; Edit corrects a mistake (EquipmentEdit). The figures are the server's. See docs/web/costs.md#equipment and
// docs/operations/economics/equipment.md.

type EquipmentCard = components["schemas"]["EquipmentCard"];
type Cost = components["schemas"]["Cost"];

/** `1 Feb 2026`, `1 февр. 2026`. */
function day(d: string, locale: string): string {
  return formatDate(new Date(`${d}T00:00:00Z`), locale, "UTC");
}

/** The month before this one, YYYY-MM: the last full month. */
function lastFullMonth(now = new Date()): string {
  return new Date(Date.UTC(now.getFullYear(), now.getMonth() - 1, 1))
    .toISOString()
    .slice(0, 7);
}

/** `/orgs/{org_id}/equipment/{equipment_id}` from the mock-ups. */
export function EquipmentCard() {
  const { orgId = "", equipmentId = "" } = useParams();
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const access = useAccess(orgId);
  const [dialog, setDialog] = useState<
    "move" | "out" | "delete" | "cost" | "edit" | null
  >(null);
  const vat = useVat(orgId);

  const card = useQuery({
    queryKey: ["orgs", orgId, "equipment", "card", equipmentId],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/equipment/{equipment_id}",
        { params: { path: { org_id: orgId, equipment_id: equipmentId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const held = rightsOf(access.data);
  const manages = held.org.has("org.costs.edit");
  const editsSomewhere = manages || held.anywhere("point.costs.edit");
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
  const categories = useQuery({
    queryKey: ["orgs", orgId, "cost-categories"],
    enabled: editsSomewhere,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/cost-categories",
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

  const back = (
    <Link
      {...backToList(`/orgs/${orgId}/equipment`)}
      className="inline-flex items-center gap-1 self-start text-small text-text-secondary"
    >
      <Icon icon={ChevronLeft} />
      {t.equipment.back}
    </Link>
  );
  if (card.isError) {
    return (
      <ErrorPanel
        title={t.equipment.cardLoadFailed}
        onRetry={() => void card.refetch()}
      />
    );
  }
  const data = card.data;
  if (data === undefined) {
    return <SkeletonRows rows={4} />;
  }
  const item = data.item;
  const pointId = item.point_id;
  const where =
    pointId === undefined ? t.equipment.shared : (item.point_name ?? "");
  // costs.edit where the item stands: at its point, or org.costs.edit for a shared item.
  const edits =
    pointId === undefined
      ? manages
      : manages || held.at("point.costs.edit", pointId);
  const out = item.out_of_use_on !== undefined;
  const acts = edits;
  const current = data.places[0];
  const history = data.places.slice(1);
  const placeName = (p: { point_id?: string; point_name?: string }) =>
    p.point_id === undefined ? t.equipment.shared : (p.point_name ?? "");
  const months =
    Number(item.month_write_off) > 0
      ? Math.min(
          item.useful_life_months,
          Math.round(Number(data.written_off) / Number(item.month_write_off)),
        )
      : 0;
  const share =
    Number(item.price) > 0
      ? Math.min(
          100,
          Math.max(0, (Number(data.written_off) / Number(item.price)) * 100),
        )
      : 0;
  const life = fill(
    pluralText(language, item.useful_life_months, t.equipment.months),
    {
      count: String(item.useful_life_months),
    },
  );
  // What the maintenance has cost so far: the one-off costs, while no recurring one names the item.
  const spent = data.costs.every((c) => c.kind === "one_off")
    ? sum(data.costs.map((c) => c.amount))
    : undefined;

  // While the organisation pays VAT the sums say that they are with it.
  const withVat = offeredOn(vat, thisMonth()) !== undefined;
  const sumsLabel = (label: string) =>
    withVat ? fill(t.vat.labelWith, { label }) : label;
  const writeOff = (
    <Card title={sumsLabel(t.equipment.writeOff)}>
      <dl className="grid grid-cols-4 gap-4 max-md:hidden">
        {[
          [t.equipment.price, money(item.price)],
          [t.equipment.usefulLife, life],
          [t.equipment.aMonth, money(item.month_write_off)],
          [t.equipment.ends, day(data.until, locale)],
        ].map(([label, value]) => (
          <div key={label} className="flex flex-col gap-0.5">
            <dt className="text-caption text-text-muted">{label}</dt>
            <dd className="text-body-strong text-text-primary tabular-nums">
              {value}
            </dd>
          </div>
        ))}
      </dl>
      <dl className="flex flex-col gap-1 text-small md:hidden">
        {[
          [t.equipment.price, money(item.price)],
          [
            fill(t.equipment.aMonthFor, { months: life }),
            money(item.month_write_off),
          ],
          [t.equipment.ends, day(data.until, locale)],
        ].map(([label, value]) => (
          <div key={label} className="flex justify-between">
            <dt className="text-text-secondary">{label}</dt>
            <dd className="text-text-primary tabular-nums">{value}</dd>
          </div>
        ))}
      </dl>
      <div
        role="progressbar"
        aria-label={t.equipment.writtenOff}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(share)}
        className="h-2 overflow-hidden rounded-full bg-bg-muted"
      >
        <div
          className="h-full rounded-full bg-accent-default"
          style={{ width: `${share}%` }}
        />
      </div>
      <dl className="flex flex-col gap-1 text-small md:hidden">
        <div className="flex justify-between">
          <dt className="text-text-secondary">{t.equipment.writtenOff}</dt>
          <dd className="text-text-primary tabular-nums">
            {money(data.written_off)}
          </dd>
        </div>
        <div className="flex justify-between">
          <dt className="text-text-secondary">{t.equipment.left}</dt>
          <dd className="text-text-primary tabular-nums">{money(item.left)}</dd>
        </div>
      </dl>
      <div className="flex items-end justify-between gap-4 max-md:hidden">
        <div className="flex flex-col gap-0.5">
          <span className="text-small text-text-secondary">
            {months > 0
              ? fill(
                  pluralText(language, months, t.equipment.writtenOffMonths),
                  {
                    count: String(months),
                  },
                )
              : t.equipment.writtenOff}
          </span>
          <span className="text-h2 text-text-primary tabular-nums">
            {money(data.written_off)}
          </span>
        </div>
        <div className="flex flex-col items-end gap-0.5">
          <span className="text-small text-text-secondary">
            {t.equipment.left}
          </span>
          <span className="text-h2 text-text-primary tabular-nums">
            {money(item.left)}
          </span>
        </div>
      </div>
      <p className="text-caption text-text-muted max-md:hidden">
        {fill(t.equipment.atTheEndOf, {
          month: monthYear(lastFullMonth(), locale),
        })}
      </p>
    </Card>
  );

  const placesCard = (
    <Card
      title={t.equipment.whereItStands}
      action={
        acts &&
        !out && (
          <>
            <Button className="max-md:hidden" onClick={() => setDialog("move")}>
              {t.equipment.move}
            </Button>
            <button
              type="button"
              className="text-small text-accent-text md:hidden"
              onClick={() => setDialog("move")}
            >
              {t.equipment.move}
            </button>
          </>
        )
      }
    >
      {current !== undefined && (
        <p className="text-body text-text-primary md:hidden">
          {fill(t.equipment.sinceAt, {
            point: placeName(current),
            date: day(current.starts_on, locale),
          })}
        </p>
      )}
      {current !== undefined && (
        <div className="flex flex-col gap-0.5 max-md:hidden">
          <span className="text-body-strong text-text-primary">
            {placeName(current)}
          </span>
          <span className="text-caption text-text-muted">
            {fill(t.equipment.since, { date: day(current.starts_on, locale) })}
          </span>
        </div>
      )}
      {history.length > 0 && (
        <div className="flex flex-col gap-1">
          <span className="text-micro uppercase text-text-muted max-md:hidden">
            {t.equipment.history}
          </span>
          <ul className="flex flex-col gap-0.5 text-small text-text-primary">
            {history.map((p) => (
              <li key={p.starts_on}>
                {`${day(p.starts_on, locale)} – ${p.ends_on === undefined ? "" : day(p.ends_on, locale)} · ${placeName(p)}`}
              </li>
            ))}
          </ul>
        </div>
      )}
      <p className="text-caption text-text-muted">{t.equipment.carries}</p>
    </Card>
  );

  const maintenance = (
    <Card
      title={t.equipment.maintenance}
      action={
        edits && (
          <>
            <Button className="max-md:hidden" onClick={() => setDialog("cost")}>
              {t.equipment.addCost}
            </Button>
            <button
              type="button"
              className="text-small text-accent-text md:hidden"
              onClick={() => setDialog("cost")}
            >
              {t.equipment.addCost}
            </button>
          </>
        )
      }
    >
      {data.costs.length === 0 ? (
        <p className="text-small text-text-muted">
          {t.equipment.noMaintenance}
        </p>
      ) : (
        <ul className="flex flex-col">
          {data.costs.map((c: Cost) => (
            <li
              key={c.id}
              className="flex items-center justify-between gap-3 border-t border-border-default py-2"
            >
              <span className="flex flex-col">
                <span className="text-body text-text-primary">{c.name}</span>
                <span className="text-caption text-text-muted">
                  {whenOf(c, t, locale)}
                </span>
              </span>
              <span className="text-body text-text-primary tabular-nums">
                {money(c.amount)}
              </span>
            </li>
          ))}
          {spent !== undefined && (
            <li className="flex items-center justify-between gap-3 border-t border-border-default py-3">
              <span className="text-body-strong text-text-primary">
                <span className="max-md:hidden">
                  {sumsLabel(t.equipment.spentSoFar)}
                </span>
                <span className="md:hidden">
                  {sumsLabel(t.equipment.spentSoFarShort)}
                </span>
              </span>
              <span className="text-body-strong text-text-primary tabular-nums">
                {money(spent)}
              </span>
            </li>
          )}
        </ul>
      )}
    </Card>
  );

  const danger = acts && (
    <section className="flex flex-col items-start gap-2 md:rounded-card md:border md:border-status-danger-border md:bg-bg-canvas md:p-5">
      {!out && (
        <>
          <h3 className="text-h3 text-text-primary max-md:hidden">
            {t.equipment.takeOutOfUse}
          </h3>
          <p className="text-body text-text-secondary max-md:hidden">
            {t.equipment.takeOutOfUseText}
          </p>
          <Button
            variant="danger"
            large
            className="max-md:w-full md:h-9"
            onClick={() => setDialog("out")}
          >
            {t.equipment.takeOutOfUseDots}
          </Button>
        </>
      )}
      {data.costs.length === 0 && (
        <>
          <p className="text-small text-text-secondary">
            {t.equipment.deleteText}
          </p>
          <Button onClick={() => setDialog("delete")}>
            {t.equipment.delete}
          </Button>
        </>
      )}
    </section>
  );

  return (
    <section className="flex flex-col gap-6">
      <div className="flex flex-col gap-1">
        {back}
        <div className="flex flex-wrap items-center gap-3">
          <h1 className="text-h1 text-text-primary">{item.name}</h1>
          <Badge tone={out ? "neutral" : "positive"}>
            {out ? t.equipment.outOfUse : t.equipment.inUse}
          </Badge>
          {acts && (
            <>
              <Button
                className="ml-auto max-md:hidden"
                onClick={() => setDialog("edit")}
              >
                {t.equipment.edit}
              </Button>
              <button
                type="button"
                className="ml-auto text-small text-accent-text md:hidden"
                onClick={() => setDialog("edit")}
              >
                {t.equipment.edit}
              </button>
            </>
          )}
        </div>
        <p className="text-small text-text-muted">
          {fill(t.equipment.boughtAt, {
            point: where,
            date: day(item.bought_on, locale),
          })}
        </p>
      </div>
      <div className="grid items-start gap-6 lg:grid-cols-[3fr_2fr]">
        <div className="flex flex-col gap-6">
          {writeOff}
          {maintenance}
        </div>
        <div className="flex flex-col gap-6">
          {placesCard}
          {danger}
        </div>
      </div>
      {dialog === "move" && (
        <MoveItem
          orgId={orgId}
          card={data}
          places={places.filter((p) => p.id !== pointId)}
          sharedOffered={manages && pointId !== undefined}
          onClose={() => setDialog(null)}
        />
      )}
      {dialog === "out" && (
        <TakeOutOfUse
          orgId={orgId}
          card={data}
          where={where}
          onClose={() => setDialog(null)}
        />
      )}
      {dialog === "edit" && (
        <EditItem
          orgId={orgId}
          card={data}
          places={places}
          sharedOffered={manages}
          onClose={() => setDialog(null)}
        />
      )}
      {dialog === "delete" && (
        <DeleteItem orgId={orgId} card={data} onClose={() => setDialog(null)} />
      )}
      {dialog === "cost" && (
        <AddCost
          orgId={orgId}
          places={places}
          sharedOffered={manages}
          categories={categories.data ?? []}
          filtered=""
          items={[
            {
              id: item.id,
              name: item.name,
              ...(pointId !== undefined && {
                pointId,
                pointName: item.point_name ?? "",
              }),
            },
          ]}
          item={item.id}
          onClose={() => setDialog(null)}
        />
      )}
    </section>
  );
}

/** Reloads the item, the list and the month's costs, which follow the item. */
function useChanged(orgId: string) {
  const queryClient = useQueryClient();
  return async () => {
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "equipment"],
    });
    await queryClient.invalidateQueries({ queryKey: ["orgs", orgId, "costs"] });
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "month-profit"],
    });
  };
}

/** Moves the item to another point or to Shared from a date; past months stay where they were. */
function MoveItem({
  orgId,
  card,
  places,
  sharedOffered,
  onClose,
}: {
  orgId: string;
  card: EquipmentCard;
  places: readonly Place[];
  sharedOffered: boolean;
  onClose: () => void;
}) {
  const t = useT();
  const formId = useId();
  const changed = useChanged(orgId);
  // A point with a closing date is not offered, whatever the date of the move: the item would be
  // left standing at a closed point. See docs/operations/economics/costs.md#closing-a-point.
  const open = places.filter((p) => p.closesOn === undefined);
  const [to, setTo] = useState(open[0]?.id ?? (sharedOffered ? SHARED : ""));
  const [from, setFrom] = useState("");
  const chosen = to === SHARED || open.some((p) => p.id === to) ? to : "";
  const move = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/equipment/{equipment_id}/move",
        {
          params: { path: { org_id: orgId, equipment_id: card.item.id } },
          body: { from, ...(chosen !== SHARED && { point_id: chosen }) },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  const name =
    chosen === SHARED
      ? t.equipment.shared
      : (places.find((p) => p.id === chosen)?.name ?? "");
  return (
    <Modal
      title={fill(t.equipment.moveTitle, { name: card.item.name })}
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
            disabled={move.isPending || chosen === "" || from === ""}
          >
            {t.equipment.move}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          move.mutate();
        }}
      >
        <div className="grid grid-cols-2 gap-4">
          <Select
            label={t.equipment.to}
            placeholder={t.equipment.choosePlace}
            value={chosen}
            onChange={(v) => {
              setTo(v);
              move.reset();
            }}
            search
            options={[
              ...named(open),
              ...(sharedOffered
                ? [{ value: SHARED, label: t.equipment.shared }]
                : []),
            ]}
          />
          <Input
            label={t.equipment.from}
            type="date"
            required
            value={from}
            onChange={(e) => {
              setFrom(e.target.value);
              move.reset();
            }}
          />
        </div>
        {chosen !== "" && (
          <Banner tone="info">
            {fill(t.equipment.moveNote, { point: name })}
          </Banner>
        )}
        {move.error !== null && (
          <Banner tone="error">{message(move.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/**
 * Takes the item out of use on a date, with the price when sold. The dialog says what will be
 * written off in that month, as the server answers, and offers to end the item's recurring costs.
 */
function TakeOutOfUse({
  orgId,
  card,
  where,
  onClose,
}: {
  orgId: string;
  card: EquipmentCard;
  where: string;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const money = useMoney();
  const formId = useId();
  const changed = useChanged(orgId);
  const [sold, setSold] = useState<"broken" | "sold">("broken");
  const [on, setOn] = useState("");
  const [price, setPrice] = useState("");
  // The recurring costs that run on the date or after it are offered to end on it.
  // A cost that starts after the date is not ended on it.
  const running = card.costs.filter(
    (c) =>
      c.kind === "recurring" &&
      (on === "" ||
        (c.starts_on <= on && (c.ends_on === undefined || c.ends_on > on))),
  );
  const [kept, setKept] = useState<string[]>([]);
  const sale = sold === "sold" ? amountOf(price) : undefined;
  const ready = on !== "" && (sold === "broken" || sale !== undefined);
  // The VAT rate of the sale price, by the date out of use.
  const vat = useVat(orgId);
  const offered = offeredOn(vat, on);
  const [typedRate, setTypedRate] = useState<string | null>(null);
  const rate =
    sold === "broken" || offered === undefined
      ? undefined
      : rateOf(typedRate ?? offered);
  const rateMissing =
    sold === "sold" && offered !== undefined && rate === undefined;
  const body = {
    on,
    ...(sale !== undefined && { sale_price: sale }),
    ...(rate !== undefined && { sale_vat_rate: rate }),
    end_costs: running.filter((c) => !kept.includes(c.id)).map((c) => c.id),
  };
  const path = { org_id: orgId, equipment_id: card.item.id };
  const preview = useQuery({
    queryKey: [
      "orgs",
      orgId,
      "equipment",
      "card",
      card.item.id,
      "out-of-use",
      on,
      sale,
    ],
    enabled: ready,
    queryFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/equipment/{equipment_id}/out-of-use-preview",
        {
          params: { path },
          body: { on, ...(sale !== undefined && { sale_price: sale }) },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const take = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/equipment/{equipment_id}/out-of-use",
        { params: { path }, body },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  let note: ReactNode;
  if (preview.isError) {
    note = <Banner tone="error">{message(preview.error)}</Banner>;
  } else if (ready && preview.data !== undefined) {
    const amount = Number(preview.data.write_off);
    const shared = card.item.point_id === undefined;
    const month = monthName(preview.data.month, locale);
    const absolute =
      amount < 0
        ? preview.data.write_off.replace("-", "")
        : preview.data.write_off;
    const first = fill(
      amount < 0
        ? shared
          ? t.equipment.lessShared
          : t.equipment.lessIn
        : shared
          ? t.equipment.moreShared
          : t.equipment.moreIn,
      { amount: money(absolute), month, point: where },
    );
    const left = sum([preview.data.write_off, sale ?? "0"]);
    note = (
      <Banner tone="warning" title={first}>
        <p>
          {sale !== undefined
            ? fill(t.equipment.leftLessSale, {
                left: money(left),
                sale: money(sale),
              })
            : fill(t.equipment.leftOfPrice, { left: money(left) })}
        </p>
        <p>{t.equipment.nothingAfter}</p>
        {sale !== undefined && rate !== undefined && Number(rate) > 0 && (
          <p>
            {fill(t.vat.intoMonth, {
              amount: money(vatIn(sale, rate)),
              month,
            })}
          </p>
        )}
      </Banner>
    );
  }
  return (
    <Modal
      title={t.equipment.takeOutOfUse}
      context={`${card.item.name} · ${where}`}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {t.equipment.cancel}
          </Button>
          <Button
            variant="danger"
            large
            className="md:h-9"
            type="submit"
            form={formId}
            disabled={take.isPending || !ready || rateMissing}
          >
            {t.equipment.takeOutOfUse}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          take.mutate();
        }}
      >
        <div className="flex flex-col gap-1">
          <span className="text-body-strong text-text-primary">
            {t.equipment.whatHappened}
          </span>
          <div className="*:w-full *:*:flex-1">
            <Segmented
              label={t.equipment.whatHappened}
              value={sold}
              onChange={(v) => {
                setSold(v);
                take.reset();
              }}
              options={[
                { value: "broken", label: t.equipment.broken },
                { value: "sold", label: t.equipment.sold },
              ]}
            />
          </div>
        </div>
        <div
          className={
            sold === "sold" && offered !== undefined
              ? "grid gap-4 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]"
              : "grid grid-cols-2 gap-4"
          }
        >
          <Input
            label={t.equipment.outOfUseOn}
            type="date"
            required
            value={on}
            onChange={(e) => {
              setOn(e.target.value);
              take.reset();
            }}
          />
          {sold === "sold" && (
            <SumWithVat
              label={t.equipment.soldFor}
              required
              value={price}
              error={
                price.trim() !== "" && sale === undefined
                  ? t.equipment.amountFormat
                  : undefined
              }
              onChange={(v) => {
                setPrice(v);
                take.reset();
              }}
              offered={offered}
              rate={typedRate}
              onRate={(v) => {
                setTypedRate(v);
                take.reset();
              }}
              none={t.vat.saleNone}
            />
          )}
        </div>
        {note}
        {running.length === 0 ? (
          <p className="text-small text-text-secondary">
            {t.equipment.noRecurring}
          </p>
        ) : (
          <fieldset className="flex flex-col gap-2">
            <legend className="text-body-strong text-text-primary">
              {t.equipment.endCosts}
            </legend>
            {running.map((c) => (
              <label
                key={c.id}
                className="flex items-center gap-3 text-body text-text-primary"
              >
                <input
                  type="checkbox"
                  className="h-4 w-4 accent-accent-default"
                  checked={!kept.includes(c.id)}
                  onChange={(x) =>
                    setKept(
                      x.target.checked
                        ? kept.filter((k) => k !== c.id)
                        : [...kept, c.id],
                    )
                  }
                />
                {c.name}
              </label>
            ))}
            <span className="text-caption text-text-muted">
              {t.equipment.endCostsHelp}
            </span>
          </fieldset>
        )}
        <p className="text-caption text-text-muted">
          {t.equipment.staysInList}
        </p>
        {take.error !== null && (
          <Banner tone="error">{message(take.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/** Deletes an item entered by mistake, while no cost names it, and goes back to the list. */
function DeleteItem({
  orgId,
  card,
  onClose,
}: {
  orgId: string;
  card: EquipmentCard;
  onClose: () => void;
}) {
  const t = useT();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const remove = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/equipment/{equipment_id}",
        { params: { path: { org_id: orgId, equipment_id: card.item.id } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "equipment"],
      });
      const list = backToList(`/orgs/${orgId}/equipment`);
      void navigate(list.to, { state: list.state });
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.equipment.deleteTitle, { name: card.item.name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.equipment.cancel}</Button>
          <Button
            variant="danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            {t.equipment.delete}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-body text-text-secondary">
          {t.equipment.deleteConfirm}
        </p>
        {remove.error !== null && (
          <Banner tone="error">{message(remove.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}
