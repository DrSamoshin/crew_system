import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useId, useState } from "react";

import type { components } from "../api/schema";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { Segmented } from "../components/ui/Segmented";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import { codeOf, message, refused } from "../lib/errors";
import { formatFieldNumber } from "../lib/format";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";

// The windows of the fields a category gives its products (the category_fields feature, #1332): Add a field,
// and a field with its values, where every change is saved at once. See docs/web/catalogue.md#a-category and
// docs/operations/catalog/product-fields.md.

type Kind = components["schemas"]["ProductFieldKind"];
type Option = components["schemas"]["ProductFieldOption"];
export type CategoryRef = components["schemas"]["CategoryRef"];

/** What a field holds: "One value", "Several values", "Number, m". */
export function kindOf(
  field: { kind: Kind; unit?: string },
  t: Dictionary,
): string {
  return field.kind === "number" && field.unit !== undefined
    ? fill(t.catalogue.fields.numberIn, { unit: field.unit })
    : t.catalogue.fields.kinds[field.kind];
}

export const namesOf = (list: readonly CategoryRef[]) =>
  list.map((c) => c.name).join(", ");

/** Everything the fields are shown in: the cards of categories, the fields and the cards of products. */
export function useFieldsReload(orgId: string) {
  const queryClient = useQueryClient();
  return () =>
    Promise.all(
      ["product-categories", "product-fields", "products"].map((what) =>
        queryClient.invalidateQueries({ queryKey: ["orgs", orgId, what] }),
      ),
    );
}

const link =
  "rounded-control text-small text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-accent-default disabled:opacity-50";
const danger =
  "rounded-control text-small text-status-missed-text hover:underline focus-visible:outline-2 focus-visible:outline-accent-default disabled:opacity-50";

/** Throws what a write was refused with; it answers nothing to ask about. */
function saved(response: Response, error: unknown): undefined {
  if (!response.ok) {
    refused(response, error);
  }
}

async function deleteField(orgId: string, fieldId: string) {
  const { error, response } = await client.DELETE(
    "/v1/orgs/{org_id}/product-fields/{product_field_id}",
    { params: { path: { org_id: orgId, product_field_id: fieldId } } },
  );
  saved(response, error);
}

/** A question before something goes: what is said, and the button that does it. */
function Confirm({
  title,
  confirm,
  tone = "danger",
  busy,
  onConfirm,
  onClose,
  children,
}: {
  title: string;
  confirm: string;
  tone?: "danger" | "primary";
  busy: boolean;
  onConfirm: () => void;
  onClose: () => void;
  children: ReactNode;
}) {
  const t = useT();
  return (
    <Modal
      kind="confirm"
      title={title}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.catalogue.cancel}</Button>
          <Button variant={tone} disabled={busy} onClick={onConfirm}>
            {confirm}
          </Button>
        </>
      }
    >
      <p className="text-body text-text-secondary">{children}</p>
    </Modal>
  );
}

/** Asks before a field is deleted, naming every category that has it. */
function DeleteField({
  field,
  busy,
  onConfirm,
  onClose,
}: {
  field: { name: string; categories: readonly CategoryRef[] };
  busy: boolean;
  onConfirm: () => void;
  onClose: () => void;
}) {
  const f = useT().catalogue.fields;
  return (
    <Confirm
      title={fill(f.deleteTitle, { name: field.name })}
      confirm={f.delete}
      busy={busy}
      onConfirm={onConfirm}
      onClose={onClose}
    >
      {field.categories.length === 0
        ? f.deleteNowhere
        : fill(f.deleteText, { categories: namesOf(field.categories) })}
    </Confirm>
  );
}

