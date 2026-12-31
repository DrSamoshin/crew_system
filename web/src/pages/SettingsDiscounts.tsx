import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronRight } from "lucide-react";
import { type FormEvent, useId, useState } from "react";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { Segmented } from "../components/ui/Segmented";
import { ListBlock } from "../components/ui/ListBlock";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import { fill, useLocale, useT } from "../lib/language";
import { useMoney } from "../lib/money";
import { message, refused } from "./Staff";

// The discounts of the organisation in Settings (the discounts_and_tags feature, #1113), built from
// the mock-ups "settings discounts and tags" and "settings add a discount": each discount with its
// name and its percentage or sum; with settings.edit Add, Change, Hide, Delete while no order took it,
// and Show again for a hidden one, which the server lists at the end. On a phone a row opens the
// discount, whose dialog carries Hide or Show again and Delete. Without settings.edit the list is read only. See
// docs/web/organisation.md#settings and docs/operations/discounts/directory.md.

type Discount = components["schemas"]["Discount"];
type Kind = Discount["kind"];

/** How much a discount takes off: `10%`, or a sum in the organisation's money. */
function useHowMuch() {
  const locale = useLocale();
  const money = useMoney();
  return (d: Discount) =>
    d.kind === "percent"
      ? `${new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(Number(d.value))}%`
      : money(d.value);
}

/** A value as typed: above zero with up to two decimals, a percentage up to 100. */
function valid(kind: Kind, value: string): boolean {
  const v = value.trim().replace(",", ".");
  if (!/^\d*\.?\d{0,2}$/.test(v) || !(Number(v) > 0)) {
    return false;
  }
  return kind === "amount" ? Number(v) < 1e8 : Number(v) <= 100;
}

