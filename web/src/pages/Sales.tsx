import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import {
  Navigate,
  useNavigate,
  useParams,
  useSearchParams,
} from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { EmptyState } from "../components/ui/EmptyState";
import { PinnedAction } from "../components/ui/PinnedAction";
import { named, Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import { CodedError, refused } from "../lib/errors";
import { fill, useT } from "../lib/language";
import { useIsPhone } from "../lib/phone";
import {
  inProgressKey,
  saleRequestsPath,
  shipmentsPath,
} from "../lib/salesOrders";
import type { Tab } from "../lib/sections";
import type { Request } from "./requestRows";
import { SalesCompleted } from "./SalesCompleted";
import { SalesInProgress } from "./SalesInProgress";
import { SaleOrderView } from "./SalesOrder";
import { SaleRefundView } from "./SalesRefund";
import { SalesNewOrder, type Written } from "./SalesNew";
import { PointOrderView } from "./SalesPointEnded";
import { SalesRequestOrder } from "./SalesRequestOrder";
import { SalesRequests, useSaleRequests } from "./SalesRequests";
import { SalesShipments, useSaleShipments } from "./SalesShipments";

// The Sales section (the sales feature, #1128): the orders of guests and for other points (#1367) at a chosen point. The point is chosen at
// the top, of those where the reader holds sales and that work with On site, Takeaway or Shipment; the tabs are
// Requests, In progress and Shipments with how many there are, and Completed, at their addresses; Requests (#1369) and
// Shipments (#1368) stand at a point with Shipment on, or while any is left there. The section opens on In progress. New order, with sales.edit, is a button
// on every tab — at the top right, on a phone pinned to the bottom — that opens the till in a window over the tab
// (the `new` parameter of the address, #1366); when the order is written, a message names its number. No
// explanations stand on these screens: what a rule means is in the documentation, not in the interface. What
// each tab shows comes with its own task. See docs/web/sales.md#sales.

type SalePoint = components["schemas"]["SalePoint"];

/** The tabs of Sales. */
export type SalesTab = "requests" | "inProgress" | "shipments" | "completed";

/** The address of a tab of Sales at a point. */
export function salesPath(
  orgId: string,
  pointId: string,
  tab: SalesTab = "inProgress",
): string {
  if (tab === "requests") {
    return saleRequestsPath(orgId, pointId);
  }
  if (tab === "shipments") {
    return shipmentsPath(orgId, pointId);
  }
  const base = `/orgs/${orgId}/points/${pointId}/sales`;
  return tab === "completed" ? `${base}/completed` : base;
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

/**
 * The tabs of a point in Sales: Requests with how many are new, where the point ships or any is left; In progress with its count; Shipments with how many have not ended, where the point
 * ships or any is left; Completed.
 */
export function salesTabs(
  t: Dictionary,
  orgId: string,
  pointId: string,
  count: number | undefined,
  ships: boolean,
  shipments: number | undefined,
  requests: number | undefined,
): Tab[] {
  return [
    ...(ships || (requests ?? 0) > 0
      ? [
          {
            label:
              requests === undefined
                ? t.sales.tabs.requests
                : fill(t.sales.tabs.requestsCount, { n: String(requests) }),
            to: salesPath(orgId, pointId, "requests"),
          },
        ]
      : []),
    {
      label:
        count === undefined
          ? t.sales.tabs.inProgress
          : fill(t.sales.tabs.inProgressCount, { n: String(count) }),
      to: salesPath(orgId, pointId),
      end: true,
    },
    ...(ships || (shipments ?? 0) > 0
      ? [
          {
            label:
              shipments === undefined
                ? t.sales.tabs.shipments
                : fill(t.sales.tabs.shipmentsCount, { n: String(shipments) }),
            to: salesPath(orgId, pointId, "shipments"),
          },
        ]
      : []),
    {
      label: t.sales.tabs.completed,
      to: salesPath(orgId, pointId, "completed"),
    },
  ];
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
      placeholder={t.sales.choosePoint}
      onChange={(v) => {
        const chosen = points.find((p) => p.id === v);
        if (chosen !== undefined) {
          navigate(salesPath(orgId, chosen.id, tab));
        }
      }}
      search
      options={named(points)}
    />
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

/** `/orgs/{org_id}/points/{point_id}/sales/new`: the window New order over In progress. */
export function SalesNewAddress() {
  const { orgId = "", pointId = "" } = useParams();
  return <Navigate to={`${salesPath(orgId, pointId)}?new=1`} replace />;
}

/**
 * A tab of Sales at the chosen point: the header with the point chosen, New order and the tabs, and under them
 * Requests — what other points ask for (#1369) — In progress — the cards (#1132) — Shipments — what leaves the point (#1368) — or Completed, a day's orders (#1133).
 */
export function SalesPage({ tab }: { tab: SalesTab }) {
  const { orgId = "", pointId = "" } = useParams();
  const t = useT();
  const phone = useIsPhone();
  const [params, setParams] = useSearchParams();
  const points = useSalePoints(orgId);
  const count = useInProgressCount(orgId, pointId);
  const shipments = useSaleShipments(orgId, pointId);
  const requests = useSaleRequests(orgId, pointId, "new");
  const point = points.data?.find((p) => p.id === pointId);
  // The order just written, named over the tab it was written from until that tab is left.
  const place = salesPath(orgId, pointId, tab);
  const [paid, setPaid] = useState<
    { written: Written; place: string } | undefined
  >();
  // The request whose order is being put together, over the tab it was accepted from.
  const [accepting, setAccepting] = useState<
    { request: Request; place: string } | undefined
  >();
  if (accepting !== undefined && accepting.place !== place) {
    setAccepting(undefined);
  }
  if (paid !== undefined && paid.place !== place) {
    setPaid(undefined);
  }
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
  // Without Shipment and with nothing left the point has no such tab: it opens at the first one.
  if (
    point?.shipment === false &&
    accepting === undefined &&
    ((tab === "shipments" && shipments.data?.length === 0) ||
      (tab === "requests" && requests.data?.length === 0))
  ) {
    return <Navigate to={salesPath(orgId, pointId)} replace />;
  }
  // New order only with sales.edit at the point.
  const edit = point?.edit === true;
  const closeNew = () =>
    setParams(
      (p) => {
        p.delete("new");
        return p;
      },
      { replace: true },
    );
  const newOrder = edit && (
    <Button
      variant="primary"
      large={phone}
      className={phone ? "w-full" : "shrink-0"}
      onClick={() => {
        setPaid(undefined);
        setParams((p) => {
          p.set("new", "1");
          return p;
        });
      }}
    >
      {t.sales.new.title}
    </Button>
  );
  return (
    <section className={edit ? "max-md:pb-20" : undefined}>
      <SectionHeader
        tabs={salesTabs(
          t,
          orgId,
          pointId,
          count.data?.count,
          point?.shipment === true,
          shipments.data?.length,
          requests.data?.length,
        )}
        action={
          points.data !== undefined && (
            <div className="flex items-center gap-3">
              <SalesPointChooser
                orgId={orgId}
                points={points.data}
                pointId={pointId}
                tab={tab}
              />
              {!phone && newOrder}
            </div>
          )
        }
      />
      {paid !== undefined && (
        <div className="mb-4">
          <Banner tone="success">
            {fill(t.sales.new[paid.written.how], {
              n: String(paid.written.number),
            })}
          </Banner>
        </div>
      )}
      {tab === "requests" && point !== undefined && (
        <SalesRequests
          key={point.id}
          orgId={orgId}
          point={point}
          onAccept={(request) => {
            setPaid(undefined);
            setAccepting({ request, place });
          }}
        />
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
            pointOrders={count.data.point_orders}
          />
        ))}
      {tab === "shipments" &&
        point !== undefined &&
        (shipments.isError ? (
          <ErrorPanel
            title={t.sales.shipments.failed}
            onRetry={() => void shipments.refetch()}
          />
        ) : shipments.data === undefined ? (
          <SkeletonRows rows={4} />
        ) : (
          <SalesShipments
            key={point.id}
            orgId={orgId}
            point={point}
            shipments={shipments.data}
          />
        ))}
      {tab === "completed" && point !== undefined && (
        <SalesCompleted key={point.id} orgId={orgId} point={point} />
      )}
      {phone && edit && <PinnedAction>{newOrder}</PinnedAction>}
      {edit && params.has("new") && (
        <SalesNewOrder
          // A key of its own: the tab under the window is its sibling and has the point's (#1384).
          key={`new ${point.id}`}
          orgId={orgId}
          point={point}
          onClose={closeNew}
          onWritten={(written) => {
            setPaid({ written, place });
            closeNew();
          }}
        />
      )}
      {edit && accepting !== undefined && (
        <SalesRequestOrder
          key={accepting.request.id}
          orgId={orgId}
          point={point}
          request={accepting.request}
          onClose={() => setAccepting(undefined)}
          onWritten={(written) => {
            setPaid({ written, place });
            setAccepting(undefined);
          }}
        />
      )}
      {/* The order a card or a row opens (#1134). */}
      {point !== undefined && <SaleOrderView orgId={orgId} point={point} />}
      {point !== undefined && <SaleRefundView orgId={orgId} point={point} />}
      {/* One for another point that is not open any more (#1367). */}
      {point !== undefined && <PointOrderView orgId={orgId} point={point} />}
    </section>
  );
}
