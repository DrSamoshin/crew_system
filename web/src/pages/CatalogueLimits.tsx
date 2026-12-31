import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useState } from "react";

import type { components } from "../api/schema";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { ErrorPanel } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { fill, useLanguage, useLocale, useT } from "../lib/language";
import { decimalOf, quantityOf } from "./Stock";
import { baseOf, fieldOf } from "./StockLimits";

// The Limits part of a card kept in stock (#1234, the limits_tab_and_card feature), built from the
// mock-ups: a row for each point the server answers, with what is available there, in red when it is
// below the minimum, and the minimum and up to. The server lists the points not closed where the reader
// holds point.stock.view; with none the part is absent. With point.purchasing.edit at a point its row has
// Change, on a phone the row itself is pressed, which opens the two fields (#1235). See
// docs/web/catalogue.md#a-card.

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
  name,
  unit,
  editsAt,
}: {
  orgId: string;
  productId: string;
  name: string;
  unit: Unit;
  // Where the reader holds point.purchasing.edit.
  editsAt: (pointId: string) => boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const texts = t.catalogue.limits;
  const [open, setOpen] = useState<ProductLimit | null>(null);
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
  const changes = limits.data.some((l) => editsAt(l.point_id));

  return (
    <section aria-label={texts.title} className="flex flex-col gap-4">
      <h2 className="text-h2 text-text-primary">{texts.title}</h2>
      <div className="max-md:hidden">
        <Table
          scrolls
          columns={[
            { label: texts.point },
            { label: texts.available, align: "right" },
            { label: texts.minimum, align: "right" },
            { label: texts.upTo, align: "right" },
            ...(changes ? [{ label: "" }] : []),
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
              {changes && (
                <TableCell align="right">
                  {editsAt(l.point_id) && (
                    <button
                      type="button"
                      aria-label={fill(texts.changeAt, { point: l.point_name })}
                      className="text-body text-accent-text hover:underline"
                      onClick={() => setOpen(l)}
                    >
                      {texts.change}
                    </button>
                  )}
                </TableCell>
              )}
            </TableRow>
          ))}
        </Table>
      </div>
      <ul className="flex flex-col gap-3 md:hidden">
        {limits.data.map((l) => {
          const body = (
            <>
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
                {fill(texts.phoneAvailable, {
                  quantity: quantity(l.available),
                })}
              </span>
            </>
          );
          return (
            <li key={l.point_id}>
              {editsAt(l.point_id) ? (
                <button
                  type="button"
                  aria-label={fill(texts.changeAt, { point: l.point_name })}
                  onClick={() => setOpen(l)}
                  className="flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4 text-left hover:bg-bg-subtle"
                >
                  {body}
                </button>
              ) : (
                <div className="flex flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4">
                  {body}
                </div>
              )}
            </li>
          );
        })}
      </ul>
      {open !== null && (
        <LimitsDialog
          orgId={orgId}
          productId={productId}
          name={name}
          unit={unit}
          point={open}
          onClose={() => setOpen(null)}
        />
      )}
    </section>
  );
}

/**
 * The limits of the card at one point, a page on a phone: what is available and what is coming there, and
 * the two fields in kilograms, litres or pieces. Both or neither, the minimum below the other, a mistake
 * said at its field; emptying both removes the limits (#1235). See
 * docs/operations/supply/restocking.md#limits.
 */
