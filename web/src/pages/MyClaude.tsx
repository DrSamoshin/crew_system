import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useLocation } from "react-router";

import type { components } from "../api/schema";
import { DesignOrgFrame } from "../components/DesignFrame";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Modal } from "../components/ui/Dialog";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { formatDate, formatTime } from "../lib/format";
import { fill, useLocale, useT } from "../lib/language";
import { useMyClaude, useMyOrganisations, useSession } from "../lib/queries";

// My Claude (behind the claude flag): how to connect Claude and the user's connections, from the
// user's menu. See docs/web/claude.md#my-claude.

type Connection = components["schemas"]["ClaudeConnection"];

/** The address Claude connects to: this deployment's own /mcp. */
export function mcpAddress(): string {
  return `${window.location.origin}/mcp`;
}

/** When a moment was: today with its time, otherwise its date. */
function when(
  moment: Date,
  locale: string,
  today: (time: string) => string,
  now = new Date(),
): string {
  return formatDate(moment, locale) === formatDate(now, locale)
    ? today(formatTime(moment, locale))
    : formatDate(moment, locale);
}

function CopyAddress() {
  const t = useT();
  const address = mcpAddress();
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  const copy = () => {
    // The clipboard is missing outside a secure context; the address can still be selected.
    const write =
      navigator.clipboard === undefined
        ? Promise.reject(new Error("no clipboard"))
        : navigator.clipboard.writeText(address);
    void write.then(
      () => setState("copied"),
      () => setState("failed"),
    );
  };
  const label = state === "copied" ? t.claude.mine.copied : undefined;
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-3 md:flex-row md:gap-4">
        <input
          aria-label={t.claude.mine.address}
          readOnly
          value={address}
          onFocus={(e) => e.target.select()}
          className="h-10 min-w-0 flex-1 rounded-control border border-border-control bg-bg-subtle px-3 text-body text-text-primary focus:outline-none"
        />
        <Button
          className="h-10 max-md:hidden"
          aria-label={t.claude.mine.copyTheAddress}
          onClick={copy}
        >
          {label ?? t.claude.mine.copy}
        </Button>
        <Button large className="md:hidden" onClick={copy}>
          {label ?? t.claude.mine.copyTheAddress}
        </Button>
      </div>
      {state === "failed" && (
        <span className="text-caption text-status-missed-text">
          {t.claude.mine.copyFailed}
        </span>
      )}
      <span className="text-caption text-text-muted max-md:hidden">
        {t.claude.mine.works}
      </span>
    </div>
  );
}

function HowToConnect() {
  const t = useT();
  const steps = [
    [t.claude.mine.step1, t.claude.mine.step1],
    [t.claude.mine.step2, t.claude.mine.step2Short],
    [t.claude.mine.step3, t.claude.mine.step3],
  ];
  return (
    <Card title={t.claude.mine.howTo}>
      <ol className="flex flex-col gap-2">
        {steps.map(([desktop, phone], i) => (
          <li key={desktop} className="flex gap-4 text-body text-text-primary">
            <span className="w-2 shrink-0 text-accent-text">{i + 1}</span>
            <span className="max-md:hidden">{desktop}</span>
            <span className="md:hidden">{phone}</span>
          </li>
        ))}
      </ol>
      <CopyAddress />
    </Card>
  );
}

