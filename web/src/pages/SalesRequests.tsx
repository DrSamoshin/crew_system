import { useMutation, useQuery } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { Link, useNavigate } from "react-router";

import type { components } from "../api/schema";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { pinnedFilters } from "../components/ui/pinned";
import { Segmented } from "../components/ui/Segmented";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { formatDay } from "../lib/format";
import { fill, useLocale, useT } from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { pointOrderPath, saleRequestsKey } from "../lib/salesOrders";
import { useRefreshPointOrders } from "./pointOrders";
import {
  hasLiveOrder,
  type Request,
  RequestBadge,
  useRequestWhat,
} from "./requestRows";

// Requests in Sales (#1369), from the mock-up "sales requests": what other points ask this one for, the nearest day
// first. A row says from which point and who of it, for which day, what and the comment, with Decline, which asks for a
// reason that may be left empty, and Accept, which writes nothing and opens the window of the order (SalesRequestOrder).
// New / Accepted and declined switches the list: an accepted one says how far its order has got and opens it, with what
// was asked beside what is in the order and later what came; a declined one says its reason. One whose order was
// cancelled stands among the new again. A request is neither changed nor cancelled here. Guests cannot ask yet, so all
// of them are of points. See docs/web/sales.md#requests.

type SalePoint = components["schemas"]["SalePoint"];

const LISTS = ["new", "answered"] as const;

/** What other points ask the point for: what waits for its answer, which the tab counts, or what it answered. */
export function useSaleRequests(
  orgId: string,
  pointId: string,
  list: (typeof LISTS)[number],
  enabled = true,
) {
  return useQuery({
    queryKey: [...saleRequestsKey(orgId, pointId), list],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/sales/points/{point_id}/requests",
        {
          params: {
            path: { org_id: orgId, point_id: pointId },
            query: list === "answered" ? { answered: true } : {},
          },
        },
      );
      return (data ?? refused(response, error)).requests;
    },
    enabled: enabled && pointId !== "",
  });
}

