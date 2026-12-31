import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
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
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { pinnedFilters } from "../components/ui/pinned";
import { Segmented } from "../components/ui/Segmented";
import { named, Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { Toggle } from "../components/ui/Toggle";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { useAccess } from "../lib/queries";
import { rateOf, rateToFollow, useVat } from "../lib/vat";
import { CatalogueCategories } from "./CatalogueCategories";
import { type Ending, EndingConfirm, endingPrices } from "./CatalogueEnding";
import {
  type CardField,
  CategoryFieldInputs,
  fieldsFit,
  useCategoryFields,
  useFieldValues,
} from "./CatalogueFieldInputs";
import { codeOf } from "../lib/errors";
import {
  CategoriesAndFilters,
  ChosenFilters,
  FiltersDrawer,
  useFieldFilters,
} from "./FieldFilters";
import { lineUnder } from "./findByFields";
import { thisMonth } from "./Pay";
import { message, refused } from "./Staff";
import { rateText } from "./SumWithVat";

// The Catalogue section (the catalogue feature), built from the mock-ups: the list of cards — name
// with its category, the marks, the unit and at how many points it is sold (what its recipe is for
// is said on the card only) — filtered by a search, a category, All / Ingredients / Products (and
// Consumables with the consumables feature, #1108); Show only hidden lists the hidden
// cards alone; a row opens the card. With
// org.catalog.edit, the categories window (CatalogueCategories) and Add a card. With the
// catalogue_list_scrolls feature the list scrolls under what stands above it (#1266). See docs/web/catalogue.md#the-list and docs/web/design.md.

type Product = components["schemas"]["Product"];
type ProductCategory = components["schemas"]["ProductCategory"];
type Unit = Product["base_unit"];
type Kind = "all" | "ingredients" | "products" | "consumables";

const KINDS: readonly Kind[] = ["all", "ingredients", "products"];
const KINDS_WITH_CONSUMABLES: readonly Kind[] = [...KINDS, "consumables"];

/**
 * How much a recipe makes, in the unit a person reads it in: pieces as they are, grams and
 * millilitres from 1000 as kilograms and litres — `40`, `500 g`, `2 l`.
 */
export function amountOf(
  quantity: string,
  unit: Unit,
  t: Dictionary,
  locale: string,
): string {
  const n = Number(quantity);
  const number = (v: number) =>
    new Intl.NumberFormat(locale, { maximumFractionDigits: 3 }).format(v);
  if (unit === "pcs") {
    return fill(t.catalogue.amount.pcs, { n: number(n) });
  }
  if (n >= 1000) {
    const big = unit === "g" ? t.catalogue.amount.kg : t.catalogue.amount.l;
    return fill(big, { n: number(n / 1000) });
  }
  return fill(t.catalogue.amount[unit], { n: number(n) });
}

/** The marks of a card as badges: Ingredient grey, Product blue, Consumable grey. */
function Marks({ product }: { product: Product }) {
  const t = useT();
  return (
    <span className="flex flex-wrap gap-2">
      {product.ingredient && <Badge>{t.catalogue.ingredient}</Badge>}
      {product.product && <Badge tone="info">{t.catalogue.product}</Badge>}
      {product.consumable === true && <Badge>{t.catalogue.consumable}</Badge>}
      {product.hidden && <Badge tone="warning">{t.catalogue.hidden}</Badge>}
    </span>
  );
}

/** The phone's one mark of a card: Ingredient, Product, Both or Consumable. */
function PhoneMark({ product }: { product: Product }) {
  const t = useT();
  if (product.consumable === true) {
    return <Badge>{t.catalogue.consumable}</Badge>;
  }
  if (product.ingredient && product.product) {
    return <Badge tone="info">{t.catalogue.both}</Badge>;
  }
  return product.product ? (
    <Badge tone="info">{t.catalogue.product}</Badge>
  ) : (
    <Badge>{t.catalogue.ingredient}</Badge>
  );
}

export function Catalogue({
  packContents = false,
  consumables = false,
  sales = false,
  scrolls = false,
  categoryCards = false,
}: {
  // The pack_contents feature: Add a card asks what is inside one piece (#990).
  packContents?: boolean;
  // The consumables feature: the Consumables filter and the Consumable mark (#1108).
  consumables?: boolean;
  // The sales feature: a product without a recipe is sold and takes no ingredients (#1137).
  sales?: boolean;
  // The catalogue_list_scrolls feature: the list scrolls under the filters and its head (#1266).
  scrolls?: boolean;
  // The category_fields feature: a category in the window opens its card (#1332), and the list is searched
  // and filtered by the fields (#1334): then category holds the ids of several, and what is found is found here.
  categoryCards?: boolean;
}) {
  const { orgId = "" } = useParams();
  const kinds = consumables ? KINDS_WITH_CONSUMABLES : KINDS;
  const [{ search, category, fields, kind, hidden }, set] = useListView({
    search: "",
    category: "",
    fields: "",
    kind: kinds,
    hidden: false,
  });
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const navigate = useNavigate();
  const access = useAccess(orgId);
  const edits = (access.data?.rights ?? []).some(
    (r) => r.right === "org.catalog.edit",
  );
  const [managing, setManaging] = useState(false);
  const [adding, setAdding] = useState(false);

  const term = search.trim();
  const list = (query: {
    search?: string;
    category?: string;
    kind?: Kind;
    hidden?: boolean;
  }) => ({
    queryKey: ["orgs", orgId, "products", query],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/products",
        { params: { path: { org_id: orgId }, query } },
      );
      return data ?? refused(response, error);
    },
  });
  const products = useQuery(
    list({
      ...(!categoryCards && {
        ...(term !== "" && { search: term }),
        ...(category !== "" && { category }),
        ...(kind !== "all" && { kind }),
      }),
      ...(hidden && { hidden: true }),
    }),
  );
  const categories = useQuery({
    queryKey: ["orgs", orgId, "product-categories"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/product-categories",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const filters = useFieldFilters({
    products: products.data ?? [],
    categories: categories.data ?? [],
    search,
    kept: { category, fields },
    set,
    rest: (p) =>
      kind === "all" ||
      (kind === "consumables"
        ? p.consumable === true
        : kind === "products"
          ? p.product
          : p.ingredient),
  });
  const filtered =
    kind !== "all" ||
    (categoryCards ? filters.narrowed : term !== "" || category !== "");
  // Every card the toggle shows, for "12 of 46 cards" while a filter is on.
  const all = useQuery({
    ...list(hidden ? { hidden: true } : {}),
    enabled: filtered,
  });
  // With the fields the list waits for the categories, which say what of the address is known.
  const data = !categoryCards
    ? products.data
    : products.data === undefined || categories.data === undefined
      ? undefined
      : filters.shown;
  // The table's block, which scrolls on a desktop with catalogue_list_scrolls.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(data !== undefined, block);
  const shownCategories = (categories.data ?? []).filter((c) => !c.hidden);
  // A card is added while there is a category to give it.
  const canAdd = edits && shownCategories.length > 0;
  const open = (p: Product) => navigate(`/orgs/${orgId}/catalogue/${p.id}`);

  // What stands under a name: the category, or the first fields that are filled in.
  const under = (p: Product) => lineUnder(p.fields, p.category_name, locale);
  // The second line of a row on a phone: the same and the unit.
  const phoneLine = (p: Product) =>
    `${under(p)} · ${t.catalogue.unitsShort[p.base_unit]}`;
  const soldAt = (p: Product) =>
    p.points_sold === 0
      ? "—"
      : pluralText(language, p.points_sold, t.catalogue.points);

  const onlyHidden = (
    <Toggle
      checked={hidden}
      onChange={(on) => set({ hidden: on })}
      label={t.catalogue.showOnlyHidden}
    />
  );
  const searchLabel = categoryCards
    ? t.catalogue.find.search
    : t.catalogue.search;
  const bar = (
    <div className={`flex flex-col gap-3 ${scrolls ? pinnedFilters : ""}`}>
      <div className="grid grid-cols-2 gap-3 md:flex md:items-center">
        <Input
          aria-label={searchLabel}
          placeholder={searchLabel}
          className={categoryCards ? "max-md:col-span-2 md:w-55" : "md:w-80"}
          value={search}
          maxLength={100}
          onChange={(e) => set({ search: e.target.value })}
        />
        {categoryCards ? (
          <div className="max-md:col-span-2">
            <CategoriesAndFilters filters={filters} />
          </div>
        ) : (
          <Select
            compact
            aria-label={t.catalogue.category}
            className="md:w-48"
            value={category}
            onChange={(v) => set({ category: v })}
            empty={t.catalogue.allCategories}
            search
            options={named(categories.data ?? [])}
          />
        )}
        <div className="col-span-2 *:w-full *:*:flex-1 md:*:w-auto">
          <Segmented
            label={t.catalogue.kind}
            options={kinds.map((k) => ({
              value: k,
              label: t.catalogue.kinds[k],
            }))}
            value={kind}
            onChange={(k) => set({ kind: k })}
          />
        </div>
        <div className="col-span-2 flex md:hidden">{onlyHidden}</div>
        {edits && (
          <Button
            className="max-md:hidden md:ml-auto"
            onClick={() => setManaging(true)}
          >
            {t.catalogue.categories}
          </Button>
        )}
      </div>
      {categoryCards && <ChosenFilters filters={filters} />}
    </div>
  );

  let body: ReactNode;
  if (
    products.isError ||
    // Without the categories the filters of the address would be dropped unseen.
    (categoryCards && data === undefined && categories.isError)
  ) {
    body = (
      <ErrorPanel
        title={t.catalogue.loadFailed}
        onRetry={() => {
          void products.refetch();
          if (categories.isError) {
            void categories.refetch();
          }
        }}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={8} />;
  } else if (
    hidden &&
    data.length === 0 &&
    (!filtered || all.data?.length === 0)
  ) {
    body = <EmptyState title={t.catalogue.nothingHidden} />;
  } else if (hidden && data.length === 0 && all.isPending) {
    // Whether nothing is hidden at all or the filters fit nothing is not known yet.
    body = <SkeletonRows rows={8} />;
  } else if (categories.data?.length === 0) {
    // While there is no category a card cannot be added: create one first, or ask for one.
    body = edits ? (
      <EmptyState
        title={t.catalogue.noCategory}
        help={t.catalogue.noCategoryHelp}
        action={
          <Button variant="primary" onClick={() => setManaging(true)}>
            {t.catalogue.openCategories}
          </Button>
        }
      />
    ) : (
      <EmptyState
        title={t.catalogue.askForCategory}
        help={t.catalogue.askForCategoryHelp}
      />
    );
  } else if (data.length === 0) {
    body = filtered ? (
      <EmptyState
        title={t.catalogue.nothingFound}
        help={t.catalogue.nothingFoundHelp}
      />
    ) : (
      <EmptyState
        title={t.catalogue.none}
        help={t.catalogue.noneHelp}
        {...(canAdd && {
          action: (
            <Button variant="primary" onClick={() => setAdding(true)}>
              {t.catalogue.addCard}
            </Button>
          ),
        })}
      />
    );
  } else {
    const cards = pluralText(
      language,
      all.data?.length ?? 0,
      t.catalogue.cards,
    );
    const count =
      filtered && all.data !== undefined
        ? fill(t.catalogue.shownOf, {
            shown: new Intl.NumberFormat(locale).format(data.length),
            count: cards,
          })
        : pluralText(language, data.length, t.catalogue.cards);
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            opensRows
            scrolls={scrolls}
            onBlock={setBlock}
            columns={[
              { label: t.catalogue.name },
              { label: t.catalogue.marks },
              { label: t.catalogue.unit },
              { label: t.catalogue.soldAt },
            ]}
          >
            {data.map((p) => (
              <TableRow key={p.id} onOpen={() => open(p)}>
                <TableCell>
                  <RowTitle title={p.name} secondary={under(p)} />
                </TableCell>
                <TableCell>
                  <Marks product={p} />
                </TableCell>
                <TableCell>{t.catalogue.units[p.base_unit]}</TableCell>
                <TableCell>{soldAt(p)}</TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {data.map((p) => (
            <li key={p.id}>
              <button
                type="button"
                aria-label={fill(t.catalogue.opens, { name: p.name })}
                onClick={() => open(p)}
                className="flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4 text-left hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-accent-default"
              >
                <span className="flex items-center justify-between gap-3">
                  <span
                    className={`text-body-strong ${p.hidden ? "text-text-muted" : "text-text-primary"}`}
                  >
                    {p.name}
                  </span>
                  <PhoneMark product={p} />
                </span>
                <span className="flex items-baseline justify-between gap-3 text-caption text-text-muted">
                  <span>{phoneLine(p)}</span>
                  {p.points_sold > 0 && <span>{soldAt(p)}</span>}
                </span>
              </button>
            </li>
          ))}
        </ul>
        <p className="text-caption text-text-muted max-md:hidden">{count}</p>
      </>
    );
  }

  return (
    <section className={canAdd ? "max-md:pb-20" : undefined}>
      <SectionHeader
        action={
          <div className="flex items-center gap-8">
            <div className="flex max-md:hidden">{onlyHidden}</div>
            {canAdd && (
              <Button
                variant="primary"
                className="max-md:hidden"
                onClick={() => setAdding(true)}
              >
                {t.catalogue.addCard}
              </Button>
            )}
            {edits && (
              <button
                type="button"
                className="text-small text-accent-text md:hidden"
                onClick={() => setManaging(true)}
              >
                {t.catalogue.categories}
              </button>
            )}
          </div>
        }
      />
      <div className="flex flex-col gap-4">
        {bar}
        {body}
      </div>
      {canAdd && (
        <div className="fixed inset-x-0 bottom-0 z-20 border-t border-border-default bg-bg-canvas px-5 py-4 md:hidden">
          <Button
            variant="primary"
            large
            className="w-full"
            onClick={() => setAdding(true)}
          >
            {t.catalogue.addCard}
          </Button>
        </div>
      )}
      {categoryCards && <FiltersDrawer filters={filters} />}
      {adding && (
        <CardDialog
          orgId={orgId}
          categories={shownCategories}
          filtered={
            // Of several categories none is the one to offer.
            categoryCards && filters.chosen.length !== 1
              ? ""
              : (filters.chosen[0]?.id ?? category)
          }
          packContents={packContents}
          consumables={consumables}
          sales={sales}
          categoryFields={categoryCards}
          onClose={() => setAdding(false)}
          onAdded={open}
        />
      )}
      {managing && (
        <CatalogueCategories
          orgId={orgId}
          categories={categories.data ?? []}
          cards={categoryCards}
          onClose={() => setManaging(false)}
        />
      )}
    </section>
  );
}

/**
 * What a sale will take with the marks chosen (docs/operations/catalog/product.md#what-the-marks-decide). With
 * the sales feature a product without a recipe is sold and takes no ingredients (#1137).
 */
export function saleOf(
  ingredient: boolean,
  product: boolean,
  consumable = false,
  sales = false,
): keyof Dictionary["catalogue"]["sale"] {
  if (consumable) {
    return "consumable";
  }
  if (ingredient && product) {
    return "both";
  }
  if (ingredient) {
    return "ingredient";
  }
  if (product) {
    return sales ? "productSales" : "product";
  }
  return "none";
}

/** A mark of the card as a box with its checkbox, its name and what it grants. */
function Mark({
  label,
  help,
  checked,
  onChange,
}: {
  label: string;
  help: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <label
      className={`flex cursor-pointer items-center gap-3 rounded-small-card border p-4 ${
        checked
          ? "border-accent-border bg-accent-subtle"
          : "border-border-default bg-bg-canvas"
      }`}
    >
      <input
        type="checkbox"
        className="h-4 w-4 accent-accent-default"
        checked={checked}
        onChange={(e) => onChange(e.target.checked)}
      />
      <span className="flex flex-col">
        <span className="text-body-strong text-text-primary">{label}</span>
        <span className="text-caption text-text-secondary">{help}</span>
      </span>
    </label>
  );
}

/**
 * Add a card, with org.catalog.edit: name, category, unit and the marks; it says what a sale will
 * take with the marks chosen. The recipe and the prices are added on the card, which opens once the
 * card is added. With `editing` the same form changes that card, titled "Change the card": the unit
 * is locked once the card was used, and a mark taken off first asks which prices end today
 * (CatalogueEnding); with none to end it saves at once. With `similar` it is a new card filled in from that
 * one: the name is selected and Add waits until it differs (docs/web/catalogue.md#a-similar-card).
 */
export function CardDialog({
  orgId,
  categories,
  filtered = "",
  editing,
  similar,
  fields,
  categoryFields = false,
  unitLocked = false,
  packContents = false,
  consumables = false,
  sales = false,
  onClose,
  onAdded,
}: {
  orgId: string;
  categories: ProductCategory[];
  // The category the list is filtered by, offered first.
  filtered?: string;
  // The card being changed; none to add one.
  editing?: Product;
  // The card a new one is filled in from (#1333).
  similar?: Product;
  // What the card changed, or the one filled in from, has in its fields.
  fields?: readonly CardField[];
  // The category_fields feature: the fields of the category under the marks (#1333).
  categoryFields?: boolean;
  // The card being changed was used, so its unit is fixed.
  unitLocked?: boolean;
  // The pack_contents feature: an ingredient in pieces asks what is inside one (#990).
  packContents?: boolean;
  // The consumables feature: the Consumable mark, which takes the other two off (#1108).
  consumables?: boolean;
  // The sales feature: a product without a recipe is sold (#1137).
  sales?: boolean;
  onClose: () => void;
  onAdded?: (p: Product) => void;
}) {
  const t = useT();
  const formId = useId();
  const queryClient = useQueryClient();
  const nameId = useId();
  const rateId = useId();
  const locale = useLocale();
  const from = editing ?? similar;
  const [name, setName] = useState(from?.name ?? "");
  // The name of a similar card is there to be typed over.
  const typedOver = similar !== undefined;
  useEffect(() => {
    if (typedOver) {
      const input = document.getElementById(nameId);
      if (input instanceof HTMLInputElement) {
        input.focus();
        input.select();
      }
    }
  }, [typedOver, nameId]);
  const [category, setCategory] = useState(
    from?.category_id ??
      (categories.some((c) => c.id === filtered) ? filtered : ""),
  );
  const [unit, setUnit] = useState<Unit>(from?.base_unit ?? "pcs");
  const [ingredient, setIngredient] = useState(from?.ingredient ?? true);
  const [product, setProduct] = useState(from?.product ?? false);
  const [consumable, setConsumable] = useState(
    consumables && from?.consumable === true,
  );
  // Consumable excludes the other two: choosing it takes them off, and choosing one of them takes it
  // off (docs/web/catalogue.md#the-list).
  // A new card is offered Consumable; a card being changed only while it is one, or an ingredient that is
  // not a product, which may be switched to it and back (#1143, docs/web/catalogue.md#a-card).
  const offersConsumable =
    consumables &&
    (editing === undefined ||
      editing.consumable === true ||
      (editing.ingredient && !editing.product));
  const chooseConsumable = (on: boolean) => {
    setConsumable(on);
    if (on) {
      setIngredient(false);
      setProduct(false);
    }
  };
  const chooseIngredient = (on: boolean) => {
    setIngredient(on);
    if (on) {
      setConsumable(false);
    }
  };
  const chooseProduct = (on: boolean) => {
    setProduct(on);
    if (on) {
      setConsumable(false);
    }
  };
  // What is inside one piece: a quantity, empty for none, in grams or millilitres. It is asked of an
  // ingredient in pieces only, whether its unit is locked or not.
  const [contentQuantity, setContentQuantity] = useState(
    from?.content_quantity === undefined
      ? ""
      : String(Number(from.content_quantity)),
  );
  const [contentUnit, setContentUnit] = useState<"g" | "ml">(
    from?.content_unit ?? "g",
  );
  // Only an ingredient is opened into another one (docs/web/catalogue.md#the-list).
  const asksContents = packContents && unit === "pcs" && ingredient;
  const contents = contentQuantity.trim().replace(",", ".");
  const held = useFieldValues(fields);
  // A hidden category is not offered for a new card, the one filled in from included.
  const chosenCategory = categories.find((c) => c.id === category);
  const asked = useCategoryFields(
    orgId,
    chosenCategory?.id ?? "",
    categoryFields,
  );
  // The rate of its sales: null while it follows the organisation's (#1321). It is asked as soon as VAT is set, even from a
  // month to come; while it is not asked the card keeps what it has.
  const followed = rateToFollow(useVat(orgId), thisMonth());
  const asksRate = followed !== undefined && product;
  const [heldRate] = useState(
    from?.vat_rate === undefined ? null : rateText(from.vat_rate, locale),
  );
  const [rate, setRate] = useState(heldRate);
  const typedRate = rate === null || rate.trim() === "" ? null : rate;
  const ownRate = typedRate === null ? undefined : rateOf(typedRate);
  // Typed back to the organisation's rate, it is not changed.
  const typedBack =
    rate !== heldRate &&
    ownRate !== undefined &&
    Number(ownRate) === Number(followed);
  const rateValid = !asksRate || typedRate === null || ownRate !== undefined;
  const entries = categoryFields ? held.entries(editing === undefined) : [];
  const [endings, setEndings] = useState<Ending[] | null>(null);
  const sale = saleOf(ingredient, product, consumable, sales);
  const add = useMutation({
    mutationFn: async () => {
      const body = {
        name,
        category_id: category,
        base_unit: unit,
        ingredient,
        product,
        ...(consumables && { consumable }),
        // Left out, or for a card not in pieces, it is none. A card without the mark Ingredient
        // keeps what it said, as it is not asked any more.
        ...(asksContents && contents !== ""
          ? { content_quantity: contents, content_unit: contentUnit }
          : !ingredient &&
              unit === "pcs" &&
              editing?.content_quantity !== undefined &&
              editing.content_unit !== undefined
            ? {
                content_quantity: editing.content_quantity,
                content_unit: editing.content_unit,
              }
            : {}),
        // Left out, it follows the organisation's.
        ...(product &&
          ownRate !== undefined &&
          !typedBack && { vat_rate: ownRate }),
        ...(entries.length > 0 && { fields: entries }),
      };
      const { data, error, response } =
        editing === undefined
          ? await client.POST("/v1/orgs/{org_id}/products", {
              params: { path: { org_id: orgId } },
              body,
            })
          : await client.PUT("/v1/orgs/{org_id}/products/{product_id}", {
              params: { path: { org_id: orgId, product_id: editing.id } },
              body: { ...body, hidden: editing.hidden },
            });
      return data ?? refused(response, error);
    },
    onSuccess: async (saved) => {
      setEndings(null);
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "products"],
      });
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "product-categories"],
      });
      onClose();
      onAdded?.(saved);
    },
    // A refusal is read in the form. A field or a value that is gone is read anew for the next opening.
    onError: (error) => {
      setEndings(null);
      if (codeOf(error)?.code === "product_fields_changed") {
        for (const what of ["products", "product-categories"]) {
          void queryClient.invalidateQueries({
            queryKey: ["orgs", orgId, what],
          });
        }
      }
    },
  });
  // Asked before a mark is taken off: the prices that need it end today.
  const ask = useMutation({
    mutationFn: () =>
      endingPrices(orgId, editing?.id ?? "", {
        ingredient,
        product,
        // Only a mark taken off ends a price; the recipe is not changed here.
        recipe: true,
      }),
    onSuccess: (list) => (list.length === 0 ? add.mutate() : setEndings(list)),
  });
  const losesMark =
    editing !== undefined &&
    ((editing.product && !product) || (editing.ingredient && !ingredient));
  const contentsValid =
    !asksContents ||
    contents === "" ||
    // Four decimals at most, as a quantity carries.
    (/^\d*\.?\d{0,4}$/.test(contents) && Number(contents) > 0);
  const renamed =
    similar === undefined ||
    name.trim().toLowerCase() !== similar.name.trim().toLowerCase();
  const ready =
    name.trim() !== "" &&
    renamed &&
    category !== "" &&
    (similar === undefined || chosenCategory !== undefined) &&
    sale !== "none" &&
    contentsValid &&
    rateValid &&
    // The fields of the category are seen before the card is saved.
    !(categoryFields && chosenCategory !== undefined && asked.isPending) &&
    fieldsFit(asked.data ?? [], held);
  if (endings !== null) {
    return (
      <EndingConfirm
        endings={endings}
        pending={add.isPending}
        onCancel={() => setEndings(null)}
        onConfirm={() => add.mutate()}
      />
    );
  }
  return (
    <Modal
      title={editing === undefined ? t.catalogue.newCard : t.catalogue.editCard}
      context={similar === undefined ? undefined : t.catalogue.notCopied}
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
            disabled={add.isPending || ask.isPending || !ready}
          >
            {editing === undefined ? t.catalogue.add : t.catalogue.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-5"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          if (losesMark) {
            ask.mutate();
          } else {
            add.mutate();
          }
        }}
      >
        <Input
          id={nameId}
          label={t.catalogue.name}
          value={name}
          required
          maxLength={100}
          onChange={(e) => {
            setName(e.target.value);
            add.reset();
            ask.reset();
          }}
        />
        <div className="flex flex-col gap-1">
          <div className="grid gap-5 md:grid-cols-2">
            <Select
              label={t.catalogue.category}
              value={category}
              placeholder={t.catalogue.chooseCategory}
              onChange={(v) => {
                setCategory(v);
                add.reset();
              }}
              search
              options={named(categories)}
            />
            <div className="flex flex-col gap-1">
              <span className="text-body-strong text-text-primary">
                {t.catalogue.unit}
              </span>
              <div className="*:w-full *:*:flex-1">
                <Segmented
                  label={t.catalogue.unit}
                  options={(["g", "ml", "pcs"] as const).map((u) => ({
                    value: u,
                    label: t.catalogue.unitChoice[u],
                  }))}
                  value={unit}
                  onChange={setUnit}
                  disabled={unitLocked}
                />
              </div>
            </div>
          </div>
          <p className="text-caption text-text-muted">
            {t.catalogue.unitFixed}
          </p>
        </div>
        {asksContents && (
          <div className="flex flex-col gap-1">
            <span className="text-body-strong text-text-primary">
              {t.catalogue.insideOne}
            </span>
            <div className="grid grid-cols-2 items-center gap-5 max-md:gap-3">
              <Input
                aria-label={t.catalogue.insideOne}
                inputMode="decimal"
                value={contentQuantity}
                onChange={(e) => {
                  setContentQuantity(e.target.value);
                  add.reset();
                }}
              />
              <div className="*:w-full *:*:flex-1">
                <Segmented
                  label={t.catalogue.insideOneUnit}
                  options={(["g", "ml"] as const).map((u) => ({
                    value: u,
                    label: t.catalogue.unitChoice[u],
                  }))}
                  value={contentUnit}
                  onChange={(u) => {
                    setContentUnit(u);
                    add.reset();
                  }}
                />
              </div>
            </div>
            <p className="text-caption text-text-muted">
              {t.catalogue.insideOneHelp}
            </p>
          </div>
        )}
        <fieldset className="flex flex-col gap-3">
          <legend className="mb-2 text-body-strong text-text-primary">
            {t.catalogue.whatItIs}
          </legend>
          <Mark
            label={t.catalogue.ingredient}
            help={t.catalogue.ingredientHelp}
            checked={ingredient}
            onChange={chooseIngredient}
          />
          <Mark
            label={t.catalogue.product}
            help={t.catalogue.productHelp}
            checked={product}
            onChange={chooseProduct}
          />
          {offersConsumable && (
            <Mark
              label={t.catalogue.consumable}
              help={t.catalogue.consumableHelp}
              checked={consumable}
              onChange={chooseConsumable}
            />
          )}
        </fieldset>
        {asksRate && (
          <div className="flex flex-col gap-1">
            <div className="flex items-baseline justify-between gap-3">
              <label
                htmlFor={rateId}
                className="text-body-strong text-text-primary"
              >
                {t.vat.productRate}
              </label>
              <span className="text-right text-caption text-text-muted">
                <span className="max-md:hidden">{t.vat.follows}</span>
                <span className="md:hidden">{t.vat.followsShort}</span>
              </span>
            </div>
            <Input
              id={rateId}
              inputMode="decimal"
              value={rate ?? rateText(followed, locale)}
              hint={t.vat.productNone}
              error={rateValid ? undefined : t.vat.rateFormat}
              onChange={(e) => {
                setRate(e.target.value);
                add.reset();
                ask.reset();
              }}
            />
          </div>
        )}
        {categoryFields && chosenCategory !== undefined && (
          <CategoryFieldInputs
            title={chosenCategory.name}
            fields={asked}
            held={held}
            onChange={() => {
              add.reset();
              ask.reset();
            }}
          />
        )}
        <div role="status">
          {sale === "none" ? (
            <Banner tone="warning">{t.catalogue.sale.none}</Banner>
          ) : sale === "consumable" ? (
            // A consumable has no recipe and no prices: nothing more is added on the card.
            <Banner tone="info" title={t.catalogue.sale.consumable} />
          ) : (
            <Banner tone="info" title={t.catalogue.sale[sale]}>
              {t.catalogue.addedOnCard}
            </Banner>
          )}
        </div>
        {(add.error ?? ask.error) !== null && (
          <Banner tone="error">{message(add.error ?? ask.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}
