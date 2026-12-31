import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useState } from "react";

import type { components } from "../api/schema";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Drawer } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { Segmented } from "../components/ui/Segmented";
import { named, Select } from "../components/ui/Select";
import { client } from "../lib/client";
import { fill, useLocale, useT } from "../lib/language";
import { offeredForCorrection, offeredOn, rateOf, useVat } from "../lib/vat";
import { amountOf, monthsText, type Place } from "./CostDialogs";
import { SHARED } from "./DesignCosts";
import { message, refused } from "./Staff";
import { rateText, SumWithVat } from "./SumWithVat";

// The Edit dialog of an item (the equipment feature): corrects a mistake — name, date bought, price,
// useful life, where it stood and since when, and for an item out of use its date and sale price, or
// puts it back in use. Before saving it names the months the correction recalculates, as the server
// answers; a date out of order is refused with the date it meets, shown by the refusal's code. See
// docs/web/costs.md#equipment and docs/operations/economics/equipment.md#a-mistake-is-corrected.

type EquipmentCard = components["schemas"]["EquipmentCard"];
type EquipmentCorrection = components["schemas"]["EquipmentCorrection"];

const LIFE = /^[1-9][0-9]{0,4}$/;

/** A useful life as typed, in whole months from 1 to 32767; undefined when it is not one. */
function lifeOf(typed: string): number | undefined {
  const s = typed.trim();
  return LIFE.test(s) && Number(s) <= 32767 ? Number(s) : undefined;
}

type PlaceRow = { place: string; startsOn: string };

