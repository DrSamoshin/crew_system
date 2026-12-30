import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, X } from "lucide-react";
import { type FormEvent, useId, useState } from "react";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { Select } from "../components/ui/Select";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { fill, useLocale, useT } from "../lib/language";

// What goes with a product on its card (the consumables feature, #1109), built from the mock-ups
// "catalogue card with consumables" and "catalogue edit the consumables": a row for each consumable and
// a column for each type of order on a desktop, a box for each type on a phone; with catalog.edit Edit
// opens a dialog where a consumable is chosen from the catalogue and its quantity typed under each type,
// empty for none. See docs/web/catalogue.md#a-card and docs/operations/catalog/consumables.md.

type Line = components["schemas"]["ProductConsumableLine"];
type OrderType = components["schemas"]["OrderTypeForConsumable"];

const TYPES: readonly OrderType[] = [
  "on_site",
  "takeaway",
  "delivery",
  "to_stock",
];

/** A consumable with its quantity under each type of order, as the card and the dialog show it. */
type Row = {
  id: string;
  name: string;
  quantities: Partial<Record<OrderType, string>>;
};

function rowsOf(lines: Line[]): Row[] {
  const rows: Row[] = [];
  for (const l of lines) {
    let row = rows.find((r) => r.id === l.consumable_id);
    if (row === undefined) {
      row = { id: l.consumable_id, name: l.consumable_name, quantities: {} };
      rows.push(row);
    }
    row.quantities[l.order_type] = l.quantity;
  }
  return rows;
}

/** A quantity as typed: above zero with up to four decimals. */
function valid(q: string): boolean {
  const v = q.trim().replace(",", ".");
  return /^\d*\.?\d{0,4}$/.test(v) && Number(v) > 0;
}

