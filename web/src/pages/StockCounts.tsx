import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft } from "lucide-react";
import { type FormEvent, type ReactNode, useId, useState } from "react";
import { Link, Navigate, useNavigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Icon } from "../components/Icon";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { named, Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import { message, refused } from "../lib/errors";
import { formatDate } from "../lib/format";
import {
  fill,
  type Language,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { backToList, useListPlace } from "../lib/listView";
import { useMoney } from "../lib/money";
import { useAccess } from "../lib/queries";
import {
  decimalOf,
  holdsAt,
  pathOf,
  PointChooser,
  quantityOf,
  stockTabs,
  usePurchasingTab,
  useShipments,
  useStockPoints,
} from "./Stock";

// The Counts tab of Stock (the stock feature), built from the mock-ups. The list: the day, the whole
// stock or a category, who, how many were counted — "9 of 10" only while open — the sum of the
// difference or "Opening stock" with point.prices.view, open or applied; when the point was last
// counted. With point.inventory.edit, New count — disabled while one is open — and on a count: each
// product with a field for what was found, saved as it is left; what should be there, the
// difference and its cost appear only beside a quantity entered; an empty field is Not counted. A
// product with no price at the point asks for one, typed by whoever counts. Apply the count confirms
// with the sums and how many were not counted; an open count may be deleted. See
// docs/web/stock.md#counts and docs/operations/stock/inventory.md.

type CountLine = components["schemas"]["CountLine"];
type CountSummary = components["schemas"]["CountSummary"];
type Unit = CountLine["base_unit"];
type EntryUnit = "kg" | "l" | "pcs";

/** A day of the API (YYYY-MM-DD) as a date. */
function dayOf(day: string): Date {
  return new Date(`${day}T00:00:00Z`);
}

/** A price or sum in the interface's language, two decimals, a true minus, a plus when asked. */
function decimalText(v: string, locale: string, signed = false): string {
  return new Intl.NumberFormat(locale, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
    ...(signed && { signDisplay: "exceptZero" as const }),
  })
    .format(Number(v))
    .replace("-", "\u2212");
}

/** The unit a quantity is found in: kilograms and litres for grams and millilitres. */
export function entryUnit(base: Unit): EntryUnit {
  return base === "g" ? "kg" : base === "ml" ? "l" : "pcs";
}

/** A quantity in the base unit as it stands in the field: kilograms, litres or pieces. */
export function entryOf(counted: string, base: Unit, locale: string): string {
  const n = Number(counted) / (base === "pcs" ? 1 : 1000);
  return new Intl.NumberFormat(locale, {
    maximumFractionDigits: base === "pcs" ? 4 : 7,
    useGrouping: false,
  }).format(n);
}

function useCounts(orgId: string, pointId: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "stock", "points", pointId, "counts"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/counts",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      return data ?? refused(response, error);
    },
  });
}