/** Add a field to a category, with org.catalog.edit: one the organisation has, or a new one. */
export function AddFieldDialog({
  orgId,
  categoryId,
  onClose,
}: {
  orgId: string;
  categoryId: string;
  onClose: () => void;
}) {
  const t = useT();
  const f = t.catalogue.fields;
  const form = useId();
  const reload = useFieldsReload(orgId);
  const [name, setName] = useState("");
  const [kind, setKind] = useState<Kind>("one");
  const [unit, setUnit] = useState("");
  const [deleting, setDeleting] = useState<string | null>(null);
  const fields = useQuery({
    queryKey: ["orgs", orgId, "product-fields"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/product-fields",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const add = useMutation({
    mutationFn: async (fieldId: string) => {
      const { error, response } = await client.PUT(
        "/v1/orgs/{org_id}/product-categories/{product_category_id}/fields/{product_field_id}",
        {
          params: {
            path: {
              org_id: orgId,
              product_category_id: categoryId,
              product_field_id: fieldId,
            },
          },
        },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSettled: reload,
  });
  const remove = useMutation({
    mutationFn: (fieldId: string) => deleteField(orgId, fieldId),
    onSettled: async () => {
      setDeleting(null);
      await reload();
    },
  });
  const create = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/product-fields",
        {
          params: { path: { org_id: orgId } },
          body: {
            name,
            kind,
            category_id: categoryId,
            ...(kind === "number" && unit.trim() !== "" && { unit }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      onClose();
      await reload();
    },
  });
  const others = (fields.data ?? []).filter(
    (field) => !field.categories.some((c) => c.id === categoryId),
  );
  const asked = others.find((field) => field.id === deleting);
  const busy = add.isPending || remove.isPending;
  const error = create.error ?? add.error ?? remove.error;
  const close = asked === undefined ? onClose : () => setDeleting(null);
  return (
    <Modal
      title={f.add}
      onClose={close}
      footer={
        <>
          <Button className="max-md:hidden" onClick={onClose}>
            {t.catalogue.cancel}
          </Button>
          <Button
            type="submit"
            form={form}
            variant="primary"
            disabled={create.isPending || name.trim() === ""}
          >
            {t.catalogue.add}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-6">
        {error !== null && <Banner tone="error">{message(error)}</Banner>}
        {fields.isError && (
          <ErrorPanel
            title={f.fieldFailed}
            onRetry={() => void fields.refetch()}
          />
        )}
        {fields.isPending && <SkeletonRows rows={2} />}
        {others.length > 0 && (
          <section className="flex flex-col gap-2">
            <h3 className="text-body-strong text-text-primary">{f.existing}</h3>
            <ul
              aria-label={f.existing}
              className="flex flex-col rounded-card border border-border-default px-4"
            >
              {others.map((field) => (
                <li
                  key={field.id}
                  className="flex items-center justify-between gap-3 border-b border-border-default py-2 last:border-b-0"
                >
                  <span className="flex min-w-0 flex-col">
                    <span className="text-body-strong text-text-primary">
                      {field.name}
                    </span>
                    <span className="text-caption text-text-muted">
                      {`${kindOf(field, t)} · ${field.categories.length === 0 ? f.inNoCategory : namesOf(field.categories)}`}
                    </span>
                  </span>
                  <span className="flex shrink-0 items-center gap-4">
                    {field.categories.length === 0 && field.products === 0 && (
                      <button
                        type="button"
                        aria-label={fill(f.deleteExisting, {
                          name: field.name,
                        })}
                        disabled={busy}
                        className={danger}
                        onClick={() => setDeleting(field.id)}
                      >
                        {f.delete}
                      </button>
                    )}
                    <button
                      type="button"
                      aria-label={fill(f.addExisting, { name: field.name })}
                      disabled={busy}
                      className={link}
                      onClick={() => {
                        create.reset();
                        remove.reset();
                        add.mutate(field.id);
                      }}
                    >
                      {t.catalogue.add}
                    </button>
                  </span>
                </li>
              ))}
            </ul>
          </section>
        )}
        <form
          id={form}
          className="flex flex-col gap-4"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            add.reset();
            remove.reset();
            create.mutate();
          }}
        >
          {others.length > 0 && (
            <h3 className="text-body-strong text-text-primary">{f.orNew}</h3>
          )}
          <Input
            label={f.name}
            value={name}
            required
            maxLength={100}
            onChange={(e) => {
              setName(e.target.value);
              create.reset();
            }}
          />
          <div className="flex flex-col gap-1">
            <span className="text-body-strong text-text-primary">{f.kind}</span>
            <div className="*:w-full *:*:flex-1">
              <Segmented
                label={f.kind}
                options={(["one", "many", "number"] as const).map((k) => ({
                  value: k,
                  label: f.kinds[k],
                }))}
                value={kind}
                onChange={setKind}
              />
            </div>
            <p className="text-caption text-text-muted">{f.kindFixed}</p>
          </div>
          {kind === "number" && (
            <Input
              label={f.unit}
              hint={f.unitHelp}
              value={unit}
              maxLength={20}
              onChange={(e) => setUnit(e.target.value)}
            />
          )}
        </form>
      </div>
      {asked !== undefined && (
        <DeleteField
          field={asked}
          busy={remove.isPending}
          onConfirm={() => {
            create.reset();
            add.reset();
            remove.mutate(asked.id);
          }}
          onClose={close}
        />
      )}
    </Modal>
  );
}

/** A name typed in place of a line, with Cancel and Save. */
function NameForm({
  label,
  start = "",
  busy,
  save,
  onSave,
  onCancel,
}: {
  label: string;
  start?: string;
  busy: boolean;
  save: string;
  onSave: (name: string) => void;
  onCancel: () => void;
}) {
  const t = useT();
  const [name, setName] = useState(start);
  return (
    <form
      className="flex items-end gap-2"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        onSave(name);
      }}
    >
      <Input
        aria-label={label}
        placeholder={label}
        className="min-w-0 flex-1"
        value={name}
        required
        autoFocus
        maxLength={100}
        onChange={(e) => setName(e.target.value)}
      />
      <Button onClick={onCancel}>{t.catalogue.cancel}</Button>
      <Button
        type="submit"
        variant="primary"
        disabled={busy || name.trim() === ""}
      >
        {save}
      </Button>
    </form>
  );
}

