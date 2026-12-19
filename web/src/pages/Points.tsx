import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import {
  browserTimezone,
  type DayHours,
  hoursInShort,
  todayIn,
  type WeekHours,
  type Weekday,
  weekdays,
} from "../lib/hours";
import { useAccess } from "../lib/queries";

export type Point = components["schemas"]["Point"];

const input = "rounded border border-gray-300 px-2 py-1";
const primary =
  "rounded-lg bg-black px-4 py-2 text-white disabled:opacity-50 self-start";

/** The server's plain message from a refused request. */
export function message(error: unknown): string {
  return error instanceof Error ? error.message : "Something went wrong.";
}

export function refused(response: Response, error: unknown): never {
  const text =
    typeof error === "object" &&
    error !== null &&
    "error" in error &&
    typeof error.error === "string"
      ? error.error
      : `Something went wrong (${response.status}).`;
  throw new Error(text);
}

export function usePoints(orgId: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "points"],
    queryFn: async () => {
      const { data } = await client.GET("/v1/orgs/{org_id}/points", {
        params: { path: { org_id: orgId } },
      });
      if (data === undefined) {
        throw new Error("points request failed");
      }
      return data;
    },
  });
}

/**
 * Whether the user holds org.points.view and org.points.edit. Without view the screen shows
 * nothing: the list would carry no status, and the card's hours need it. The server checks every
 * change.
 */
export function useRights(orgId: string): { view: boolean; edit: boolean } {
  const access = useAccess(orgId);
  const held = (r: string) =>
    access.data?.rights.some((e) => e.right === r) ?? false;
  return { view: held("org.points.view"), edit: held("org.points.edit") };
}

const noRight = <p>You may not see the organisation's points.</p>;

/** The day after a `YYYY-MM-DD` day. */
export function dayAfter(d: string): string {
  const t = new Date(`${d}T00:00:00Z`);
  t.setUTCDate(t.getUTCDate() + 1);
  return t.toISOString().slice(0, 10);
}

function status(p: Point): string {
  switch (p.status) {
    case "opens":
      return `opens on ${p.opens_on ?? ""}`;
    case "closed":
      return `closed since ${p.closes_on ?? ""}`;
    default:
      return "working";
  }
}

/** Opening hours per weekday: open from and to, or closed. */
function HoursEditor({
  value,
  onChange,
}: {
  value: WeekHours;
  onChange: (h: WeekHours) => void;
}) {
  const set = (d: Weekday, h: DayHours | undefined) => {
    // A weekday left out is closed.
    const next: WeekHours = {};
    for (const w of weekdays) {
      const day = w === d ? h : value[w];
      if (day !== undefined) {
        next[w] = day;
      }
    }
    onChange(next);
  };
  return (
    <fieldset className="flex flex-col gap-1 text-sm">
      <legend className="font-medium">Opening hours</legend>
      {weekdays.map((d) => {
        const h = value[d];
        return (
          <div key={d} className="flex flex-wrap items-center gap-2">
            <label className="flex w-32 items-center gap-1 capitalize">
              <input
                checked={h !== undefined}
                type="checkbox"
                onChange={(e) =>
                  set(
                    d,
                    e.target.checked
                      ? { open: "08:00", close: "20:00" }
                      : undefined,
                  )
                }
              />
              {d}
            </label>
            {h === undefined ? (
              <span className="text-gray-500">closed</span>
            ) : (
              <>
                <input
                  aria-label={`${d} opens`}
                  className={input}
                  type="time"
                  value={h.open}
                  onChange={(e) => set(d, { ...h, open: e.target.value })}
                />
                –
                <input
                  aria-label={`${d} closes`}
                  className={input}
                  type="time"
                  value={h.close}
                  onChange={(e) => set(d, { ...h, close: e.target.value })}
                />
              </>
            )}
          </div>
        );
      })}
    </fieldset>
  );
}

