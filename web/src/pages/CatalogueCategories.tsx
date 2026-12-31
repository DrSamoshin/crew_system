import { useMutation, useQueryClient } from "@tanstack/react-query";
import { MoreHorizontal } from "lucide-react";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { Link } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { client } from "../lib/client";
import { fill, pluralText, useLanguage, useT } from "../lib/language";
import { message, refused } from "./Staff";

// The window of the catalogue's categories (the catalogue feature), as costs have it
// (CostCategories): New category, the list with how many cards each has, Rename, Hide, Delete for one
// with no cards, and hidden ones at the end with Show again. On a phone the actions sit under the
// dots. Names are shown as entered. See docs/web/catalogue.md#the-list.

type ProductCategory = components["schemas"]["ProductCategory"];

/** A category's count of cards: `3 cards`, `1 card`, `No cards`. */
function useCount() {
  const t = useT();
  const { language } = useLanguage();
  return (n: number) =>
    n === 0 ? t.catalogue.noCards : pluralText(language, n, t.catalogue.cards);
}

/** What a row can do: rename and hide or delete a shown category, show a hidden one again. */
type Action = "rename" | "hide" | "delete" | "show";

function actionsOf(c: ProductCategory): Action[] {
  if (c.hidden) {
    return ["show"];
  }
  return ["rename", c.products === 0 ? "delete" : "hide"];
}

