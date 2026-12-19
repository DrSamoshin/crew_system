import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";

import type { components } from "../api/schema";
import { client } from "../lib/client";

type AuditRecord = components["schemas"]["AuditRecord"];
type Organisation = components["schemas"]["PlatformOrganisation"];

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

const none: Filters = {
  org_id: "",
  user_id: "",
  action: "",
  target_type: "",
  target_id: "",
  from: "",
  to: "",
};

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

function shown(v: unknown): string {
  return v === undefined ? "—" : JSON.stringify(v);
}

function Entry({
  record,
  orgs,
  byUser,
}: {
  record: AuditRecord;
  orgs: Map<string, string>;
  byUser: (id: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const org =
    record.org_id === undefined
      ? "Platform"
      : (orgs.get(record.org_id) ?? record.org_id);
  return (
    <li
      aria-label={`${record.action} ${record.occurred_at}`}
      className="rounded-lg border border-gray-200 p-3 text-sm"
    >
      <button
        aria-expanded={open}
        className="w-full text-left"
        type="button"
        onClick={() => setOpen(!open)}
      >
        <span className="font-medium">{record.action}</span> · {org}
        <span className="block text-gray-500">
          {new Date(record.occurred_at).toLocaleString()}
          {record.target_type !== undefined &&
            ` · ${record.target_type} ${record.target_id ?? ""}`}
        </span>
      </button>
      {record.user_id !== undefined && (
        <button
          className="text-xs text-gray-500 underline"
          type="button"
          onClick={() => byUser(record.user_id ?? "")}
        >
          Only by user {record.user_id}
        </button>
      )}
      {open && (
        <div className="mt-3 flex flex-col gap-3">
          <div>
            <h4 className="font-medium">Request</h4>
            <pre className="overflow-x-auto rounded bg-gray-100 p-2">
              {record.request === undefined
                ? "No request body"
                : JSON.stringify(record.request, null, 2)}
            </pre>
          </div>
          <div>
            <h4 className="font-medium">Changes</h4>
            <table className="w-full text-left">
              <thead>
                <tr>
                  <th>Row</th>
                  <th>Field</th>
                  <th>Before</th>
                  <th>After</th>
                </tr>
              </thead>
              <tbody>
                {difference(record.before, record.after).map((c) => (
                  <tr key={`${c.row}.${c.field}`}>
                    <td className="break-all">{c.row}</td>
                    <td>{c.field}</td>
                    <td className="break-all">{shown(c.before)}</td>
                    <td className="break-all">{shown(c.after)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </li>
  );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="flex flex-col gap-1 text-sm">
      <span>{label}</span>
      {children}
    </label>
  );
}

const input = "rounded border border-gray-300 px-2 py-1";

/**
 * The audit log of every organisation: filters by organisation, who acted, action, target and
 * period; newest first; a record opens to its request and its before and after as a difference of
 * fields. The newest records are read on opening, then again only when the filters are applied,
 * not as they are typed, since every read is itself recorded. Hidden without audit.view. See docs/web/platform.md#audit-log.
 */
export function AuditLog({ organisations }: { organisations: Organisation[] }) {
  const [draft, setDraft] = useState<Filters>(none);
  const [applied, setApplied] = useState<Filters>(none);
  const records = useRecords(applied);
  const orgs = new Map(organisations.map((o) => [o.id, o.name]));
  const set =
    (key: keyof Filters) =>
    (e: { target: { value: string } }): void => {
      setDraft({ ...draft, [key]: e.target.value });
    };

  if (records.data === null) {
    return null;
  }
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-lg font-semibold">Audit log</h2>
      <form
        className="grid grid-cols-1 gap-2 sm:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault();
          setApplied(draft);
        }}
      >
        <Field label="Organisation">
          <select
            className={input}
            value={draft.org_id}
            onChange={set("org_id")}
          >
            <option value="">Any</option>
            {organisations.map((o) => (
              <option key={o.id} value={o.id}>
                {o.name}
              </option>
            ))}
          </select>
        </Field>
        <Field label="Who acted (user id)">
          <input
            className={input}
            value={draft.user_id}
            onChange={set("user_id")}
          />
        </Field>
        <Field label="Action">
          <input
            className={input}
            value={draft.action}
            onChange={set("action")}
          />
        </Field>
        <Field label="Target table">
          <input
            className={input}
            value={draft.target_type}
            onChange={set("target_type")}
          />
        </Field>
        <Field label="Target id">
          <input
            className={input}
            value={draft.target_id}
            onChange={set("target_id")}
          />
        </Field>
        <Field label="From">
          <input
            className={input}
            type="date"
            value={draft.from}
            onChange={set("from")}
          />
        </Field>
        <Field label="To">
          <input
            className={input}
            type="date"
            value={draft.to}
            onChange={set("to")}
          />
        </Field>
        <button
          className="self-end rounded-lg bg-black px-4 py-2 text-white"
          type="submit"
        >
          Apply
        </button>
      </form>
      {records.isError && <p>Something went wrong. Check the filters.</p>}
      {records.isPending && <p className="text-sm text-gray-500">Loading…</p>}
      {records.data?.length === 0 && <p>No records.</p>}
      <ul className="flex flex-col gap-2">
        {records.data?.map((r) => (
          <Entry
            key={r.id}
            byUser={(id) => {
              const next = { ...draft, user_id: id };
              setDraft(next);
              setApplied(next);
            }}
            orgs={orgs}
            record={r}
          />
        ))}
      </ul>
    </section>
  );
}
