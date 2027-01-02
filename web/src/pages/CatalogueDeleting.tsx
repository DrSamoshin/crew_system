import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Link } from "react-router";

import type { components } from "../api/schema";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import { CodedError, message, refused } from "../lib/errors";
import { formatDate } from "../lib/format";
import { fill, useLocale, useT } from "../lib/language";
import { useAccess } from "../lib/queries";
import {
  guestOrderPath,
  pointOrderPath,
  saleRequestsPath,
  shipmentsPath,
} from "../lib/salesOrders";
import { holdsAt, seesSalesAt } from "./Stock";

// Deleting a card for good, or a category no card has (#1392). The server says what stops it before the question is
// asked: then the dialog lists where, has no Delete, and what the reader may open is a link. When something came in the
// way while the question stood open, the refusal shows the same list. See docs/web/catalogue.md#a-card and
// docs/web/catalogue.md#a-category.

type ProductUse = components["schemas"]["ProductUse"];
type OpenCount = components["schemas"]["CategoryOpenCount"];
type Access = components["schemas"]["MyAccess"];

interface Item {
  key: string;
  title: string;
  caption: string;
  to: string | undefined;
}

/** What a refusal with the code names under the parameter; undefined for any other error. */
function namedBy<T>(
  error: Error | null,
  code: string,
  param: string,
): T[] | undefined {
  if (!(error instanceof CodedError) || error.code !== code) {
    return undefined;
  }
  const list = error.params[param];
  return Array.isArray(list) ? (list as T[]) : [];
}

const seesStockAt = (access: Access | undefined, pointId: string) =>
  holdsAt(access, pointId, "point.stock.view") ||
  holdsAt(access, pointId, "point.stock.edit");

const seesCountsAt = (access: Access | undefined, pointId: string) =>
  holdsAt(access, pointId, "point.inventory.view") ||
  holdsAt(access, pointId, "point.inventory.edit");

const buysAt = (access: Access | undefined, pointId: string) =>
  holdsAt(access, pointId, "point.purchasing.view") ||
  holdsAt(access, pointId, "point.purchasing.edit");

/** Where a place opens for this reader; undefined where they may not open it. */
export function placeOf(
  orgId: string,
  use: ProductUse,
  access: Access | undefined,
): string | undefined {
  const point = use.point_id ?? "";
  const other = use.other_point_id ?? "";
  const at = (pointId: string) => `/orgs/${orgId}/points/${pointId}`;
  const id = use.id ?? "";
  switch (use.kind) {
    case "recipe":
    case "goes_with":
      return `/orgs/${orgId}/catalogue/${id}`;
    case "order":
    case "unsettled":
      if (use.order_type === "to_stock") {
        return seesStockAt(access, point)
          ? `${at(point)}/orders/${id}`
          : undefined;
      }
      if (!seesSalesAt(access, point)) {
        return undefined;
      }
      return use.customer === "guest"
        ? guestOrderPath(orgId, point, id)
        : pointOrderPath(orgId, point, id);
    case "restock":
      return seesStockAt(access, point)
        ? `${at(point)}/requests`
        : buysAt(access, point)
          ? `/orgs/${orgId}/purchasing`
          : undefined;
    case "count":
      return seesCountsAt(access, point)
        ? `${at(point)}/counts/${id}`
        : undefined;
    case "request":
      // Nothing opens a guest's request.
      if (use.customer === "guest") {
        return undefined;
      }
      return seesSalesAt(access, point)
        ? saleRequestsPath(orgId, point)
        : other !== "" && seesStockAt(access, other)
          ? `${at(other)}/requests`
          : undefined;
    case "shipment":
      return seesSalesAt(access, point)
        ? shipmentsPath(orgId, point)
        : other !== "" && seesStockAt(access, other)
          ? `${at(other)}/shipments`
          : undefined;
    case "stock":
      // The page of the product there is added by the card, which knows it.
      return seesStockAt(access, point) ? `${at(point)}/stock` : undefined;
  }
}

function useDay() {
  const locale = useLocale();
  return (day: string | undefined) =>
    day === undefined
      ? undefined
      : formatDate(new Date(`${day}T00:00:00Z`), locale, "UTC");
}

const line = (parts: (string | undefined)[]) =>
  parts.filter((p) => p !== undefined && p !== "").join(" · ");

