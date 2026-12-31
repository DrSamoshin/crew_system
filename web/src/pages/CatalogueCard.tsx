import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { type ReactNode, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { BlocksPage } from "../components/ui/BlocksPage";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { PinnedAction } from "../components/ui/PinnedAction";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { useAccess } from "../lib/queries";
import { amountOf, CardDialog } from "./Catalogue";
import { CardConsumables } from "./CatalogueConsumables";
import { CardFields } from "./CatalogueCardFields";
import { CardLimits } from "./CatalogueLimits";
import { CardPrices } from "./CataloguePrices";
import { RecipeDialog } from "./CatalogueRecipe";
import { CardUses } from "./CatalogueUses";
import { holdsAt } from "./Stock";
import { message, refused } from "../lib/errors";
import { backToList } from "../lib/listView";

// A card of the catalogue (the catalogue feature), built from the mock-ups: its details, its recipe
// in quantities only, the recipe dialog (CatalogueRecipe), and Hide, or Delete while it was used
// nowhere, with org.catalog.edit. The figures are the server's (GET /products/{id}); the screen lays
// them out. The Prices part is CataloguePrices, the Limits part CatalogueLimits, and with the category_fields
// feature the fields of its category CatalogueCardFields; Create a similar one opens New card filled in from it.
// See docs/web/catalogue.md#a-card.

export type ProductCard = components["schemas"]["ProductCard"];
type Unit = ProductCard["product"]["base_unit"];

/** A quantity said in its unit: `6 pcs`, `300 g`, `2.4 kg`, `1.2 l`. */
export function quantityOf(
  quantity: string,
  unit: Unit,
  t: Dictionary,
  locale: string,
): string {
  if (unit === "pcs") {
    const n = new Intl.NumberFormat(locale, {
      maximumFractionDigits: 4,
    }).format(Number(quantity));
    return fill(t.catalogue.card.pieces, { n });
  }
  return amountOf(quantity, unit, t, locale);
}

/** What a card's details say is in stock: `58 pcs at 3 points`, or None. */
function inStock(
  card: ProductCard,
  t: Dictionary,
  locale: string,
  language: "en" | "ru",
) {
  if (card.on_hand_points === 0 && Number(card.on_hand) === 0) {
    return t.catalogue.card.nothingInStock;
  }
  return fill(
    pluralText(language, card.on_hand_points, t.catalogue.card.inStockAt),
    { amount: quantityOf(card.on_hand, card.product.base_unit, t, locale) },
  );
}

/**
 * Whether a card looks used nowhere, so Delete is offered in place of Hide: no recipe, in no recipe,
 * nothing in stock and no price in force. The server decides and refuses one used elsewhere.
 */
function looksUnused(card: ProductCard): boolean {
  return (
    card.recipe === undefined &&
    card.goes_into.length === 0 &&
    card.on_hand_points === 0 &&
    Number(card.on_hand) === 0 &&
    card.product.points_sold === 0 &&
    card.points.every(
      (p) => p.internal_price === undefined && p.external_price === undefined,
    )
  );
}

// The details on a desktop: as many equal columns as there are fields, over the whole width.
const detailColumns =
  "grid auto-cols-fr grid-flow-col gap-4 rounded-card border border-border-default p-5 max-md:hidden";

export function Detail({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="flex flex-col gap-1">
      <dt className="text-caption text-text-muted">{label}</dt>
      <dd className="text-body text-text-primary">{value}</dd>
    </div>
  );
}

/** A line of the details on a phone: the name on the left, the value on the right. */
export function DetailRow({
  label,
  value,
}: {
  label: string;
  value: ReactNode;
}) {
  return (
    <div className="flex items-baseline justify-between gap-3 border-b border-border-default py-3 last:border-b-0">
      <dt className="text-body text-text-primary">{label}</dt>
      <dd className="text-right text-small text-text-secondary">{value}</dd>
    </div>
  );
}

export function CatalogueCard({
  packContents = false,
  consumables = false,
  sales = false,
  limits = false,
  categoryFields = false,
}: {
  // The pack_contents feature: what is inside one piece among the details and in Edit (#990).
  packContents?: boolean;
  // The consumables feature: the Consumable mark; a consumable's card has no recipe and no prices and
  // says with which products it goes (#1108).
  consumables?: boolean;
  // The sales feature: Edit says a product without a recipe is sold and takes no ingredients (#1137).
  sales?: boolean;
  // The limits_tab_and_card feature: the limits of a card kept in stock at every point (#1234).
  limits?: boolean;
  // The category_fields feature: the category opens its card, its fields, and a similar card (#1333).
  categoryFields?: boolean;
}) {
  const { orgId = "", productId = "" } = useParams();
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const access = useAccess(orgId);
  const edits = (access.data?.rights ?? []).some(
    (r) => r.right === "org.catalog.edit",
  );
  // Where the reader changes prices: every point with point.prices.edit in an organisation role,
  // otherwise the points where a point role gives it.
  const editsAt = (pointId: string) =>
    (access.data?.rights ?? []).some((r) => r.right === "point.prices.edit") ||
    (access.data?.points ?? []).some(
      (a) => a.point_id === pointId && a.rights.includes("point.prices.edit"),
    );
  const [editing, setEditing] = useState(false);
  const [changing, setChanging] = useState(false);
  const [copying, setCopying] = useState(false);
  const categories = useQuery({
    queryKey: ["orgs", orgId, "product-categories"],
    enabled: edits && (changing || copying),
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/product-categories",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const [deleting, setDeleting] = useState(false);

  const card = useQuery({
    queryKey: ["orgs", orgId, "products", productId, "card"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/products/{product_id}",
        {
          params: { path: { org_id: orgId, product_id: productId } },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const reload = async () => {
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "products"],
    });
  };
  const hide = useMutation({
    mutationFn: async (hidden: boolean) => {
      const p = card.data?.product;
      if (p === undefined) {
        return;
      }
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/products/{product_id}",
        {
          params: { path: { org_id: orgId, product_id: productId } },
          body: {
            name: p.name,
            category_id: p.category_id,
            base_unit: p.base_unit,
            ingredient: p.ingredient,
            product: p.product,
            hidden,
            // A change replaces the card: what is inside one piece stays as it is.
            ...(p.content_quantity !== undefined && p.content_unit !== undefined
              ? {
                  content_quantity: p.content_quantity,
                  content_unit: p.content_unit,
                }
              : {}),
            // So does the rate of its sales; without one it follows the organisation's (#1321).
            ...(p.vat_rate !== undefined && { vat_rate: p.vat_rate }),
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: reload,
  });
  const remove = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/products/{product_id}",
        { params: { path: { org_id: orgId, product_id: productId } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      setDeleting(false);
      const list = backToList(`/orgs/${orgId}/catalogue`);
      navigate(list.to, { state: list.state });
      await reload();
    },
  });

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
        <ErrorPanel
          title={t.catalogue.card.loadFailed}
          onRetry={() => void card.refetch()}
        />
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
  const p = data.product;
  const unused = looksUnused(data);
  // What is inside one piece, among the details of an ingredient in pieces only: `330 ml`, or a dash
  // when not said (#990). A card that lost the mark keeps what it said, and it is not shown.
  const inside =
    packContents && p.ingredient && p.base_unit === "pcs"
      ? p.content_quantity !== undefined && p.content_unit !== undefined
        ? amountOf(p.content_quantity, p.content_unit, t, locale)
        : "—"
      : undefined;
  const recipe = data.recipe;
  const error = hide.error ?? remove.error;

  const hideButton = (wide: boolean, width = "w-full") =>
    !edits ? null : p.hidden ? (
      <Button
        large={wide}
        className={wide ? width : undefined}
        disabled={hide.isPending}
        onClick={() => hide.mutate(false)}
      >
        {t.catalogue.card.showAgain}
      </Button>
    ) : unused ? (
      <Button
        variant="danger"
        large={wide}
        className={wide ? width : undefined}
        onClick={() => setDeleting(true)}
      >
        {t.catalogue.card.delete}
      </Button>
    ) : (
      <Button
        large={wide}
        className={wide ? width : undefined}
        disabled={hide.isPending}
        onClick={() => hide.mutate(true)}
      >
        {t.catalogue.card.hide}
      </Button>
    );

  const marks = (
    <span className="flex flex-wrap items-center gap-2">
      {p.ingredient && <Badge>{t.catalogue.ingredient}</Badge>}
      {p.product && <Badge tone="info">{t.catalogue.product}</Badge>}
      {consumables && p.consumable === true && (
        <Badge>{t.catalogue.consumable}</Badge>
      )}
      {p.hidden && <Badge tone="warning">{t.catalogue.hidden}</Badge>}
    </span>
  );

  // With the category_fields feature the category opens its own card.
  const category = (phone: boolean): ReactNode =>
    categoryFields ? (
      <Link
        to={`/orgs/${orgId}/catalogue/categories/${p.category_id}`}
        className="inline-flex items-center gap-1 text-accent-text hover:underline"
      >
        {p.category_name}
        {phone && <Icon icon={ChevronRight} />}
      </Link>
    ) : (
      p.category_name
    );

  // A consumable: no recipe and no prices; its details say with which products it goes.
  const consumable = consumables && p.consumable === true;
  const withProducts = data.goes_with ?? [];
  const goesWith = (phone: boolean): ReactNode => (
    <CardUses
      key={p.id}
      orgId={orgId}
      title={t.catalogue.card.goesWith}
      uses={withProducts}
      count={pluralText(
        language,
        withProducts.length,
        t.catalogue.card.goesWithCount,
      )}
      nothing={t.catalogue.card.goesWithNothing}
      phone={phone}
      side="right"
    />
  );

  const goesInto = (phone: boolean): ReactNode => (
    <CardUses
      key={p.id}
      orgId={orgId}
      title={t.catalogue.card.goesInto}
      uses={data.goes_into}
      count={pluralText(
        language,
        data.goes_into.length,
        t.catalogue.card.goesIntoCount,
      )}
      nothing={t.catalogue.card.goesIntoNothing}
      phone={phone}
    />
  );
  // A drink made for the guest has no balance and goes into no recipe: its details say neither.
  // See docs/operations/catalog/product.md#what-the-marks-decide.
  const kept =
    p.ingredient ||
    data.on_hand_points > 0 ||
    Number(data.on_hand) !== 0 ||
    data.goes_into.length > 0;

  const yieldAmount =
    p.recipe_yield === undefined
      ? ""
      : p.base_unit === "pcs" && Number(p.recipe_yield) === 1
        ? t.catalogue.card.one.pcs
        : quantityOf(p.recipe_yield, p.base_unit, t, locale);
  const minutes =
    data.recipe_minutes === undefined
      ? undefined
      : fill(t.catalogue.card.minutes, {
          n: new Intl.NumberFormat(locale).format(Number(data.recipe_minutes)),
        });
  // "2 min", "60 min for 40 pcs", or a dash.
  const timeToMake =
    minutes === undefined
      ? "—"
      : p.recipe_yield === undefined || Number(p.recipe_yield) === 1
        ? minutes
        : fill(t.catalogue.card.timeFor, { minutes, amount: yieldAmount });
  // "For 40 pcs · 60 min".
  const recipeBadge = [
    fill(t.catalogue.card.forAmount, { amount: yieldAmount }),
    ...(minutes === undefined ? [] : [minutes]),
  ].join(" · ");

  let recipeBody: ReactNode;
  if (recipe === undefined) {
    recipeBody = (
      <EmptyState
        title={t.catalogue.card.noRecipe}
        help={t.catalogue.card.noRecipeHelp}
        {...(edits && {
          action: (
            <Button variant="primary" onClick={() => setEditing(true)}>
              {t.catalogue.card.addRecipe}
            </Button>
          ),
        })}
      />
    );
  } else {
    recipeBody = (
      <>
        <div className="max-md:hidden">
          <Table
            scrolls
            columns={[
              { label: t.catalogue.card.ingredient },
              {
                label: fill(t.catalogue.card.forAmount, {
                  amount: yieldAmount,
                }),
                align: "right",
              },
            ]}
          >
            {recipe.lines.map((l) => (
              <TableRow key={l.input_product_id}>
                <TableCell>{l.input_name}</TableCell>
                <TableCell align="right">
                  {quantityOf(l.quantity, l.base_unit, t, locale)}
                </TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <div className="md:hidden">
          <ul className="flex flex-col rounded-card border border-border-default px-4">
            {recipe.lines.map((l) => (
              <li
                key={l.input_product_id}
                className="flex items-baseline justify-between gap-3 border-b border-border-default py-3 text-body last:border-b-0"
              >
                <span className="flex-1 text-text-primary">{l.input_name}</span>
                <span className="text-small text-text-secondary">
                  {quantityOf(l.quantity, l.base_unit, t, locale)}
                </span>
              </li>
            ))}
          </ul>
        </div>
      </>
    );
  }

  return (
    <BlocksPage
      className={`flex flex-col gap-6 ${categoryFields && edits ? "max-md:pb-24" : "max-md:pb-6"}`}
    >
      <div className="flex flex-col gap-2">
        {back}
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex flex-wrap items-center gap-3">
            <h1 className="text-h1 text-text-primary">{p.name}</h1>
            <span className="max-md:hidden">{marks}</span>
          </div>
          <div className="flex items-center gap-3">
            {categoryFields && edits && (
              <Button
                className="max-md:hidden"
                onClick={() => setCopying(true)}
              >
                {t.catalogue.card.similar}
              </Button>
            )}
            <span className="max-md:hidden">{hideButton(false)}</span>
            {edits && (
              <Button
                variant="primary"
                className="max-md:hidden"
                onClick={() => setChanging(true)}
              >
                {t.catalogue.edit}
              </Button>
            )}
            {edits && !categoryFields && (
              <button
                type="button"
                className="text-body text-accent-text md:hidden"
                onClick={() => setChanging(true)}
              >
                {t.catalogue.edit}
              </button>
            )}
          </div>
        </div>
        <div className="flex items-center justify-between gap-3 md:hidden">
          {marks}
          {!categoryFields && (
            <span className="text-small text-text-secondary">
              {`${p.category_name} · ${t.catalogue.card.unitLower[p.base_unit]}`}
            </span>
          )}
        </div>
        {p.hidden && (
          <p className="text-caption text-text-muted">
            {t.catalogue.card.hiddenNote}
          </p>
        )}
      </div>
      {error !== null && <Banner tone="error">{message(error)}</Banner>}
      {consumable && (
        <dl className={detailColumns}>
          <Detail label={t.catalogue.card.category} value={category(false)} />
          <Detail
            label={t.catalogue.card.unit}
            value={t.catalogue.card.unitName[p.base_unit]}
          />
          <Detail
            label={t.catalogue.card.inStock}
            value={inStock(data, t, locale, language)}
          />
          <Detail label={t.catalogue.card.goesWith} value={goesWith(false)} />
        </dl>
      )}
      {!consumable && (
        <dl className={detailColumns}>
          <Detail label={t.catalogue.card.category} value={category(false)} />
          <Detail
            label={t.catalogue.card.unit}
            value={t.catalogue.card.unitName[p.base_unit]}
          />
          {inside !== undefined && (
            <Detail label={t.catalogue.insideOne} value={inside} />
          )}
          {kept && (
            <>
              <Detail
                label={t.catalogue.card.inStock}
                value={inStock(data, t, locale, language)}
              />
              <Detail
                label={t.catalogue.card.goesInto}
                value={goesInto(false)}
              />
            </>
          )}
          <Detail label={t.catalogue.card.timeToMake} value={timeToMake} />
        </dl>
      )}
      <dl className="flex flex-col rounded-card border border-border-default px-4 md:hidden">
        {categoryFields && (
          <>
            <DetailRow
              label={t.catalogue.card.category}
              value={category(true)}
            />
            <DetailRow
              label={t.catalogue.card.unit}
              value={t.catalogue.card.unitName[p.base_unit]}
            />
          </>
        )}
        {(consumable || kept) && (
          <DetailRow
            label={t.catalogue.card.inStock}
            value={inStock(data, t, locale, language)}
          />
        )}
        {!consumable && inside !== undefined && (
          <DetailRow label={t.catalogue.insideOne} value={inside} />
        )}
        {consumable ? (
          <DetailRow label={t.catalogue.card.goesWith} value={goesWith(true)} />
        ) : (
          <>
            {kept && (
              <DetailRow
                label={t.catalogue.card.goesInto}
                value={goesInto(true)}
              />
            )}
            <DetailRow label={t.catalogue.card.timeToMake} value={timeToMake} />
          </>
        )}
      </dl>
      {categoryFields && (
        <CardFields
          title={p.category_name}
          fields={data.fields ?? []}
          onAdd={edits ? () => setChanging(true) : undefined}
        />
      )}
      {!consumable && (
        <section
          aria-label={t.catalogue.card.recipe}
          className="flex flex-col gap-4"
        >
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-3">
              <h2 className="text-h2 text-text-primary max-md:hidden">
                {t.catalogue.card.recipe}
              </h2>
              {recipe !== undefined && (
                <>
                  <span className="max-md:hidden">
                    <Badge>{recipeBadge}</Badge>
                  </span>
                  <h2 className="text-h3 text-text-primary md:hidden">
                    {`${fill(t.catalogue.card.recipeFor, { amount: yieldAmount })}${minutes === undefined ? "" : ` · ${minutes}`}`}
                  </h2>
                </>
              )}
              {recipe === undefined && (
                <h2 className="text-h3 text-text-primary md:hidden">
                  {t.catalogue.card.recipe}
                </h2>
              )}
            </div>
            <div className="flex items-center gap-3">
              {edits && recipe !== undefined && (
                <>
                  <Button
                    className="max-md:hidden"
                    onClick={() => setEditing(true)}
                  >
                    {t.catalogue.card.editRecipe}
                  </Button>
                  <button
                    type="button"
                    className="text-small text-accent-text md:hidden"
                    onClick={() => setEditing(true)}
                  >
                    {t.catalogue.card.editRecipe}
                  </button>
                </>
              )}
            </div>
          </div>
          {recipeBody}
        </section>
      )}
      {consumables && p.product && (
        <CardConsumables
          orgId={orgId}
          productId={p.id}
          name={p.name}
          edits={edits}
        />
      )}
      {!consumable && data.points.length > 0 && (
        <CardPrices orgId={orgId} card={data} editsAt={editsAt} />
      )}
      {limits && (p.ingredient || consumable) && (
        <CardLimits
          orgId={orgId}
          productId={p.id}
          name={p.name}
          unit={p.base_unit}
          editsAt={(pointId) =>
            holdsAt(access.data, pointId, "point.purchasing.edit")
          }
        />
      )}
      {!categoryFields && <div className="md:hidden">{hideButton(true)}</div>}
      {categoryFields && edits && (
        <>
          <Button
            large
            className="w-full md:hidden"
            onClick={() => setCopying(true)}
          >
            {t.catalogue.card.similar}
          </Button>
          <PinnedAction>
            <div className="flex gap-3">
              {hideButton(true, "flex-1")}
              <Button
                variant="primary"
                large
                className="flex-2"
                onClick={() => setChanging(true)}
              >
                {t.catalogue.edit}
              </Button>
            </div>
          </PinnedAction>
        </>
      )}
      {editing && (
        <RecipeDialog
          orgId={orgId}
          card={data}
          onClose={() => setEditing(false)}
        />
      )}
      {changing && (
        <CardDialog
          orgId={orgId}
          // The card keeps a hidden category it already has.
          categories={(categories.data ?? []).filter(
            (c) => !c.hidden || c.id === p.category_id,
          )}
          editing={p}
          fields={data.fields}
          categoryFields={categoryFields}
          unitLocked={!unused}
          packContents={packContents}
          sales={sales}
          consumables={consumables}
          onClose={() => setChanging(false)}
        />
      )}
      {copying && (
        <CardDialog
          orgId={orgId}
          categories={(categories.data ?? []).filter((c) => !c.hidden)}
          similar={p}
          fields={data.fields}
          categoryFields={categoryFields}
          packContents={packContents}
          sales={sales}
          consumables={consumables}
          onClose={() => setCopying(false)}
          onAdded={(added) => navigate(`/orgs/${orgId}/catalogue/${added.id}`)}
        />
      )}
      {deleting && (
        <Modal
          kind="confirm"
          title={fill(t.catalogue.card.deleteTitle, { name: p.name })}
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
                {t.catalogue.card.delete}
              </Button>
            </>
          }
        >
          <div className="flex flex-col gap-3">
            <p className="text-body text-text-secondary">
              {t.catalogue.card.deleteText}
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
