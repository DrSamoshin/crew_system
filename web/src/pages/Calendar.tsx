import type { components } from "../api/schema";

type CalendarEvent = components["schemas"]["CalendarEvent"];
/** The days of a month, `YYYY-MM-DD`. */
export function monthDays(month: string): string[] {
  const [year, m] = month.split("-").map(Number) as [number, number];
  const count = new Date(Date.UTC(year, m, 0)).getUTCDate();
  return Array.from(
    { length: count },
    (_, i) => `${month}-${String(i + 1).padStart(2, "0")}`,
  );
}

/** How many days of the week before the month's first day, Monday first. */
export function leadingDays(month: string): number {
  return (new Date(`${month}-01T00:00:00Z`).getUTCDay() + 6) % 7;
}

/** A moment's day on the browser's clock, `YYYY-MM-DD`. */
function localDay(moment: string): string {
  return new Date(moment).toLocaleDateString("en-CA");
}

/** Whether an event meets the day on the browser's clock. */
export function eventOn(e: CalendarEvent, date: string): boolean {
  return localDay(e.starts_at) <= date && date <= localDay(e.ends_at);
}