/** The question, or what stops it: with `items` there is no Delete. */
function DeleteDialog({
  title,
  text,
  stoppedTitle,
  stoppedText,
  loadFailed,
  items,
  failed,
  onRetry,
  error,
  pending,
  onDelete,
  onClose,
}: {
  title: string;
  text: string;
  stoppedTitle: string;
  stoppedText: string;
  loadFailed: string;
  /** What stops it; undefined until the server says. */
  items: Item[] | undefined;
  failed: boolean;
  onRetry: () => void;
  /** Any other refusal of deleting. */
  error: Error | null;
  pending: boolean;
  onDelete: () => void;
  onClose: () => void;
}) {
  const t = useT();
  const stopped = items !== undefined && items.length > 0;
  const asks = items !== undefined && items.length === 0;
  let body: ReactNode;
  if (items === undefined) {
    body = failed ? (
      <ErrorPanel title={loadFailed} onRetry={onRetry} />
    ) : (
      <SkeletonRows rows={2} />
    );
  } else if (stopped) {
    body = (
      <>
        <p className="text-body text-text-secondary">{stoppedText}</p>
        <ul aria-label={stoppedTitle} className="flex flex-col">
          {items.map((item) => (
            <li
              key={item.key}
              className="flex flex-col border-b border-border-default py-2 last:border-b-0"
            >
              {item.to === undefined ? (
                <span className="text-body text-text-primary">
                  {item.title}
                </span>
              ) : (
                <Link
                  to={item.to}
                  onClick={onClose}
                  className="self-start text-body text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-accent-default"
                >
                  {item.title}
                </Link>
              )}
              {item.caption !== "" && (
                <span className="text-caption text-text-muted">
                  {item.caption}
                </span>
              )}
            </li>
          ))}
        </ul>
      </>
    );
  } else {
    body = <p className="text-body text-text-secondary">{text}</p>;
  }
  return (
    <Modal
      kind="confirm"
      title={stopped ? stoppedTitle : title}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>
            {stopped ? t.catalogue.stopped.close : t.catalogue.cancel}
          </Button>
          {asks && (
            <Button variant="danger" disabled={pending} onClick={onDelete}>
              {t.catalogue.action.delete}
            </Button>
          )}
        </>
      }
    >
      <div className="flex flex-col gap-3">
        {body}
        {error !== null && <Banner tone="error">{message(error)}</Banner>}
      </div>
    </Modal>
  );
}

/** Asks before a card is deleted for good, or says where it is in use. */
export function DeleteCardDialog({
  orgId,
  product,
  error,
  pending,
  onDelete,
  onClose,
}: {
  orgId: string;
  product: { id: string; name: string };
  error: Error | null;
  pending: boolean;
  onDelete: () => void;
  onClose: () => void;
}) {
  const t = useT();
  const s = t.catalogue.stopped;
  const day = useDay();
  const access = useAccess(orgId);
  const uses = useQuery({
    queryKey: ["orgs", orgId, "products", product.id, "uses"],
    // Asked anew each time the question is opened.
    gcTime: 0,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/products/{product_id}/uses",
        {
          params: { path: { org_id: orgId, product_id: product.id } },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const named = namedBy<ProductUse>(error, "product_in_use", "uses");
  const titleOf = (use: ProductUse): string => {
    const number = String(use.number ?? "");
    const point = use.point_name ?? "";
    switch (use.kind) {
      case "stock":
      case "restock":
      case "count":
        return fill(s[use.kind], { point });
      case "recipe":
      case "goes_with":
        return fill(s[use.kind], { name: use.name ?? "" });
      case "order":
      case "shipment":
      case "unsettled":
        return fill(s[use.kind], { number });
      case "request":
        return use.other_point_name === undefined
          ? s.guestRequest
          : fill(s.request, { point: use.other_point_name });
    }
  };
  const captionOf = (use: ProductUse): string =>
    use.kind === "stock" || use.kind === "restock"
      ? ""
      : line([use.kind === "count" ? undefined : use.point_name, day(use.day)]);
  const items = (named ?? uses.data)?.map((use, i): Item => {
    const to = placeOf(orgId, use, access.data);
    return {
      key: `${use.kind}-${use.point_id ?? ""}-${use.id ?? String(i)}`,
      title: titleOf(use),
      caption: captionOf(use),
      to: use.kind === "stock" && to !== undefined ? `${to}/${product.id}` : to,
    };
  });
  return (
    <DeleteDialog
      title={fill(t.catalogue.card.deleteTitle, { name: product.name })}
      text={fill(t.catalogue.card.deleteText, { name: product.name })}
      stoppedTitle={fill(s.cardTitle, { name: product.name })}
      stoppedText={s.cardText}
      loadFailed={s.loadFailed}
      items={items}
      failed={uses.isError}
      onRetry={() => void uses.refetch()}
      error={named === undefined ? error : null}
      pending={pending}
      onDelete={onDelete}
      onClose={onClose}
    />
  );
}

/** Asks before a category with no cards is deleted, or says at which points a count of it is open. */
export function DeleteCategoryDialog({
  orgId,
  category,
  error,
  pending,
  onDelete,
  onClose,
}: {
  orgId: string;
  category: { id: string; name: string };
  error: Error | null;
  pending: boolean;
  onDelete: () => void;
  onClose: () => void;
}) {
  const t = useT();
  const s = t.catalogue.stopped;
  const day = useDay();
  const access = useAccess(orgId);
  const counts = useQuery({
    queryKey: ["orgs", orgId, "product-categories", category.id, "open-counts"],
    // Asked anew each time the question is opened.
    gcTime: 0,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/product-categories/{product_category_id}/open-counts",
        {
          params: {
            path: { org_id: orgId, product_category_id: category.id },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const named = namedBy<OpenCount>(error, "product_category_counted", "counts");
  const items = (named ?? counts.data)?.map((c): Item => ({
    key: c.id,
    title: fill(s.count, { point: c.point_name }),
    caption: line([day(c.day)]),
    to: seesCountsAt(access.data, c.point_id)
      ? `/orgs/${orgId}/points/${c.point_id}/counts/${c.id}`
      : undefined,
  }));
  return (
    <DeleteDialog
      title={fill(t.catalogue.deleteTitle, { name: category.name })}
      text={t.catalogue.deleteText}
      stoppedTitle={fill(s.categoryTitle, { name: category.name })}
      stoppedText={s.categoryText}
      loadFailed={s.loadFailed}
      items={items}
      failed={counts.isError}
      onRetry={() => void counts.refetch()}
      error={named === undefined ? error : null}
      pending={pending}
      onDelete={onDelete}
      onClose={onClose}
    />
  );
}
