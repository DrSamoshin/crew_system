import { useMutation, useQuery } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, GripVertical } from "lucide-react";
import { type FormEvent, type ReactNode, useId, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { BlocksPage } from "../components/ui/BlocksPage";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { PinnedAction } from "../components/ui/PinnedAction";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { formatFieldNumber } from "../lib/format";
import { fill, useLocale, useT } from "../lib/language";
import { backToList } from "../lib/listView";
import { useAccess } from "../lib/queries";
import { useReorder } from "../lib/reorder";
import { amountOf } from "./Catalogue";
import { quantityOf } from "./CatalogueCard";
import {
  AddFieldDialog,
  FieldDialog,
  kindOf,
  namesOf,
  useFieldsReload,
  withUnit,
} from "./CatalogueFields";

// The card of a category (the category_fields feature, #1332), built from the mock-ups: Rename in Edit, and
// Hide, or Delete while it has no products; the fields it gives its products, dragged into another order;
// its products. See docs/web/catalogue.md#a-category.

type CategoryField = components["schemas"]["CategoryField"];
type CategoryProduct = components["schemas"]["CategoryProduct"];
type ProductCategory = components["schemas"]["ProductCategory"];

/** Renames the category, with org.catalog.edit. */
function EditCategory({
  busy,
  category,
  error,
  onSave,
  onClose,
}: {
  busy: boolean;
  category: ProductCategory;
  error: Error | null;
  onSave: (name: string) => void;
  onClose: () => void;
}) {
  const t = useT();
  const form = useId();
  const [name, setName] = useState(category.name);
  return (
    <Modal
      title={t.catalogue.fields.editTitle}
      onClose={onClose}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {t.catalogue.cancel}
          </Button>
          <Button
            type="submit"
            form={form}
            variant="primary"
            disabled={busy || name.trim() === ""}
          >
            {t.catalogue.save}
          </Button>
        </>
      }
    >
      <form
        id={form}
        className="flex flex-col gap-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          onSave(name);
        }}
      >
        {error !== null && <Banner tone="error">{message(error)}</Banner>}
        <Input
          label={t.catalogue.name}
          value={name}
          required
          maxLength={100}
          onChange={(e) => setName(e.target.value)}
        />
      </form>
    </Modal>
  );
}

