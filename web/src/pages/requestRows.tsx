import type { components } from "../api/schema";
import { Badge, type BadgeTone } from "../components/ui/Badge";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { quantityOf } from "./Stock";

// What Stock and Sales say alike of a request between points (#1369): how far it has got, read from its order and that
// order's shipment, and what was asked beside what is in the order and, later, what came. See
// docs/operations/transfers/requests.md#statuses.

export type Request = components["schemas"]["Request"];
type Unit = components["schemas"]["RequestLine"]["base_unit"];

const TONES: Record<Request["status"], BadgeTone> = {
  new: "info",
  accepted: "positive",
  declined: "danger",
  cancelled: "neutral",
};

/** Whether the request has an order that is not cancelled. */
export function hasLiveOrder(r: Request): boolean {
  return (
    r.status === "accepted" &&
    r.order !== undefined &&
    r.order.status !== "cancelled"
  );
}

/** A product of a request, in the base unit: what was asked of it, what is in the order, what came; absent when not known. */
export type RequestItem = {
  product: string;
  name: string;
  unit: Unit;
  asked?: string;
  ordered?: string;
  came?: string;
};

/** What was asked, each with what is in the live order and what came, and then what the order holds besides. */
export function requestItems(r: Request): RequestItem[] {
  const order = hasLiveOrder(r) ? r.order?.lines : undefined;
  const asked = r.lines.map((l) => ({
    product: l.product_id,
    name: l.name,
    unit: l.base_unit,
    asked: l.quantity,
    ...(order !== undefined && {
      ordered:
        order.find((o) => o.product_id === l.product_id)?.quantity ?? "0",
    }),
    ...(l.came !== undefined && { came: l.came }),
  }));
  const added = (order ?? [])
    .filter((o) => !r.lines.some((l) => l.product_id === o.product_id))
    .map((o) => ({
      product: o.product_id,
      name: o.name,
      unit: o.base_unit,
      ordered: o.quantity,
      ...(o.came !== undefined && { came: o.came }),
    }));
  return [...asked, ...added];
}

/** What a request asks for in a row: each product with what was asked and, where they differ, what is in the order and what came. */
export function useRequestWhat(): (r: Request) => string {
  const t = useT();
  const f = t.stock.requests.lines;
  const locale = useLocale();
  const { language } = useLanguage();
  const same = (a: string, b: string) => Number(a) === Number(b);
  return (r) => {
    let differs = false;
    const items = requestItems(r).map((i) => {
      const quantity = (q: string) =>
        quantityOf(q, i.unit, t, language, locale);
      // The quantity the row says last: what came is said when it is another one.
      let last = i.asked ?? i.ordered ?? "0";
      let text = `${i.name} ${quantity(last)}`;
      if (i.asked === undefined) {
        differs = true;
        text = fill(f.added, { line: text });
      } else if (i.ordered !== undefined && Number(i.ordered) === 0) {
        differs = true;
        return fill(f.notInOrder, { asked: text });
      } else if (
        i.ordered !== undefined &&
        !same(i.ordered, i.asked) &&
        (i.came === undefined || !same(i.came, i.ordered))
      ) {
        differs = true;
        text = fill(f.inOrder, { asked: text, quantity: quantity(i.ordered) });
        last = i.ordered;
      }
      if (i.came !== undefined && !same(i.came, last)) {
        differs = true;
        text = fill(f.came, { asked: text, came: quantity(i.came) });
      }
      return text;
    });
    return items.join(differs ? "; " : ", ");
  };
}

/** How far a request has got: its status, and once accepted its order's and then that order's shipment's (#924). */
export function RequestBadge({ request: r }: { request: Request }) {
  const t = useT();
  const f = t.stock.requests;
  if (hasLiveOrder(r) && r.shipment !== undefined) {
    return <Badge tone="info">{f.shipmentStatuses[r.shipment.status]}</Badge>;
  }
  if (hasLiveOrder(r) && r.order?.status !== "completed") {
    return <Badge tone="positive">{f.beingMade}</Badge>;
  }
  return <Badge tone={TONES[r.status]}>{f.statuses[r.status]}</Badge>;
}
