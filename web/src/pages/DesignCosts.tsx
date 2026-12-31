import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Button } from "../components/ui/Button";
import { EmptyState } from "../components/ui/EmptyState";
import { pinnedFilters } from "../components/ui/pinned";
import { named, Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import { formatDate } from "../lib/format";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { type Money, useMoney } from "../lib/money";
import { useAccess } from "../lib/queries";
import { offeredOn, useVat } from "../lib/vat";
import { MonthSwitcher } from "./DesignCalendar";
import { useMonth } from "./Pay";
import { CategoriesWindow } from "./CostCategories";
import { AddCost, CostWindow, type Item, type Place } from "./CostDialogs";
import { refused } from "./Staff";

// The Costs tab of Economics, built from the mock-ups (the costs feature): the costs that reach a
// month, filtered by point (Shared among them) and category, with their total. The figures are the
// server's; the screen lays them out. With org.costs.edit a button opens the categories window
// (CostCategories), and a tab with no category says to create one. With costs.edit Add cost opens
// its dialog and a row opens the cost with its actions (CostDialogs). See docs/web/costs.md#costs and
// docs/web/design.md.

type MonthCost = components["schemas"]["MonthCost"];
type Cost = components["schemas"]["Cost"];

/** The point filter's value for the organisation's own costs, as the API takes it. */
export const SHARED = "shared";

/** `November`, `ноябрь`: the month named on its own, as the language writes it. */
export function monthName(month: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, {
    month: "long",
    timeZone: "UTC",
  }).format(new Date(`${month}-01T00:00:00Z`));
}

function day(d: string, locale: string): string {
  return formatDate(new Date(`${d}T00:00:00Z`), locale, "UTC");
}

/** `12 Nov`. */
function shortDay(d: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, {
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  }).format(new Date(`${d}T00:00:00Z`));
}

/** How often a recurring cost repeats: `Monthly`. */
function periodOf(c: Cost, t: Dictionary): string {
  const p = c.period_months as keyof Dictionary["costs"]["period"] | undefined;
  return p !== undefined && Object.hasOwn(t.costs.period, p)
    ? t.costs.period[p]
    : "";
}

/** When a cost falls: its date, or how often it repeats and since when — `Monthly since 1 Mar 2025`. */
export function whenOf(c: Cost, t: Dictionary, locale: string): string {
  if (c.kind === "one_off") {
    return day(c.starts_on, locale);
  }
  const period = periodOf(c, t);
  return c.ends_on === undefined
    ? fill(t.costs.since, { period, date: day(c.starts_on, locale) })
    : fill(t.costs.fromTo, {
        period,
        from: day(c.starts_on, locale),
        to: day(c.ends_on, locale),
      });
}

/** A phone card's note on when: `12 Nov`, `Monthly`, or `Yearly €1,200.00` when billed otherwise. */
function shortWhen(m: MonthCost, t: Dictionary, locale: string, money: Money) {
  const c = m.cost;
  if (c.kind === "one_off") {
    return shortDay(c.starts_on, locale);
  }
  const period = periodOf(c, t);
  return Number(c.amount) === Number(m.in_month)
    ? period
    : `${period} ${money(c.amount)}`;
}

/**
 * `/orgs/{org_id}/costs?month=&point=&category=` from the mock-ups. With org.costs.view every cost,
 * shared ones included; with point.costs.view only, the costs of those points. With pointsOffered
 * (the cost_points_offered flag) Add cost offers the points of the costs read, with their closing
 * dates, with or without points.view. See docs/web/costs.md#costs.
 */
