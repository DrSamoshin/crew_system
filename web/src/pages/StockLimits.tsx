import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft } from "lucide-react";
import { useMemo, useState } from "react";
import { Link, useParams } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useAccess } from "../lib/queries";
import { decimalOf, holdsAt, quantityOf } from "./Stock";

// Limits (#1039, the restocking feature), built from the mock-ups: opened from Purchasing, the ingredients
// of one chosen point with what is available and two fields each, minimum and up to, in kilograms, litres
// or pieces; search, a category and "Not set only". Each row saves itself when a field is left, as a count
// does: both figures set or change the limits, one alone says that the other is needed, emptying both
// removes them. Seen with point.purchasing.view, changed with point.purchasing.edit. See
// docs/web/stock.md#limits and docs/operations/supply/restocking.md#limits.

type PointLimit = components["schemas"]["PointLimit"];
type Unit = PointLimit["base_unit"];

const VIEW = "point.purchasing.view";
const EDIT = "point.purchasing.edit";

/** A figure in the base unit as a field shows it: kilograms, litres or pieces. */
function fieldOf(base: string | undefined, unit: Unit): string {
  if (base === undefined) {
    return "";
  }
  const n = unit === "pcs" ? Number(base) : Number(base) / 1000;
  return String(Number(n.toFixed(3)));
}

/** A figure typed in kilograms, litres or pieces, in the base unit as the API takes it. */
function baseOf(value: number, unit: Unit): string {
  return (unit === "pcs" ? value : value * 1000).toFixed(4);
}

