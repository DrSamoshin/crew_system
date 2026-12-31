import { useSearchParams } from "react-router";

import { Drawer } from "../components/ui/Dialog";
import { useLocale, useT } from "../lib/language";
import { monthLabel } from "./DesignCalendar";
import { type Column, ORG, usePlain, vatText } from "./profitLines";

// What the line VAT of a month is made of (the vat feature, #1321): VAT of sales less VAT from suppliers, of the
// organisation or of a point, a drawer on a desktop and a page on a phone, as the discounts. See
// docs/web/economics.md#profit.

/** The VAT the address asks for with `vat=`, a point's id or `org`, of one of the columns shown. */
export function MonthVat({
  month,
  columns,
}: {
  month: string;
  columns: readonly Column[];
}) {
  const [params, setParams] = useSearchParams();
  const t = useT();
  const locale = useLocale();
  const plain = usePlain();
  const asked = params.get("vat");
  const column = columns.find((c) => (c.point ?? ORG) === asked);
  const lines = column?.lines;
  // No line VAT, nothing to open.
  if (column === undefined || lines?.vat === undefined) {
    return null;
  }
  const close = () =>
    setParams(
      (p) => {
        p.delete("vat");
        return p;
      },
      // The browser's Back does not open it again.
      { replace: true },
    );
  const row =
    "flex min-h-11 items-center justify-between gap-3 border-b border-border-default py-2 last:border-b-0";
  return (
    <Drawer
      title={t.vat.vat}
      context={`${column.name} · ${monthLabel(locale, month)}`}
      onClose={close}
      onBack={close}
    >
      <dl className="text-small text-text-primary tabular-nums">
        <div className={row}>
          <dt className="text-text-secondary">{t.vat.ofSales}</dt>
          <dd>{plain(Number(lines.vat_of_sales ?? 0))}</dd>
        </div>
        <div className={row}>
          <dt className="text-text-secondary">{t.vat.fromSuppliers}</dt>
          {/* Taken from zero, so that nothing has no minus. */}
          <dd>{plain(0 - Number(lines.vat_from_suppliers ?? 0))}</dd>
        </div>
        <div className={`${row} font-semibold`}>
          <dt>{t.vat.vat}</dt>
          <dd>{vatText(lines.vat, plain)}</dd>
        </div>
      </dl>
    </Drawer>
  );
}
