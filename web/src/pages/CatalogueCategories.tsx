import { useMutation, useQuery } from "@tanstack/react-query";
import {
  type FormEvent,
  type ReactNode,
  useEffect,
  useId,
  useState,
} from "react";
import { useNavigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { SectionHeader } from "../components/DesignFrame";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { pinnedFilters } from "../components/ui/pinned";
import { PinnedAction } from "../components/ui/PinnedAction";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { Toggle } from "../components/ui/Toggle";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { useAccess } from "../lib/queries";
import { useFieldsReload } from "./CatalogueFields";

// The tab Categories of the Catalogue (#1354), built from the mock-ups: each category with its fields and how
// many cards it has, found by name, the hidden ones behind Show only hidden. A row opens the card of the
// category, where it is changed; with org.catalog.edit one is added here. See docs/web/catalogue.md#the-categories.

type ProductCategory = components["schemas"]["ProductCategory"];

// How many fields a card of the list names on a phone.
const PHONE_FIELDS = 3;

/** The organisation's categories by name, the hidden ones last. */
export function useCategories(orgId: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "product-categories"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/product-categories",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
}

/** Adding a category takes only its name; its card opens after. */
function AddCategory({
  orgId,
  onClose,
}: {
  orgId: string;
  onClose: () => void;
}) {
  const t = useT();
  const navigate = useNavigate();
  const reload = useFieldsReload(orgId);
  const form = useId();
  const nameId = useId();
  // After the dialog has taken the focus to itself.
  useEffect(() => {
    document.getElementById(nameId)?.focus();
  }, [nameId]);
  const [name, setName] = useState("");
  const create = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/product-categories",
        { params: { path: { org_id: orgId } }, body: { name: name.trim() } },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async (created) => {
      await reload();
      void navigate(`/orgs/${orgId}/catalogue/categories/${created.id}`);
    },
  });
  return (
    <Modal
      title={t.catalogue.addCategory}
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
            large
            className="md:h-9"
            disabled={create.isPending || name.trim() === ""}
          >
            {t.catalogue.add}
          </Button>
        </>
      }
    >
      <form
        id={form}
        className="flex flex-col gap-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          create.mutate();
        }}
      >
        {create.isError && (
          <Banner tone="error">{message(create.error)}</Banner>
        )}
        <Input
          id={nameId}
          label={t.catalogue.name}
          value={name}
          required
          maxLength={100}
          onChange={(e) => {
            setName(e.target.value);
            create.reset();
          }}
        />
      </form>
    </Modal>
  );
}

