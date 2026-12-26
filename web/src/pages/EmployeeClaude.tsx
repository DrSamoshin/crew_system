import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Modal } from "../components/ui/Dialog";
import { client } from "../lib/client";
import { message, refused } from "../lib/errors";
import { formatDate, formatTime } from "../lib/format";
import { fill, useLocale, useT } from "../lib/language";

// Claude on an employee's card (behind the claude flag): beside the account, only while the
// employee's Claude reads this organisation — one block however many applications — and with
// staff.edit Disconnect, confirmed. See docs/web/claude.md#on-an-employees-card.

function useEmployeeClaude(orgId: string, employeeId: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "employees", employeeId, "claude"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/employees/{employee_id}/claude",
        { params: { path: { org_id: orgId, employee_id: employeeId } } },
      );
      return data ?? refused(response, error);
    },
  });
}

/** When a moment was: today with its time, otherwise its date. */
function when(moment: Date, locale: string, today: (time: string) => string) {
  return formatDate(moment, locale) === formatDate(new Date(), locale)
    ? today(formatTime(moment, locale))
    : formatDate(moment, locale);
}

function Disconnect({
  orgId,
  employeeId,
  name,
  onClose,
}: {
  orgId: string;
  employeeId: string;
  name: string;
  onClose: () => void;
}) {
  const t = useT();
  const queries = useQueryClient();
  const disconnect = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/employees/{employee_id}/claude",
        { params: { path: { org_id: orgId, employee_id: employeeId } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await queries.invalidateQueries({
        queryKey: ["orgs", orgId, "employees", employeeId, "claude"],
      });
      onClose();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.claude.card.disconnectTitle, { name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.claude.card.cancel}</Button>
          <Button
            variant="danger"
            disabled={disconnect.isPending}
            onClick={() => disconnect.mutate()}
          >
            {t.claude.card.disconnect}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-body text-text-secondary">
          {fill(t.claude.card.disconnectText, { name })}
        </p>
        {disconnect.isError && (
          <Banner tone="error">{message(disconnect.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** The block; nothing while the employee's Claude does not read this organisation. */
export function EmployeeClaude({
  orgId,
  employeeId,
  name,
  disconnect,
}: {
  orgId: string;
  employeeId: string;
  name: string;
  // staff.edit: Disconnect is offered.
  disconnect: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const claude = useEmployeeClaude(orgId, employeeId);
  const [leaving, setLeaving] = useState(false);
  const c = claude.data;
  if (c === undefined || !c.connected || c.since === undefined) {
    return null;
  }
  const today = (time: string) => fill(t.claude.card.today, { time });
  const action = "self-start text-body text-status-missed-text hover:underline";
  return (
    <Card
      title={t.claude.card.title}
      action={
        disconnect && (
          <button
            type="button"
            className={`${action} lg:hidden`}
            onClick={() => setLeaving(true)}
          >
            {t.claude.card.disconnectShort}
          </button>
        )
      }
    >
      <div className="flex flex-col gap-4">
        <div className="flex flex-col gap-1">
          <span className="text-body text-text-primary">
            {fill(t.claude.card.since, {
              date: formatDate(new Date(c.since), locale),
            })}
          </span>
          <span className="text-small text-text-muted">
            {c.last_used_at === undefined
              ? t.claude.card.notUsed
              : fill(t.claude.card.lastUsed, {
                  when: when(new Date(c.last_used_at), locale, today),
                })}
          </span>
        </div>
        {disconnect && (
          <button
            type="button"
            className={`${action} max-lg:hidden`}
            onClick={() => setLeaving(true)}
          >
            {t.claude.card.disconnect}
          </button>
        )}
      </div>
      {leaving && (
        <Disconnect
          orgId={orgId}
          employeeId={employeeId}
          name={name}
          onClose={() => setLeaving(false)}
        />
      )}
    </Card>
  );
}