/** `.../points/{point_id}/counts`: the counts of the chosen point. */
export function StockCounts() {
  const { orgId = "", pointId = "" } = useParams();
  const t = useT();
  const locale = useLocale();
  const navigate = useNavigate();
  const access = useAccess(orgId);
  const points = useStockPoints(orgId);
  const counts = useCounts(orgId, pointId);
  // The block of the list, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(counts.data !== undefined, block);
  const [starting, setStarting] = useState(false);
  const edits = holdsAt(access.data, pointId, "point.inventory.edit");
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
  if (point !== undefined && !point.inventory) {
    return <Navigate to={pathOf(orgId, point)} replace />;
  }

  const data = counts.data;
  const open = data?.counts.find((c) => c.applied_at === undefined);
  const date = (day: string) => formatDate(dayOf(day), locale, "UTC");
  const scope = (c: CountSummary) => c.category_name ?? t.stock.counts.whole;
  const countedText = (c: CountSummary) =>
    c.applied_at === undefined
      ? fill(t.stock.counts.of, {
          counted: String(c.counted),
          of: String(c.of),
        })
      : String(c.counted);
  const difference = (c: CountSummary) =>
    c.applied_at === undefined
      ? "\u2014"
      : c.opening_only
        ? t.stock.counts.openingStock
        : c.difference === undefined
          ? ""
          : decimalText(c.difference, locale);
  const status = (c: CountSummary) =>
    c.applied_at === undefined ? (
      <Badge tone="info">{t.stock.counts.open}</Badge>
    ) : (
      <Badge tone="positive">{t.stock.counts.applied}</Badge>
    );
  const openCount = (c: CountSummary) =>
    navigate(`/orgs/${orgId}/points/${pointId}/counts/${c.id}`);
  const prices = (data?.counts ?? []).some(
    (c) => c.difference !== undefined || c.opening !== undefined,
  );

  const chooser = (className: string) =>
    list.length > 0 && (
      <PointChooser
        orgId={orgId}
        points={list}
        pointId={pointId}
        tab="counts"
        className={className}
      />
    );
  const newCount = (wide: boolean) => (
    <Button
      variant="primary"
      large={wide}
      className={wide ? "w-full" : undefined}
      disabled={data === undefined || open !== undefined}
      onClick={() => setStarting(true)}
    >
      {t.stock.counts.newCount}
    </Button>
  );

  let body: ReactNode;
  if (counts.isError) {
    body = (
      <ErrorPanel
        title={t.stock.counts.loadFailed}
        onRetry={() => void counts.refetch()}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={6} />;
  } else if (data.counts.length === 0) {
    body = (
      <EmptyState title={t.stock.counts.none} help={t.stock.counts.noneHelp} />
    );
  } else {
    body = (
      <>
        {open !== undefined && (
          <>
            <div className="max-md:hidden">
              <Banner tone="info">
                {fill(t.stock.counts.openBanner, {
                  date: date(open.counted_on),
                })}
              </Banner>
            </div>
            <div className="md:hidden">
              <Banner tone="info" title={t.stock.counts.openTitle}>
                <span>{t.stock.counts.openHelp}</span>
              </Banner>
            </div>
          </>
        )}
        <div className="max-md:hidden">
          <Table
            opensRows
            scrolls
            onBlock={setBlock}
            columns={[
              { label: t.stock.counts.day },
              { label: t.stock.counts.what },
              { label: t.stock.counts.who },
              { label: t.stock.counts.counted, align: "right" },
              ...(prices
                ? [
                    {
                      label: t.stock.counts.difference,
                      align: "right" as const,
                    },
                  ]
                : []),
              { label: t.stock.counts.status },
            ]}
          >
            {data.counts.map((c) => (
              <TableRow key={c.id} onOpen={() => openCount(c)}>
                <TableCell>{date(c.counted_on)}</TableCell>
                <TableCell>{scope(c)}</TableCell>
                <TableCell>{c.created_by_name}</TableCell>
                <TableCell align="right">{countedText(c)}</TableCell>
                {prices && <TableCell align="right">{difference(c)}</TableCell>}
                <TableCell>{status(c)}</TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {data.counts.map((c) => (
            <li key={c.id}>
              <button
                type="button"
                aria-label={fill(t.stock.counts.opens, {
                  date: date(c.counted_on),
                })}
                onClick={() => openCount(c)}
                className="flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4 text-left hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-accent-default"
              >
                <span className="flex items-center justify-between gap-3">
                  <span className="text-body-strong text-text-primary">
                    {date(c.counted_on)}
                  </span>
                  {status(c)}
                </span>
                <span className="flex items-baseline justify-between gap-3 text-caption text-text-muted">
                  <span>
                    {c.applied_at === undefined
                      ? `${scope(c)} · ${countedText(c)}`
                      : scope(c)}
                  </span>
                  <span className="text-small text-text-primary">
                    {difference(c)}
                  </span>
                </span>
              </button>
            </li>
          ))}
        </ul>
        <p className="text-caption text-text-muted">
          {[
            data.last_counted_on === undefined
              ? t.stock.counts.neverCounted
              : fill(t.stock.counts.lastCounted, {
                  date: date(data.last_counted_on),
                }),
            t.stock.counts.footnote,
          ].join(". ")}
        </p>
      </>
    );
  }

  return (
    <section className={edits ? "max-md:pb-20" : undefined}>
      <SectionHeader
        tabs={tabs}
        action={
          <div className="flex items-center gap-3 max-md:hidden">
            {chooser("w-62")}
            {edits && newCount(false)}
          </div>
        }
      />
      <div className="flex flex-col gap-4">
        <div className="md:hidden">{chooser("w-full")}</div>
        {body}
      </div>
      {edits && (
        <div className="fixed inset-x-0 bottom-0 z-20 border-t border-border-default bg-bg-canvas px-5 py-4 md:hidden">
          {newCount(true)}
        </div>
      )}
      {starting && (
        <NewCountDialog
          orgId={orgId}
          pointId={pointId}
          onClose={() => setStarting(false)}
        />
      )}
    </section>
  );
}

/**
 * New count: the whole stock or one category, and the day — the point's today unless an earlier one
 * is chosen. The categories are the stock directory's, whatever the reader's right to the catalogue.
 */
function NewCountDialog({
  orgId,
  pointId,
  onClose,
}: {
  orgId: string;
  pointId: string;
  onClose: () => void;
}) {
  const t = useT();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const formId = useId();
  // The categories come with the stock directory, read without the right to the catalogue (#881).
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
  const [category, setCategory] = useState("");
  const [day, setDay] = useState("");
  const start = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/counts",
        {
          params: { path: { org_id: orgId, point_id: pointId } },
          body: {
            ...(category !== "" && { category_id: category }),
            ...(day !== "" && { counted_on: day }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async (count) => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "stock", "points", pointId, "counts"],
      });
      navigate(`/orgs/${orgId}/points/${pointId}/counts/${count.id}`);
    },
  });
  return (
    <Modal
      title={t.stock.counts.new.title}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {t.stock.counts.new.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            type="submit"
            form={formId}
            disabled={start.isPending}
          >
            {t.stock.counts.new.start}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-5"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          start.mutate();
        }}
      >
        <Select
          label={t.stock.counts.new.scope}
          value={category}
          onChange={setCategory}
          empty={t.stock.counts.whole}
          search
          options={named(directory.data?.categories ?? [])}
        />
        <Input
          label={t.stock.counts.new.day}
          type="date"
          value={day}
          hint={t.stock.counts.new.dayHelp}
          onChange={(e) => setDay(e.target.value)}
        />
        {start.error !== null && (
          <Banner tone="error">{message(start.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/** `.../points/{point_id}/counts/{count_id}`: a count, filled as it goes and applied. */
export function StockCount() {
  const { orgId = "", pointId = "", countId = "" } = useParams();
  const t = useT();
  const locale = useLocale();
  const money = useMoney();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const access = useAccess(orgId);
  const points = useStockPoints(orgId);
  const counts = useCounts(orgId, pointId);
  const [applying, setApplying] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const edits = holdsAt(access.data, pointId, "point.inventory.edit");
  const key = [
    "orgs",
    orgId,
    "stock",
    "points",
    pointId,
    "counts",
    countId,
  ] as const;
  const count = useQuery({
    queryKey: key,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, count_id: countId },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const reload = () =>
    queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "stock", "points", pointId],
    });
  const apply = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}/apply",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, count_id: countId },
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      setApplying(false);
      await reload();
    },
  });
  const remove = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, count_id: countId },
          },
        },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      const list = backToList(`/orgs/${orgId}/points/${pointId}/counts`);
      navigate(list.to, { state: list.state });
      await reload();
    },
  });

  const back = (
    <Link
      {...backToList(`/orgs/${orgId}/points/${pointId}/counts`)}
      className="inline-flex items-center gap-1 self-start text-small text-accent-text"
    >
      <Icon icon={ChevronLeft} />
      {t.stock.counts.count.back}
    </Link>
  );
  if (count.isError) {
    return (
      <section className="flex flex-col gap-4">
        {back}
        <ErrorPanel
          title={t.stock.counts.count.loadFailed}
          onRetry={() => void count.refetch()}
        />
      </section>
    );
  }
  const data = count.data;
  if (data === undefined) {
    return (
      <section className="flex flex-col gap-4">
        {back}
        <SkeletonRows rows={8} />
      </section>
    );
  }
  const pointName =
    (points.data ?? []).find((p) => p.id === pointId)?.name ?? "";
  const isOpen = data.applied_at === undefined;
  const changes = edits && isOpen;
  const prices = data.shortage !== undefined;
  const date = (day: string) => formatDate(dayOf(day), locale, "UTC");
  const counted = data.lines.length - data.not_counted;
  const scope = data.category_name ?? t.stock.counts.whole;
  const opening = prices && Number(data.opening ?? "0") !== 0;

  const figure = (label: string, value: ReactNode) => (
    <div className="flex flex-col gap-0.5">
      <span className="text-caption text-text-muted">{label}</span>
      <span className="text-h3 text-text-primary">{value}</span>
    </div>
  );
  const actions = (wide: boolean) =>
    changes && (
      <>
        <Button
          variant="danger"
          large={wide}
          className={wide ? "w-full" : "max-md:hidden"}
          onClick={() => setDeleting(true)}
        >
          {t.stock.counts.count.delete}
        </Button>
        <Button
          variant="primary"
          large={wide}
          className={wide ? "w-full" : "max-md:hidden"}
          onClick={() => setApplying(true)}
        >
          {t.stock.counts.count.apply}
        </Button>
      </>
    );

  return (
    <section className={`flex flex-col gap-6 ${changes ? "max-md:pb-36" : ""}`}>
      <div className="flex items-start justify-between gap-4">
        <div className="flex flex-col gap-1">
          {back}
          <h1 className="text-h1 text-text-primary">
            {pointName === ""
              ? t.stock.counts.count.titleShort
              : fill(t.stock.counts.count.title, { point: pointName })}
          </h1>
          <p className="text-small text-text-secondary">
            {[
              fill(t.stock.counts.count.subtitle, {
                scope,
                date: date(data.counted_on),
                who: data.created_by_name,
              }),
              ...(isOpen ? [t.stock.counts.count.saved] : []),
            ].join(" · ")}
          </p>
        </div>
        <div className="flex items-center gap-3">{actions(false)}</div>
      </div>

      <div className="grid grid-cols-2 gap-4 rounded-card border border-border-default bg-bg-canvas p-5 md:grid-cols-4">
        {figure(
          t.stock.counts.count.countedLabel,
          isOpen
            ? fill(t.stock.counts.count.countedOf, {
                counted: String(counted),
                of: String(data.lines.length),
              })
            : fill(t.stock.counts.count.countedOnly, {
                counted: String(counted),
              }),
        )}
        {prices && figure(t.stock.counts.count.shortages, money(data.shortage))}
        {prices && figure(t.stock.counts.count.surpluses, money(data.surplus))}
        {opening && figure(t.stock.counts.count.opening, money(data.opening))}
        {isOpen &&
          counts.data !== undefined &&
          figure(
            t.stock.counts.count.lastCount,
            counts.data.last_counted_on === undefined
              ? t.stock.counts.neverCounted
              : date(counts.data.last_counted_on),
          )}
      </div>

      <div className="max-md:hidden">
        <Table
          scrolls
          columns={[
            { label: t.stock.counts.count.product },
            { label: t.stock.counts.count.shouldBe, align: "right" },
            { label: t.stock.counts.count.found, align: "right" },
            { label: t.stock.counts.count.difference, align: "right" },
            ...(prices
              ? [
                  {
                    label: t.stock.counts.count.atCost,
                    align: "right" as const,
                  },
                ]
              : []),
          ]}
          {...(prices && {
            total: (
              <>
                <td className="px-4 text-body-strong">
                  {t.stock.counts.count.total}
                </td>
                <td colSpan={3} />
                <td className="px-4 text-right text-body-strong tabular-nums">
                  {decimalText(data.difference ?? "0", locale)}
                </td>
              </>
            ),
          })}
        >
          {data.lines.map((line) => (
            <LineRow
              key={line.product_id}
              line={line}
              prices={prices}
              changes={changes}
              countKey={key}
              orgId={orgId}
              pointId={pointId}
              countId={countId}
            />
          ))}
        </Table>
      </div>
      <ul className="flex flex-col gap-3 md:hidden">
        {data.lines.map((line) => (
          <LineCard
            key={line.product_id}
            line={line}
            prices={prices}
            changes={changes}
            countKey={key}
            orgId={orgId}
            pointId={pointId}
            countId={countId}
          />
        ))}
      </ul>
      <p className="text-caption text-text-muted">
        {t.stock.counts.count.footnote}
      </p>

      {changes && (
        <div className="fixed inset-x-0 bottom-0 z-20 flex flex-col gap-3 border-t border-border-default bg-bg-canvas px-5 py-4 md:hidden">
          <Button
            variant="primary"
            large
            className="w-full"
            onClick={() => setApplying(true)}
          >
            {t.stock.counts.count.apply}
          </Button>
          <Button
            variant="danger"
            large
            className="w-full"
            onClick={() => setDeleting(true)}
          >
            {t.stock.counts.count.delete}
          </Button>
        </div>
      )}
      {applying && (
        <Modal
          kind="confirm"
          title={fill(t.stock.counts.count.applyTitle, {
            date: date(data.counted_on),
          })}
          onClose={() => setApplying(false)}
          footer={
            <>
              <Button onClick={() => setApplying(false)}>
                {t.stock.counts.count.keep}
              </Button>
              <Button
                variant="primary"
                disabled={apply.isPending}
                onClick={() => apply.mutate()}
              >
                {t.stock.counts.count.applyConfirm}
              </Button>
            </>
          }
        >
          <div className="flex flex-col gap-3">
            <p className="text-body text-text-secondary">
              {t.stock.counts.count.applyText}
            </p>
            {prices && (
              <dl className="grid grid-cols-2 gap-2 text-small">
                <dt className="text-text-muted">
                  {t.stock.counts.count.shortages}
                </dt>
                <dd className="text-right tabular-nums">
                  {money(data.shortage)}
                </dd>
                <dt className="text-text-muted">
                  {t.stock.counts.count.surpluses}
                </dt>
                <dd className="text-right tabular-nums">
                  {money(data.surplus)}
                </dd>
                {opening && (
                  <>
                    <dt className="text-text-muted">
                      {t.stock.counts.count.opening}
                    </dt>
                    <dd className="text-right tabular-nums">
                      {money(data.opening)}
                    </dd>
                  </>
                )}
              </dl>
            )}
            <p className="text-small text-text-primary">
              {data.not_counted === 0
                ? t.stock.counts.count.allCounted
                : fill(t.stock.counts.count.notCountedLine, {
                    n: String(data.not_counted),
                  })}
            </p>
            {apply.error !== null && (
              <Banner tone="error">{message(apply.error)}</Banner>
            )}
          </div>
        </Modal>
      )}
      {deleting && (
        <Modal
          kind="confirm"
          title={fill(t.stock.counts.count.deleteTitle, {
            date: date(data.counted_on),
          })}
          onClose={() => setDeleting(false)}
          footer={
            <>
              <Button onClick={() => setDeleting(false)}>
                {t.stock.counts.count.keep}
              </Button>
              <Button
                variant="danger"
                disabled={remove.isPending}
                onClick={() => remove.mutate()}
              >
                {t.stock.counts.count.deleteConfirm}
              </Button>
            </>
          }
        >
          <div className="flex flex-col gap-3">
            <p className="text-body text-text-secondary">
              {t.stock.counts.count.deleteText}
            </p>
            {remove.error !== null && (
              <Banner tone="error">{message(remove.error)}</Banner>
            )}
          </div>
        </Modal>
      )}
    </section>
  );
}

