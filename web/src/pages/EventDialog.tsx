import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { input, message, primary, refused } from "./Staff";

type CalendarEvent = components["schemas"]["CalendarEvent"];

/** A moment as a `datetime-local` value on the browser's clock. */
export function localInput(moment: string): string {
  const d = new Date(moment);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** A `datetime-local` value on the browser's clock as a moment. */
export function moment(local: string): string {
  return new Date(local).toISOString();
}

/**
 * The event dialog of an employee's calendar, with org.events.edit: name, start, end, address
 * and the participants — this employee by default, others added. The event shows in every
 * participant's calendar and is changed or deleted from any of them. See
 * docs/web/calendar.md#adding-an-event and docs/operations/staff/events.md.
 */
export function EventDialog({
  orgId,
  employeeId,
  event,
  onDone,
}: {
  orgId: string;
  employeeId: string;
  /** The event to change, with its participants; none to add one. */
  event?: CalendarEvent | undefined;
  onDone: () => void;
}) {
  const queryClient = useQueryClient();
  const [name, setName] = useState(event?.name ?? "");
  const [from, setFrom] = useState(
    event !== undefined ? localInput(event.starts_at) : "",
  );
  const [to, setTo] = useState(
    event !== undefined ? localInput(event.ends_at) : "",
  );
  const [address, setAddress] = useState(event?.address ?? "");
  const [people, setPeople] = useState<string[]>(
    event?.participants ?? [employeeId],
  );
  const employees = useQuery({
    queryKey: ["orgs", orgId, "staff", "for-events"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/staff",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });

  async function refresh() {
    await queryClient.invalidateQueries({ queryKey: ["orgs", orgId] });
    onDone();
  }

  const save = useMutation({
    mutationFn: async () => {
      const body = {
        name: name.trim(),
        starts_at: moment(from),
        ends_at: moment(to),
        ...(address.trim() !== "" && { address: address.trim() }),
        participants: people,
      };
      const { data, error, response } =
        event === undefined
          ? await client.POST("/v1/orgs/{org_id}/events", {
              params: { path: { org_id: orgId } },
              body,
            })
          : await client.PUT("/v1/orgs/{org_id}/events/{event_id}", {
              params: { path: { org_id: orgId, event_id: event.id } },
              body,
            });
      return data ?? refused(response, error);
    },
    onSuccess: refresh,
  });
  const remove = useMutation({
    mutationFn: async () => {
      if (event === undefined) {
        return;
      }
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/events/{event_id}",
        { params: { path: { org_id: orgId, event_id: event.id } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: refresh,
  });

  function submit(e: FormEvent) {
    e.preventDefault();
    save.mutate();
  }

  const busy = save.isPending || remove.isPending;
  const failed = [save, remove].find((m) => m.isError);
  const toggle = (id: string, on: boolean) =>
    setPeople((p) => (on ? [...p, id] : p.filter((x) => x !== id)));
  // Participants no longer in the list the reader sees stay, named as such.
  const known = new Set((employees.data ?? []).map((e) => e.id));
  const others =
    employees.data === undefined
      ? 0
      : people.filter((p) => !known.has(p)).length;

  return (
    <form
      aria-label={event === undefined ? "Add an event" : "Change the event"}
      className="flex max-w-md flex-col gap-2 rounded-lg border border-gray-200 p-3 text-sm"
      onSubmit={submit}
    >
      <label className="flex flex-col gap-1">
        Name
        <input
          className={input}
          maxLength={200}
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <div className="flex flex-wrap gap-3">
        <label className="flex flex-col gap-1">
          Start
          <input
            className={input}
            required
            type="datetime-local"
            value={from}
            onChange={(e) => setFrom(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          End
          <input
            className={input}
            min={from}
            required
            type="datetime-local"
            value={to}
            onChange={(e) => setTo(e.target.value)}
          />
        </label>
      </div>
      <label className="flex flex-col gap-1">
        Address
        <input
          className={input}
          value={address}
          onChange={(e) => setAddress(e.target.value)}
        />
      </label>
      <fieldset className="flex flex-col gap-1">
        <legend>Participants</legend>
        {(employees.data ?? []).map((e) => (
          <label key={e.id} className="flex items-center gap-2">
            <input
              checked={people.includes(e.id)}
              type="checkbox"
              onChange={(x) => toggle(e.id, x.target.checked)}
            />
            {e.name}
          </label>
        ))}
        {others > 0 && (
          <p className="text-gray-600">
            and {others} more you do not see in the list
          </p>
        )}
      </fieldset>
      <div className="flex gap-3">
        <button className={primary} disabled={busy} type="submit">
          Save
        </button>
        {event !== undefined && (
          <button
            className="underline"
            disabled={busy}
            type="button"
            onClick={() => {
              if (window.confirm("Delete this event?")) {
                remove.mutate();
              }
            }}
          >
            Delete
          </button>
        )}
        <button className="underline" type="button" onClick={onDone}>
          Cancel
        </button>
      </div>
      {failed !== undefined && <p role="alert">{message(failed.error)}</p>}
    </form>
  );
}