/** What the window asks before it does it. */
type Asking =
  | { what: "takeOff" }
  | { what: "deleteField" }
  | { what: "deleteValue"; option: Option }
  | {
      what: "becomes";
      option: Option;
      name: string;
      other: string;
      products: number;
    };

/** The window of a field, opened from the card of a category. Without `edits` it is only read. */
export function FieldDialog({
  orgId,
  category,
  fieldId,
  edits,
  onClose,
}: {
  orgId: string;
  category: CategoryRef;
  fieldId: string;
  edits: boolean;
  onClose: () => void;
}) {
  const t = useT();
  const f = t.catalogue.fields;
  const locale = useLocale();
  const { language } = useLanguage();
  const reload = useFieldsReload(orgId);
  const [asking, setAsking] = useState<Asking | null>(null);
  // What is typed now: a new name of the "field", a "new" value, or a new name of a value by its id.
  const [typing, setTyping] = useState<string | null>(null);
  const path = { org_id: orgId, product_field_id: fieldId };
  const read = async () => {
    const { data, error, response } = await client.GET(
      "/v1/orgs/{org_id}/product-fields/{product_field_id}",
      { params: { path } },
    );
    return data ?? refused(response, error);
  };
  const field = useQuery({
    queryKey: ["orgs", orgId, "product-fields", fieldId],
    queryFn: read,
  });
  // What takes the field from the category closes the window: there is nothing left to read.
  const leave = useMutation({
    mutationFn: (write: () => Promise<unknown>) => write(),
    onSuccess: async () => {
      onClose();
      await reload();
    },
    onError: async () => {
      setAsking(null);
      await reload();
    },
  });
  // Every change is saved at once, one at a time. One that has to be asked about first answers the question.
  const change = useMutation({
    mutationFn: (write: () => Promise<Asking | undefined>) => write(),
    // What an earlier try was refused with says nothing of this one.
    onMutate: () => leave.reset(),
    onSuccess: (question) => {
      setAsking(question ?? null);
      if (question === undefined) {
        setTyping(null);
      }
    },
    onError: () => setAsking(null),
    onSettled: reload,
  });
  const renameField = async (name: string) => {
    const { error, response } = await client.PUT(
      "/v1/orgs/{org_id}/product-fields/{product_field_id}",
      { params: { path }, body: { name } },
    );
    return saved(response, error);
  };
  const enter = async (name: string) => {
    const { error, response } = await client.POST(
      "/v1/orgs/{org_id}/product-fields/{product_field_id}/options",
      { params: { path }, body: { name } },
    );
    return saved(response, error);
  };
  // A name another value has is refused with that value and how many products would change: it is asked
  // about, and sent again with `merge` only when that is meant.
  const rename = async (
    option: Option,
    name: string,
    merge: boolean,
  ): Promise<Asking | undefined> => {
    const { error, response } = await client.PUT(
      "/v1/orgs/{org_id}/product-fields/{product_field_id}/options/{product_field_option_id}",
      {
        params: { path: { ...path, product_field_option_id: option.id } },
        body: { name, merge },
      },
    );
    const coded = codeOf(error);
    if (coded?.code === "product_field_option_exists") {
      return {
        what: "becomes",
        option,
        name,
        other: String(coded.params.name),
        products: Number(coded.params.products),
      };
    }
    return saved(response, error);
  };
  const removeOption = async (option: Option) => {
    const { error, response } = await client.DELETE(
      "/v1/orgs/{org_id}/product-fields/{product_field_id}/options/{product_field_option_id}",
      { params: { path: { ...path, product_field_option_id: option.id } } },
    );
    return saved(response, error);
  };
  // How many products have the value is read anew: one given to a product while the window is open is asked
  // about, and one that nobody has is deleted at once. One already gone needs nothing.
  const askToRemove = async (id: string): Promise<Asking | undefined> => {
    const option = (await read()).options.find((o) => o.id === id);
    if (option === undefined) {
      return undefined;
    }
    return option.products === 0
      ? removeOption(option)
      : { what: "deleteValue", option };
  };
  const takeOff = async () => {
    const { error, response } = await client.DELETE(
      "/v1/orgs/{org_id}/product-categories/{product_category_id}/fields/{product_field_id}",
      { params: { path: { ...path, product_category_id: category.id } } },
    );
    if (!response.ok) {
      refused(response, error);
    }
  };
  const data = field.data;
  const busy = change.isPending || leave.isPending;
  const error = leave.error ?? change.error;
  const cancelAsking = () => setAsking(null);

  let body: ReactNode;
  if (field.isError) {
    body = (
      <ErrorPanel title={f.fieldFailed} onRetry={() => void field.refetch()} />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={4} />;
  } else if (data.field.kind === "number") {
    body =
      data.least === undefined || data.greatest === undefined ? (
        <p className="text-small text-text-secondary">{f.noNumbers}</p>
      ) : (
        <dl className="flex flex-col rounded-card border border-border-default px-4">
          {(
            [
              [f.least, data.least],
              [f.greatest, data.greatest],
            ] as const
          ).map(([label, number]) => (
            <div
              key={label}
              className="flex items-center justify-between gap-3 border-b border-border-default py-3 text-body last:border-b-0"
            >
              <dt className="text-text-primary">{label}</dt>
              <dd className="text-text-secondary tabular-nums">
                {withUnit(number, data.field.unit, locale)}
              </dd>
            </div>
          ))}
        </dl>
      );
  } else {
    body = (
      <section className="flex flex-col gap-2">
        <div className="flex items-center justify-between gap-3">
          <h3 className="text-body-strong text-text-primary">{f.values}</h3>
          {edits && typing !== "new" && (
            <button
              type="button"
              className={link}
              disabled={busy}
              onClick={() => {
                change.reset();
                setTyping("new");
              }}
            >
              {f.addValue}
            </button>
          )}
        </div>
        {typing === "new" && (
          <NameForm
            label={f.newValue}
            save={t.catalogue.add}
            busy={busy}
            onSave={(name) => change.mutate(() => enter(name))}
            onCancel={() => setTyping(null)}
          />
        )}
        {data.options.length === 0 ? (
          <p className="text-small text-text-secondary">{f.noValues}</p>
        ) : (
          <ul
            aria-label={f.values}
            className="flex flex-col rounded-card border border-border-default px-4"
          >
            {data.options.map((option) => (
              <li
                key={option.id}
                className="border-b border-border-default py-3 last:border-b-0"
              >
                {typing === option.id ? (
                  <NameForm
                    label={fill(f.renameValueTo, { name: option.name })}
                    start={option.name}
                    save={t.catalogue.save}
                    busy={busy}
                    onSave={(name) =>
                      change.mutate(() => rename(option, name, false))
                    }
                    onCancel={() => setTyping(null)}
                  />
                ) : (
                  <span className="flex items-center gap-3">
                    <span className="w-26 min-w-0 text-body break-words text-text-primary">
                      {option.name}
                    </span>
                    <span className="flex-1 text-caption text-text-muted">
                      {option.products === 0
                        ? f.nobody
                        : pluralText(language, option.products, f.have)}
                    </span>
                    {edits && (
                      <button
                        type="button"
                        aria-label={fill(f.deleteValue, { name: option.name })}
                        className={danger}
                        disabled={busy}
                        onClick={() =>
                          change.mutate(() => askToRemove(option.id))
                        }
                      >
                        {f.delete}
                      </button>
                    )}
                    {edits && (
                      <button
                        type="button"
                        aria-label={fill(f.renameValue, { name: option.name })}
                        className={link}
                        disabled={busy}
                        onClick={() => {
                          change.reset();
                          setTyping(option.id);
                        }}
                      >
                        {f.rename}
                      </button>
                    )}
                  </span>
                )}
              </li>
            ))}
          </ul>
        )}
        {edits && data.options.length > 0 && (
          <p className="text-caption text-text-muted">{f.becomesNote}</p>
        )}
      </section>
    );
  }

  return (
    <Modal
      title={
        <span className="inline-flex items-baseline gap-4">
          <span>{data?.field.name ?? f.field}</span>
          {edits && data !== undefined && typing !== "field" && (
            <button
              type="button"
              className={link}
              disabled={busy}
              onClick={() => {
                change.reset();
                setTyping("field");
              }}
            >
              {f.rename}
            </button>
          )}
        </span>
      }
      onClose={asking === null ? onClose : cancelAsking}
      footer={
        <>
          {edits && data !== undefined && (
            <span className="flex items-center gap-6 max-md:justify-center md:mr-auto">
              <button
                type="button"
                className={danger}
                disabled={busy}
                onClick={() => setAsking({ what: "takeOff" })}
              >
                {fill(f.takeOff, { category: category.name })}
              </button>
              {data.field.products === 0 && (
                <button
                  type="button"
                  className={danger}
                  disabled={busy}
                  onClick={() => setAsking({ what: "deleteField" })}
                >
                  {f.delete}
                </button>
              )}
            </span>
          )}
          <Button variant="primary" onClick={onClose}>
            {f.done}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        {data !== undefined && typing === "field" && (
          <NameForm
            label={f.newName}
            start={data.field.name}
            save={t.catalogue.save}
            busy={busy}
            onSave={(name) => change.mutate(() => renameField(name))}
            onCancel={() => setTyping(null)}
          />
        )}
        {error !== null && <Banner tone="error">{message(error)}</Banner>}
        {data !== undefined && (
          <p className="text-small text-text-secondary">
            {`${kindOf(data.field, t)} · ${namesOf(data.field.categories)}`}
          </p>
        )}
        {body}
      </div>
      {asking?.what === "takeOff" && data !== undefined && (
        <Confirm
          title={fill(f.takeOffTitle, {
            name: data.field.name,
            category: category.name,
          })}
          confirm={f.takeOffConfirm}
          busy={busy}
          onConfirm={() => leave.mutate(takeOff)}
          onClose={cancelAsking}
        >
          {f.takeOffText}
        </Confirm>
      )}
      {asking?.what === "deleteField" && data !== undefined && (
        <DeleteField
          field={data.field}
          busy={busy}
          onConfirm={() => leave.mutate(() => deleteField(orgId, fieldId))}
          onClose={cancelAsking}
        />
      )}
      {asking?.what === "deleteValue" && data !== undefined && (
        <Confirm
          title={fill(f.deleteTitle, { name: asking.option.name })}
          confirm={f.delete}
          busy={busy}
          onConfirm={() => change.mutate(() => removeOption(asking.option))}
          onClose={cancelAsking}
        >
          {fill(
            pluralText(
              language,
              asking.option.products,
              f.deleteValueText[data.field.kind === "many" ? "many" : "one"],
            ),
            { name: asking.option.name, field: data.field.name },
          )}
        </Confirm>
      )}
      {asking?.what === "becomes" && (
        <Confirm
          title={fill(f.becomesTitle, {
            name: asking.option.name,
            other: asking.other,
          })}
          confirm={f.becomesConfirm}
          tone="primary"
          busy={busy}
          onConfirm={() =>
            change.mutate(() => rename(asking.option, asking.name, true))
          }
          onClose={cancelAsking}
        >
          {asking.products === 0
            ? f.becomesNobody
            : fill(pluralText(language, asking.products, f.becomes), {
                other: asking.other,
              })}
        </Confirm>
      )}
    </Modal>
  );
}

/** A number of a field with its unit: `1900 m`. */
export function withUnit(
  number: string,
  unit: string | undefined,
  locale: string,
): string {
  const n = formatFieldNumber(number, locale);
  return unit === undefined ? n : `${n} ${unit}`;
}
