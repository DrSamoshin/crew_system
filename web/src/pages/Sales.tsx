import { useQuery } from "@tanstack/react-query";
import { Navigate, useNavigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { EmptyState } from "../components/ui/EmptyState";
import { Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import { CodedError, refused } from "../lib/errors";
import { fill, useT } from "../lib/language";
import type { Tab } from "../lib/sections";
import { SalesCompleted } from "./SalesCompleted";
import { inProgressKey, SalesInProgress } from "./SalesInProgress";
import { SaleOrderView } from "./SalesOrder";
import { SaleRefundView } from "./SalesRefund";
import { SalesNewOrder } from "./SalesNew";

// The Sales section (the sales feature, #1128): the orders of guests at a chosen point. The point is chosen at
// the top, of those where the reader holds sales and that work with On site, Takeaway or Shipment; the tabs are
// New order — with sales.edit — In progress with how many there are, and Completed, at their addresses. No
// explanations stand on these screens: what a rule means is in the documentation, not in the interface. What
// each tab shows comes with its own task. See docs/web/sales.md#sales.

type SalePoint = components["schemas"]["SalePoint"];

/** The tabs of Sales. */
export type SalesTab = "new" | "inProgress" | "completed";

/** The address of a tab of Sales at a point. */
export function salesPath(
  orgId: string,
  pointId: string,
  tab: SalesTab = "inProgress",
): string {
  const base = `/orgs/${orgId}/points/${pointId}/sales`;
  return tab === "new"
    ? `${base}/new`
    : tab === "completed"
      ? `${base}/completed`
      : base;
}

/** The points the reader opens in Sales, by name. */
export function useSalePoints(orgId: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "sales", "points"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points",
        {
          params: { path: { org_id: orgId } },
        },
      );
      return (data ?? refused(response, error)).points;
    },
  });
}

/** The orders in progress at the point, and how many, for the tab. */
function useInProgressCount(orgId: string, pointId: string) {
  return useQuery({
    queryKey: inProgressKey(orgId, pointId),
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points/{point_id}/orders",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      return data ?? refused(response, error);
    },
    enabled: pointId !== "",
  });
}

/** The tabs of a point in Sales: New order with sales.edit there, In progress with its count, Completed. */
export function salesTabs(
  t: Dictionary,
  orgId: string,
  pointId: string,
  point: SalePoint | undefined,
  count: number | undefined,
): Tab[] {
  const tabs: Tab[] = [];
  if (point?.edit === true) {
    tabs.push({
      label: t.sales.tabs.new,
      to: salesPath(orgId, pointId, "new"),
    });
  }
  tabs.push({
    label:
      count === undefined
        ? t.sales.tabs.inProgress
        : fill(t.sales.tabs.inProgressCount, { n: String(count) }),
    to: salesPath(orgId, pointId),
    end: true,
  });
  tabs.push({
    label: t.sales.tabs.completed,
    to: salesPath(orgId, pointId, "completed"),
  });
  return tabs;
}

/** The point chosen at the top; choosing another opens the same tab there. */
function SalesPointChooser({
  orgId,
  points,
  pointId,
  tab,
}: {
  orgId: string;
  points: readonly SalePoint[];
  pointId: string;
  tab: SalesTab;
}) {
  const t = useT();
  const navigate = useNavigate();
  return (
    <Select
      aria-label={t.sales.point}
      className="md:w-62"
      value={pointId}
      {...(pointId === "" && { placeholder: t.sales.choosePoint })}
      onChange={(e) => {
        const chosen = points.find((p) => p.id === e.target.value);
        if (chosen !== undefined) {
          // New order only where the reader may write one.
          navigate(
            salesPath(
              orgId,
              chosen.id,
              tab === "new" && !chosen.edit ? "inProgress" : tab,
            ),
          );
        }
      }}
    >
      {points.map((p) => (
        <option key={p.id} value={p.id}>
          {p.name}
        </option>
      ))}
    </Select>
  );
}

/** `/orgs/{org_id}/sales`: one point opens at once; several ask which. */
export function SalesLanding() {
  const { orgId = "" } = useParams();
  const t = useT();
  const points = useSalePoints(orgId);
  if (points.isError) {
    // Not found: the reader opens no point in Sales; anything else may be tried again.
    const none =
      points.error instanceof CodedError && points.error.code === "not_found";
    return (
      <section>
        <SectionHeader />
        {none ? (
          <EmptyState title={t.sales.noPoints} help={null} />
        ) : (
          <ErrorPanel
            title={t.sales.pointsFailed}
            onRetry={() => void points.refetch()}
          />
        )}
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
  const only = points.data.length === 1 ? points.data[0] : undefined;
  if (only !== undefined) {
    return <Navigate to={salesPath(orgId, only.id)} replace />;
  }
  return (
    <section>
      <SectionHeader
        action={
          points.data.length > 0 && (
            <SalesPointChooser
              orgId={orgId}
              points={points.data}
              pointId=""
              tab="inProgress"
            />
          )
        }
      />
      <EmptyState
        title={
          points.data.length === 0 ? t.sales.noPoints : t.sales.choosePoint
        }
        help={null}
      />
    </section>
  );
}

/**
 * A tab of Sales at the chosen point: the header with the point chosen and the tabs, and under them New order —
 * the till (#1129), In progress — the cards (#1132) — or Completed, a day's orders (#1133).
 */
export function SalesPage({ tab }: { tab: SalesTab }) {
  const { orgId = "", pointId = "" } = useParams();
  const t = useT();
  const points = useSalePoints(orgId);
  const count = useInProgressCount(orgId, pointId);
  const point = points.data?.find((p) => p.id === pointId);
  if (points.isError) {
    return (
      <section>
        <SectionHeader />
        <ErrorPanel
          title={t.sales.pointsFailed}
          onRetry={() => void points.refetch()}
        />
      </section>
    );
  }
  // An address of a point the reader does not open in Sales goes back to the choice.
  if (points.data !== undefined && point === undefined) {
    return <Navigate to={`/orgs/${orgId}/sales`} replace />;
  }
  // New order only with sales.edit at the point.
  if (tab === "new" && point !== undefined && !point.edit) {
    return <Navigate to={salesPath(orgId, pointId)} replace />;
  }
  return (
    <section>
      <SectionHeader
        tabs={salesTabs(t, orgId, pointId, point, count.data?.count)}
        action={
          points.data !== undefined && (
            <SalesPointChooser
              orgId={orgId}
              points={points.data}
              pointId={pointId}
              tab={tab}
            />
          )
        }
      />
      {tab === "new" && point?.edit === true && (
        <SalesNewOrder key={point.id} orgId={orgId} point={point} />
      )}
      {tab === "inProgress" &&
        point !== undefined &&
        (count.isError ? (
          <ErrorPanel
            title={t.sales.inProgress.failed}
            onRetry={() => void count.refetch()}
          />
        ) : count.data === undefined ? (
          <SkeletonRows rows={4} />
        ) : (
          <SalesInProgress
            orgId={orgId}
            point={point}
            orders={count.data.orders}
          />
        ))}
      {tab === "completed" && point !== undefined && (
        <SalesCompleted key={point.id} orgId={orgId} point={point} />
      )}
      {/* The order a card or a row opens (#1134). */}
      {point !== undefined && <SaleOrderView orgId={orgId} point={point} />}
      {point !== undefined && <SaleRefundView orgId={orgId} point={point} />}
    </section>
  );
}
