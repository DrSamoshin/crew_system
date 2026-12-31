import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  createContext,
  type FormEvent,
  type ReactNode,
  useContext,
  useId,
  useState,
} from "react";
import {
  Navigate,
  Outlet,
  useLocation,
  useNavigate,
  useOutletContext,
  useParams,
} from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { pinnedFilters } from "../components/ui/pinned";
import { Segmented } from "../components/ui/Segmented";
import { named, Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import { message, refused } from "../lib/errors";
import { browserTimezone, todayIn } from "../lib/hours";
import {
  fill,
  type Language,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { useMoney } from "../lib/money";
import { useAccess } from "../lib/queries";
import type { Tab } from "../lib/sections";
import { offeredOn, rateOf, useVat } from "../lib/vat";
import {
  CategoriesAndFilters,
  ChosenFilters,
  FiltersDrawer,
  useFieldFilters,
} from "./FieldFilters";
import { lineUnder } from "./findByFields";
import { ConvertDialog } from "./StockConvert";
import { AskToRestockDialog } from "./StockRestock";
import { SumWithVat } from "./SumWithVat";

// The Stock section (the stock feature), built from the mock-ups: the point is chosen at the top, and
// whoever has one point sees it at once; Balances lists what the point holds — on hand, reserved,
// available, the last price and the sum at cost, what is below zero first with a banner — with a
// search and a category over the loaded list; with point.stock.edit, Add a supply. Prices and sums
// come only with point.prices.view: the API leaves them out, and so do the columns. See
// docs/web/stock.md#balances and docs/web/design.md.

/** A point of Stock; with the shipments feature, whether it ships, as the stock directory answers it (#972). */
type StockPoint = components["schemas"]["StockPoint"] & { shipment?: boolean };
type Balance = components["schemas"]["StockBalance"];
type MyAccess = components["schemas"]["MyAccess"];
type Unit = Balance["base_unit"];

/** Whether the reader holds a right at a point: in an organisation role, or a role held there. */
export function holdsAt(
  access: MyAccess | undefined,
  pointId: string,
  right: string,
): boolean {
  return (
    (access?.rights ?? []).some((r) => r.right === right) ||
    (access?.points ?? []).some(
      (a) => a.point_id === pointId && a.rights.includes(right),
    )
  );
}

/**
 * A quantity in the base unit as a person reads it: pieces as they are, grams and millilitres from
 * 1000 as kilograms and litres — `200 g`, `9.6 kg`, `3 pcs`, `−200 g`.
 */
export function quantityOf(
  quantity: string,
  unit: Unit,
  t: Dictionary,
  language: Language,
  locale: string,
): string {
  const n = Number(quantity);
  const number = (v: number) =>
    new Intl.NumberFormat(locale, { maximumFractionDigits: 3 })
      .format(v)
      .replace("-", "\u2212");
  if (unit === "pcs") {
    return pluralText(language, n, t.stock.quantity.pcs).replace("-", "\u2212");
  }
  if (Math.abs(n) >= 1000) {
    const big = unit === "g" ? t.stock.quantity.kg : t.stock.quantity.l;
    return fill(big, { n: number(n / 1000) });
  }
  return fill(t.stock.quantity[unit], { n: number(n) });
}

/**
 * The points the reader opens in Stock, by name; with the shipments feature each says whether it ships,
 * read from the stock directory (#972). Where only purchasing is held a point opens with the
 * limits_tab_and_card feature, which the API's `purchasing` is read behind (#1233).
 */
export function useStockPoints(orgId: string) {
  const shipments = useShipments();
  const limitsTab = useLimitsTab();
  const points = useQuery({
    queryKey: ["orgs", orgId, "stock", "points"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const directory = useQuery({
    queryKey: ["orgs", orgId, "stock", "directory"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/directory",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
    enabled: shipments,
  });
  const ships = new Set(
    (directory.data?.points ?? [])
      .filter((p) => p.shipment === true)
      .map((p) => p.id),
  );
  // Until the directory answers, which points ship is not known yet: the points are still loading, so
  // nothing redirects away from Orders too early. A directory refused reads as no point shipping.
  const data: StockPoint[] | undefined =
    points.data === undefined || (shipments && directory.isPending)
      ? undefined
      : openedAt(
          points.data.map((p) => ({
            ...p,
            shipment: shipments && ships.has(p.id),
            purchasing: limitsTab && p.purchasing === true,
          })),
        );
  return { ...points, data };
}

/** The points Stock opens at: those where the reader holds stock, inventory or, for Limits, purchasing. */
function openedAt(points: readonly StockPoint[]): StockPoint[] {
  return points.filter((p) => p.stock || p.inventory || p.purchasing === true);
}

const ShipmentsOn = createContext(false);
const RestockingOn = createContext(false);
const SalesOn = createContext(false);
const LimitsTabOn = createContext(false);

/**
 * The Stock pages under it show Requests while the shipments feature is on (#813): it reaches the tabs
 * of every page of the section.
 */
export function ShipmentsScope({
  on,
  restocking = false,
  sales = false,
  limitsTab = false,
}: {
  on: boolean;
  // The restocking feature: the Purchasing tab on every page of the section (#1036).
  restocking?: boolean;
  // The sales feature: guests' orders are in Sales, and a guest's request is paid (#1136).
  sales?: boolean;
  // The limits_tab_and_card feature: the Limits tab (#1233).
  limitsTab?: boolean;
}) {
  // The frame's context — the section and its tabs — passes through to the pages.
  const context: unknown = useOutletContext();
  return (
    <ShipmentsOn.Provider value={on}>
      <RestockingOn.Provider value={restocking}>
        <SalesOn.Provider value={sales}>
          <LimitsTabOn.Provider value={limitsTab}>
            <Outlet context={context} />
          </LimitsTabOn.Provider>
        </SalesOn.Provider>
      </RestockingOn.Provider>
    </ShipmentsOn.Provider>
  );
}

/**
 * Whether the Stock pages show Purchasing: the restocking feature is on and the reader holds purchasing at
 * any point (#1036).
 */
export function usePurchasingTab(orgId: string): boolean {
  const on = useContext(RestockingOn);
  const access = useAccess(orgId);
  const held = (r: string) =>
    r === "point.purchasing.view" || r === "point.purchasing.edit";
  return (
    on &&
    ((access.data?.rights ?? []).some((r) => held(r.right)) ||
      (access.data?.points ?? []).some((p) => p.rights.some(held)))
  );
}

/**
 * Whether the sales feature is on for the Stock pages (#1136): Orders keeps orders to stock and for other points,
 * and a guest's request is written down and accepted with point.sales.edit, with its payment.
 */
export function useSalesInStock(): boolean {
  return useContext(SalesOn);
}

/** Whether Limits is a tab of a point in Stock: the limits_tab_and_card feature (#1233). */
function useLimitsTab(): boolean {
  return useContext(LimitsTabOn);
}

/** Whether the shipments feature is on for the Stock pages. */
export function useShipments(): boolean {
  return useContext(ShipmentsOn);
}

export type StockTab =
  "stock" | "requests" | "orders" | "shipments" | "counts" | "limits";

/**
 * Where a point opens in Stock: the tab asked for when the reader holds it there, else Balances with
 * stock, else Counts with inventory, else Limits.
 */
export function pathOf(
  orgId: string,
  point: StockPoint,
  tab: StockTab = "stock",
): string {
  const held: Record<StockTab, boolean> = {
    stock: point.stock,
    requests: point.stock,
    orders: hasOrders(point),
    shipments: point.stock,
    counts: point.inventory,
    limits: point.purchasing === true,
  };
  const first = point.stock ? "stock" : point.inventory ? "counts" : "limits";
  const chosen = held[tab] ? tab : first;
  return `/orgs/${orgId}/points/${point.id}/${chosen}`;
}

/**
 * Whether a point of Stock has Orders: it works to stock or, with the shipments feature, ships (#972).
 */
export function hasOrders(point: StockPoint): boolean {
  return point.stock && (point.to_stock === true || point.shipment === true);
}

/**
 * The tabs of a point in Stock: Balances with stock, Requests and Shipments with stock while the shipments
 * feature is on (`requests`), Orders where the point works to stock or ships, Counts with inventory, Limits
 * with purchasing there.
 */
export function stockTabs(
  t: Dictionary,
  orgId: string,
  pointId: string,
  point: StockPoint | undefined,
  requests = false,
  purchasing = false,
): Tab[] {
  const tabs: Tab[] = [];
  if (point === undefined || point.stock) {
    tabs.push({
      label: t.stock.tabs.balances,
      to: `/orgs/${orgId}/points/${pointId}/stock`,
    });
  }
  if (requests && point?.stock === true) {
    tabs.push({
      label: t.stock.tabs.requests,
      to: `/orgs/${orgId}/points/${pointId}/requests`,
    });
  }
  // The orders_to_stock feature: Orders at a point that works to stock, or ships (#930).
  if (point !== undefined && hasOrders(point)) {
    tabs.push({
      label: t.stock.tabs.orders,
      to: `/orgs/${orgId}/points/${pointId}/orders`,
    });
  }
  // Shipments with stock while the shipments feature is on (#815).
  if (requests && point?.stock === true) {
    tabs.push({
      label: t.stock.tabs.shipments,
      to: `/orgs/${orgId}/points/${pointId}/shipments`,
    });
  }
  if (point?.inventory === true) {
    tabs.push({
      label: t.stock.tabs.counts,
      to: `/orgs/${orgId}/points/${pointId}/counts`,
    });
  }
  // Limits with purchasing at the point, with the limits_tab_and_card feature (#1233).
  if (point?.purchasing === true) {
    tabs.push({
      label: t.stock.tabs.limits,
      to: `/orgs/${orgId}/points/${pointId}/limits`,
    });
  }
  // Purchasing, for all the reader's points, with the restocking feature (#1036).
  if (purchasing) {
    tabs.push({
      label: t.stock.tabs.purchasing,
      to: `/orgs/${orgId}/purchasing`,
    });
  }
  return tabs;
}

/**
 * The point chosen at the top; choosing another opens the same tab there, when it has it, looked at in
 * the same way.
 */
export function PointChooser({
  orgId,
  points,
  pointId,
  tab = "stock",
  className = "",
}: {
  orgId: string;
  points: readonly StockPoint[];
  pointId: string;
  tab?: StockTab;
  className?: string;
}) {
  const t = useT();
  const navigate = useNavigate();
  const { search } = useLocation();
  return (
    <Select
      aria-label={t.stock.point}
      className={className}
      value={pointId}
      placeholder={t.stock.choosePoint}
      onChange={(v) => {
        const chosen = points.find((p) => p.id === v);
        if (chosen !== undefined) {
          const path = pathOf(orgId, chosen, tab);
          navigate(path.endsWith(`/${tab}`) ? `${path}${search}` : path);
        }
      }}
      search
      options={named(points)}
    />
  );
}

/** `/orgs/{org_id}/stock`: one point opens at once; several ask which. */
export function StockLanding() {
  const { orgId = "" } = useParams();
  const t = useT();
  const points = useStockPoints(orgId);
  const purchasing = usePurchasingTab(orgId);
  // Whoever holds purchasing and opens no point opens Purchasing (#1036); so does who holds neither stock nor
  // inventory at any of several points: all of them are there at once (#1233).
  if (
    purchasing &&
    (points.isError ||
      (points.data !== undefined &&
        points.data.length !== 1 &&
        !points.data.some((p) => p.stock || p.inventory)))
  ) {
    return <Navigate to={`/orgs/${orgId}/purchasing`} replace />;
  }
  if (points.isError) {
    return (
      <section>
        <SectionHeader />
        <ErrorPanel
          title={t.stock.pointsFailed}
          onRetry={() => void points.refetch()}
        />
      </section>
    );
  }
  if (points.data === undefined) {
    return (
      <section>
        <SectionHeader />
        <SkeletonRows rows={6} />
      </section>
    );
  }
  const list = points.data;
  const only = list.length === 1 ? list[0] : undefined;
  if (only !== undefined) {
    return <Navigate to={pathOf(orgId, only)} replace />;
  }
  return (
    <section>
      <SectionHeader
        action={
          list.length > 0 && (
            <PointChooser
              orgId={orgId}
              points={list}
              pointId=""
              className="md:w-62"
            />
          )
        }
      />
      {list.length === 0 ? (
        <EmptyState title={t.stock.noPoints} help={t.stock.noPointsHelp} />
      ) : (
        <EmptyState
          title={t.stock.choosePoint}
          help={t.stock.choosePointHelp}
        />
      )}
    </section>
  );
}

/**
 * `/orgs/{org_id}/points/{point_id}/stock`: the balances of the chosen point. With the stock_limits
 * feature what is low follows what is below zero with the badge Low, and All / Low narrows the list to
 * it, saying how many there are; in Low the price and cost columns give way to Minimum and Up to
 * (#1019). With the category_fields feature the list is searched and filtered by the fields, on a phone too
 * (#1334). See docs/web/stock.md#balances and docs/operations/supply/restocking.md#low.
 */
export function StockBalances({
  conversion = false,
  limits = false,
  restocking = false,
  categoryFields = false,
}: {
  // The conversion feature: Convert beside Add a supply (#999).
  conversion?: boolean;
  // The stock_limits feature: Low and All / Low (#1019).
  limits?: boolean;
  // The restocking feature: in Low, what is coming beside the limits (#1032).
  restocking?: boolean;
  // The category_fields feature: the search and the filters by the fields (#1334). The address then holds
  // the ids of several categories, and the name of one without it.
  categoryFields?: boolean;
}) {
  const { orgId = "", pointId = "" } = useParams();
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const access = useAccess(orgId);
  const points = useStockPoints(orgId);
  const [view, set] = useListView({
    search: "",
    category: "",
    fields: "",
    low: false,
  });
  const { search, low: lowOnly } = view;
  const [adding, setAdding] = useState(false);
  const [converting, setConverting] = useState(false);
  const [asking, setAsking] = useState(false);
  const edits = holdsAt(access.data, pointId, "point.stock.edit");
  const converts = conversion && edits;
  // Ask to restock, with the restocking feature and stock.edit (#1033).
  const asks = restocking && edits;
  const navigate = useNavigate();
  const open = (b: Balance) =>
    navigate(`/orgs/${orgId}/points/${pointId}/stock/${b.product_id}`);
  const balances = useQuery({
    queryKey: ["orgs", orgId, "stock", "points", pointId, "balances"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/balances",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      return data ?? refused(response, error);
    },
  });
  // The block of the list, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(balances.data !== undefined, block);
  const list = points.data ?? [];
  const point = list.find((p) => p.id === pointId);
  const tabs = stockTabs(
    t,
    orgId,
    pointId,
    point,
    useShipments(),
    usePurchasingTab(orgId),
  );

  const quantity = (q: string, unit: Unit) =>
    quantityOf(q, unit, t, language, locale);
  // A price or a sum in the interface's language, two decimals, a true minus.
  const decimal2 = (v: string) =>
    new Intl.NumberFormat(locale, {
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    })
      .format(Number(v))
      .replace("-", "\u2212");
  const perUnit = (b: Balance) =>
    b.last_price === undefined
      ? ""
      : fill(t.stock.perUnit[b.base_unit], { price: decimal2(b.last_price) });
  const reserved = (b: Balance) =>
    Number(b.reserved) === 0 ? "" : quantity(b.reserved, b.base_unit);
  const below = (b: Balance) => Number(b.on_hand) < 0;
  const red = (b: Balance, text: string) =>
    below(b) ? <span className="text-status-missed-text">{text}</span> : text;

  const data = balances.data;
  const prices = data?.sum !== undefined;
  // What was bought in the point's current month, whatever narrows the list (#1308).
  const bought = data?.bought && {
    month: new Intl.DateTimeFormat(locale, {
      month: "long",
      timeZone: "UTC",
    }).format(new Date(`${data.bought.month}-01T00:00:00Z`)),
    sum: money(data.bought.sum),
  };
  const categories = [
    ...new Set((data?.products ?? []).map((b) => b.category_name)),
  ].sort((a, b) => a.localeCompare(b, locale));
  // A category this point has nothing of, as after choosing another point, narrows nothing.
  const category = categories.includes(view.category) ? view.category : "";
  const term = search.trim().toLocaleLowerCase(locale);
  // The server puts what is low after what is below zero (#1019).
  const low = limits && lowOnly;
  const filters = useFieldFilters({
    products: data?.products ?? [],
    categories: data?.categories ?? [],
    search,
    kept: view,
    set,
    rest: (b) => !low || b.low === true,
  });
  const shown = categoryFields
    ? filters.shown
    : (data?.products ?? []).filter(
        (b) =>
          (term === "" || b.name.toLocaleLowerCase(locale).includes(term)) &&
          (category === "" || b.category_name === category) &&
          (!low || b.low === true),
      );
  const narrowed = categoryFields
    ? filters.narrowed
    : term !== "" || category !== "";
  // What stands under a name: the category, or the first fields that are filled in.
  const under = (b: Balance) => lineUnder(b.fields, b.category_name, locale);
  const negative = (data?.products ?? []).filter(below);

  const chooser = (className: string) =>
    list.length > 0 && (
      <PointChooser
        orgId={orgId}
        points={list}
        pointId={pointId}
        className={className}
      />
    );

  // A point where the reader holds inventory only opens at Counts, purchasing only at Limits.
  if (point !== undefined && !point.stock) {
    return <Navigate to={pathOf(orgId, point, "counts")} replace />;
  }

  let body: ReactNode;
  if (balances.isError) {
    body = (
      <ErrorPanel
        title={t.stock.loadFailed}
        onRetry={() => void balances.refetch()}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={8} />;
  } else if (data.products.length === 0) {
    body = (
      <EmptyState
        title={t.stock.none}
        help={t.stock.noneHelp}
        {...(edits && {
          action: (
            <Button variant="primary" onClick={() => setAdding(true)}>
              {t.stock.supply.add}
            </Button>
          ),
        })}
      />
    );
  } else {
    const columns = low
      ? [
          { label: t.stock.product },
          { label: t.stock.onHand, align: "right" as const },
          { label: t.stock.available, align: "right" as const },
          { label: t.stock.minimum, align: "right" as const },
          { label: t.stock.upTo, align: "right" as const },
          ...(restocking ? [{ label: t.stock.coming.label }] : []),
        ]
      : [
          { label: t.stock.product },
          { label: t.stock.onHand, align: "right" as const },
          { label: t.stock.reserved, align: "right" as const },
          { label: t.stock.available, align: "right" as const },
          ...(prices
            ? [
                { label: t.stock.price, align: "right" as const },
                { label: t.stock.atCost, align: "right" as const },
              ]
            : []),
        ];
    // The badge Low beside the name of what is low (#1019).
    const named = (b: Balance) =>
      limits && b.low === true ? (
        <span className="inline-flex items-center gap-2">
          {b.name}
          <Badge tone="warning">{t.stock.low}</Badge>
        </span>
      ) : (
        b.name
      );
    const lowRed = (text: string) => (
      <span className="text-status-missed-text">{text}</span>
    );
    // What is coming (#1032): asked, ordered as a badge, and what comes from a point.
    const comingOf = (b: Balance) => {
      const coming = b.coming ?? [];
      if (coming.length === 0) {
        return (
          <span className="text-text-muted">{t.stock.coming.nothing}</span>
        );
      }
      return (
        <span className="inline-flex flex-wrap items-center gap-2">
          {coming.map((c) => {
            const q = quantity(c.quantity, b.base_unit);
            if (c.kind === "ordered") {
              return (
                <Badge key="ordered" tone="info">
                  {fill(t.stock.coming.ordered, { quantity: q })}
                </Badge>
              );
            }
            return (
              <span key={`${c.kind}-${c.point_name ?? ""}`}>
                {c.kind === "asked"
                  ? fill(t.stock.coming.asked, { quantity: q })
                  : fill(t.stock.coming.fromPoint, {
                      quantity: q,
                      point: c.point_name ?? "",
                    })}
              </span>
            );
          })}
        </span>
      );
    };
    const comingPhone = (b: Balance) =>
      (b.coming ?? [])
        .map((c) => {
          const q = quantity(c.quantity, b.base_unit);
          return c.kind === "ordered"
            ? fill(t.stock.coming.orderedPhone, { quantity: q })
            : c.kind === "asked"
              ? fill(t.stock.coming.askedPhone, { quantity: q })
              : fill(t.stock.coming.comingPhone, { quantity: q });
        })
        .join(" · ");
    // Read once per row: what is coming as the phone says it, empty without the feature.
    const phoneText = new Map<string, string>();
    const phoneComing = (b: Balance) => {
      if (!restocking) {
        return "";
      }
      let text = phoneText.get(b.product_id);
      if (text === undefined) {
        text = comingPhone(b);
        phoneText.set(b.product_id, text);
      }
      return text;
    };
    const searchLabel = categoryFields
      ? t.catalogue.find.search
      : t.stock.search;
    body = (
      <>
        {negative.length > 0 && (
          <Banner
            tone="warning"
            title={fill(pluralText(language, negative.length, t.stock.below), {
              names: negative.map((b) => b.name).join(", "),
            })}
          >
            <span>{t.stock.belowWhy}</span>
          </Banner>
        )}
        <div
          className={`${
            limits || categoryFields
              ? "flex flex-wrap items-center gap-3"
              : "flex flex-col gap-3 md:flex-row md:items-center"
          } ${pinnedFilters}`}
        >
          <Input
            aria-label={searchLabel}
            placeholder={searchLabel}
            className={
              categoryFields
                ? "max-md:w-full md:w-60"
                : limits
                  ? "max-md:min-w-0 max-md:flex-1 md:w-75"
                  : "md:w-75"
            }
            value={search}
            maxLength={100}
            onChange={(e) => set({ search: e.target.value })}
          />
          {categoryFields ? (
            <CategoriesAndFilters filters={filters} />
          ) : (
            <Select
              compact
              aria-label={t.stock.category}
              className="max-md:hidden md:w-48"
              value={category}
              onChange={(v) => set({ category: v })}
              empty={t.stock.allCategories}
              search
              options={categories.map((c) => ({ value: c, label: c }))}
            />
          )}
          {limits && (
            <div
              className={
                categoryFields
                  ? "max-md:w-full max-md:*:w-full max-md:*:*:flex-1"
                  : "contents"
              }
            >
              <Segmented
                label={t.stock.lowFilter}
                value={low ? "low" : "all"}
                onChange={(v) => set({ low: v === "low" })}
                options={[
                  { value: "all", label: t.stock.lowAll },
                  {
                    value: "low",
                    label: fill(t.stock.lowOnly, {
                      count: String(data.low ?? 0),
                    }),
                  },
                ]}
              />
            </div>
          )}
          {low && asks && (
            <Button
              className="max-md:hidden md:ml-auto"
              onClick={() => setAsking(true)}
            >
              {t.stock.ask.open}
            </Button>
          )}
          {prices && !low && (
            <div className="flex flex-col items-end max-md:hidden md:ml-auto">
              <p className="text-body-strong text-text-primary">
                {fill(t.stock.total, { sum: money(data.sum) })}
              </p>
              {bought !== undefined && (
                <p className="text-caption text-text-secondary">
                  {fill(t.stock.bought, bought)}
                </p>
              )}
            </div>
          )}
          {categoryFields && <ChosenFilters filters={filters} />}
        </div>
        {prices && !low && (
          // Not among the filters, which stay at the top: the sums scroll away with the cards.
          <div className="flex w-full flex-wrap justify-between gap-x-3 text-caption md:hidden">
            <p className="font-semibold text-text-primary">
              {fill(t.stock.totalPhone, { sum: money(data.sum) })}
            </p>
            {bought !== undefined && (
              <p className="text-text-secondary">
                {fill(t.stock.boughtPhone, bought)}
              </p>
            )}
          </div>
        )}
        {shown.length === 0 && low && !narrowed ? (
          // Nothing is low and nothing narrows the list: a state of its own (#1084).
          <EmptyState
            title={t.stock.nothingLow}
            help={t.stock.nothingLowHelp}
          />
        ) : shown.length === 0 ? (
          <EmptyState
            title={t.stock.nothingFound}
            help={t.stock.nothingFoundHelp}
          />
        ) : low ? (
          <>
            <div className="max-md:hidden">
              <Table opensRows scrolls onBlock={setBlock} columns={columns}>
                {shown.map((b) => (
                  <TableRow key={b.product_id} onOpen={() => open(b)}>
                    <TableCell>
                      <RowTitle title={b.name} secondary={under(b)} />
                    </TableCell>
                    <TableCell align="right">
                      {red(b, quantity(b.on_hand, b.base_unit))}
                    </TableCell>
                    <TableCell align="right">
                      {lowRed(quantity(b.available, b.base_unit))}
                    </TableCell>
                    <TableCell align="right">
                      {b.limits === undefined
                        ? ""
                        : quantity(b.limits.minimum, b.base_unit)}
                    </TableCell>
                    <TableCell align="right">
                      {b.limits === undefined
                        ? ""
                        : quantity(b.limits.up_to, b.base_unit)}
                    </TableCell>
                    {restocking && <TableCell>{comingOf(b)}</TableCell>}
                  </TableRow>
                ))}
              </Table>
            </div>
            <ul className="flex flex-col gap-3 md:hidden">
              {shown.map((b) => (
                <li key={b.product_id}>
                  <button
                    type="button"
                    aria-label={fill(t.stock.opens, { name: b.name })}
                    onClick={() => open(b)}
                    className="flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4 text-left hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-accent-default"
                  >
                    <span className="flex items-center justify-between gap-3">
                      <span className="text-body-strong text-text-primary">
                        {b.name}
                      </span>
                      <span className="text-body-strong tabular-nums">
                        {lowRed(quantity(b.available, b.base_unit))}
                      </span>
                    </span>
                    {categoryFields && (
                      <span className="text-caption text-text-muted">
                        {under(b)}
                      </span>
                    )}
                    {(b.limits !== undefined || phoneComing(b) !== "") && (
                      <span className="flex items-baseline justify-between gap-3 text-caption text-text-muted">
                        <span>
                          {b.limits === undefined
                            ? ""
                            : fill(t.stock.lowPhoneLine, {
                                minimum: quantity(
                                  b.limits.minimum,
                                  b.base_unit,
                                ),
                                upTo: quantity(b.limits.up_to, b.base_unit),
                              })}
                        </span>
                        {phoneComing(b) !== "" && (
                          <span className="text-accent-text">
                            {phoneComing(b)}
                          </span>
                        )}
                      </span>
                    )}
                  </button>
                </li>
              ))}
            </ul>
          </>
        ) : (
          <>
            <div className="max-md:hidden">
              <Table opensRows scrolls onBlock={setBlock} columns={columns}>
                {shown.map((b) => (
                  <TableRow key={b.product_id} onOpen={() => open(b)}>
                    <TableCell>
                      <RowTitle title={named(b)} secondary={under(b)} />
                    </TableCell>
                    <TableCell align="right">
                      {red(b, quantity(b.on_hand, b.base_unit))}
                    </TableCell>
                    <TableCell align="right">{reserved(b)}</TableCell>
                    <TableCell align="right">
                      {red(b, quantity(b.available, b.base_unit))}
                    </TableCell>
                    {prices && (
                      <>
                        <TableCell align="right">{perUnit(b)}</TableCell>
                        <TableCell align="right">
                          {b.sum === undefined ? "" : decimal2(b.sum)}
                        </TableCell>
                      </>
                    )}
                  </TableRow>
                ))}
              </Table>
            </div>
            <ul className="flex flex-col gap-3 md:hidden">
              {shown.map((b) => (
                <li key={b.product_id}>
                  <button
                    type="button"
                    aria-label={fill(t.stock.opens, { name: b.name })}
                    onClick={() => open(b)}
                    className="flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4 text-left hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-accent-default"
                  >
                    <span className="flex items-center justify-between gap-3">
                      <span className="text-body-strong text-text-primary">
                        {named(b)}
                      </span>
                      <span className="text-body-strong tabular-nums">
                        {red(b, quantity(b.available, b.base_unit))}
                      </span>
                    </span>
                    {categoryFields && (
                      <span className="text-caption text-text-muted">
                        {under(b)}
                      </span>
                    )}
                    <span className="flex items-baseline justify-between gap-3 text-caption text-text-muted">
                      <span>
                        {Number(b.reserved) === 0
                          ? categoryFields
                            ? fill(t.stock.phoneNoneReserved, {
                                onHand: quantity(b.on_hand, b.base_unit),
                              })
                            : b.category_name
                          : fill(t.stock.phoneLine, {
                              onHand: quantity(b.on_hand, b.base_unit),
                              reserved: quantity(b.reserved, b.base_unit),
                            })}
                      </span>
                      {prices && <span>{perUnit(b)}</span>}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          </>
        )}
        <p className="text-caption text-text-muted max-md:hidden">
          {low
            ? restocking
              ? t.stock.lowComingFootnote
              : t.stock.lowFootnote
            : categoryFields && narrowed
              ? fill(t.catalogue.shownOf, {
                  shown: new Intl.NumberFormat(locale).format(shown.length),
                  count: pluralText(
                    language,
                    data.products.length,
                    t.catalogue.find.products,
                  ),
                })
              : t.stock.footnote}
        </p>
      </>
    );
  }

  return (
    <section
      className={
        converts || (low && asks)
          ? "max-md:pb-36"
          : edits
            ? "max-md:pb-20"
            : undefined
      }
    >
      <SectionHeader
        tabs={tabs}
        action={
          <div className="flex items-center gap-3 max-md:hidden">
            {chooser("w-62")}
            {converts && (
              <Button onClick={() => setConverting(true)}>
                {t.stock.convert.open}
              </Button>
            )}
            {edits && (
              <Button variant="primary" onClick={() => setAdding(true)}>
                {t.stock.supply.add}
              </Button>
            )}
          </div>
        }
      />
      <div className="flex flex-col gap-4">
        <div className="md:hidden">{chooser("w-full")}</div>
        {body}
      </div>
      {edits && (
        <div className="fixed inset-x-0 bottom-0 z-20 flex flex-col gap-3 border-t border-border-default bg-bg-canvas px-5 py-4 md:hidden">
          {low && asks && (
            <Button
              variant="primary"
              large
              className="w-full"
              onClick={() => setAsking(true)}
            >
              {t.stock.ask.open}
            </Button>
          )}
          <Button
            variant={low && asks ? "secondary" : "primary"}
            large
            className="w-full"
            onClick={() => setAdding(true)}
          >
            {t.stock.supply.add}
          </Button>
          {converts && !(low && asks) && (
            <Button
              large
              className="w-full"
              onClick={() => setConverting(true)}
            >
              {t.stock.convert.open}
            </Button>
          )}
        </div>
      )}
      {categoryFields && <FiltersDrawer filters={filters} />}
      {converting && (
        <ConvertDialog
          orgId={orgId}
          pointId={pointId}
          pointName={point?.name ?? ""}
          balances={data?.products ?? []}
          onClose={() => setConverting(false)}
        />
      )}
      {asking && (
        <AskToRestockDialog
          orgId={orgId}
          pointId={pointId}
          balances={data?.products ?? []}
          onClose={() => setAsking(false)}
        />
      )}
      {adding && (
        <SupplyDialog
          orgId={orgId}
          pointId={pointId}
          pointName={point?.name ?? ""}
          balances={data?.products ?? []}
          onClose={() => setAdding(false)}
        />
      )}
    </section>
  );
}

type Card = components["schemas"]["StockCard"];
type SupplyUnit = components["schemas"]["NewSupply"]["unit"];

/** The units a quantity of a card is entered in: its own, or kg / l for grams and millilitres. */
export function unitsOf(base: Unit): SupplyUnit[] {
  if (base === "g") {
    return ["kg", "g"];
  }
  return base === "ml" ? ["l", "ml"] : ["pcs"];
}

/** How many base units one unit of the field holds. */
export function factorOf(unit: SupplyUnit): number {
  return unit === "kg" || unit === "l" ? 1000 : 1;
}

/** A decimal as typed, a comma taken as the point; undefined when it is not one with up to `places`. */
export function decimalOf(typed: string, places: number): number | undefined {
  const v = typed.trim().replace(",", ".");
  if (!new RegExp(`^\\d+(\\.\\d{1,${places}})?$`).test(v)) {
    return undefined;
  }
  return Number(v);
}

/**
 * Add a supply, with point.stock.edit: what came, how much and in which unit, the price for all of it
 * or per kilogram, litre or piece, and the date — the point's today unless changed. It shows what is
 * there now, the price per unit it comes to and the last price (with point.prices.view, which the
 * balances answer). "Add and enter another" keeps it open for the next line of a delivery. See
 * docs/web/stock.md#balances and docs/operations/supply/supply.md.
 */
export function SupplyDialog({
  orgId,
  pointId,
  pointName,
  balances,
  product = "",
  ordered,
  onClose,
}: {
  orgId: string;
  pointId: string;
  pointName: string;
  balances: readonly Balance[];
  // The ingredient chosen at first, on the page of a product.
  product?: string;
  // Receive (#1035): an ordered restock line received by the supply — its product, fixed, and what is left of
  // the order in the base unit, filled in; when less came it asks whether the rest is still coming.
  ordered?: { lineId: string; quantity: string; total: string; on: string };
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  const queryClient = useQueryClient();
  const formId = useId();
  const directory = useQuery({
    queryKey: ["orgs", orgId, "stock", "directory"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/directory",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const [productId, setProductId] = useState(product);
  const [amount, setAmount] = useState("");
  // Received, the quantity is filled in until it is typed.
  const [touched, setTouched] = useState(false);
  const [rest, setRest] = useState<"coming" | "not">("coming");
  const [unit, setUnit] = useState<SupplyUnit | "">("");
  const [kind, setKind] = useState<"total" | "price">("total");
  const [price, setPrice] = useState("");
  const [date, setDate] = useState("");
  // The VAT rate as typed; null while it is the one offered (the vat feature, #1320).
  const [vat, setVat] = useState<string | null>(null);
  const [added, setAdded] = useState("");

  const cards: Card[] = directory.data?.cards ?? [];
  const card = cards.find((c) => c.id === productId);
  const units = card === undefined ? [] : unitsOf(card.base_unit);
  const chosenUnit: SupplyUnit | undefined =
    unit !== "" && units.includes(unit) ? unit : units[0];
  const balance = balances.find((b) => b.product_id === productId);
  // Received, what is left of the order is filled in once the card is known, in the unit chosen.
  const orderedField =
    ordered !== undefined && card !== undefined && chosenUnit !== undefined
      ? String(
          Number((Number(ordered.quantity) / factorOf(chosenUnit)).toFixed(4)),
        )
      : "";
  const typed = ordered !== undefined && !touched ? orderedField : amount;
  const q = decimalOf(typed, 4);
  // What has not come of the order when less came, in the base unit to four decimals.
  const restLeft =
    ordered !== undefined && chosenUnit !== undefined && q !== undefined
      ? Number((Number(ordered.quantity) - q * factorOf(chosenUnit)).toFixed(4))
      : 0;
  const p = decimalOf(price, 2);
  // The rate offered on the supply's date, today while none is typed; undefined when the organisation pays no VAT then.
  const offered = offeredOn(
    useVat(orgId),
    date === "" ? todayIn(browserTimezone()) : date,
  );
  const rate = offered === undefined ? undefined : rateOf(vat ?? offered);
  const valid =
    (offered === undefined || rate !== undefined) &&
    card !== undefined &&
    chosenUnit !== undefined &&
    q !== undefined &&
    q > 0 &&
    p !== undefined;

  // The price per kilogram, litre or piece the supply comes to.
  let comesTo: string | undefined;
  if (card !== undefined && chosenUnit !== undefined && q !== undefined) {
    const base = q * factorOf(chosenUnit);
    const per = card.base_unit === "pcs" ? 1 : 1000;
    if (kind === "total" && p !== undefined && base > 0) {
      comesTo = ((p / base) * per).toFixed(2);
    }
  }
  const hint = (() => {
    if (card === undefined) {
      return undefined;
    }
    const parts: string[] = [];
    if (comesTo !== undefined) {
      parts.push(
        fill(t.stock.supply.comesTo[card.base_unit], { price: money(comesTo) }),
      );
    }
    if (balance?.last_price !== undefined) {
      parts.push(
        fill(t.stock.supply.last, { price: money(balance.last_price) }),
      );
    }
    return parts.length === 0 ? undefined : parts.join(" ");
  })();

  const save = useMutation({
    // `next` keeps the form open for the next line of a delivery.
    mutationFn: async (next: boolean) => {
      if (card === undefined || chosenUnit === undefined) {
        return next;
      }
      const value = price.trim().replace(",", ".");
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/supplies",
        {
          params: { path: { org_id: orgId, point_id: pointId } },
          body: {
            product_id: card.id,
            quantity: typed.trim().replace(",", "."),
            unit: chosenUnit,
            ...(kind === "total" ? { total: value } : { price: value }),
            ...(rate !== undefined && { vat_rate: rate }),
            ...(date !== "" && { date }),
            ...(ordered !== undefined && {
              restock_line_id: ordered.lineId,
              rest_coming: restLeft > 0 && rest === "coming",
            }),
          },
        },
      );
      if (data === undefined) {
        refused(response, error);
      }
      return next;
    },
    onSuccess: async (next) => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "stock", "points", pointId],
      });
      if (next) {
        setAdded(card?.name ?? "");
        setProductId("");
        setAmount("");
        setUnit("");
        setPrice("");
        setVat(null);
        return;
      }
      onClose();
    },
  });
  const submit = (next: boolean) => {
    setAdded("");
    save.mutate(next);
  };

  return (
    <Modal
      title={
        ordered === undefined ? t.stock.supply.title : t.stock.receive.title
      }
      onClose={onClose}
      footer={
        <div className="flex w-full flex-col gap-3 md:flex-row md:justify-end">
          <Button className="max-md:hidden" onClick={onClose}>
            {t.stock.supply.cancel}
          </Button>
          {ordered === undefined && (
            <Button
              large
              className="md:h-9"
              disabled={!valid || save.isPending}
              onClick={() => submit(true)}
            >
              {t.stock.supply.submitAnother}
            </Button>
          )}
          <Button
            variant="primary"
            large
            className="md:h-9 max-md:order-first"
            type="submit"
            form={formId}
            disabled={!valid || save.isPending}
          >
            {ordered === undefined
              ? t.stock.supply.submit
              : t.stock.receive.submit}
          </Button>
        </div>
      }
    >
      {directory.isError ? (
        <Banner tone="error">{message(directory.error)}</Banner>
      ) : directory.data === undefined ? (
        <SkeletonRows rows={4} />
      ) : cards.length === 0 ? (
        <Banner tone="info">{t.stock.supply.noCards}</Banner>
      ) : (
        <form
          id={formId}
          className="flex flex-col gap-5"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            if (valid) {
              submit(false);
            }
          }}
        >
          {added !== "" && (
            <Banner tone="success">
              {fill(t.stock.supply.added, { name: added })}
            </Banner>
          )}
          <Select
            label={t.stock.supply.what}
            placeholder={t.stock.supply.choose}
            value={productId}
            disabled={ordered !== undefined}
            onChange={setProductId}
            {...(card !== undefined && {
              hint: fill(
                ordered === undefined
                  ? t.stock.supply.now
                  : t.stock.receive.orderedNow,
                {
                  ordered: quantityOf(
                    ordered?.total ?? "0",
                    card.base_unit,
                    t,
                    language,
                    locale,
                  ),
                  on: ordered?.on ?? "",
                  quantity: quantityOf(
                    balance?.on_hand ?? "0",
                    card.base_unit,
                    t,
                    language,
                    locale,
                  ),
                  point: pointName,
                },
              ),
            })}
            search
            options={named(cards)}
          />
          <div className="grid grid-cols-[1fr_9rem] items-end gap-3">
            <Input
              label={t.stock.supply.quantity}
              inputMode="decimal"
              value={typed}
              maxLength={20}
              onChange={(e) => {
                setTouched(true);
                setAmount(e.target.value);
              }}
              {...(typed !== "" &&
                (q === undefined || q <= 0) && {
                  error: t.stock.supply.quantityInvalid,
                })}
            />
            <Select
              aria-label={t.stock.supply.unit}
              value={chosenUnit ?? ""}
              disabled={card === undefined}
              onChange={(v) => setUnit(v as SupplyUnit)}
              options={units.map((u) => ({
                value: u,
                label:
                  u === "pcs"
                    ? t.catalogue.unitsShort.pcs
                    : fill(t.stock.quantity[u], { n: "" }).trim(),
              }))}
            />
          </div>
          {ordered !== undefined && card !== undefined && restLeft > 0 && (
            <div className="flex flex-col gap-2">
              <span className="text-body-strong text-text-primary">
                {fill(t.stock.receive.rest, {
                  quantity: quantityOf(
                    String(restLeft),
                    card.base_unit,
                    t,
                    language,
                    locale,
                  ),
                })}
              </span>
              <div className="*:w-full *:*:flex-1">
                <Segmented
                  label={t.stock.receive.restLabel}
                  options={[
                    { value: "coming" as const, label: t.stock.receive.coming },
                    { value: "not" as const, label: t.stock.receive.notComing },
                  ]}
                  value={rest}
                  onChange={setRest}
                />
              </div>
            </div>
          )}
          <div className="flex flex-col gap-2">
            <span className="text-body-strong text-text-primary">
              {t.stock.supply.priceLabel}
            </span>
            <div className="*:w-full *:*:flex-1">
              <Segmented
                label={t.stock.supply.priceKind}
                options={[
                  { value: "total" as const, label: t.stock.supply.forAll },
                  {
                    value: "price" as const,
                    label: t.stock.supply.per[card?.base_unit ?? "g"],
                  },
                ]}
                value={kind}
                onChange={setKind}
              />
            </div>
            <SumWithVat
              bare
              label={t.stock.supply.priceLabel}
              value={price}
              hint={hint}
              error={
                price !== "" && p === undefined
                  ? t.stock.supply.priceInvalid
                  : undefined
              }
              onChange={setPrice}
              offered={offered}
              rate={vat}
              onRate={setVat}
              none={t.vat.sellerNone}
            />
          </div>
          <Input
            label={t.stock.supply.date}
            type="date"
            value={date}
            hint={t.stock.supply.dateHelp}
            onChange={(e) => setDate(e.target.value)}
          />
          <p className="text-caption text-text-muted max-md:hidden">
            {t.stock.supply.note}
          </p>
          {save.error !== null && (
            <Banner tone="error">{message(save.error)}</Banner>
          )}
        </form>
      )}
    </Modal>
  );
}
