// Dates, times and money in the language of the interface, through the browser's Intl
// (docs/web/design.md, Patterns; docs/web/languages.md, Formats). The English forms are the
// mock-ups': `18 Dec 2026`, `Thu 17 Dec`, `07:30–15:00`, `€1,260.00`. Time is 24-hour, on the
// point's clock where a point is involved (`timeZone`).

/** The locale of the interface's English. */
export const ENGLISH = "en-GB";

/** An amount (the API's Money, a decimal string) in the deployment's currency: `€1,260.00`. */
export function formatMoney(
  amount: string,
  currency: string,
  locale: string = ENGLISH,
): string {
  return new Intl.NumberFormat(locale, {
    style: "currency",
    currency,
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(Number(amount));
}

/** A date with its year: `18 Dec 2026`. */
export function formatDate(
  moment: Date,
  locale: string = ENGLISH,
  timeZone?: string,
): string {
  return new Intl.DateTimeFormat(locale, {
    day: "numeric",
    month: "short",
    year: "numeric",
    timeZone,
  }).format(moment);
}

/** A day of the week with its date: `Thu 17 Dec`. */
export function formatDay(
  moment: Date,
  locale: string = ENGLISH,
  timeZone?: string,
): string {
  return new Intl.DateTimeFormat(locale, {
    weekday: "short",
    day: "numeric",
    month: "short",
    timeZone,
  }).format(moment);
}

/** A 24-hour time: `07:30`. */
export function formatTime(
  moment: Date,
  locale: string = ENGLISH,
  timeZone?: string,
): string {
  return new Intl.DateTimeFormat(locale, {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
    timeZone,
  }).format(moment);
}

/** A span of time: `07:30–15:00`. */
export function formatTimeRange(
  start: Date,
  end: Date,
  locale: string = ENGLISH,
  timeZone?: string,
): string {
  return `${formatTime(start, locale, timeZone)}–${formatTime(end, locale, timeZone)}`;
}