function LimitsDialog({
  orgId,
  productId,
  name,
  unit,
  point,
  onClose,
}: {
  orgId: string;
  productId: string;
  name: string;
  unit: Unit;
  point: ProductLimit;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const texts = t.catalogue.limits;
  const queryClient = useQueryClient();
  const formId = useId();
  const [minimum, setMinimum] = useState(fieldOf(point.limits?.minimum, unit));
  const [upTo, setUpTo] = useState(fieldOf(point.limits?.up_to, unit));
  const low = decimalOf(minimum, 3);
  const high = decimalOf(upTo, 3);
  const empty = minimum.trim() === "" && upTo.trim() === "";
  const disordered =
    low !== undefined && high !== undefined && low > 0 && high <= low;
  const ready = empty
    ? point.limits !== undefined
    : low !== undefined && high !== undefined && low > 0 && high > low;
  const save = useMutation({
    mutationFn: async () => {
      const path = {
        org_id: orgId,
        point_id: point.point_id,
        product_id: productId,
      };
      if (empty) {
        const { error, response } = await client.DELETE(
          "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}/limits",
          { params: { path } },
        );
        return response.ok ? null : refused(response, error);
      }
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}/limits",
        {
          params: { path },
          body: {
            minimum: baseOf(low ?? 0, unit),
            up_to: baseOf(high ?? 0, unit),
          },
        },
      );
      return data ?? refused(response, error);
    },
    // The same figures stand on the card, in the tab Limits with Purchasing, and in the point's stock.
    onSuccess: async () => {
      await Promise.all(
        [
          ["orgs", orgId, "products", productId, "limits"],
          ["orgs", orgId, "purchasing"],
          ["orgs", orgId, "stock", "points", point.point_id],
        ].map((queryKey) => queryClient.invalidateQueries({ queryKey })),
      );
      onClose();
    },
  });
  const mistake = (typed: string, value: number | undefined) =>
    typed.trim() === ""
      ? empty
        ? undefined
        : t.stock.card.limitsOtherNeeded
      : value === undefined || value <= 0
        ? t.stock.card.limitsInvalid
        : undefined;
  const minimumError = mistake(minimum, low);
  const upToError =
    mistake(upTo, high) ?? (disordered ? t.stock.card.limitsOrder : undefined);

  const quantity = (base: string) =>
    quantityOf(base, unit, t, language, locale);
  const coming = point.coming.map((c) => {
    const q = { quantity: quantity(c.quantity) };
    const said = t.stock.coming;
    return c.kind === "asked"
      ? { wide: fill(said.asked, q), phone: fill(said.askedPhone, q) }
      : c.kind === "ordered"
        ? { wide: fill(said.ordered, q), phone: fill(said.orderedPhone, q) }
        : {
            wide: fill(said.fromPoint, { ...q, point: c.point_name ?? "" }),
            phone: fill(said.comingPhone, q),
          };
  });

  return (
    <Modal
      title={fill(texts.dialogTitle, { point: point.point_name })}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {texts.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            type="submit"
            form={formId}
            disabled={!ready || save.isPending}
          >
            {texts.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          if (ready && !save.isPending) {
            save.mutate();
          }
        }}
      >
        <div className="flex flex-col gap-2">
          <p className="text-body-strong text-text-primary">{name}</p>
          <p className="text-caption text-text-muted md:hidden">
            {[
              fill(texts.phoneAvailable, {
                quantity: quantity(point.available),
              }),
              ...(coming.length === 0
                ? [texts.phoneNothingComing]
                : coming.map((c) => c.phone)),
            ].join(" · ")}
          </p>
          <dl className="grid grid-cols-2 gap-4 rounded-small-card border border-border-default bg-bg-subtle px-4 py-2 max-md:hidden">
            <div className="flex flex-col gap-1">
              <dt className="text-caption text-text-muted">
                {texts.available}
              </dt>
              <dd className="text-body-strong text-text-primary">
                {quantity(point.available)}
              </dd>
            </div>
            <div className="flex flex-col gap-1">
              <dt className="text-caption text-text-muted">
                {t.stock.coming.label}
              </dt>
              {coming.length === 0 ? (
                <dd className="text-body-strong text-text-primary">
                  {t.stock.coming.nothing}
                </dd>
              ) : (
                coming.map((c, i) => (
                  <dd key={i} className="text-body-strong text-text-primary">
                    {c.wide}
                  </dd>
                ))
              )}
            </div>
          </dl>
        </div>
        <div className="grid gap-4 md:grid-cols-2">
          <Input
            label={t.stock.card.limitsMinimum[unit]}
            inputMode="decimal"
            value={minimum}
            maxLength={20}
            hint={texts.minimumHint}
            onChange={(e) => setMinimum(e.target.value)}
            {...(minimumError !== undefined && { error: minimumError })}
          />
          <Input
            label={t.stock.card.limitsUpTo[unit]}
            inputMode="decimal"
            value={upTo}
            maxLength={20}
            hint={texts.upToHint}
            onChange={(e) => setUpTo(e.target.value)}
            {...(upToError !== undefined && { error: upToError })}
          />
        </div>
        {save.error !== null && (
          <Banner tone="error">{message(save.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}