export function CatalogueCategories() {
  const { orgId = "" } = useParams();
  const t = useT();
  const c = t.catalogue.categoryList;
  const locale = useLocale();
  const { language } = useLanguage();
  const navigate = useNavigate();
  const access = useAccess(orgId);
  const edits = (access.data?.rights ?? []).some(
    (r) => r.right === "org.catalog.edit",
  );
  const [{ search, hidden }, set] = useListView({ search: "", hidden: false });
  const [adding, setAdding] = useState(false);
  const categories = useCategories(orgId);
  // The table's block, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(categories.data !== undefined, block);

  const open = (category: ProductCategory) =>
    void navigate(`/orgs/${orgId}/catalogue/categories/${category.id}`);
  const fieldsOf = (category: ProductCategory) =>
    (category.fields ?? []).map((field) => field.name);
  // "Roaster, Country, Processing +3"
  const phoneFields = (category: ProductCategory) => {
    const names = fieldsOf(category);
    if (names.length === 0) {
      return c.noFields;
    }
    const more = names.length - PHONE_FIELDS;
    return `${names.slice(0, PHONE_FIELDS).join(", ")}${more > 0 ? ` +${more}` : ""}`;
  };
  const number = (n: number) => new Intl.NumberFormat(locale).format(n);

  const addButton = (phone: boolean) => (
    <Button
      variant="primary"
      {...(phone
        ? { large: true, className: "w-full" }
        : { className: "max-md:hidden" })}
      onClick={() => setAdding(true)}
    >
      {t.catalogue.addCategory}
    </Button>
  );
  const onlyHidden = (
    <Toggle
      checked={hidden}
      onChange={(on) => set({ hidden: on })}
      label={t.catalogue.showOnlyHidden}
    />
  );

  // What the toggle shows, and what the search leaves of it.
  const kept = (categories.data ?? []).filter((k) => k.hidden === hidden);
  const text = search.trim().toLowerCase();
  const found = kept.filter((k) => k.name.toLowerCase().includes(text));

  let body: ReactNode;
  if (categories.data === undefined) {
    body = categories.isError ? (
      <ErrorPanel
        title={c.loadFailed}
        onRetry={() => void categories.refetch()}
      />
    ) : (
      <SkeletonRows rows={8} />
    );
  } else if (kept.length === 0) {
    body = hidden ? (
      <EmptyState title={t.catalogue.nothingHidden} />
    ) : (
      <EmptyState
        title={t.catalogue.askForCategory}
        help={
          edits ? t.catalogue.noCategoryHelp : t.catalogue.askForCategoryHelp
        }
        {...(edits && {
          action: (
            <Button variant="primary" onClick={() => setAdding(true)}>
              {t.catalogue.addCategory}
            </Button>
          ),
        })}
      />
    );
  } else if (found.length === 0) {
    body = <EmptyState title={c.nothingFound} help={c.nothingFoundHelp} />;
  } else {
    const all = pluralText(language, kept.length, t.catalogue.find.categories);
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            opensRows
            scrolls
            onBlock={setBlock}
            columns={[
              { label: t.catalogue.name },
              { label: t.catalogue.fields.title },
              { label: c.cards, align: "right" },
            ]}
          >
            {found.map((k) => (
              <TableRow key={k.id} onOpen={() => open(k)}>
                <TableCell>
                  <RowTitle title={k.name} />
                </TableCell>
                <TableCell>{fieldsOf(k).join(", ") || "—"}</TableCell>
                <TableCell align="right">{number(k.products)}</TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul
          aria-label={t.catalogue.categories}
          className="flex flex-col gap-3 md:hidden"
        >
          {found.map((k) => (
            <li key={k.id}>
              <button
                type="button"
                aria-label={fill(t.catalogue.opens, { name: k.name })}
                onClick={() => open(k)}
                className="flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4 text-left hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-accent-default"
              >
                <span className="text-body-strong text-text-primary">
                  {k.name}
                </span>
                <span className="flex w-full items-baseline justify-between gap-3 text-caption text-text-muted">
                  <span>{phoneFields(k)}</span>
                  <span className="shrink-0">
                    {pluralText(language, k.products, t.catalogue.cards)}
                  </span>
                </span>
              </button>
            </li>
          ))}
        </ul>
        <p className="text-caption text-text-muted max-md:hidden">
          {text === ""
            ? all
            : fill(t.catalogue.shownOf, {
                shown: number(found.length),
                count: all,
              })}
        </p>
      </>
    );
  }

  return (
    <section className={edits ? "max-md:pb-20" : undefined}>
      <SectionHeader
        action={
          <div className="flex items-center gap-8">
            <div className="flex max-md:hidden">{onlyHidden}</div>
            {edits && addButton(false)}
          </div>
        }
      />
      <div className="flex flex-col gap-4">
        <div className={`flex flex-col gap-3 ${pinnedFilters}`}>
          <Input
            aria-label={c.search}
            placeholder={c.search}
            className="md:w-75"
            value={search}
            maxLength={100}
            onChange={(e) => set({ search: e.target.value })}
          />
          <div className="flex md:hidden">{onlyHidden}</div>
        </div>
        {body}
      </div>
      {edits && <PinnedAction>{addButton(true)}</PinnedAction>}
      {adding && <AddCategory orgId={orgId} onClose={() => setAdding(false)} />}
    </section>
  );
}
