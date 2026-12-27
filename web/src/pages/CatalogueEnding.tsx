import type { components } from "../api/schema";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { client } from "../lib/client";
import { refused } from "../lib/errors";
import { fill, useT } from "../lib/language";
import { useMoney } from "../lib/money";

// Taking a mark or the recipe off a card ends the prices that need it from today (the catalogue
// feature): before such a change is saved the screen asks which prices end and at which points,
// a price where the reader has no prices.view named without its figure. With no price to end the
// change is saved without asking. See docs/web/catalogue.md#a-card and
// docs/operations/catalog/product.md#changing-a-card.

export type Ending = components["schemas"]["EndingPrice"];

/** The prices in force a card would lose with these marks and with or without its recipe. */
export async function endingPrices(
  orgId: string,
  productId: string,
  keeps: { ingredient: boolean; product: boolean; recipe: boolean },
): Promise<Ending[]> {
  const { data, error, response } = await client.GET(
    "/v1/orgs/{org_id}/products/{product_id}/ending-prices",
    {
      params: {
        path: { org_id: orgId, product_id: productId },
        query: keeps,
      },
    },
  );
  return data ?? refused(response, error);
}

/** The question before the change: which prices end today, and where. */
export function EndingConfirm({
  endings,
  pending,
  onCancel,
  onConfirm,
}: {
  endings: Ending[];
  pending: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const t = useT();
  const money = useMoney();
  return (
    <Modal
      kind="confirm"
      title={t.catalogue.ending.title}
      onClose={onCancel}
      footer={
        <>
          <Button onClick={onCancel}>{t.catalogue.cancel}</Button>
          <Button variant="primary" disabled={pending} onClick={onConfirm}>
            {t.catalogue.ending.confirm}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <ul aria-label={t.catalogue.ending.title} className="flex flex-col">
          {endings.map((e) => (
            <li
              key={`${e.point_id}-${e.kind}`}
              className="flex justify-between gap-3 border-b border-border-default py-2 text-body last:border-b-0"
            >
              <span className="text-text-primary">
                {fill(t.catalogue.ending.at, {
                  kind: t.catalogue.prices[e.kind],
                  point: e.point_name,
                })}
              </span>
              {e.price !== undefined && (
                <span className="tabular-nums text-text-secondary">
                  {money(e.price)}
                </span>
              )}
            </li>
          ))}
        </ul>
        <Banner tone="warning">{t.catalogue.ending.note}</Banner>
      </div>
    </Modal>
  );
}