export const weekdaysOpen: WeekHours = {
  monday: { open: "08:00", close: "20:00" },
  tuesday: { open: "08:00", close: "20:00" },
  wednesday: { open: "08:00", close: "20:00" },
  thursday: { open: "08:00", close: "20:00" },
  friday: { open: "08:00", close: "20:00" },
};

function CreatePoint({ orgId }: { orgId: string }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [name, setName] = useState("");
  const [address, setAddress] = useState("");
  const [timezone, setTimezone] = useState(browserTimezone());
  const [opensOn, setOpensOn] = useState(todayIn(browserTimezone()));
  const [hours, setHours] = useState<WeekHours>(weekdaysOpen);
  const create = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/points",
        {
          params: { path: { org_id: orgId } },
          body: {
            name: name.trim(),
            address: address.trim(),
            timezone,
            opens_on: opensOn,
            hours,
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async (p) => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "points"],
      });
      navigate(`/orgs/${orgId}/points/${p.id}`);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate();
  };
  return (
    <form
      aria-label="New point"
      className="flex flex-col gap-3 rounded-lg border border-gray-200 p-3"
      onSubmit={submit}
    >
      <label className="flex flex-col gap-1 text-sm">
        Name
        <input
          className={input}
          maxLength={100}
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1 text-sm">
        Address
        <input
          className={input}
          value={address}
          onChange={(e) => setAddress(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1 text-sm">
        Timezone
        <input
          className={input}
          required
          value={timezone}
          onChange={(e) => setTimezone(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1 text-sm">
        Opening date
        <input
          className={input}
          required
          type="date"
          value={opensOn}
          onChange={(e) => setOpensOn(e.target.value)}
        />
      </label>
      <HoursEditor value={hours} onChange={setHours} />
      {create.isError && <p role="alert">{message(create.error)}</p>}
      <button className={primary} disabled={create.isPending} type="submit">
        Create
      </button>
    </form>
  );
}

/**
 * `/orgs/{org_id}/points`: name, address, status and current hours in short; closed points
 * hidden by default; creating a point with points.edit. See docs/web/organisation.md#points.
 */
export function Points() {
  const { orgId = "" } = useParams();
  const points = usePoints(orgId);
  const { view, edit } = useRights(orgId);
  const [closed, setClosed] = useState(false);
  const [creating, setCreating] = useState(false);
  const list = (points.data ?? []).filter(
    (p) => closed || p.status !== "closed",
  );
  if (!view) {
    return noRight;
  }
  return (
    <section className="flex flex-col gap-4">
      <h1 className="text-xl font-semibold">Points</h1>
      <div className="flex flex-wrap items-center gap-4">
        <label className="flex items-center gap-2 text-sm">
          <input
            checked={closed}
            type="checkbox"
            onChange={(e) => setClosed(e.target.checked)}
          />
          Show closed points
        </label>
        {edit && !creating && (
          <button
            className="text-sm underline"
            type="button"
            onClick={() => setCreating(true)}
          >
            New point
          </button>
        )}
      </div>
      {creating && <CreatePoint orgId={orgId} />}
      {points.isError && <p>Something went wrong.</p>}
      {points.isPending && <p className="text-sm text-gray-500">Loading…</p>}
      <ul className="flex flex-col gap-2">
        {list.map((p) => (
          <li key={p.id} aria-label={p.name}>
            <Link
              className="block rounded-lg border border-gray-200 p-3"
              to={`/orgs/${orgId}/points/${p.id}`}
            >
              <span className="font-medium">{p.name}</span>
              <span className="ml-2 text-sm text-gray-500">{status(p)}</span>
              {p.address !== undefined && p.address !== "" && (
                <span className="block text-sm">{p.address}</span>
              )}
              <span className="block text-sm text-gray-500">
                {hoursInShort(p.hours)}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** Name and address freely; timezone and opening date only while the point has not opened. */
function Details({
  orgId,
  point,
  edit,
}: {
  orgId: string;
  point: Point;
  edit: boolean;
}) {
  const queryClient = useQueryClient();
  const [name, setName] = useState(point.name);
  const [address, setAddress] = useState(point.address ?? "");
  const [timezone, setTimezone] = useState(point.timezone ?? "");
  const [opensOn, setOpensOn] = useState(point.opens_on ?? "");
  const before = point.status === "opens";
  const save = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/points/{point_id}",
        {
          params: { path: { org_id: orgId, point_id: point.id } },
          body: {
            name: name.trim(),
            address: address.trim(),
            timezone,
            opens_on: opensOn,
          },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: ["orgs", orgId, "points"] }),
  });
  return (
    <form
      aria-label="Point"
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <label className="flex flex-col gap-1 text-sm">
        Name
        <input
          className={input}
          disabled={!edit}
          maxLength={100}
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1 text-sm">
        Address
        <input
          className={input}
          disabled={!edit}
          value={address}
          onChange={(e) => setAddress(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1 text-sm">
        Timezone
        <input
          className={input}
          disabled={!edit || !before}
          value={timezone}
          onChange={(e) => setTimezone(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1 text-sm">
        Opening date
        <input
          className={input}
          disabled={!edit || !before}
          min={todayIn(point.timezone ?? "UTC")}
          type="date"
          value={opensOn}
          onChange={(e) => setOpensOn(e.target.value)}
        />
      </label>
      {!before && (
        <p className="text-sm text-gray-500">
          The timezone and opening date no longer change: the point has opened.
        </p>
      )}
      {save.isError && <p role="alert">{message(save.error)}</p>}
      {save.isSuccess && <p role="status">Saved.</p>}
      {edit && (
        <button className={primary} disabled={save.isPending} type="submit">
          Save
        </button>
      )}
    </form>
  );
}

export function useHours(orgId: string, pointId: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "points", pointId, "hours"],
    queryFn: async () => {
      const { data } = await client.GET(
        "/v1/orgs/{org_id}/points/{point_id}/hours",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      if (data === undefined) {
        throw new Error("hours request failed");
      }
      return data;
    },
  });
}

/** The current hours, "change from a date" (today or later) and their history. */
function Hours({
  orgId,
  point,
  edit,
}: {
  orgId: string;
  point: Point;
  edit: boolean;
}) {
  const queryClient = useQueryClient();
  const history = useHours(orgId, point.id);
  const today = todayIn(point.timezone ?? "UTC");
  const [changing, setChanging] = useState(false);
  const [from, setFrom] = useState(
    point.opens_on !== undefined && point.opens_on > today
      ? point.opens_on
      : today,
  );
  const [hours, setHours] = useState<WeekHours>(point.hours);
  const change = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/points/{point_id}/hours",
        {
          params: { path: { org_id: orgId, point_id: point.id } },
          body: { starts_on: from, hours },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      setChanging(false);
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "points"],
      });
    },
  });
  return (
    <section className="flex flex-col gap-2">
      <h2 className="text-lg font-semibold">Hours</h2>
      <p>{hoursInShort(point.hours)}</p>
      {edit && !changing && (
        <button
          className="self-start text-sm underline"
          type="button"
          onClick={() => setChanging(true)}
        >
          Change from a date
        </button>
      )}
      {changing && (
        <form
          aria-label="Change hours"
          className="flex flex-col gap-3 rounded-lg border border-gray-200 p-3"
          onSubmit={(e) => {
            e.preventDefault();
            change.mutate();
          }}
        >
          <label className="flex flex-col gap-1 text-sm">
            From
            <input
              className={input}
              min={today}
              required
              type="date"
              value={from}
              onChange={(e) => setFrom(e.target.value)}
            />
          </label>
          <HoursEditor value={hours} onChange={setHours} />
          {change.isError && <p role="alert">{message(change.error)}</p>}
          <button className={primary} disabled={change.isPending} type="submit">
            Change hours
          </button>
        </form>
      )}
      <h3 className="font-medium">History</h3>
      {history.isError && <p>Something went wrong.</p>}
      <ul className="flex flex-col gap-1 text-sm">
        {history.data?.map((h) => (
          <li key={h.id}>
            From {h.starts_on}: {hoursInShort(h.hours)}
          </li>
        ))}
      </ul>
    </section>
  );
}

/** Close the point from today or later, confirmed. A closed point does not reopen. */
function Close({ orgId, point }: { orgId: string; point: Point }) {
  const queryClient = useQueryClient();
  // Today or later, and after the opening date.
  const today = todayIn(point.timezone ?? "UTC");
  const afterOpening =
    point.opens_on === undefined ? today : dayAfter(point.opens_on);
  const earliest = afterOpening > today ? afterOpening : today;
  const [on, setOn] = useState(earliest);
  const [confirming, setConfirming] = useState(false);
  const close = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/points/{point_id}/close",
        {
          params: { path: { org_id: orgId, point_id: point.id } },
          body: { closes_on: on },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: ["orgs", orgId, "points"] }),
  });
  return (
    <section className="flex flex-col gap-2">
      <h2 className="text-lg font-semibold">Close the point</h2>
      <label className="flex flex-col gap-1 text-sm">
        Closing date
        <input
          className={input}
          min={earliest}
          type="date"
          value={on}
          onChange={(e) => {
            setOn(e.target.value);
            setConfirming(false);
          }}
        />
      </label>
      {!confirming ? (
        <button
          className="self-start text-sm text-red-700 underline"
          type="button"
          onClick={() => setConfirming(true)}
        >
          Close the point
        </button>
      ) : (
        <div className="flex flex-col gap-2 text-sm">
          <p>
            {point.name} stops working from {on}. A closed point does not
            reopen.
          </p>
          <div className="flex gap-3">
            <button
              className="rounded bg-red-700 px-3 py-2 text-white disabled:opacity-50"
              disabled={close.isPending}
              type="button"
              onClick={() => close.mutate()}
            >
              Close from {on}
            </button>
            <button
              className="underline"
              type="button"
              onClick={() => setConfirming(false)}
            >
              Cancel
            </button>
          </div>
        </div>
      )}
      {/* A refusal names what is in the way, e.g. the shifts on or after the date. */}
      {close.isError && <p role="alert">{message(close.error)}</p>}
    </section>
  );
}

