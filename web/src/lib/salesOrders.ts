// Where an order opens in Sales (#1367): one for another point has a page of its own, which hands over to Completed
// or Shipments once it is not open; a guest's opens over In progress. See docs/web/sales.md#an-order-for-a-point.

/** The address of an order for another point, at the point that makes it. */
export function pointOrderPath(
  orgId: string,
  pointId: string,
  orderId: string,
): string {
  return `/orgs/${orgId}/points/${pointId}/sales/orders/${orderId}`;
}

/** The address of a guest's order. */
export function guestOrderPath(
  orgId: string,
  pointId: string,
  orderId: string,
): string {
  return `/orgs/${orgId}/points/${pointId}/sales?order=${orderId}`;
}

/** The address of what other points ask a point for (#1369). */
export function saleRequestsPath(orgId: string, pointId: string): string {
  return `/orgs/${orgId}/points/${pointId}/sales/requests`;
}

/** The key of what other points ask a point for, which the tab's count reads too. */
export function saleRequestsKey(orgId: string, pointId: string) {
  return ["orgs", orgId, "sales", "points", pointId, "requests"];
}

/** The address of what leaves a point and has not ended (#1368). */
export function shipmentsPath(orgId: string, pointId: string): string {
  return `/orgs/${orgId}/points/${pointId}/sales/shipments`;
}

/** The key of what leaves a point and has not ended, which the tab's count reads too. */
export function shipmentsKey(orgId: string, pointId: string) {
  return ["orgs", orgId, "sales", "points", pointId, "shipments"];
}

/** The key of the point's orders in progress, which the tab's count reads too. */
export function inProgressKey(orgId: string, pointId: string) {
  return ["orgs", orgId, "sales", "points", pointId, "orders"];
}
