import { useMutation } from "@tanstack/react-query";
import { useState } from "react";

import type { components } from "../api/schema";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { Select } from "../components/ui/Select";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { useMoney } from "../lib/money";
import { decimalOf, quantityOf } from "./Stock";
import { entryOf, entryUnit } from "./StockCounts";

// Refund of an order for another point whose shipment was cancelled (#932, in Sales since #1367): for each line how many
// of what is not refunded yet — all of it to begin with — and Lost, the default, or Back in stock; a reason, optional.
// Nobody paid it, so no method is asked; with prices.view the button says the sum at internal prices. See
// docs/web/sales.md#refund and docs/operations/selling/refunds.md#an-order-with-a-shipment.

type Order = components["schemas"]["Order"];
type OrderLine = components["schemas"]["OrderLine"];

export function PointRefundDialog({
  orgId,
  pointId,
  order: o,
  onClose,
  onDone,
}: {
  orgId: string;
  pointId: string;
  order: Order;
  onClose: () => void;
  onDone: () => Promise<void>;
}) {
  const t = useT();
  const r = t.sales.refund;
  const locale = useLocale();
  const { language } = useLanguage();
  const money = useMoney();
  // The answer's lines are already less what was refunded, their totals too.
  const lines = o.lines.filter((l) => Number(l.planned) > 0);
  const [back, setBack] = useState<string[]>(
    lines.map((l) => entryOf(l.planned, l.base_unit, locale)),
  );
  const [stock, setStock] = useState<boolean[]>(lines.map(() => false));
  const [reason, setReason] = useState("");
  const baseOf = (i: number, l: OrderLine) => {
    const n = decimalOf(back[i] ?? "", 4);
    return n === undefined ? undefined : l.base_unit === "pcs" ? n : n * 1000;
  };
  const given = lines.flatMap((l, i) => {
    const q = baseOf(i, l);
    return q === undefined || q <= 0 ? [] : [{ l, i, q }];
  });
  // The first line that gives back no quantity, or more than is left.
  const wrong = lines.find((l, i) => {
    const q = baseOf(i, l);
    return q === undefined || q > Number(l.planned);
  });
  // A line's share of its sum, in cents: its total × given back / what is left.
  const cents = given.reduce(
    (sum, { l, q }) =>
      sum +
      (l.total === undefined
        ? 0
        : Math.round(
            (Math.round(Number(l.total) * 100) * q) / Number(l.planned),
          )),
    0,
  );
  const refund = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/orders/{order_id}/refund",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, order_id: o.id },
          },
          body: {
            lines: given.map(({ l, i }) => ({
              product_id: l.product_id,
              quantity: (back[i] ?? "").trim().replace(",", "."),
              unit: entryUnit(l.base_unit),
              ...(stock[i] === true && { back_in_stock: true }),
            })),
            ...(reason.trim() !== "" && { reason: reason.trim() }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: onDone,
  });
  return (
    <Modal
      title={fill(r.title, { n: String(o.number) })}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {r.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            disabled={
              wrong !== undefined || given.length === 0 || refund.isPending
            }
            onClick={() => refund.mutate()}
          >
            {cents > 0
              ? fill(r.refundSum, { sum: money((cents / 100).toFixed(2)) })
              : r.refund}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <ul className="flex flex-col divide-y divide-border-default">
          {lines.map((l, i) => (
            <li
              key={l.product_id}
              className="flex flex-col gap-2 py-3 md:flex-row md:items-center md:gap-3"
            >
              <span className="flex-1 text-body-strong text-text-primary">
                {l.name}
              </span>
              <span className="flex items-center gap-3">
                <input
                  aria-label={fill(r.giveBackOf, { name: l.name })}
                  inputMode="decimal"
                  maxLength={20}
                  className="h-11 w-20 rounded-control border border-border-default bg-bg-canvas px-3 text-right text-body tabular-nums md:h-9"
                  value={back[i] ?? ""}
                  onChange={(e) =>
                    setBack(back.map((x, j) => (j === i ? e.target.value : x)))
                  }
                />
                <span className="text-caption text-text-muted">
                  {fill(r.of, {
                    quantity: quantityOf(
                      l.planned,
                      l.base_unit,
                      t,
                      language,
                      locale,
                    ),
                  })}
                </span>
                {/* Nothing of a deleted card comes back into stock (#1392). */}
                {l.card_deleted !== true && (
                  <Select
                    aria-label={fill(r.goodsOf, { name: l.name })}
                    className="w-40"
                    value={stock[i] === true ? "back" : "lost"}
                    onChange={(v) =>
                      setStock(
                        stock.map((x, j) => (j === i ? v === "back" : x)),
                      )
                    }
                    options={[
                      { value: "lost", label: r.lost },
                      { value: "back", label: r.backInStock },
                    ]}
                  />
                )}
              </span>
            </li>
          ))}
        </ul>
        <Input
          label={r.reason}
          placeholder={r.optional}
          maxLength={300}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
        />
        {wrong !== undefined && (
          <p className="text-small text-status-missed-text">
            {fill(t.sales.pointOrder.refundWrong, { name: wrong.name })}
          </p>
        )}
        {refund.error !== null && (
          <Banner tone="error">{message(refund.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}
