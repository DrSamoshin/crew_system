import { useQuery } from "@tanstack/react-query";

import type { components } from "../api/schema";
import { ErrorPanel } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { refused } from "../lib/errors";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { quantityOf } from "./Stock";

// The Limits part of a card kept in stock (#1234, the limits_tab_and_card feature), built from the
// mock-ups: a row for each point the server answers, with what is available there, in red when it is
// below the minimum, and the minimum and up to. The server lists the points not closed where the reader
// holds point.stock.view; with none the part is absent. See docs/web/catalogue.md#a-card.

type ProductLimit = components["schemas"]["ProductLimit"];
type Unit = components["schemas"]["PointLimit"]["base_unit"];

/** Low: less is available than the minimum; never without limits. */
function isLow(l: ProductLimit): boolean {
  return (
    l.limits !== undefined && Number(l.available) < Number(l.limits.minimum)
  );
}

export function CardLimits({
  orgId,
  productId,
  unit,
}: {
  orgId: string;
  productId: string;
  unit: Unit;
}) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const texts = t.catalogue.limits;
  const limits = useQuery({
    queryKey: ["orgs", orgId, "products", productId, "limits"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/products/{product_id}/limits",
        { params: { path: { org_id: orgId, product_id: productId } } },
      );
      return data ?? refused(response, error);
    },
  });
  if (limits.isError) {
    return (
      <ErrorPanel
        title={texts.loadFailed}
        onRetry={() => void limits.refetch()}
      />
    );
  }
  // Nothing while it loads: whether there is a part at all is known only from the answer.
  if (limits.data === undefined || limits.data.length === 0) {
    return null;
  }

  const quantity = (base: string) =>
    quantityOf(base, unit, t, language, locale);
  // On a phone pieces stand without their unit, "10, up to 30": the line under them names it. Grams and
  // millilitres keep theirs, as one figure may be in grams and the other in kilograms.
  const phoneFigure = (base: string) =>
    unit === "pcs"
      ? new Intl.NumberFormat(locale, { maximumFractionDigits: 3 }).format(
          Number(base),
        )
      : quantity(base);

  return (
    <section aria-label={texts.title} className="flex flex-col gap-4">
      <h2 className="text-h2 text-text-primary">{texts.title}</h2>
      <div className="max-md:hidden">
        <Table
          columns={[
            { label: texts.point },
            { label: texts.available, align: "right" },
            { label: texts.minimum, align: "right" },
            { label: texts.upTo, align: "right" },
          ]}
        >
          {limits.data.map((l) => (
            <TableRow key={l.point_id}>
              <TableCell>{l.point_name}</TableCell>
              <TableCell align="right">
                <span
                  className={isLow(l) ? "text-status-missed-text" : undefined}
                >
                  {quantity(l.available)}
                </span>
              </TableCell>
              <TableCell align="right">
                {l.limits === undefined ? "—" : quantity(l.limits.minimum)}
              </TableCell>
              <TableCell align="right">
                {l.limits === undefined ? "—" : quantity(l.limits.up_to)}
              </TableCell>
            </TableRow>
          ))}
        </Table>
      </div>
      <ul className="flex flex-col gap-3 md:hidden">
        {limits.data.map((l) => (
          <li
            key={l.point_id}
            className="flex flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4"
          >
            <span className="flex items-baseline justify-between gap-3 text-body-strong text-text-primary">
              <span>{l.point_name}</span>
              <span className="tabular-nums">
                {l.limits === undefined
                  ? texts.notSet
                  : fill(texts.phoneLimits, {
                      minimum: phoneFigure(l.limits.minimum),
                      upTo: phoneFigure(l.limits.up_to),
                    })}
              </span>
            </span>
            <span
              className={`text-caption ${isLow(l) ? "text-status-missed-text" : "text-text-muted"}`}
            >
              {fill(texts.phoneAvailable, { quantity: quantity(l.available) })}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