/**
 * `/orgs/{org_id}/points/{point_id}`: a point's card. What a point sells and produces is not
 * shown. See docs/web/organisation.md#points.
 */
export function PointCard() {
  const { orgId = "", pointId = "" } = useParams();
  const points = usePoints(orgId);
  const { view, edit } = useRights(orgId);
  if (!view) {
    return noRight;
  }
  if (points.isError) {
    return <p>Something went wrong.</p>;
  }
  if (points.data === undefined) {
    return <p className="text-sm text-gray-500">Loading…</p>;
  }
  const point = points.data.find((p) => p.id === pointId);
  if (point === undefined) {
    return <p>No such point.</p>;
  }
  return (
    <section className="flex max-w-xl flex-col gap-6">
      <Link className="text-sm underline" to={`/orgs/${orgId}/points`}>
        All points
      </Link>
      <h1 className="text-xl font-semibold">
        {point.name}{" "}
        <span className="text-sm font-normal text-gray-500">
          {status(point)}
        </span>
      </h1>
      <Details key={point.id} edit={edit} orgId={orgId} point={point} />
      <Hours
        key={`${point.id}-hours`}
        edit={edit}
        orgId={orgId}
        point={point}
      />
      {edit && point.status !== "closed" && (
        <Close orgId={orgId} point={point} />
      )}
    </section>
  );
}