function ConsumablesDialog({
  orgId,
  productId,
  name,
  rows: initial,
  onClose,
}: {
  orgId: string;
  productId: string;
  name: string;
  rows: Row[];
  onClose: () => void;
}) {
  const t = useT();
  const formId = useId();
  const queryClient = useQueryClient();
  const [rows, setRows] = useState<Row[]>(
    initial.map((r) => ({
      ...r,
      quantities: Object.fromEntries(
        Object.entries(r.quantities).map(([k, v]) => [k, String(Number(v))]),
      ),
    })),
  );
  const [choosing, setChoosing] = useState(false);
  // The catalogue's shown consumables, to choose from.
  const offered = useQuery({
    queryKey: ["orgs", orgId, "products", { kind: "consumables" }],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/products",
        { params: { path: { org_id: orgId }, query: { kind: "consumables" } } },
      );
      return data ?? refused(response, error);
    },
  });
  const save = useMutation({
    mutationFn: async () => {
      const lines = rows.flatMap((r) =>
        TYPES.flatMap((type) => {
          const q = (r.quantities[type] ?? "").trim().replace(",", ".");
          return q === ""
            ? []
            : [{ order_type: type, consumable_id: r.id, quantity: q }];
        }),
      );
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/products/{product_id}/consumables",
        {
          params: { path: { org_id: orgId, product_id: productId } },
          body: { lines },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "products", productId, "consumables"],
      });
      onClose();
    },
  });
  const set = (id: string, type: OrderType, value: string) => {
    setRows(
      rows.map((r) =>
        r.id === id
          ? { ...r, quantities: { ...r.quantities, [type]: value } }
          : r,
      ),
    );
    save.reset();
  };
  const ready = rows.every((r) =>
    TYPES.every((type) => {
      const q = (r.quantities[type] ?? "").trim();
      return q === "" || valid(q);
    }),
  );
  const choices = (offered.data ?? []).filter(
    (c) => !c.hidden && !rows.some((r) => r.id === c.id),
  );
  return (
    <Modal
      title={fill(t.catalogue.card.consumablesOf, { name })}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {t.catalogue.cancel}
          </Button>
          <Button
            variant="primary"
            large
            className="md:h-9"
            type="submit"
            form={formId}
            disabled={save.isPending || !ready}
          >
            {t.catalogue.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <div className="flex flex-col gap-3">
          <div className="flex items-center gap-3 text-caption font-semibold text-text-muted max-md:hidden">
            <span className="min-w-0 flex-1">
              {t.catalogue.card.consumable}
            </span>
            {TYPES.map((type) => (
              <span key={type} className="w-16 shrink-0 text-center">
                {t.catalogue.card.orderTypes[type]}
              </span>
            ))}
            <span aria-hidden="true" className="w-6 shrink-0" />
          </div>
          {rows.map((r) => (
            <div
              key={r.id}
              className="flex items-center gap-3 max-md:flex-col max-md:items-stretch max-md:rounded-card max-md:border max-md:border-border-default max-md:p-4"
            >
              <span className="flex min-w-0 flex-1 items-center justify-between text-body text-text-primary">
                {r.name}
                <button
                  type="button"
                  onClick={() => {
                    setRows(rows.filter((o) => o.id !== r.id));
                    save.reset();
                  }}
                  className="rounded-control p-1 text-text-muted hover:bg-bg-muted md:hidden"
                >
                  <Icon
                    icon={X}
                    label={fill(t.catalogue.card.removeConsumable, {
                      name: r.name,
                    })}
                  />
                </button>
              </span>
              <span className="grid grid-cols-4 gap-3 md:contents">
                {TYPES.map((type) => (
                  <label key={type} className="flex flex-col gap-1 md:w-16">
                    <span className="text-caption text-text-secondary md:hidden">
                      {t.catalogue.card.orderTypes[type]}
                    </span>
                    <Input
                      aria-label={fill(t.catalogue.card.quantityUnder, {
                        name: r.name,
                        type: t.catalogue.card.orderTypes[type],
                      })}
                      className="text-right"
                      inputMode="decimal"
                      value={r.quantities[type] ?? ""}
                      onChange={(e) => set(r.id, type, e.target.value)}
                    />
                  </label>
                ))}
              </span>
              <button
                type="button"
                onClick={() => {
                  setRows(rows.filter((o) => o.id !== r.id));
                  save.reset();
                }}
                className="w-6 shrink-0 rounded-control p-1 text-text-muted hover:bg-bg-muted max-md:hidden"
              >
                <Icon
                  icon={X}
                  label={fill(t.catalogue.card.removeConsumable, {
                    name: r.name,
                  })}
                />
              </button>
            </div>
          ))}
        </div>
        {choosing ? (
          <Select
            aria-label={t.catalogue.card.consumable}
            placeholder={t.catalogue.card.chooseConsumable}
            value=""
            onChange={(e) => {
              const c = choices.find((x) => x.id === e.target.value);
              if (c !== undefined) {
                setRows([...rows, { id: c.id, name: c.name, quantities: {} }]);
              }
              setChoosing(false);
            }}
          >
            {choices.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </Select>
        ) : (
          <button
            type="button"
            className="inline-flex items-center gap-1 self-start text-body text-accent-text"
            onClick={() => setChoosing(true)}
          >
            <Icon icon={Plus} />
            {t.catalogue.card.addConsumable}
          </button>
        )}
        {save.error !== null && (
          <Banner tone="error">{message(save.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/** The Consumables part of a Product card. */
export function CardConsumables({
  orgId,
  productId,
  name,
  edits,
}: {
  orgId: string;
  productId: string;
  name: string;
  // org.catalog.edit: Edit is offered.
  edits: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const [editing, setEditing] = useState(false);
  const got = useQuery({
    queryKey: ["orgs", orgId, "products", productId, "consumables"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/products/{product_id}/consumables",
        { params: { path: { org_id: orgId, product_id: productId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const number = (q: string | undefined) =>
    q === undefined
      ? "—"
      : new Intl.NumberFormat(locale, { maximumFractionDigits: 4 }).format(
          Number(q),
        );
  const lines = got.data?.lines ?? [];
  const rows = rowsOf(lines);
  let body;
  if (got.isError) {
    body = <Banner tone="error">{message(got.error)}</Banner>;
  } else if (got.data === undefined) {
    body = null;
  } else if (rows.length === 0) {
    body = (
      <p className="text-body text-text-secondary">
        {t.catalogue.card.noConsumables}
      </p>
    );
  } else {
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            columns={[
              { label: t.catalogue.card.consumable },
              ...TYPES.map((type) => ({
                label: t.catalogue.card.orderTypes[type],
                align: "right" as const,
              })),
            ]}
          >
            {rows.map((r) => (
              <TableRow key={r.id}>
                <TableCell>{r.name}</TableCell>
                {TYPES.map((type) => (
                  <TableCell key={type} align="right">
                    {number(r.quantities[type])}
                  </TableCell>
                ))}
              </TableRow>
            ))}
          </Table>
        </div>
        <div className="flex flex-col gap-3 md:hidden">
          {TYPES.filter((type) => lines.some((l) => l.order_type === type)).map(
            (type) => (
              <div
                key={type}
                className="flex flex-col gap-1 rounded-card border border-border-default p-4"
              >
                <span className="text-caption text-text-secondary">
                  {t.catalogue.card.orderTypes[type]}
                </span>
                {lines
                  .filter((l) => l.order_type === type)
                  .map((l) => (
                    <span
                      key={l.consumable_id}
                      className="flex justify-between text-body text-text-primary"
                    >
                      <span>{l.consumable_name}</span>
                      <span>{number(l.quantity)}</span>
                    </span>
                  ))}
              </div>
            ),
          )}
        </div>
      </>
    );
  }
  return (
    <section
      aria-label={t.catalogue.card.consumables}
      className="flex flex-col gap-4"
    >
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-h2 text-text-primary max-md:text-h3">
          {t.catalogue.card.consumables}
        </h2>
        {edits && (
          <>
            <Button className="max-md:hidden" onClick={() => setEditing(true)}>
              {t.catalogue.card.editConsumables}
            </Button>
            <button
              type="button"
              className="text-small text-accent-text md:hidden"
              onClick={() => setEditing(true)}
            >
              {t.catalogue.card.editConsumables}
            </button>
          </>
        )}
      </div>
      {body}
      {editing && (
        <ConsumablesDialog
          orgId={orgId}
          productId={productId}
          name={name}
          rows={rows}
          onClose={() => setEditing(false)}
        />
      )}
    </section>
  );
}