function DiscountDialog({
  orgId,
  editing,
  onClose,
}: {
  orgId: string;
  // The discount being changed; none to add one.
  editing?: Discount;
  onClose: () => void;
}) {
  const t = useT();
  const formId = useId();
  const queryClient = useQueryClient();
  const [name, setName] = useState(editing?.name ?? "");
  const [kind, setKind] = useState<Kind>(editing?.kind ?? "percent");
  const [value, setValue] = useState(
    editing === undefined ? "" : String(Number(editing.value)),
  );
  const [deleting, setDeleting] = useState(false);
  const done = async () => {
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "discounts"],
    });
    onClose();
  };
  const save = useMutation({
    mutationFn: async (hidden?: boolean) => {
      const body = {
        name: name.trim(),
        kind,
        value: value.trim().replace(",", "."),
      };
      const { data, error, response } =
        editing === undefined
          ? await client.POST("/v1/orgs/{org_id}/discounts", {
              params: { path: { org_id: orgId } },
              body,
            })
          : await client.PUT("/v1/orgs/{org_id}/discounts/{discount_id}", {
              params: { path: { org_id: orgId, discount_id: editing.id } },
              body: { ...body, hidden: hidden ?? editing.hidden },
            });
      return data ?? refused(response, error);
    },
    onSuccess: done,
  });
  const ready = name.trim() !== "" && valid(kind, value);
  const busy = save.isPending;
  if (deleting && editing !== undefined) {
    return (
      <DeleteDiscount orgId={orgId} discount={editing} onClose={onClose} />
    );
  }
  return (
    <Modal
      title={
        editing === undefined
          ? t.discounts.newDiscount
          : t.discounts.changeDiscount
      }
      onClose={onClose}
      footer={
        <>
          {editing !== undefined && (
            // On a phone the row opens this dialog: hiding and deleting are here.
            <span className="mr-auto flex gap-2 md:hidden">
              <Button
                disabled={busy}
                onClick={() => save.mutate(!editing.hidden)}
              >
                {editing.hidden ? t.discounts.showAgain : t.discounts.hide}
              </Button>
              {!editing.used && (
                <Button
                  variant="danger"
                  disabled={busy}
                  onClick={() => setDeleting(true)}
                >
                  {t.discounts.delete}
                </Button>
              )}
            </span>
          )}
          <Button className="max-md:hidden" onClick={onClose}>
            {t.discounts.cancel}
          </Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={busy || !ready}
          >
            {editing === undefined ? t.discounts.add : t.discounts.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-5"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          save.mutate(undefined);
        }}
      >
        <Input
          label={t.discounts.name}
          value={name}
          required
          maxLength={100}
          onChange={(e) => {
            setName(e.target.value);
            save.reset();
          }}
        />
        <div className="flex flex-col gap-1">
          <span className="text-body-strong text-text-primary">
            {t.discounts.howMuch}
          </span>
          <div className="grid grid-cols-2 items-center gap-5 max-md:gap-3">
            <div className="*:w-full *:*:flex-1">
              <Segmented
                label={t.discounts.kind}
                options={[
                  { value: "percent" as const, label: t.discounts.percent },
                  { value: "amount" as const, label: t.discounts.sum },
                ]}
                value={kind}
                onChange={(k) => {
                  setKind(k);
                  save.reset();
                }}
              />
            </div>
            <div className="relative">
              <Input
                aria-label={t.discounts.value}
                inputMode="decimal"
                value={value}
                onChange={(e) => {
                  setValue(e.target.value);
                  save.reset();
                }}
              />
              {kind === "percent" && (
                <span className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-text-muted">
                  %
                </span>
              )}
            </div>
          </div>
        </div>
        {save.error !== null && (
          <Banner tone="error">{message(save.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/** The Discounts section of Settings; without settings.edit it is read only. */
export function SettingsDiscounts({
  orgId,
  edit,
}: {
  orgId: string;
  edit: boolean;
}) {
  const t = useT();
  const howMuch = useHowMuch();
  const queryClient = useQueryClient();
  const [adding, setAdding] = useState(false);
  const [changing, setChanging] = useState<Discount | null>(null);
  const [deleting, setDeleting] = useState<Discount | null>(null);
  const list = useQuery({
    queryKey: ["orgs", orgId, "discounts"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/discounts",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const hide = useMutation({
    mutationFn: async ({ d, hidden }: { d: Discount; hidden: boolean }) => {
      const { error, response } = await client.PUT(
        "/v1/orgs/{org_id}/discounts/{discount_id}",
        {
          params: { path: { org_id: orgId, discount_id: d.id } },
          body: { name: d.name, kind: d.kind, value: d.value, hidden },
        },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: ["orgs", orgId, "discounts"] }),
  });

  const link = (label: string, onClick: () => void, danger = false) => (
    <button
      type="button"
      disabled={hide.isPending}
      className={`text-small ${danger ? "text-status-danger-strong" : "text-accent-text"} hover:underline disabled:opacity-50`}
      onClick={onClick}
    >
      {label}
    </button>
  );

  let body;
  if (list.isError) {
    body = (
      <ErrorPanel
        title={t.discounts.loadFailed}
        onRetry={() => void list.refetch()}
      />
    );
  } else if (list.data === undefined) {
    body = <SkeletonRows rows={3} />;
  } else if (list.data.length === 0) {
    body = <p className="text-body text-text-secondary">{t.discounts.none}</p>;
  } else {
    body = (
      <ListBlock className="flex flex-col">
        {list.data.map((d) => (
          <li
            key={d.id}
            className="flex items-center gap-4 border-t border-border-default py-3"
          >
            <span
              className={`flex-1 text-body-strong ${d.hidden ? "text-text-muted" : "text-text-primary"}`}
            >
              {d.name}
              {d.hidden && (
                <span className="ml-2 text-caption text-text-muted">
                  {t.discounts.hidden}
                </span>
              )}
            </span>
            <span className="text-body text-text-primary md:w-48">
              {howMuch(d)}
            </span>
            {edit && (
              <>
                <span className="flex items-center gap-8 max-md:hidden">
                  {link(t.discounts.change, () => setChanging(d))}
                  {link(
                    d.hidden ? t.discounts.showAgain : t.discounts.hide,
                    () => hide.mutate({ d, hidden: !d.hidden }),
                  )}
                  {!d.used &&
                    link(t.discounts.delete, () => setDeleting(d), true)}
                </span>
                <button
                  type="button"
                  aria-label={fill(t.discounts.opens, { name: d.name })}
                  className="text-text-muted md:hidden"
                  onClick={() => setChanging(d)}
                >
                  <Icon icon={ChevronRight} />
                </button>
              </>
            )}
          </li>
        ))}
      </ListBlock>
    );
  }

  return (
    <Card
      title={t.discounts.title}
      action={
        edit ? (
          <>
            <Button className="max-md:hidden" onClick={() => setAdding(true)}>
              {t.discounts.add}
            </Button>
            <button
              type="button"
              className="text-small text-accent-text md:hidden"
              onClick={() => setAdding(true)}
            >
              {t.discounts.add}
            </button>
          </>
        ) : undefined
      }
    >
      {body}
      {hide.error !== null && (
        <Banner tone="error">{message(hide.error)}</Banner>
      )}
      {adding && (
        <DiscountDialog orgId={orgId} onClose={() => setAdding(false)} />
      )}
      {changing !== null && (
        <DiscountDialog
          orgId={orgId}
          editing={changing}
          onClose={() => setChanging(null)}
        />
      )}
      {deleting !== null && (
        <DeleteDiscount
          orgId={orgId}
          discount={deleting}
          onClose={() => setDeleting(null)}
        />
      )}
    </Card>
  );
}

/** Delete asks first; a discount an order took is refused by the server and stays. */
function DeleteDiscount({
  orgId,
  discount,
  onClose,
}: {
  orgId: string;
  discount: Discount;
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const remove = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/discounts/{discount_id}",
        { params: { path: { org_id: orgId, discount_id: discount.id } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "discounts"],
      });
      onClose();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.discounts.deleteTitle, { name: discount.name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.discounts.cancel}</Button>
          <Button
            variant="danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            {t.discounts.delete}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-body text-text-secondary">
          {t.discounts.deleteText}
        </p>
        {remove.error !== null && (
          <Banner tone="error">{message(remove.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}