export function EditItem({
  orgId,
  card,
  places,
  sharedOffered,
  onClose,
}: {
  orgId: string;
  card: EquipmentCard;
  // The points the reader may enter costs for; the item's own places stay offered.
  places: readonly Place[];
  sharedOffered: boolean;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const formId = useId();
  const queryClient = useQueryClient();
  const item = card.item;
  // The item's places, the earliest first.
  const [rows, setRows] = useState<PlaceRow[]>(() =>
    [...card.places]
      .reverse()
      .map((p) => ({ place: p.point_id ?? SHARED, startsOn: p.starts_on })),
  );
  const [name, setName] = useState(item.name);
  const [boughtOn, setBoughtOn] = useState(item.bought_on);
  const [price, setPrice] = useState(item.price);
  const [life, setLife] = useState(String(item.useful_life_months));
  const wasOut = item.out_of_use_on !== undefined;
  const [backInUse, setBackInUse] = useState(false);
  const [outOn, setOutOn] = useState(item.out_of_use_on ?? "");
  const [sale, setSale] = useState(item.sale_price ?? "");

  // Every point offered, the item's own places among them, by name.
  const offered = new Map(places.map((p) => [p.id, p.name]));
  for (const p of card.places) {
    if (p.point_id !== undefined && !offered.has(p.point_id)) {
      offered.set(p.point_id, p.point_name ?? "");
    }
  }
  const sharedShown =
    sharedOffered || card.places.some((p) => p.point_id === undefined);
  const options = [...offered]
    .sort(([, a], [, b]) => a.localeCompare(b, locale))
    .map(([id, n]) => ({ id, name: n }));

  const priceValue = amountOf(price);
  const lifeValue = lifeOf(life);
  const out = wasOut && !backInUse;
  const saleValue = sale.trim() === "" ? undefined : amountOf(sale);
  // The VAT rates as typed, null while they are the ones offered: of the price by the date bought, of the sale price by
  // the date out of use. The months the correction recalculates do not depend on them.
  const typedOf = (rate: string | undefined) =>
    rate === undefined ? null : rateText(rate, locale);
  const [vat, setVat] = useState(() => typedOf(item.vat_rate));
  const [saleVat, setSaleVat] = useState(() => typedOf(item.sale_vat_rate));
  const changes = useVat(orgId);
  const vatOffered = offeredForCorrection(
    changes,
    { rate: item.vat_rate, on: item.bought_on },
    boughtOn,
  );
  const saleOffered =
    !out || sale.trim() === ""
      ? undefined
      : item.sale_price === undefined || item.out_of_use_on === undefined
        ? offeredOn(changes, outOn)
        : offeredForCorrection(
            changes,
            { rate: item.sale_vat_rate, on: item.out_of_use_on },
            outOn,
          );
  const rate = vatOffered === undefined ? undefined : rateOf(vat ?? vatOffered);
  const saleRate =
    saleOffered === undefined ? undefined : rateOf(saleVat ?? saleOffered);
  const rateMissing =
    (vatOffered !== undefined && rate === undefined) ||
    (saleOffered !== undefined && saleRate === undefined);
  const body: EquipmentCorrection | undefined =
    name.trim() === "" ||
    boughtOn === "" ||
    priceValue === undefined ||
    lifeValue === undefined ||
    rows.some((r, i) => r.place === "" || (i > 0 && r.startsOn === "")) ||
    (out && (outOn === "" || (sale.trim() !== "" && saleValue === undefined)))
      ? undefined
      : {
          name: name.trim(),
          bought_on: boughtOn,
          price: priceValue,
          useful_life_months: lifeValue,
          ...(out && {
            out_of_use_on: outOn,
            ...(saleValue !== undefined && { sale_price: saleValue }),
          }),
          // The first place starts on the date bought.
          places: rows.map((r, i) => ({
            starts_on: i === 0 ? boughtOn : r.startsOn,
            ...(r.place !== SHARED && { point_id: r.place }),
          })),
        };
  const path = { org_id: orgId, equipment_id: item.id };
  const months = useQuery({
    queryKey: [
      "orgs",
      orgId,
      "equipment",
      "card",
      item.id,
      "correction-months",
      body,
    ],
    enabled: body !== undefined,
    queryFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/equipment/{equipment_id}/correction-months",
        { params: { path }, body: body as EquipmentCorrection },
      );
      return data ?? refused(response, error);
    },
  });
  const save = useMutation({
    mutationFn: async (b: EquipmentCorrection) => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/equipment/{equipment_id}",
        { params: { path }, body: b },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "equipment"],
      });
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "costs"],
      });
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "month-report"],
      });
      onClose();
    },
  });
  const touched = () => save.reset();
  const setRow = (i: number, next: Partial<PlaceRow>) => {
    setRows(rows.map((r, j) => (j === i ? { ...r, ...next } : r)));
    touched();
  };

  return (
    <Drawer
      title={fill(t.equipment.editTitle, { name: item.name })}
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
            disabled={
              save.isPending ||
              body === undefined ||
              rateMissing ||
              save.error !== null ||
              months.isError
            }
          >
            {t.equipment.save}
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
            save.mutate({
              ...body,
              ...(rate !== undefined && { vat_rate: rate }),
              ...(saleRate !== undefined && { sale_vat_rate: saleRate }),
            });
          }
        }}
      >
        <p className="text-small text-text-secondary">{t.equipment.editText}</p>
        <Input
          label={t.equipment.name}
          required
          maxLength={100}
          value={name}
          onChange={(e) => {
            setName(e.target.value);
            touched();
          }}
        />
        <div
          className={
            vatOffered === undefined
              ? "grid grid-cols-3 gap-4"
              : "flex flex-col gap-4"
          }
        >
          <Input
            label={t.equipment.boughtOn}
            type="date"
            required
            value={boughtOn}
            onChange={(e) => {
              setBoughtOn(e.target.value);
              touched();
            }}
          />
          <SumWithVat
            label={t.equipment.price}
            required
            value={price}
            error={
              price.trim() !== "" && priceValue === undefined
                ? t.equipment.amountFormat
                : undefined
            }
            onChange={(v) => {
              setPrice(v);
              touched();
            }}
            offered={vatOffered}
            rate={vat}
            onRate={(v) => {
              setVat(v);
              touched();
            }}
            none={t.vat.sellerNone}
          />
          <Input
            label={t.equipment.usefulLifeMonths}
            inputMode="numeric"
            required
            value={life}
            error={
              life.trim() !== "" && lifeValue === undefined
                ? t.equipment.usefulLifeFormat
                : undefined
            }
            onChange={(e) => {
              setLife(e.target.value);
              touched();
            }}
          />
        </div>
        <fieldset className="flex flex-col gap-2">
          <legend className="text-body-strong text-text-primary">
            {t.equipment.places}
          </legend>
          {rows.map((r, i) => (
            <div key={i} className="grid grid-cols-2 gap-4">
              <Select
                label={`${t.equipment.place} ${i + 1}`}
                placeholder={t.equipment.choosePlace}
                value={r.place}
                onChange={(v) => setRow(i, { place: v })}
                search
                options={[
                  ...named(options),
                  ...(sharedShown
                    ? [{ value: SHARED, label: t.equipment.shared }]
                    : []),
                ]}
              />
              {i === 0 ? (
                <Input
                  label={t.equipment.from}
                  type="date"
                  locked
                  value={boughtOn}
                  hint={t.equipment.fromBought}
                  onChange={() => undefined}
                />
              ) : (
                <Input
                  label={t.equipment.from}
                  type="date"
                  required
                  value={r.startsOn}
                  onChange={(e) => setRow(i, { startsOn: e.target.value })}
                />
              )}
            </div>
          ))}
          <div className="flex gap-4">
            <button
              type="button"
              className="text-small text-accent-text"
              onClick={() => {
                setRows([...rows, { place: "", startsOn: "" }]);
                touched();
              }}
            >
              {t.equipment.addPlace}
            </button>
            {rows.length > 1 && (
              <button
                type="button"
                className="text-small text-accent-text"
                onClick={() => {
                  setRows(rows.slice(0, -1));
                  touched();
                }}
              >
                {t.equipment.removePlace}
              </button>
            )}
          </div>
        </fieldset>
        {wasOut && (
          <div className="flex flex-col gap-3">
            <Segmented
              label={t.equipment.status}
              options={[
                { value: "out", label: t.equipment.outOfUse },
                { value: "back", label: t.equipment.backInUse },
              ]}
              value={backInUse ? "back" : "out"}
              onChange={(v) => {
                setBackInUse(v === "back");
                touched();
              }}
            />
            {!backInUse && (
              <div
                className={
                  saleOffered === undefined
                    ? "grid grid-cols-2 gap-4"
                    : "grid gap-4 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]"
                }
              >
                <Input
                  label={t.equipment.outOfUseOn}
                  type="date"
                  required
                  value={outOn}
                  onChange={(e) => {
                    setOutOn(e.target.value);
                    touched();
                  }}
                />
                <SumWithVat
                  label={t.equipment.soldFor}
                  value={sale}
                  error={
                    sale.trim() !== "" && saleValue === undefined
                      ? t.equipment.amountFormat
                      : undefined
                  }
                  onChange={(v) => {
                    setSale(v);
                    touched();
                  }}
                  offered={saleOffered}
                  rate={saleVat}
                  onRate={(v) => {
                    setSaleVat(v);
                    touched();
                  }}
                  none={t.vat.saleNone}
                />
              </div>
            )}
          </div>
        )}
        {months.isError ? (
          <Banner tone="error">{message(months.error)}</Banner>
        ) : (
          months.data !== undefined &&
          months.data.months.length > 0 && (
            <Banner tone="warning">
              {fill(t.equipment.recalculates, {
                months: monthsText(months.data.months, t, locale),
              })}
            </Banner>
          )
        )}
        {save.error !== null && (
          <Banner tone="error">{message(save.error)}</Banner>
        )}
      </form>
    </Drawer>
  );
}
