import { useQuery } from "@tanstack/react-query";

import type { components } from "../api/schema";
import { client } from "../lib/client";

type AuditRecord = components["schemas"]["AuditRecord"];
/** The filters of the log; empty fields are not sent. */
export interface Filters {
  org_id: string;
  user_id: string;
  action: string;
  target_type: string;
  target_id: string;
  /** Days, `YYYY-MM-DD`, both included. */
  from: string;
  to: string;
}

/** The query of the API: the period's days as instants, its end exclusive. */
export function query(f: Filters) {
  const q: Record<string, string> = {};
  for (const key of [
    "org_id",
    "user_id",
    "action",
    "target_type",
    "target_id",
  ] as const) {
    const v = f[key].trim();
    if (v !== "") {
      q[key] = v;
    }
  }
  if (f.from !== "") {
    q.from = new Date(`${f.from}T00:00:00`).toISOString();
  }
  if (f.to !== "") {
    const end = new Date(`${f.to}T00:00:00`);
    end.setDate(end.getDate() + 1);
    q.to = end.toISOString();
  }
  return q;
}

/** The records, newest first, or null without audit.view. Reading the log is itself recorded. */
export function useRecords(filters: Filters) {
  return useQuery({
    queryKey: ["platform", "audit-records", filters],
    queryFn: async (): Promise<AuditRecord[] | null> => {
      const { data, response } = await client.GET(
        "/v1/platform/audit-records",
        {
          params: { query: query(filters) },
        },
      );
      if (data !== undefined) {
        return data;
      }
      if (response.status === 404) {
        return null;
      }
      throw new Error("audit request failed");
    },
  });
}

/** One changed field of a row: before and after, either absent when the row was created or deleted. */
export interface Change {
  row: string;
  field: string;
  before?: unknown;
  after?: unknown;
}

/** The before and after of a record as a difference of fields: only the fields that changed. */
export function difference(
  before: AuditRecord["before"],
  after: AuditRecord["after"],
): Change[] {
  const out: Change[] = [];
  const rows = [...new Set([...Object.keys(before), ...Object.keys(after)])];
  for (const row of rows.sort()) {
    const b = before[row] ?? {};
    const a = after[row] ?? {};
    const fields = [...new Set([...Object.keys(b), ...Object.keys(a)])];
    for (const field of fields.sort()) {
      if (JSON.stringify(b[field]) !== JSON.stringify(a[field])) {
        out.push({ row, field, before: b[field], after: a[field] });
      }
    }
  }
  return out;
}

type AuditActor = components["schemas"]["AuditActor"];

/**
 * Who acted in the log, by name: the users with records in it, within the organisation when one is
 * given (the audit_filters feature). Not recorded, unlike a read of the log.
 */
export function useAuditActors(orgId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["platform", "audit-actors", orgId],
    enabled,
    queryFn: async (): Promise<AuditActor[]> => {
      const { data } = await client.GET("/v1/platform/audit-actors", {
        params: { query: orgId === "" ? {} : { org_id: orgId } },
      });
      if (data === undefined) {
        throw new Error("who acted could not be read");
      }
      return data;
    },
  });
}

/**
 * The actions in the log: those with records in it, within the organisation when one is given,
 * each once (the audit_filters feature). Not recorded, unlike a read of the log.
 */
export function useAuditActions(orgId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["platform", "audit-actions", orgId],
    enabled,
    queryFn: async (): Promise<string[]> => {
      const { data } = await client.GET("/v1/platform/audit-actions", {
        params: { query: orgId === "" ? {} : { org_id: orgId } },
      });
      if (data === undefined) {
        throw new Error("the actions could not be read");
      }
      return data;
    },
  });
}

/** A day as `YYYY-MM-DD` in local time. */
export function day(d: Date): string {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

export type Preset = "today" | "last7" | "last30" | "thisMonth";

/** The days of a preset period, both included, ending today. */
export function presetPeriod(
  preset: Preset,
  today: Date,
): { from: string; to: string } {
  const start = new Date(
    today.getFullYear(),
    today.getMonth(),
    today.getDate(),
  );
  if (preset === "last7") {
    start.setDate(start.getDate() - 6);
  } else if (preset === "last30") {
    start.setDate(start.getDate() - 29);
  } else if (preset === "thisMonth") {
    start.setDate(1);
  }
  return { from: day(start), to: day(today) };
}
