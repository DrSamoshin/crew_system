import { useQuery, useQueryClient } from "@tanstack/react-query";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { refused } from "../lib/errors";
import { fill } from "../lib/language";
import { inProgressKey } from "../lib/salesOrders";

// What the screens of Sales share about orders for other points (#1367): reading one, what a new one is written from,
// completing it, what is missing of it, and whose request it came from. See docs/web/sales.md#an-order-for-a-point.

type Order = components["schemas"]["Order"];

/** The key of one order for a point: under the orders in progress, so what refreshes them refreshes it. */
function pointOrderKey(orgId: string, pointId: string, orderId: string) {
  return [...inProgressKey(orgId, pointId), "point", orderId];
}

/** What an order for another point is written from: the other open points, and what is kept in stock here. */
export function useForPoint(orgId: string, pointId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["orgs", orgId, "sales", "points", pointId, "for-a-point"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points/{point_id}/for-a-point",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      return data ?? refused(response, error);
    },
    enabled,
  });
}

/** Reads everything of Sales at the point again, and Stock, whose reserve and shipments follow these orders. */
export function useRefreshPointOrders(orgId: string, pointId: string) {
  const queryClient = useQueryClient();
  return async () => {
    await Promise.all([
      queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "sales", "points", pointId],
      }),
      queryClient.invalidateQueries({ queryKey: ["orgs", orgId, "stock"] }),
    ]);
  };
}

/** Completes an order for another point, with no question. */
export async function completePointOrder(
  orgId: string,
  pointId: string,
  orderId: string,
): Promise<Order> {
  const { data, error, response } = await client.POST(
    "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/complete",
    {
      params: {
        path: { org_id: orgId, point_id: pointId, order_id: orderId },
      },
      body: {},
    },
  );
  return data ?? refused(response, error);
}

/** The products without a recipe that are not all there, by name: the order is not completed while there are any. */
export function missingOf(order: Order): string[] {
  return order.lines
    .filter((l) => Number(l.missing ?? "0") > 0)
    .map((l) => l.name);
}

/** One order of the point, as the API answers it. */
export function usePointOrder(orgId: string, pointId: string, orderId: string) {
  return useQuery({
    queryKey: pointOrderKey(orgId, pointId, orderId),
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, order_id: orderId },
            query: {},
          },
        },
      );
      return data ?? refused(response, error);
    },
    enabled: orderId !== "",
  });
}

/** Whose request an order came from: "by the request of Ona", or by a request when nobody is named. */
export function requestText(
  o: Order,
  f: { byRequestOf: string; byRequest: string },
): string | undefined {
  if (o.request_id === undefined) {
    return undefined;
  }
  return o.requested_by_name === undefined
    ? f.byRequest
    : fill(f.byRequestOf, { who: o.requested_by_name });
}