export function CatalogueCategory({
  packContents = false,
}: {
  // The pack_contents feature: what is inside one piece of each product.
  packContents?: boolean;
}) {
  const { orgId = "", categoryId = "" } = useParams();
  const t = useT();
  const f = t.catalogue.fields;
  const locale = useLocale();
  const navigate = useNavigate();
  const access = useAccess(orgId);
  const edits = (access.data?.rights ?? []).some(
    (r) => r.right === "org.catalog.edit",
  );
  const reload = useFieldsReload(orgId);
  const [editing, setEditing] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [adding, setAdding] = useState(false);
  const [opened, setOpened] = useState<string | null>(null);

  const path = { org_id: orgId, product_category_id: categoryId };
  const card = useQuery({
    queryKey: ["orgs", orgId, "product-categories", categoryId],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/product-categories/{product_category_id}",
        { params: { path } },
      );
      return data ?? refused(response, error);
    },
  });
  const change = useMutation({
    mutationFn: async (body: { name: string; hidden: boolean }) => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/product-categories/{product_category_id}",
        { params: { path }, body },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      setEditing(false);
      await reload();
    },
  });
  const remove = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/product-categories/{product_category_id}",
        { params: { path } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      const list = backToList(`/orgs/${orgId}/catalogue`);
      navigate(list.to, { state: list.state });
      await reload();
    },
  });
  const order = useMutation({
    mutationFn: async (ids: string[]) => {
      const { error, response } = await client.PUT(
        "/v1/orgs/{org_id}/product-categories/{product_category_id}/fields",
        { params: { path }, body: { field_ids: ids } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSettled: reload,
  });
  const listed = card.data?.fields ?? [];
  const rows = useReorder(
    listed.map((field) => field.id),
    order.mutateAsync,
  );

  const back = (
    <Link
      {...backToList(`/orgs/${orgId}/catalogue`)}
      className="inline-flex items-center gap-1 self-start text-small text-accent-text"
    >
      <Icon icon={ChevronLeft} />
      {t.catalogue.card.back}
    </Link>
  );
  if (card.isError) {
    return (
      <section className="flex flex-col gap-4">
        {back}
        <ErrorPanel title={f.loadFailed} onRetry={() => void card.refetch()} />
      </section>
    );
  }
  const data = card.data;
  if (data === undefined) {
    return (
      <section className="flex flex-col gap-4">
        {back}
        <SkeletonRows rows={8} />
      </section>
    );
  }
  const { category, products } = data;
  const fields = rows.order.flatMap(
    (id) => listed.find((field) => field.id === id) ?? [],
  );
  const error = order.error ?? (editing ? null : change.error);

  // Hide, or Delete while the category has no products, hidden ones among them.
  const hideButton = (phone: boolean) => {
    const wide = phone && { large: true, className: "flex-1" };
    if (category.hidden) {
      return (
        <Button
          {...wide}
          disabled={change.isPending}
          onClick={() => change.mutate({ name: category.name, hidden: false })}
        >
          {t.catalogue.action.show}
        </Button>
      );
    }
    return category.products === 0 ? (
      <Button {...wide} variant="danger" onClick={() => setDeleting(true)}>
        {t.catalogue.action.delete}
      </Button>
    ) : (
      <Button
        {...wide}
        disabled={change.isPending}
        onClick={() => change.mutate({ name: category.name, hidden: true })}
      >
        {t.catalogue.action.hide}
      </Button>
    );
  };
  const edit = () => {
    change.reset();
    setEditing(true);
  };

  const grip = (field: CategoryField) => (
    <button
      type="button"
      aria-label={fill(f.move, { name: field.name })}
      className="cursor-grab touch-none rounded-control p-1 text-text-muted hover:bg-bg-muted focus-visible:outline-2 focus-visible:outline-accent-default"
      {...rows.handle(field.id)}
    >
      <Icon icon={GripVertical} />
    </button>
  );
  const valuesOf = (field: CategoryField): string => {
    if (field.kind !== "number") {
      return field.options.length === 0 ? "—" : field.options.join(", ");
    }
    if (field.least === undefined || field.greatest === undefined) {
      return "—";
    }
    const least = formatFieldNumber(field.least, locale);
    const greatest = formatFieldNumber(field.greatest, locale);
    return least === greatest ? least : fill(f.span, { least, greatest });
  };
  const filled = (field: CategoryField) =>
    fill(f.filled, {
      filled: String(field.filled),
      count: String(products.length),
    });

  // The first three fields that are filled in; the category when none is.
  const lineOf = (p: CategoryProduct) =>
    p.fields.length === 0
      ? category.name
      : p.fields
          .map((x) =>
            x.number === undefined
              ? x.values.join(", ")
              : withUnit(x.number, x.unit, locale),
          )
          .join(" · ");
  const inside = (p: CategoryProduct) =>
    p.content_quantity === undefined || p.content_unit === undefined
      ? "—"
      : amountOf(p.content_quantity, p.content_unit, t, locale);
  const inStock = (p: CategoryProduct) =>
    p.on_hand === undefined
      ? "—"
      : quantityOf(p.on_hand, p.base_unit, t, locale);
  const open = (p: CategoryProduct) =>
    navigate(`/orgs/${orgId}/catalogue/${p.id}`);

  let fieldsBody: ReactNode;
  if (fields.length === 0) {
    fieldsBody = (
      <EmptyState
        title={f.none}
        help={f.noneHelp}
        {...(edits && {
          action: <Button onClick={() => setAdding(true)}>{f.add}</Button>,
        })}
      />
    );
  } else {
    fieldsBody = (
      <>
        <div className="max-md:hidden">
          <Table
            opensRows
            scrolls
            columns={[
              ...(edits ? [{ label: "" }] : []),
              { label: f.field },
              { label: f.kind },
              { label: f.values },
              { label: f.filledIn, align: "right" as const },
              { label: f.alsoIn },
            ]}
          >
            {fields.map((field) => (
              <TableRow key={field.id} onOpen={() => setOpened(field.id)}>
                {edits && <TableCell>{grip(field)}</TableCell>}
                <TableCell>
                  <RowTitle title={field.name} />
                </TableCell>
                <TableCell>{kindOf(field, t)}</TableCell>
                <TableCell>{valuesOf(field)}</TableCell>
                <TableCell align="right">{filled(field)}</TableCell>
                <TableCell>
                  {field.also_in.length === 0 ? "—" : namesOf(field.also_in)}
                </TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul
          aria-label={f.title}
          className="flex flex-col rounded-card border border-border-default px-3 md:hidden"
        >
          {fields.map((field) => (
            <li
              key={field.id}
              className="flex items-center gap-2 border-b border-border-default bg-bg-canvas last:border-b-0"
            >
              {edits && grip(field)}
              <button
                type="button"
                aria-label={fill(f.opens, { name: field.name })}
                onClick={() => setOpened(field.id)}
                className="flex min-w-0 flex-1 items-center justify-between gap-3 rounded-control py-2 text-left focus-visible:outline-2 focus-visible:outline-accent-default"
              >
                <span className="flex min-w-0 flex-col">
                  <span className="text-body-strong text-text-primary">
                    {field.name}
                  </span>
                  <span className="text-caption text-text-muted">
                    {[
                      kindOf(field, t),
                      ...(field.also_in.length === 0
                        ? []
                        : [
                            fill(f.alsoInLine, {
                              categories: namesOf(field.also_in),
                            }),
                          ]),
                    ].join(" · ")}
                  </span>
                </span>
                <span className="flex shrink-0 items-center gap-2 text-small text-text-secondary">
                  {filled(field)}
                  <Icon icon={ChevronRight} />
                </span>
              </button>
            </li>
          ))}
        </ul>
        <p className="text-caption text-text-muted md:hidden">{f.optional}</p>
      </>
    );
  }

  return (
    <BlocksPage
      className={`flex flex-col gap-6 ${edits ? "max-md:pb-24" : "max-md:pb-6"}`}
    >
      <div className="flex flex-col gap-2">
        {back}
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex flex-wrap items-center gap-3">
            <h1 className="text-h1 text-text-primary">{category.name}</h1>
            {category.hidden && (
              <Badge tone="warning">{t.catalogue.hidden}</Badge>
            )}
          </div>
          {edits && (
            <div className="flex items-center gap-3 max-md:hidden">
              {hideButton(false)}
              <Button variant="primary" onClick={edit}>
                {t.catalogue.edit}
              </Button>
            </div>
          )}
        </div>
        {category.hidden && (
          <p className="text-caption text-text-muted">{f.hiddenNote}</p>
        )}
      </div>
      {error !== null && <Banner tone="error">{message(error)}</Banner>}
      <section aria-label={f.title} className="flex flex-col gap-3">
        <div className="flex items-center justify-between gap-3">
          <div className="flex items-baseline gap-4">
            <h2 className="text-h3 text-text-primary">{f.title}</h2>
            {fields.length > 0 && (
              <span className="text-caption text-text-muted max-md:hidden">
                {edits ? f.optionalDrag : f.optional}
              </span>
            )}
          </div>
          {edits && fields.length > 0 && (
            <>
              <Button className="max-md:hidden" onClick={() => setAdding(true)}>
                {f.add}
              </Button>
              <button
                type="button"
                className="text-small text-accent-text md:hidden"
                onClick={() => setAdding(true)}
              >
                {f.add}
              </button>
            </>
          )}
        </div>
        {fieldsBody}
      </section>
      <section aria-label={f.products} className="flex flex-col gap-3">
        <div className="flex items-baseline gap-2">
          <h2 className="text-h3 text-text-primary">{f.products}</h2>
          <span className="text-caption text-text-muted">
            {new Intl.NumberFormat(locale).format(products.length)}
          </span>
        </div>
        {products.length === 0 ? (
          <EmptyState title={f.noProducts} />
        ) : (
          <>
            <div className="max-md:hidden">
              <Table
                opensRows
                scrolls
                columns={[
                  { label: f.product },
                  ...(packContents
                    ? [
                        {
                          label: t.catalogue.insideOne,
                          align: "right" as const,
                        },
                      ]
                    : []),
                  { label: t.catalogue.card.inStock, align: "right" },
                ]}
              >
                {products.map((p) => (
                  <TableRow key={p.id} onOpen={() => open(p)}>
                    <TableCell>
                      <RowTitle title={p.name} secondary={lineOf(p)} />
                    </TableCell>
                    {packContents && (
                      <TableCell align="right">{inside(p)}</TableCell>
                    )}
                    <TableCell align="right">{inStock(p)}</TableCell>
                  </TableRow>
                ))}
              </Table>
            </div>
            <ul
              aria-label={f.products}
              className="flex flex-col gap-3 md:hidden"
            >
              {products.map((p) => (
                <li key={p.id}>
                  <button
                    type="button"
                    aria-label={fill(t.catalogue.opens, { name: p.name })}
                    onClick={() => open(p)}
                    className="flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas px-4 py-3 text-left hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-accent-default"
                  >
                    <span className="flex w-full items-baseline justify-between gap-3 text-body-strong text-text-primary">
                      <span>{p.name}</span>
                      <span className="shrink-0 text-body">{inStock(p)}</span>
                    </span>
                    <span className="text-caption text-text-muted">
                      {packContents && p.content_quantity !== undefined
                        ? `${lineOf(p)} · ${inside(p)}`
                        : lineOf(p)}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          </>
        )}
      </section>
      {edits && (
        <PinnedAction>
          <div className="flex gap-3">
            {hideButton(true)}
            <Button variant="primary" large className="flex-2" onClick={edit}>
              {t.catalogue.edit}
            </Button>
          </div>
        </PinnedAction>
      )}
      {editing && (
        <EditCategory
          category={category}
          busy={change.isPending}
          error={change.error}
          onSave={(name) => change.mutate({ name, hidden: category.hidden })}
          onClose={() => {
            change.reset();
            setEditing(false);
          }}
        />
      )}
      {adding && (
        <AddFieldDialog
          orgId={orgId}
          categoryId={categoryId}
          onClose={() => setAdding(false)}
        />
      )}
      {opened !== null && (
        <FieldDialog
          key={opened}
          orgId={orgId}
          category={category}
          fieldId={opened}
          edits={edits}
          onClose={() => setOpened(null)}
        />
      )}
      {deleting && (
        <Modal
          kind="confirm"
          title={fill(t.catalogue.deleteTitle, { name: category.name })}
          onClose={() => setDeleting(false)}
          footer={
            <>
              <Button onClick={() => setDeleting(false)}>
                {t.catalogue.cancel}
              </Button>
              <Button
                variant="danger"
                disabled={remove.isPending}
                onClick={() => remove.mutate()}
              >
                {t.catalogue.action.delete}
              </Button>
            </>
          }
        >
          <div className="flex flex-col gap-3">
            <p className="text-body text-text-secondary">
              {t.catalogue.deleteText}
            </p>
            {remove.error !== null && (
              <Banner tone="error">{message(remove.error)}</Banner>
            )}
          </div>
        </Modal>
      )}
    </BlocksPage>
  );
}