/** The dots of a row on a phone, opening its actions. */
function Dots({
  category,
  busy,
  onAction,
}: {
  category: ProductCategory;
  busy: boolean;
  onAction: (a: Action) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) {
      return;
    }
    const close = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);
  return (
    <div ref={box} className="relative md:hidden">
      <button
        type="button"
        aria-label={fill(t.catalogue.actionsFor, { name: category.name })}
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="rounded-control p-1.5 text-text-secondary hover:bg-bg-muted"
      >
        <Icon icon={MoreHorizontal} />
      </button>
      {open && (
        <div className="absolute top-9 right-0 z-30 w-44 rounded-small-card border border-border-default bg-bg-canvas py-1 shadow-lg">
          {actionsOf(category).map((a) => (
            <button
              key={a}
              type="button"
              disabled={busy}
              className={`w-full px-3 py-2 text-left text-body hover:bg-bg-subtle ${
                a === "delete" ? "text-status-missed-text" : "text-text-primary"
              }`}
              onClick={() => {
                setOpen(false);
                onAction(a);
              }}
            >
              {t.catalogue.action[a]}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

function Row({
  orgId,
  category,
  card,
  busy,
  onAction,
}: {
  orgId: string;
  category: ProductCategory;
  card: boolean;
  busy: boolean;
  onAction: (a: Action, name?: string) => void;
}) {
  const t = useT();
  const count = useCount();
  const [renaming, setRenaming] = useState(false);
  const [name, setName] = useState(category.name);
  const act = (a: Action) => {
    if (a === "rename") {
      setName(category.name);
      setRenaming(true);
    } else {
      onAction(a);
    }
  };
  if (renaming) {
    return (
      <li className="border-b border-border-default py-3">
        <form
          className="flex items-end gap-2"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            onAction("rename", name);
            setRenaming(false);
          }}
        >
          <Input
            id={`${orgId}-${category.id}-name`}
            aria-label={fill(t.catalogue.renameLabel, { name: category.name })}
            className="flex-1"
            value={name}
            required
            maxLength={100}
            onChange={(e) => setName(e.target.value)}
          />
          <Button onClick={() => setRenaming(false)}>
            {t.catalogue.cancel}
          </Button>
          <Button type="submit" variant="primary" disabled={busy}>
            {t.catalogue.save}
          </Button>
        </form>
      </li>
    );
  }
  const link = "text-body text-accent-text hover:underline disabled:opacity-50";
  return (
    <li className="flex items-center justify-between gap-3 border-b border-border-default py-3">
      <span className="flex min-w-0 flex-col md:flex-row md:items-baseline md:gap-3">
        <span
          className={`truncate text-body ${category.hidden ? "text-text-muted" : "text-text-primary"}`}
        >
          {card ? (
            <Link
              to={`/orgs/${orgId}/catalogue/categories/${category.id}`}
              className={`rounded-control hover:underline focus-visible:outline-2 focus-visible:outline-accent-default ${category.hidden ? "" : "text-accent-text"}`}
            >
              {category.name}
            </Link>
          ) : (
            category.name
          )}
        </span>
        <span className="text-caption text-text-muted md:hidden">
          {category.hidden
            ? `${t.catalogue.hidden} · ${count(category.products)}`
            : count(category.products)}
        </span>
      </span>
      <span className="flex shrink-0 items-center gap-8 max-md:hidden">
        <span className="w-16 text-right text-caption text-text-muted">
          {count(category.products)}
        </span>
        {category.hidden ? (
          <button
            type="button"
            disabled={busy}
            className={link}
            onClick={() => act("show")}
          >
            {t.catalogue.action.show}
          </button>
        ) : (
          <>
            <button
              type="button"
              disabled={busy}
              className={link}
              onClick={() => act("rename")}
            >
              {t.catalogue.action.rename}
            </button>
            {category.products === 0 ? (
              <button
                type="button"
                disabled={busy}
                className="w-14 text-right text-body text-status-missed-text hover:underline disabled:opacity-50"
                onClick={() => act("delete")}
              >
                {t.catalogue.action.delete}
              </button>
            ) : (
              <button
                type="button"
                disabled={busy}
                className={`w-14 text-right ${link}`}
                onClick={() => act("hide")}
              >
                {t.catalogue.action.hide}
              </button>
            )}
          </>
        )}
      </span>
      <Dots category={category} busy={busy} onAction={act} />
    </li>
  );
}

/**
 * The window of the catalogue's categories, with org.catalog.edit. A change reloads the categories
 * and the cards, whose rows show the categories' names.
 */
export function CatalogueCategories({
  orgId,
  categories,
  cards = false,
  onClose,
}: {
  orgId: string;
  categories: ProductCategory[];
  // The category_fields feature: a name opens the card of the category (#1332).
  cards?: boolean;
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const [name, setName] = useState("");
  const reload = async () => {
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "product-categories"],
    });
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "products"],
    });
  };
  const create = useMutation({
    mutationFn: async (n: string) => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/product-categories",
        { params: { path: { org_id: orgId } }, body: { name: n } },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      setName("");
      await reload();
    },
  });
  const change = useMutation({
    mutationFn: async ({
      category,
      action,
      newName,
    }: {
      category: ProductCategory;
      action: Action;
      newName?: string;
    }) => {
      const path = { org_id: orgId, product_category_id: category.id };
      if (action === "delete") {
        const { error, response } = await client.DELETE(
          "/v1/orgs/{org_id}/product-categories/{product_category_id}",
          { params: { path } },
        );
        if (!response.ok) {
          refused(response, error);
        }
        return;
      }
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/product-categories/{product_category_id}",
        {
          params: { path },
          body: {
            name:
              action === "rename" ? (newName ?? category.name) : category.name,
            hidden:
              action === "hide"
                ? true
                : action === "show"
                  ? false
                  : category.hidden,
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSettled: reload,
  });
  // Deleting is confirmed: a destructive action says what goes (docs/web/design.md, Patterns).
  const [deleting, setDeleting] = useState<ProductCategory | null>(null);
  const shown = categories.filter((c) => !c.hidden);
  const hidden = categories.filter((c) => c.hidden);
  const row = (c: ProductCategory) => (
    <Row
      key={c.id}
      orgId={orgId}
      category={c}
      card={cards}
      busy={change.isPending}
      onAction={(action, newName) =>
        action === "delete"
          ? setDeleting(c)
          : change.mutate({ category: c, action, newName })
      }
    />
  );
  const error = create.error ?? change.error;
  return (
    <Modal title={t.catalogue.categoriesTitle} onClose={onClose}>
      <div className="flex flex-col gap-4">
        <form
          className="flex items-end gap-3"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            create.mutate(name);
          }}
        >
          <Input
            label={t.catalogue.newCategory}
            placeholder={t.catalogue.newCategoryExample}
            className="flex-1"
            value={name}
            required
            maxLength={100}
            onChange={(e) => {
              setName(e.target.value);
              create.reset();
            }}
          />
          <Button type="submit" variant="primary" disabled={create.isPending}>
            {t.catalogue.add}
          </Button>
        </form>
        {error !== null && <Banner tone="error">{message(error)}</Banner>}
        <ul aria-label={t.catalogue.categoriesTitle} className="flex flex-col">
          {shown.map(row)}
        </ul>
        {hidden.length > 0 && (
          <section className="flex flex-col max-md:-mt-4">
            <h3 className="text-caption font-semibold tracking-wide text-text-muted uppercase max-md:hidden">
              {t.catalogue.hiddenHeading}
            </h3>
            <ul
              aria-label={t.catalogue.hiddenHeading}
              className="flex flex-col"
            >
              {hidden.map(row)}
            </ul>
          </section>
        )}
        <p className="text-caption text-text-muted max-md:hidden">
          {t.catalogue.hiddenNote}
        </p>
        <p className="text-caption text-text-muted md:hidden">
          {t.catalogue.underTheDots}
        </p>
      </div>
      {deleting !== null && (
        <Modal
          kind="confirm"
          title={fill(t.catalogue.deleteTitle, { name: deleting.name })}
          onClose={() => setDeleting(null)}
          footer={
            <>
              <Button onClick={() => setDeleting(null)}>
                {t.catalogue.cancel}
              </Button>
              <Button
                variant="danger"
                disabled={change.isPending}
                onClick={() => {
                  change.mutate({ category: deleting, action: "delete" });
                  setDeleting(null);
                }}
              >
                {t.catalogue.action.delete}
              </Button>
            </>
          }
        >
          <p className="text-body text-text-secondary">
            {t.catalogue.deleteText}
          </p>
        </Modal>
      )}
    </Modal>
  );
}
