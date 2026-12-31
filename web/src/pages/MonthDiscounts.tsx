import { useQuery } from "@tanstack/react-query";
import { useNavigate, useSearchParams } from "react-router";

import type { components } from "../api/schema";
import { Drawer } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { useMoney } from "../lib/money";
import { monthLabel } from "./DesignCalendar";
import { th } from "./MonthCategories";
import {
  type Column,
  OpensFigure,
  ORG,
  useAddressWith,
  usePlain,
  useShare,
} from "./profitLines";
import { refused } from "./Staff";

// What each discount took off in a month, by name (the month_economics feature, #1314): opened from the line
// Discounts of the organisation or of a point, a drawer on a desktop and a page on a phone. For the organisation also
// by point, where a sum opens that point's. See docs/web/economics.md#discounts.

type Discounts = components["schemas"]["MonthDiscounts"];

/** The discounts the address asks for with `discounts=`, a point's id or `org`, of one of the columns shown. */
export function MonthDiscounts({
  orgId,
  month,
  columns,
}: {
  orgId: string;
  month: string;
  columns: readonly Column[];
}) {
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const t = useT();
  const locale = useLocale();
  const asked = params.get("discounts");
  const column = columns.find((c) => (c.point ?? ORG) === asked);
  const point = column?.point;
  const discounts = useQuery({
    queryKey: ["orgs", orgId, "month-discounts", month, asked],
    enabled: column !== undefined,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/month-discounts",
        {
          params: {
            path: { org_id: orgId },
            query: { month, ...(point !== undefined && { point }) },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  if (column === undefined) {
    return null;
  }
  const close = () =>
    setParams(
      (p) => {
        p.delete("discounts");
        return p;
      },
      // The browser's Back does not open them again.
      { replace: true },
    );
  return (
    <Drawer
      title={t.profit.discounts}
      context={`${column.name} · ${monthLabel(locale, month)}`}
      onClose={close}
      // A point's opened from the organisation's goes back to them.
      onBack={() => {
        const state = window.history.state as { idx?: number } | null;
        if ((state?.idx ?? 0) > 0) {
          void navigate(-1);
        } else {
          close();
        }
      }}
    >
      {discounts.isError ? (
        <ErrorPanel
          title={t.profit.discountsLoadFailed}
          onRetry={() => void discounts.refetch()}
        />
      ) : discounts.data === undefined ? (
        <SkeletonRows rows={4} />
      ) : discounts.data.discounts.length === 0 ? (
        <EmptyState title={t.profit.noDiscounts} />
      ) : (
        <ByName data={discounts.data} />
      )}
    </Drawer>
  );
}

function ByName({ data }: { data: Discounts }) {
  const t = useT();
  const { language } = useLanguage();
  const locale = useLocale();
  const money = useMoney();
  const plain = usePlain();
  const share = useShare();
  const addressWith = useAddressWith();
  const count = (n: string | number) =>
    new Intl.NumberFormat(locale, { maximumFractionDigits: 4 }).format(
      Number(n),
    );
  const row = "h-11 border-b border-border-default";
  const number = "pl-4 text-right whitespace-nowrap tabular-nums";
  const points = data.points ?? [];
  const byPoint = (phone: boolean) => (
    <table
      aria-label={t.profit.byPoint}
      className={`w-full border-collapse text-small text-text-primary ${phone ? "" : "border-t border-border-default"}`}
    >
      <tbody>
        {points.map((p) => (
          <tr key={p.point_id} className={`${row} last:border-b-0`}>
            <th
              scope="row"
              className="text-left font-normal max-md:text-text-secondary"
            >
              {p.point_name}
            </th>
            <td className={number}>
              <OpensFigure
                to={addressWith("discounts", p.point_id)}
                phone={phone}
              >
                {plain(Number(p.amount))}
              </OpensFigure>
            </td>
            {!phone && (
              <td className={`${number} w-32`}>
                {share(p.amount, p.full_price)}
              </td>
            )}
          </tr>
        ))}
      </tbody>
    </table>
  );
  return (
    <div className="flex flex-col gap-6">
      <table className="w-full border-collapse text-small text-text-primary max-md:hidden">
        <thead>
          <tr>
            <th scope="col" className={`${th} pl-0 text-left`}>
              {t.profit.discount}
            </th>
            <th scope="col" className={`${th} pr-0 text-right`}>
              {t.profit.orders}
            </th>
            <th scope="col" className={`${th} pr-0 text-right`}>
              {t.profit.pieces}
            </th>
            <th scope="col" className={`${th} pr-0 text-right`}>
              {t.profit.sum}
            </th>
            <th scope="col" className={`${th} w-32 pr-0 text-right`}>
              {t.profit.ofSalesHead}
            </th>
          </tr>
        </thead>
        <tbody>
          {data.discounts.map((d) => (
            <tr key={d.name} className={row}>
              <th scope="row" className="text-left font-semibold">
                {d.name}
              </th>
              <td className={number}>{count(d.figures.orders)}</td>
              <td className={number}>{count(d.figures.pieces)}</td>
              <td className={number}>{plain(Number(d.figures.amount))}</td>
              <td className={number}>
                {share(d.figures.amount, data.full_price)}
              </td>
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr className="h-11 font-semibold">
            <th scope="row" className="text-left font-normal">
              {t.profit.total}
            </th>
            <td className={number}>{count(data.total.orders)}</td>
            <td className={number}>{count(data.total.pieces)}</td>
            <td className={number}>{plain(Number(data.total.amount))}</td>
            <td className={number}>
              {share(data.total.amount, data.full_price)}
            </td>
          </tr>
        </tfoot>
      </table>
      <div className="flex flex-col gap-3 md:hidden">
        <ul className="flex flex-col gap-3">
          {data.discounts.map((d) => (
            <li
              key={d.name}
              aria-label={d.name}
              className="flex flex-col gap-1 rounded-card border border-border-default bg-bg-canvas px-4 py-3"
            >
              <div className="flex justify-between gap-3 text-body-strong text-text-primary">
                <span>{d.name}</span>
                <span className="tabular-nums">{money(d.figures.amount)}</span>
              </div>
              <div className="flex justify-between gap-3 text-caption text-text-muted">
                <span>
                  {pluralText(language, d.figures.orders, t.profit.inOrders)}
                  {" · "}
                  {pluralText(
                    language,
                    Number(d.figures.pieces),
                    t.profit.onPieces,
                  )}
                </span>
                <span>
                  {fill(t.profit.ofSales, {
                    share: share(d.figures.amount, data.full_price),
                  })}
                </span>
              </div>
            </li>
          ))}
        </ul>
        <div className="flex justify-between gap-3 px-4 py-2 text-body-strong text-text-primary">
          <span>{t.profit.total}</span>
          <span className="tabular-nums">{money(data.total.amount)}</span>
        </div>
      </div>
      {points.length > 0 && (
        <section className="flex flex-col gap-3">
          <h3 className="text-h3 text-text-primary">{t.profit.byPoint}</h3>
          <div className="max-md:hidden">{byPoint(false)}</div>
          <div className="rounded-card border border-border-default px-4 md:hidden">
            {byPoint(true)}
          </div>
        </section>
      )}
    </div>
  );
}
