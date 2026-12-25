import { useMutation, useQueryClient } from "@tanstack/react-query";
import { MoreHorizontal } from "lucide-react";
import { type FormEvent, useEffect, useRef, useState } from "react";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { client } from "../lib/client";
import { fill, pluralText, useLanguage, useT } from "../lib/language";
import { message, refused } from "./Staff";

// The window of cost categories (the costs feature), from the mock-ups: New category, the list with
// how many costs each has, Rename, Hide, Delete for one with no costs, and hidden ones at the end
// with Show again. On a phone the actions sit under the dots. Names are shown as entered. See
// docs/web/costs.md#costs.

type CostCategory = components["schemas"]["CostCategory"];

/** A category's count of costs: `3 costs`, `1 cost`, `No costs`. */
function useCount() {
  const t = useT();
  const { language } = useLanguage();
  return (n: number) =>
    n === 0 ? t.costs.noCosts : pluralText(language, n, t.costs.costsCount);
}

/** What a row can do: rename and hide or delete a shown category, show a hidden one again. */
type Action = "rename" | "hide" | "delete" | "show";

function actionsOf(c: CostCategory): Action[] {
  if (c.hidden) {
    return ["show"];
  }
  return ["rename", c.costs === 0 ? "delete" : "hide"];
}

/** The dots of a row on a phone, opening its actions. */
function Dots({
  category,
  busy,
  onAction,
}: {
  category: CostCategory;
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
        aria-label={fill(t.costs.actionsFor, { name: category.name })}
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
              {t.costs.action[a]}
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
  busy,
  onAction,
}: {
  orgId: string;
  category: CostCategory;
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
            aria-label={fill(t.costs.renameLabel, { name: category.name })}
            className="flex-1"
            value={name}
            required
            maxLength={100}
            onChange={(e) => setName(e.target.value)}
          />
          <Button onClick={() => setRenaming(false)}>{t.costs.cancel}</Button>
          <Button type="submit" variant="primary" disabled={busy}>
            {t.costs.save}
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
          {category.name}
        </span>
        <span className="text-caption text-text-muted md:hidden">
          {category.hidden
            ? `${t.costs.hidden} · ${count(category.costs)}`
            : count(category.costs)}
        </span>
      </span>
      <span className="flex shrink-0 items-center gap-8 max-md:hidden">
        <span className="w-16 text-right text-caption text-text-muted">
          {count(category.costs)}
        </span>
        {category.hidden ? (
          <button
            type="button"
            disabled={busy}
            className={link}
            onClick={() => act("show")}
          >
            {t.costs.action.show}
          </button>
        ) : (
          <>
            <button
              type="button"
              disabled={busy}
              className={link}
              onClick={() => act("rename")}
            >
              {t.costs.action.rename}
            </button>
            {category.costs === 0 ? (
              <button
                type="button"
                disabled={busy}
                className="w-14 text-right text-body text-status-missed-text hover:underline disabled:opacity-50"
                onClick={() => act("delete")}
              >
                {t.costs.action.delete}
              </button>
            ) : (
              <button
                type="button"
                disabled={busy}
                className={`w-14 text-right ${link}`}
                onClick={() => act("hide")}
              >
                {t.costs.action.hide}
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
 * The window of the organisation's cost categories, with org.costs.edit. A change reloads the list
 * and the costs, whose rows show the categories' names.
 */
export function CategoriesWindow({
  orgId,
  categories,
  onClose,
}: {
  orgId: string;
  categories: CostCategory[];
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const [name, setName] = useState("");
  const reload = async () => {
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "cost-categories"],
    });
    await queryClient.invalidateQueries({ queryKey: ["orgs", orgId, "costs"] });
  };
  const create = useMutation({
    mutationFn: async (n: string) => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/cost-categories",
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
      category: CostCategory;
      action: Action;
      newName?: string;
    }) => {
      const path = { org_id: orgId, category_id: category.id };
      if (action === "delete") {
        const { error, response } = await client.DELETE(
          "/v1/orgs/{org_id}/cost-categories/{category_id}",
          { params: { path } },
        );
        if (!response.ok) {
          refused(response, error);
        }
        return;
      }
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/cost-categories/{category_id}",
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
  const [deleting, setDeleting] = useState<CostCategory | null>(null);
  const shown = categories.filter((c) => !c.hidden);
  const hidden = categories.filter((c) => c.hidden);
  const row = (c: CostCategory) => (
    <Row
      key={c.id}
      orgId={orgId}
      category={c}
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
    <Modal title={t.costs.categoriesTitle} onClose={onClose}>
      <div className="flex flex-col gap-4">
        <form
          className="flex items-end gap-3"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            create.mutate(name);
          }}
        >
          <Input
            label={t.costs.newCategory}
            placeholder={t.costs.newCategoryExample}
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
            {t.costs.add}
          </Button>
        </form>
        {error !== null && <Banner tone="error">{message(error)}</Banner>}
        <ul aria-label={t.costs.categoriesTitle} className="flex flex-col">
          {shown.map(row)}
        </ul>
        {hidden.length > 0 && (
          <section className="flex flex-col max-md:-mt-4">
            <h3 className="text-caption font-semibold tracking-wide text-text-muted uppercase max-md:hidden">
              {t.costs.hiddenHeading}
            </h3>
            <ul aria-label={t.costs.hiddenHeading} className="flex flex-col">
              {hidden.map(row)}
            </ul>
          </section>
        )}
        <p className="text-caption text-text-muted max-md:hidden">
          {t.costs.hiddenNote}
        </p>
        <p className="text-caption text-text-muted md:hidden">
          {t.costs.underTheDots}
        </p>
      </div>
      {deleting !== null && (
        <Modal
          kind="confirm"
          title={fill(t.costs.deleteTitle, { name: deleting.name })}
          onClose={() => setDeleting(null)}
          footer={
            <>
              <Button onClick={() => setDeleting(null)}>
                {t.costs.cancel}
              </Button>
              <Button
                variant="danger"
                disabled={change.isPending}
                onClick={() => {
                  change.mutate({ category: deleting, action: "delete" });
                  setDeleting(null);
                }}
              >
                {t.costs.action.delete}
              </Button>
            </>
          }
        >
          <p className="text-body text-text-secondary">{t.costs.deleteText}</p>
        </Modal>
      )}
    </Modal>
  );
}