function Disconnect({
  connection,
  onClose,
}: {
  connection: Connection;
  onClose: () => void;
}) {
  const t = useT();
  const queries = useQueryClient();
  const disconnect = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/me/claude/{connection_id}",
        { params: { path: { connection_id: connection.id } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await queries.invalidateQueries({ queryKey: ["me", "claude"] });
      onClose();
    },
  });
  const application = connection.application;
  return (
    <Modal
      kind="confirm"
      title={fill(t.claude.mine.disconnectTitle, { application })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.claude.mine.cancel}</Button>
          <Button
            variant="danger"
            disabled={disconnect.isPending}
            onClick={() => disconnect.mutate()}
          >
            {t.claude.mine.disconnect}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-body text-text-secondary">
          {fill(t.claude.mine.disconnectText, { application })}
        </p>
        {disconnect.isError && (
          <Banner tone="error">{message(disconnect.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

function ConnectionRow({
  connection,
  onDisconnect,
}: {
  connection: Connection;
  onDisconnect: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const today = (time: string) => fill(t.claude.mine.today, { time });
  const used =
    connection.last_used_at === undefined
      ? undefined
      : when(new Date(connection.last_used_at), locale, today);
  const since = fill(t.claude.mine.since, {
    date: formatDate(new Date(connection.since), locale),
  });
  const reads = fill(t.claude.mine.reads, {
    organisations: connection.organisations.map((o) => o.name).join(", "),
  });
  return (
    <li className="flex items-center justify-between gap-4 border-border-default max-md:items-start max-md:rounded-card max-md:border max-md:bg-bg-canvas max-md:p-4 md:border-t md:py-4">
      <div className="flex min-w-0 flex-col gap-1">
        <span className="text-body-strong text-text-primary">
          {connection.application}
        </span>
        <span className="text-caption text-text-muted">
          {since} ·{" "}
          {used === undefined
            ? t.claude.mine.notUsed
            : fill(t.claude.mine.lastUsed, { when: used })}
        </span>
        <span className="text-caption text-text-secondary">{reads}</span>
      </div>
      <Button
        variant="danger-outline"
        className="max-md:hidden"
        aria-label={`${t.claude.mine.disconnect} ${connection.application}`}
        onClick={onDisconnect}
      >
        {t.claude.mine.disconnect}
      </Button>
      <button
        type="button"
        className="text-body text-status-missed-text md:hidden"
        aria-label={`${t.claude.mine.disconnect} ${connection.application}`}
        onClick={onDisconnect}
      >
        {t.claude.mine.disconnect}
      </button>
    </li>
  );
}

function Connections({ list }: { list: Connection[] }) {
  const t = useT();
  const [leaving, setLeaving] = useState<Connection>();
  // On a desktop one card with a row per connection; on a phone a card per connection.
  return (
    <>
      <section className="flex flex-col md:gap-4 md:rounded-card md:border md:border-border-default md:bg-bg-canvas md:p-5">
        <h3 className="text-h3 text-text-primary max-md:hidden">
          {t.claude.mine.connections}
        </h3>
        {list.length === 0 ? (
          <p className="text-body text-text-muted">{t.claude.mine.none}</p>
        ) : (
          <ul className="flex flex-col max-md:gap-3">
            {list.map((c) => (
              <ConnectionRow
                key={c.id}
                connection={c}
                onDisconnect={() => setLeaving(c)}
              />
            ))}
          </ul>
        )}
      </section>
      {leaving !== undefined && (
        <Disconnect
          connection={leaving}
          onClose={() => setLeaving(undefined)}
        />
      )}
    </>
  );
}

/** The page, inside an organisation's frame as on the mock-up. */
export function MyClaude() {
  const t = useT();
  const mine = useMyClaude();
  return (
    <div className="flex max-w-2xl flex-col gap-6">
      <div className="flex flex-col gap-0.5">
        <h1 className="text-h1 text-text-primary">{t.claude.mine.title}</h1>
        <p className="text-small text-text-muted max-md:hidden">
          {t.claude.mine.subtitle}
        </p>
        <p className="text-small text-text-muted md:hidden">
          {t.claude.mine.subtitleShort}
        </p>
      </div>
      {mine.isPending && <SkeletonRows />}
      {mine.isError && (
        <ErrorPanel
          title={t.claude.mine.loadFailed}
          onRetry={() => void mine.refetch()}
        />
      )}
      {mine.data === null && (
        <Banner tone="info">{t.claude.mine.notAvailable}</Banner>
      )}
      {mine.data !== undefined && mine.data !== null && (
        <>
          <HowToConnect />
          <Connections list={mine.data} />
          <p className="text-caption text-text-muted">
            {t.claude.mine.endsByItself}
          </p>
        </>
      )}
    </div>
  );
}

/**
 * /me/claude: the user's own page, at the address the API's /v1/me/claude repeats, drawn in the frame
 * of the organisation the user came from (the user's menu says which), or else their first, as the
 * mock-up draws it with no section chosen. See docs/web/claude.md#my-claude.
 */
export function MyClaudeFrame({
  me,
  costs,
  report,
  equipment,
}: {
  me: boolean;
  costs: boolean;
  report: boolean;
  equipment: boolean;
}) {
  const session = useSession();
  const mine = useMyOrganisations(session.data === true);
  const { state } = useLocation();
  const from = (state as { orgId?: string } | null)?.orgId;
  const list = mine.data?.organisations ?? [];
  const orgId =
    list.find((o) => o.id === from)?.id ??
    list.find((o) => o.active && o.employee)?.id ??
    list[0]?.id;
  return (
    <DesignOrgFrame
      orgId={orgId ?? ""}
      me={me}
      costs={costs}
      report={report}
      equipment={equipment}
      claude
    />
  );
}