type LineProps = {
  line: CountLine;
  prices: boolean;
  changes: boolean;
  countKey: readonly unknown[];
  orgId: string;
  pointId: string;
  countId: string;
};

/**
 * What was found of a product, as it is typed: saved when the field is left — a quantity, and for a
 * product with no price at the point its price; an emptied field leaves the product not counted.
 */
function useLine({ line, countKey, orgId, pointId, countId }: LineProps) {
  const t = useT();
  const locale = useLocale();
  const queryClient = useQueryClient();
  const stored =
    line.counted === undefined
      ? ""
      : entryOf(line.counted, line.base_unit, locale);
  const [found, setFound] = useState<string | undefined>(undefined);
  const [price, setPrice] = useState<string | undefined>(undefined);
  const shownFound = found ?? stored;
  const shownPrice = price ?? line.unit_price ?? "";
  const quantity = shownFound === "" ? 0 : decimalOf(shownFound, 4);
  const typedPrice = shownPrice === "" ? undefined : decimalOf(shownPrice, 2);
  const save = useMutation({
    // What is sent: the field as it stood when it was left.
    mutationFn: async (sent: { found: string; price: string }) => {
      const path = {
        org_id: orgId,
        point_id: pointId,
        count_id: countId,
        product_id: line.product_id,
      };
      if (sent.found.trim() === "") {
        const { error, response } = await client.DELETE(
          "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}/lines/{product_id}",
          { params: { path } },
        );
        if (!response.ok) {
          refused(response, error);
        }
        return;
      }
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/stock/points/{point_id}/counts/{count_id}/lines/{product_id}",
        {
          params: { path },
          body: {
            counted: sent.found.trim().replace(",", "."),
            unit: entryUnit(line.base_unit),
            ...(!line.has_price &&
              sent.price.trim() !== "" && {
                unit_price: sent.price.trim().replace(",", "."),
              }),
          },
        },
      );
      if (data === undefined) {
        refused(response, error);
      }
    },
    onSuccess: async (_data, sent) => {
      await queryClient.invalidateQueries({ queryKey: countKey });
      // A value typed while this was saved stays, and is saved when its field is left.
      setFound((current) => (current === sent.found ? undefined : current));
      setPrice((current) => (current === sent.price ? undefined : current));
    },
  });
  const changed =
    shownFound.trim() !== stored ||
    (!line.has_price && shownPrice.trim() !== (line.unit_price ?? ""));
  const valid =
    quantity !== undefined &&
    (shownPrice.trim() === "" || typedPrice !== undefined);
  const leave = () => {
    // A price typed before the quantity waits for it: there is no line to save it on yet.
    const nothing = shownFound.trim() === "" && line.counted === undefined;
    if (changed && valid && !nothing) {
      save.mutate({ found: shownFound, price: shownPrice });
    }
  };
  const error =
    shownFound !== "" && quantity === undefined
      ? t.stock.counts.count.quantityInvalid
      : shownPrice !== "" && typedPrice === undefined
        ? t.stock.supply.priceInvalid
        : save.error !== null
          ? fill(t.stock.counts.count.saveFailed, {
              reason: message(save.error),
            })
          : undefined;
  return {
    shownFound,
    shownPrice,
    setFound,
    setPrice,
    leave,
    error,
  };
}