export function StockLimits() {
  const { orgId = "" } = useParams();
  const t = useT();
  const locale = useLocale();
  const p = t.stock.purchasing;
  const access = useAccess(orgId);
  // The points the reader may see; those where purchasing is held are offered.
  const points = useQuery({
    queryKey: ["orgs", orgId, "points"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/points",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const offered = useMemo(
    () =>
      (points.data ?? []).filter(
        (x) =>
          holdsAt(access.data, x.id, VIEW) || holdsAt(access.data, x.id, EDIT),
      ),
    [points.data, access.data],
  );
  const [chosen, setChosen] = useState("");
  const pointId = chosen !== "" ? chosen : (offered[0]?.id ?? "");
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("");
  const [notSet, setNotSet] = useState(false);

  const limitsKey = ["orgs", orgId, "purchasing", "limits", pointId];
  const limits = useQuery({
    queryKey: limitsKey,
    enabled: pointId !== "",
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/purchasing/points/{point_id}/limits",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const edits = holdsAt(access.data, pointId, EDIT);
  const all = limits.data ?? [];
  const categories = [...new Set(all.map((x) => x.category_name))].sort(
    (a, b) => a.localeCompare(b, locale),
  );
  const term = search.trim().toLocaleLowerCase(locale);
  const shown = all.filter(
    (x) =>
      (term === "" || x.name.toLocaleLowerCase(locale).includes(term)) &&
      (category === "" || x.category_name === category) &&
      (!notSet || x.limits === undefined),
  );

  const pointSelect = (className: string) => (
    <Select
      compact
      aria-label={p.limitsPoint}
      className={className}
      value={pointId}
      onChange={(e) => setChosen(e.target.value)}
    >
      {offered.map((x) => (
        <option key={x.id} value={x.id}>
          {x.name}
        </option>
      ))}
    </Select>
  );

  let body;
  if (limits.isError || points.isError) {
    body = (
      <ErrorPanel
        title={p.limitsLoadFailed}
        onRetry={() => {
          void points.refetch();
          void limits.refetch();
        }}
      />
    );
  } else if (points.data === undefined || access.data === undefined) {
    body = <SkeletonRows rows={8} />;
  } else if (pointId === "") {
    body = <EmptyState title={p.limitsNoPoints} help={p.limitsNoPointsHelp} />;
  } else if (limits.data === undefined) {
    body = <SkeletonRows rows={8} />;
  } else if (shown.length === 0) {
    body = (
      <EmptyState
        title={all.length === 0 ? p.limitsNone : p.limitsNoneMatch}
        help={all.length === 0 ? p.limitsNoneHelp : p.limitsNoneMatchHelp}
      />
    );
  } else {
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            columns={[
              { label: p.product },
              { label: p.available, align: "right" },
              { label: p.minimum, align: "right" },
              { label: p.upTo, align: "right" },
              { label: "" },
            ]}
          >
            {shown.map((x) => (
              <LimitRow
                key={`${pointId}:${x.product_id}`}
                orgId={orgId}
                pointId={pointId}
                item={x}
                edits={edits}
                limitsKey={limitsKey}
              />
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {shown.map((x) => (
            <LimitRow
              key={`${pointId}:${x.product_id}`}
              orgId={orgId}
              pointId={pointId}
              item={x}
              edits={edits}
              limitsKey={limitsKey}
              phone
            />
          ))}
        </ul>
        <p className="text-caption text-text-muted max-md:hidden">
          {p.limitsFootnote}
        </p>
      </>
    );
  }

  return (
    <section className="flex flex-col gap-6">
      <div className="flex items-start justify-between gap-4">
        <div className="flex flex-col gap-1">
          <Link
            to={`/orgs/${orgId}/purchasing`}
            className="inline-flex items-center gap-1 self-start text-small text-accent-text"
          >
            <Icon icon={ChevronLeft} />
            {p.limitsBack}
          </Link>
          <h1 className="text-h1 text-text-primary">{p.limitsTitle}</h1>
        </div>
        {pointSelect("max-md:hidden md:w-50")}
      </div>
      <div className="flex flex-col gap-4">
        {pointSelect("md:hidden w-full")}
        <div className="flex flex-col gap-3 md:flex-row md:items-center">
          <Input
            aria-label={t.stock.search}
            placeholder={t.stock.search}
            className="md:w-75"
            value={search}
            maxLength={100}
            onChange={(e) => setSearch(e.target.value)}
          />
          <Select
            compact
            aria-label={t.stock.category}
            className="max-md:hidden md:w-48"
            value={category}
            onChange={(e) => setCategory(e.target.value)}
          >
            <option value="">{t.stock.allCategories}</option>
            {categories.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </Select>
          <label className="inline-flex items-center gap-2 text-body text-text-secondary">
            <input
              type="checkbox"
              className="h-4 w-4 accent-accent-default"
              checked={notSet}
              onChange={(e) => setNotSet(e.target.checked)}
            />
            {p.notSetOnly}
          </label>
        </div>
        {body}
      </div>
    </section>
  );
}

/**
 * One product's limits, saved when a field is left: both figures set or change them, emptying both removes
 * them, one alone says that the other is needed. A figure typed while a save is on its way stays.
 */
function LimitRow({
  orgId,
  pointId,
  item,
  edits,
  limitsKey,
  phone = false,
}: {
  orgId: string;
  pointId: string;
  item: PointLimit;
  edits: boolean;
  limitsKey: readonly unknown[];
  phone?: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const p = t.stock.purchasing;
  const queryClient = useQueryClient();
  const unit = item.base_unit;
  const storedMin = fieldOf(item.limits?.minimum, unit);
  const storedUp = fieldOf(item.limits?.up_to, unit);
  const [minimum, setMinimum] = useState<string | undefined>(undefined);
  const [upTo, setUpTo] = useState<string | undefined>(undefined);
  const min = minimum ?? storedMin;
  const up = upTo ?? storedUp;
  const low = decimalOf(min, 3);
  const high = decimalOf(up, 3);
  const save = useMutation({
    mutationFn: async (sent: { min: string; up: string }) => {
      const path = {
        org_id: orgId,
        point_id: pointId,
        product_id: item.product_id,
      };
      if (sent.min.trim() === "" && sent.up.trim() === "") {
        const { error, response } = await client.DELETE(
          "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}/limits",
          { params: { path } },
        );
        if (!response.ok) {
          refused(response, error);
        }
        return;
      }
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}/limits",
        {
          params: { path },
          body: {
            minimum: baseOf(decimalOf(sent.min, 3) ?? 0, unit),
            up_to: baseOf(decimalOf(sent.up, 3) ?? 0, unit),
          },
        },
      );
      if (data === undefined) {
        refused(response, error);
      }
    },
    onSuccess: async (_data, sent) => {
      await queryClient.invalidateQueries({ queryKey: limitsKey });
      setMinimum((current) => (current === sent.min ? undefined : current));
      setUpTo((current) => (current === sent.up ? undefined : current));
    },
  });
  const invalid = (typed: string, value: number | undefined) =>
    typed.trim() !== "" && (value === undefined || value <= 0);
  const bothEmpty = min.trim() === "" && up.trim() === "";
  const oneAlone = !bothEmpty && (min.trim() === "" || up.trim() === "");
  // The minimum is below the other, said in the fields' own terms before the API is asked.
  const disordered =
    low !== undefined && high !== undefined && low > 0 && high <= low;
  const changed = min.trim() !== storedMin || up.trim() !== storedUp;
  const leave = () => {
    if (
      !changed ||
      invalid(min, low) ||
      invalid(up, high) ||
      oneAlone ||
      disordered
    ) {
      return;
    }
    if (bothEmpty && item.limits === undefined) {
      return;
    }
    save.mutate({ min, up });
  };
  const fieldError = (typed: string, value: number | undefined) =>
    invalid(typed, value) ? t.stock.card.limitsInvalid : undefined;
  const rowError = oneAlone
    ? t.stock.card.limitsOtherNeeded
    : save.error !== null
      ? fill(p.limitsSaveFailed, { reason: message(save.error) })
      : undefined;
  const field = (
    which: "minimum" | "upTo",
    value: string,
    set: (v: string) => void,
    error: string | undefined,
  ) => (
    <Input
      aria-label={fill(which === "minimum" ? p.minimumOf : p.upToOf, {
        product: item.name,
      })}
      {...(phone && { label: which === "minimum" ? p.minimum : p.upTo })}
      inputMode="decimal"
      maxLength={20}
      className={phone ? "min-w-0 flex-1" : "w-30"}
      value={value}
      disabled={!edits}
      onChange={(e) => set(e.target.value)}
      onBlur={leave}
      onKeyDown={(e) => {
        if (e.key === "Enter") {
          leave();
        }
      }}
      {...(error !== undefined && { error })}
    />
  );
  const available = quantityOf(item.available, unit, t, language, locale);
  const unitText = p.units[unit];
  const minField = field("minimum", min, setMinimum, fieldError(min, low));
  const upField = field(
    "upTo",
    up,
    setUpTo,
    fieldError(up, high) ?? (disordered ? t.stock.card.limitsOrder : undefined),
  );
  const note =
    rowError === undefined ? null : (
      <span className="text-caption text-status-missed-text">{rowError}</span>
    );

  if (phone) {
    return (
      <li className="flex flex-col gap-3 rounded-card border border-border-default bg-bg-canvas p-4">
        <span className="flex items-baseline justify-between gap-3">
          <span className="text-body-strong text-text-primary">
            {item.name}
          </span>
          <span className="text-small text-text-secondary">{available}</span>
        </span>
        <span className="grid grid-cols-2 gap-3">
          <span className="flex items-end gap-2">
            {minField}
            <span className="pb-2 text-small text-text-secondary">
              {unitText}
            </span>
          </span>
          <span className="flex items-end gap-2">
            {upField}
            <span className="pb-2 text-small text-text-secondary">
              {unitText}
            </span>
          </span>
        </span>
        {note}
      </li>
    );
  }
  return (
    <TableRow>
      <TableCell>
        <span className="flex flex-col gap-1">
          <RowTitle title={item.name} secondary={item.category_name} />
          {note}
        </span>
      </TableCell>
      <TableCell align="right">{available}</TableCell>
      <TableCell align="right">
        <span className="inline-flex justify-end">{minField}</span>
      </TableCell>
      <TableCell align="right">
        <span className="inline-flex justify-end">{upField}</span>
      </TableCell>
      <TableCell>
        <span className="text-body text-text-secondary">{unitText}</span>
      </TableCell>
    </TableRow>
  );
}