export function DesignCosts({
  pointsOffered = false,
  equipment = false,
}: {
  pointsOffered?: boolean;
  // The equipment feature: a cost may name an item, and its row names it.
  equipment?: boolean;
}) {
  const { orgId = "" } = useParams();
  const [month, setMonth] = useMonth();
  const [{ point, category }, set] = useListView({ point: "", category: "" });
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const access = useAccess(orgId);
  // In a month when the organisation pays VAT the total says that it is with it.
  const withVat = offeredOn(useVat(orgId), month) !== undefined;

  const costs = useQuery({
    queryKey: ["orgs", orgId, "costs", month, point, category],
    queryFn: async () => {
      const query: { month: string; point?: string; category?: string } = {
        month,
      };
      if (point !== "") {
        query.point = point;
      }
      if (category !== "") {
        query.category = category;
      }
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/costs",
        { params: { path: { org_id: orgId }, query } },
      );
      return data ?? refused(response, error);
    },
  });
  // The block of the list, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(costs.data !== undefined, block);
  const categories = useQuery({
    queryKey: ["orgs", orgId, "cost-categories"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/cost-categories",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  // The points offered in the filter; a cost carries its point's name itself.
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

  const rights = access.data?.rights.map((r) => r.right) ?? [];
  // The points the reader may enter costs for, with their closing dates (cost_points_offered); asked
  // only of whoever edits costs somewhere.
  const costPoints = useQuery({
    queryKey: ["orgs", orgId, "cost-points"],
    enabled:
      pointsOffered &&
      (rights.includes("org.costs.edit") ||
        rights.includes("point.costs.edit") ||
        (access.data?.points ?? []).some((p) =>
          p.rights.includes("point.costs.edit"),
        )),
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/cost-points",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });

  // Where the reader reads costs: org.costs.view everything, shared costs included; point.costs.view
  // in an organisation role every point; at a point that point only.
  const everything = rights.includes("org.costs.view");
  // The categories are managed with org.costs.edit (docs/web/costs.md#costs).
  const manages = rights.includes("org.costs.edit");
  const [managing, setManaging] = useState(false);
  const everyPoint = everything || rights.includes("point.costs.view");
  const reached = new Set(
    (access.data?.points ?? [])
      .filter((p) => p.rights.includes("point.costs.view"))
      .map((p) => p.point_id),
  );
  // The points in the reader's reach, and those the month's costs name: a reader without
  // points.view sees only some points in the list of points.
  const offered = new Map(
    (points.data ?? [])
      .filter((p) => everyPoint || reached.has(p.id))
      .map((p) => [p.id, p.name]),
  );
  for (const m of costs.data?.costs ?? []) {
    if (m.cost.point_id !== undefined && !offered.has(m.cost.point_id)) {
      offered.set(m.cost.point_id, m.cost.point_name ?? "");
    }
  }
  // Where the reader edits costs: org.costs.edit everywhere, shared costs included; point.costs.edit
  // in an organisation role every point; at a point that point only (docs/operations/economics/
  // costs.md#rights).
  const editsEveryPoint = manages || rights.includes("point.costs.edit");
  const editedAt = new Set(
    (access.data?.points ?? [])
      .filter((p) => p.rights.includes("point.costs.edit"))
      .map((p) => p.point_id),
  );
  const edits = (c: Cost) =>
    c.point_id === undefined
      ? manages
      : editsEveryPoint || editedAt.has(c.point_id);
  const toPlaces = (
    list: { id: string; name: string; closes_on?: string }[],
  ): Place[] =>
    list
      .map((p) => ({
        id: p.id,
        name: p.name,
        ...(p.closes_on !== undefined && { closesOn: p.closes_on }),
      }))
      .sort((a, b) => a.name.localeCompare(b.name, locale));
  // The points of a cost's actions: the list of points, which a reader without points.view sees only
  // in part.
  const places = toPlaces(
    (points.data ?? []).filter((p) => editsEveryPoint || editedAt.has(p.id)),
  );
  // Add cost offers, with cost_points_offered, every point of the costs read with its closing date.
  const addPlaces = pointsOffered ? toPlaces(costPoints.data ?? []) : places;
  // The items a cost may name, with where each stands now (the equipment feature).
  const equipmentList = useQuery({
    queryKey: ["orgs", orgId, "equipment", false],
    enabled: equipment && (manages || editsEveryPoint || editedAt.size > 0),
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/equipment",
        { params: { path: { org_id: orgId }, query: {} } },
      );
      return data ?? refused(response, error);
    },
  });
  const items: Item[] = (equipmentList.data ?? []).map((i) => ({
    id: i.id,
    name: i.name,
    ...(i.point_id !== undefined && {
      pointId: i.point_id,
      pointName: i.point_name ?? "",
    }),
  }));
  const [adding, setAdding] = useState(false);
  const [opened, setOpened] = useState<MonthCost | null>(null);
  // A cost is added while there is a category to give it, where the reader edits costs.
  const canAdd =
    (addPlaces.length > 0 || manages) &&
    (categories.data ?? []).some((c) => !c.hidden);
  const inMonthLabel = fill(t.costs.inMonth, {
    month: monthName(month, locale),
  });

  // A cost's category, with the item it names.
  const categoryOf = (c: Cost) =>
    !equipment || c.equipment_name === undefined
      ? c.category_name
      : `${c.category_name} · ${c.equipment_name}`;
  const pointOf = (c: Cost) =>
    c.point_id === undefined ? t.costs.shared : (c.point_name ?? "");

  const categoriesButton = manages && (
    <>
      <Button
        className="max-md:hidden md:ml-auto"
        onClick={() => setManaging(true)}
      >
        {t.costs.categories}
      </Button>
      <button
        type="button"
        className="col-span-2 justify-self-end text-small text-accent-text md:hidden"
        onClick={() => setManaging(true)}
      >
        {t.costs.categories}
      </button>
    </>
  );
  const filters = (
    <div className={`grid grid-cols-2 gap-3 md:flex ${pinnedFilters}`}>
      <Select
        compact
        aria-label={t.costs.point}
        className="md:w-56"
        value={point}
        onChange={(v) => set({ point: v })}
        empty={everything ? t.costs.allPointsAndShared : t.costs.allPoints}
        search
        options={[
          ...[...offered]
            .sort(([, a], [, b]) => a.localeCompare(b, locale))
            .map(([id, name]) => ({ value: id, label: name })),
          ...(everything ? [{ value: SHARED, label: t.costs.shared }] : []),
        ]}
      />
      <Select
        compact
        aria-label={t.costs.category}
        className="md:w-56"
        value={category}
        onChange={(v) => set({ category: v })}
        empty={t.costs.allCategories}
        search
        options={named(categories.data ?? [])}
      />
      {categoriesButton}
    </div>
  );

  const data = costs.data;
  let body: ReactNode;
  if (costs.isError) {
    body = (
      <ErrorPanel
        title={t.costs.loadFailed}
        onRetry={() => void costs.refetch()}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={6} />;
  } else if (categories.data?.length === 0) {
    // While there is no category a cost cannot be added: create one first, or ask for one.
    body = manages ? (
      <EmptyState
        title={t.costs.noCategory}
        help={t.costs.noCategoryHelp}
        action={
          <Button variant="primary" onClick={() => setManaging(true)}>
            {t.costs.openCategories}
          </Button>
        }
      />
    ) : (
      <EmptyState
        title={t.costs.askForCategory}
        help={t.costs.askForCategoryHelp}
      />
    );
  } else if (data.costs.length === 0) {
    body = (
      <EmptyState
        title={fill(t.costs.none, { month: monthName(month, locale) })}
        help={t.costs.noneHelp}
      />
    );
  } else {
    // A phone card names the point or Shared when more than one of them is shown.
    const places = new Set(data.costs.map((m) => m.cost.point_id ?? SHARED));
    const named = point === "" && places.size > 1;
    const count = fill(
      pluralText(language, data.costs.length, t.costs.costCount),
      { month: monthName(month, locale) },
    );
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            opensRows
            scrolls
            onBlock={setBlock}
            columns={[
              { label: t.costs.cost },
              { label: t.costs.for },
              { label: t.costs.when },
              { label: t.costs.amount, align: "right" },
              { label: inMonthLabel, align: "right" },
            ]}
            total={
              <>
                <th
                  scope="row"
                  colSpan={4}
                  className="px-4 text-left text-body-strong"
                >
                  {withVat
                    ? fill(t.vat.labelWith, { label: t.costs.total })
                    : t.costs.total}
                </th>
                <td className="px-4 text-right font-semibold tabular-nums">
                  {money(data.total)}
                </td>
                <td />
              </>
            }
          >
            {data.costs.map((m) => (
              <TableRow key={m.cost.id} onOpen={() => setOpened(m)}>
                <TableCell>
                  <RowTitle
                    title={m.cost.name}
                    secondary={categoryOf(m.cost)}
                  />
                </TableCell>
                <TableCell>{pointOf(m.cost)}</TableCell>
                <TableCell>{whenOf(m.cost, t, locale)}</TableCell>
                <TableCell align="right">{money(m.cost.amount)}</TableCell>
                <TableCell align="right">
                  <span className="font-semibold">{money(m.in_month)}</span>
                </TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <div className="flex flex-col gap-3 md:hidden">
          <p className="flex items-baseline justify-between gap-3 text-small text-text-secondary">
            <span>
              {withVat ? fill(t.vat.labelWith, { label: count }) : count}
            </span>
            <span className="text-body-strong text-text-primary tabular-nums">
              {money(data.total)}
            </span>
          </p>
          <ul className="flex flex-col gap-3">
            {data.costs.map((m) => (
              <li key={m.cost.id}>
                <button
                  type="button"
                  onClick={() => setOpened(m)}
                  className="flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4 text-left hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-accent-default"
                >
                  <span className="flex items-baseline justify-between gap-3">
                    <span className="text-body-strong text-text-primary">
                      {m.cost.name}
                    </span>
                    <span className="text-body-strong text-text-primary tabular-nums">
                      {money(m.in_month)}
                    </span>
                  </span>
                  <span className="flex items-baseline justify-between gap-3 text-caption text-text-muted">
                    <span>
                      {named
                        ? `${categoryOf(m.cost)} · ${pointOf(m.cost)}`
                        : categoryOf(m.cost)}
                    </span>
                    <span>{shortWhen(m, t, locale, money)}</span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </div>
      </>
    );
  }

  const switcher = <MonthSwitcher month={month} setMonth={setMonth} />;
  return (
    <section className={canAdd ? "max-md:pb-20" : undefined}>
      <SectionHeader
        action={
          <div className="flex items-center gap-3 max-md:hidden">
            {switcher}
            {canAdd && (
              <Button variant="primary" onClick={() => setAdding(true)}>
                {t.costs.addCost}
              </Button>
            )}
          </div>
        }
      />
      <div className="flex flex-col gap-4">
        <div className="md:hidden">{switcher}</div>
        {filters}
        {body}
      </div>
      {canAdd && (
        <div className="fixed inset-x-0 bottom-0 z-20 border-t border-border-default bg-bg-canvas px-5 py-4 md:hidden">
          <Button
            variant="primary"
            large
            className="w-full"
            onClick={() => setAdding(true)}
          >
            {t.costs.addCost}
          </Button>
        </div>
      )}
      {adding && (
        <AddCost
          orgId={orgId}
          places={addPlaces}
          sharedOffered={manages}
          categories={categories.data ?? []}
          filtered={point}
          items={items}
          onClose={() => setAdding(false)}
        />
      )}
      {opened !== null && (
        <CostWindow
          orgId={orgId}
          row={opened}
          when={whenOf(opened.cost, t, locale)}
          inMonth={inMonthLabel}
          withVat={withVat}
          edits={edits(opened.cost)}
          places={places}
          sharedOffered={manages}
          categories={categories.data ?? []}
          items={items}
          onClose={() => setOpened(null)}
        />
      )}
      {managing && (
        <CategoriesWindow
          orgId={orgId}
          categories={categories.data ?? []}
          onClose={() => setManaging(false)}
        />
      )}
    </section>
  );
}