/** The figures beside a quantity entered: what should be there, the difference and its cost. */
function useFigures(line: CountLine, t: Dictionary, language: Language) {
  const locale = useLocale();
  const shipments = useShipments();
  const quantity = (q: string) =>
    quantityOf(q, line.base_unit, t, language, locale);
  const diff = line.difference === undefined ? 0 : Number(line.difference);
  return {
    shouldBe: line.expected === undefined ? "" : quantity(line.expected),
    // What the point's shipments hold ready to go: on the shelf, not to be counted (#940, #865).
    ready:
      !shipments || line.ready === undefined || Number(line.ready) === 0
        ? undefined
        : quantity(line.ready),
    difference:
      line.difference === undefined
        ? ""
        : diff > 0
          ? `+${quantity(line.difference)}`
          : quantity(line.difference),
    cost: line.cost === undefined ? "" : decimalText(line.cost, locale, true),
    tone:
      diff > 0
        ? "text-status-positive-text"
        : diff < 0
          ? "text-text-primary"
          : "text-text-muted",
  };
}

function FoundField({
  line,
  value,
  onChange,
  onLeave,
  disabled,
  className = "",
}: {
  line: CountLine;
  value: string;
  onChange: (v: string) => void;
  onLeave: () => void;
  disabled: boolean;
  className?: string;
}) {
  const t = useT();
  return (
    <input
      aria-label={fill(t.stock.counts.count.found + " — {name}", {
        name: line.name,
      })}
      inputMode="decimal"
      maxLength={20}
      placeholder={t.stock.counts.count.notCounted}
      className={`h-9 rounded-control border border-border-default bg-bg-canvas px-3 text-right text-body tabular-nums text-text-primary placeholder:text-text-muted disabled:bg-bg-subtle ${className}`}
      value={value}
      disabled={disabled}
      onChange={(e) => onChange(e.target.value)}
      onBlur={onLeave}
      onKeyDown={(e) => {
        if (e.key === "Enter") {
          onLeave();
        }
      }}
    />
  );
}

