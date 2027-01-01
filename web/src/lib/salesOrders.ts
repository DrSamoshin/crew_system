// Where an order opens in Sales (#1367): one for another point has a page of its own, which hands over to Completed
// once it is not open; a guest's opens over In progress. See docs/web/sales.md#an-order-for-a-point.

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

/** The key of the point's orders in progress, which the tab's count reads too. */
export function inProgressKey(orgId: string, pointId: string) {
  return ["orgs", orgId, "sales", "points", pointId, "orders"];
}
