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

/**
 * The number of a product's field (the API's decimal string), its thousands parted from 10,000 up: a year
 * reads `2025` and a height `1900` (docs/operations/catalog/product-fields.md).
 */
export function formatFieldNumber(
  number: string,
  locale: string = ENGLISH,
): string {
  const n = Number(number);
  return new Intl.NumberFormat(locale, {
    maximumFractionDigits: 4,
    useGrouping: n >= 10_000,
  }).format(n);
}

/**
 * Russian as docs/web/languages.md#formats writes it: no "г." after the year and no comma after
 * the weekday — `18 дек. 2026`, `чт 17 дек.`.
 */
function russian(text: string, locale: string): string {
  if (!locale.startsWith("ru")) {
    return text;
  }
  return text.replace(/\s?г\.$/, "").replace(/^([^\s,]+), /, "$1 ");
}

/** Whether a text is a day as the API writes it, `2026-12-18`, for one that comes from an address. */
export function isDay(text: string): boolean {
  const at = new Date(`${text}T00:00:00Z`);
  // A day past the end of its month may be read as one of the next month.
  return !Number.isNaN(at.getTime()) && at.toISOString().slice(0, 10) === text;
}

/** A date with its year: `18 Dec 2026`, `18 дек. 2026`. */
export function formatDate(
  moment: Date,
  locale: string = ENGLISH,
  timeZone?: string,
): string {
  return russian(
    new Intl.DateTimeFormat(locale, {
      day: "numeric",
      month: "short",
      year: "numeric",
      timeZone,
    }).format(moment),
    locale,
  );
}

/** A day of the week with its date: `Thu 17 Dec`. */
export function formatDay(
  moment: Date,
  locale: string = ENGLISH,
  timeZone?: string,
): string {
  return russian(
    new Intl.DateTimeFormat(locale, {
      weekday: "short",
      day: "numeric",
      month: "short",
      timeZone,
    }).format(moment),
    locale,
  );
}

/** A day without its year: `1 Dec`, `1 дек.`. */
export function formatShortDate(
  moment: Date,
  locale: string = ENGLISH,
  timeZone?: string,
): string {
  return new Intl.DateTimeFormat(locale, {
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