export function SalesRequests({
  orgId,
  point,
  onAccept,
}: {
  orgId: string;
  point: SalePoint;
  /** Opens the window of the request's order. */
  onAccept: (request: Request) => void;
}) {
  const t = useT();
  const f = t.sales.requests;
  const locale = useLocale();
  const navigate = useNavigate();
  const what = useRequestWhat();
  const refresh = useRefreshPointOrders(orgId, point.id);
  const [{ status: list }, set] = useListView({ status: LISTS });
  const requests = useSaleRequests(orgId, point.id, list);
  const [declining, setDeclining] = useState<Request | undefined>();
  // The block of the list, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(requests.data !== undefined, block);

  const answered = list === "answered";
  const day = (r: Request) =>
    formatDay(new Date(`${r.needed_on}T00:00:00Z`), locale, "UTC");
  const secondary = (r: Request, forDay = false) =>
    [
      f.point,
      forDay ? fill(f.forDay, { day: day(r) }) : undefined,
      r.asked_by_name,
      r.comment,
    ]
      .filter((part) => part !== undefined && part !== "")
      .join(" \u00b7 ");
  const reason = (r: Request): ReactNode =>
    r.status === "declined" &&
    r.decline_reason !== undefined && (
      <span className="text-caption text-text-muted">
        {fill(t.stock.requests.reason, { reason: r.decline_reason })}
      </span>
    );
  const steps = (r: Request) =>
    point.edit && (
      <>
        <Button className="max-md:flex-1" onClick={() => setDeclining(r)}>
          {f.decline}
        </Button>
        <Button
          variant="primary"
          className="max-md:flex-1"
          onClick={() => onAccept(r)}
        >
          {f.accept}
        </Button>
      </>
    );

  let body: ReactNode;
  if (requests.isError) {
    body = (
      <ErrorPanel title={f.failed} onRetry={() => void requests.refetch()} />
    );
  } else if (requests.data === undefined) {
    body = <SkeletonRows rows={4} />;
  } else if (requests.data.length === 0) {
    body = <EmptyState title={answered ? f.emptyAnswered : f.empty} />;
  } else {
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            scrolls
            onBlock={setBlock}
            opensRows={answered}
            columns={[
              { label: f.from },
              { label: f.for },
              { label: f.what },
              answered
                ? { label: f.status }
                : { label: "", align: "right" as const },
            ]}
          >
            {requests.data.map((r) => {
              const opens = answered && hasLiveOrder(r) ? r.order : undefined;
              return (
                <TableRow
                  key={r.id}
                  {...(opens !== undefined && {
                    onOpen: () =>
                      void navigate(pointOrderPath(orgId, point.id, opens.id)),
                  })}
                >
                  <TableCell>
                    <RowTitle
                      title={r.customer_point.name}
                      secondary={secondary(r)}
                    />
                  </TableCell>
                  <TableCell>{day(r)}</TableCell>
                  <TableCell>
                    <span className="flex flex-col">
                      <span>{what(r)}</span>
                      {reason(r)}
                    </span>
                  </TableCell>
                  {answered ? (
                    <TableCell>
                      <RequestBadge request={r} />
                    </TableCell>
                  ) : (
                    <TableCell align="right">
                      <span className="inline-flex items-center gap-2">
                        {steps(r)}
                      </span>
                    </TableCell>
                  )}
                  {answered && opens === undefined && (
                    <TableCell>{null}</TableCell>
                  )}
                </TableRow>
              );
            })}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {requests.data.map((r) => (
            <li
              key={r.id}
              className="flex flex-col gap-1 rounded-card border border-border-default bg-bg-canvas p-4"
            >
              <span className="flex items-center justify-between gap-3">
                <span className="text-body-strong text-text-primary">
                  {r.customer_point.name}
                </span>
                {answered && <RequestBadge request={r} />}
              </span>
              <span className="text-caption text-text-muted">
                {secondary(r, true)}
              </span>
              <span className="text-small text-text-secondary">{what(r)}</span>
              {reason(r)}
              {answered
                ? hasLiveOrder(r) &&
                  r.order !== undefined && (
                    <Link
                      to={pointOrderPath(orgId, point.id, r.order.id)}
                      className="mt-1 self-start text-small text-accent-text"
                    >
                      {fill(f.openOrder, { n: String(r.order.number) })}
                    </Link>
                  )
                : point.edit && (
                    <span className="mt-1 flex gap-3">{steps(r)}</span>
                  )}
            </li>
          ))}
        </ul>
      </>
    );
  }
  return (
    <div className="flex flex-col gap-4">
      <div className={`*:w-full *:*:flex-1 md:*:w-90 ${pinnedFilters}`}>
        <Segmented
          label={f.filter}
          options={LISTS.map((v) => ({ value: v, label: f.filters[v] }))}
          value={list}
          onChange={(status) => set({ status })}
        />
      </div>
      {body}
      {declining !== undefined && (
        <DeclineDialog
          orgId={orgId}
          pointId={point.id}
          request={declining}
          onClose={() => setDeclining(undefined)}
          onDone={() => {
            setDeclining(undefined);
            void refresh();
          }}
        />
      )}
    </div>
  );
}

/** Decline, with an optional reason of up to 300 characters. */
function DeclineDialog({
  orgId,
  pointId,
  request,
  onClose,
  onDone,
}: {
  orgId: string;
  pointId: string;
  request: Request;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useT();
  const f = t.sales.requests;
  const [reason, setReason] = useState("");
  const decline = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/stock/points/{point_id}/requests/{request_id}/decline",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, request_id: request.id },
          },
          body: reason.trim() === "" ? {} : { reason: reason.trim() },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: onDone,
  });
  return (
    <Modal
      kind="confirm"
      title={f.declineTitle}
      context={request.customer_point.name}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{f.keep}</Button>
          <Button
            variant="danger"
            disabled={decline.isPending}
            onClick={() => decline.mutate()}
          >
            {f.decline}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <Input
          label={f.declineReason}
          hint={f.declineHelp}
          maxLength={300}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
        />
        {decline.error !== null && (
          <Banner tone="error">{message(decline.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}
