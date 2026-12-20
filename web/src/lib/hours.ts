import type { components } from "../api/schema";

export type WeekHours = components["schemas"]["WeekHours"];
export type DayHours = components["schemas"]["DayHours"];

export const weekdays = [
  "monday",
  "tuesday",
  "wednesday",
  "thursday",
  "friday",
  "saturday",
  "sunday",
] as const;
export type Weekday = (typeof weekdays)[number];

const short: Record<Weekday, string> = {
  monday: "Mon",
  tuesday: "Tue",
  wednesday: "Wed",
  thursday: "Thu",
  friday: "Fri",
  saturday: "Sat",
  sunday: "Sun",
};

function day(h: DayHours | undefined, closed: string): string {
  return h === undefined ? closed : `${h.open}–${h.close}`;
}

/**
 * The hours in short: consecutive weekdays with the same hours together, e.g.
 * "Mon–Fri 08:00–20:00, Sat 09:00–18:00, Sun closed".
 */
export function hoursInShort(
  hours: WeekHours,
  // The weekdays' short names and the word for a closed day, in the interface's language.
  words: { short: Record<Weekday, string>; closed: string } = {
    short,
    closed: "closed",
  },
): string {
  const parts: string[] = [];
  let start = 0;
  for (let i = 1; i <= weekdays.length; i++) {
    const prev = day(hours[weekdays[i - 1] as Weekday], words.closed);
    const next =
      i < weekdays.length
        ? day(hours[weekdays[i] as Weekday], words.closed)
        : undefined;
    if (next !== prev) {
      const from = words.short[weekdays[start] as Weekday];
      const to = words.short[weekdays[i - 1] as Weekday];
      parts.push(`${start === i - 1 ? from : `${from}–${to}`} ${prev}`);
      start = i;
    }
  }
  return parts.join(", ");
}

/** Today in a timezone, `YYYY-MM-DD`: a point's own day. */
export function todayIn(timezone: string, now = new Date()): string {
  try {
    return new Intl.DateTimeFormat("en-CA", { timeZone: timezone }).format(now);
  } catch {
    return now.toISOString().slice(0, 10);
  }
}

/** The browser's timezone, the default of a new point. */
export function browserTimezone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone;
}