function PriceField({
  line,
  value,
  onChange,
  onLeave,
  disabled,
}: {
  line: CountLine;
  value: string;
  onChange: (v: string) => void;
  onLeave: () => void;
  disabled: boolean;
}) {
  const t = useT();
  return (
    <label className="flex items-center gap-2 text-caption text-text-secondary">
      <span>{t.stock.counts.count.priceLabel[line.base_unit]}</span>
      <input
        aria-label={`${t.stock.counts.count.priceLabel[line.base_unit]} — ${line.name}`}
        inputMode="decimal"
        maxLength={20}
        className="h-8 w-24 rounded-control border border-border-default bg-bg-canvas px-2 text-right text-small tabular-nums text-text-primary disabled:bg-bg-subtle"
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
        onBlur={onLeave}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            onLeave();
          }
        }}
      />
    </label>
  );
}

function LineRow(props: LineProps) {
  const { line, prices, changes } = props;
  const t = useT();
  const { language } = useLanguage();
  const state = useLine(props);
  const f = useFigures(line, t, language);
  const entered = line.counted !== undefined;
  return (
    <TableRow>
      <TableCell>
        <div className="flex flex-col gap-1">
          <RowTitle
            title={line.name}
            secondary={
              [
                line.category_name,
                f.ready === undefined
                  ? undefined
                  : fill(t.stock.counts.count.ready, { quantity: f.ready }),
              ]
                .filter(Boolean)
                .join(" \u00b7 ") || undefined
            }
          />
          {!line.has_price && (changes || line.unit_price !== undefined) && (
            <PriceField
              line={line}
              value={state.shownPrice}
              onChange={state.setPrice}
              onLeave={state.leave}
              disabled={!changes}
            />
          )}
          {line.opening && (
            <Badge tone="info">{t.stock.counts.count.openingMark}</Badge>
          )}
        </div>
      </TableCell>
      <TableCell align="right">{f.shouldBe}</TableCell>
      <TableCell align="right">
        <div className="flex flex-col items-end gap-1">
          <span className="flex items-center justify-end gap-2">
            <FoundField
              line={line}
              value={state.shownFound}
              onChange={state.setFound}
              onLeave={state.leave}
              disabled={!changes}
              className="w-32"
            />
            <span className="w-8 text-left text-small text-text-secondary">
              {entered || state.shownFound !== ""
                ? unitLabel(line.base_unit, t)
                : ""}
            </span>
          </span>
          {state.error !== undefined && (
            <span className="text-caption text-status-missed-text">
              {state.error}
            </span>
          )}
        </div>
      </TableCell>
      <TableCell align="right">
        {entered ? (
          <span className={f.tone}>{f.difference}</span>
        ) : (
          <span className="text-text-muted">
            {t.stock.counts.count.leftAsItIs}
          </span>
        )}
      </TableCell>
      {prices && (
        <TableCell align="right">
          <span className={f.tone}>{f.cost}</span>
        </TableCell>
      )}
    </TableRow>
  );
}

/** The short name of the unit a quantity is found in: kg, l or pcs. */
function unitLabel(base: Unit, t: Dictionary): string {
  const unit = entryUnit(base);
  return unit === "pcs"
    ? fill(t.stock.quantity.pcs.other, { count: "" }).trim()
    : fill(t.stock.quantity[unit], { n: "" }).trim();
}

function LineCard(props: LineProps) {
  const { line, prices, changes } = props;
  const t = useT();
  const { language } = useLanguage();
  const state = useLine(props);
  const f = useFigures(line, t, language);
  const entered = line.counted !== undefined;
  return (
    <li className="flex flex-col gap-2 rounded-card border border-border-default bg-bg-canvas p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <span className="text-body-strong text-text-primary">
            {line.name}
          </span>
          {entered ? (
            <>
              <span className="text-caption text-text-muted">
                {[
                  fill(t.stock.counts.count.shouldBeLine, {
                    quantity: f.shouldBe,
                  }),
                  f.ready === undefined
                    ? undefined
                    : fill(t.stock.counts.count.readyShort, {
                        quantity: f.ready,
                      }),
                ]
                  .filter(Boolean)
                  .join(" \u00b7 ")}
              </span>
              <span className={`text-caption ${f.tone}`}>
                {[f.difference, prices ? f.cost : ""]
                  .filter(Boolean)
                  .join(" · ")}
              </span>
            </>
          ) : (
            <>
              {f.ready !== undefined && (
                <span className="text-caption text-text-muted">
                  {fill(t.stock.counts.count.readyShort, { quantity: f.ready })}
                </span>
              )}
              <span className="text-caption text-text-secondary">
                {t.stock.counts.count.notCountedPhone}
              </span>
            </>
          )}
        </div>
        <FoundField
          line={line}
          value={state.shownFound}
          onChange={state.setFound}
          onLeave={state.leave}
          disabled={!changes}
          className="w-24"
        />
      </div>
      {!line.has_price && (changes || line.unit_price !== undefined) && (
        <PriceField
          line={line}
          value={state.shownPrice}
          onChange={state.setPrice}
          onLeave={state.leave}
          disabled={!changes}
        />
      )}
      {state.error !== undefined && (
        <span className="text-caption text-status-missed-text">
          {state.error}
        </span>
      )}
    </li>
  );
}
