import type { components } from "../api/schema";
import { errorsEn } from "./dictionaries/errors-en";
import { errorsRu } from "./dictionaries/errors-ru";
import { formatDate } from "./format";

// The server's codes as sentences. The server knows no language: every answer that is not a
// success is a code with its parameters, and the web writes the sentence in the language of the
// interface; a code the web does not know shows "Something went wrong". While the languages
// feature is off the server still answers with text, shown as it comes. See
// docs/web/languages.md#errors-from-the-server.

export type ErrorCode = components["schemas"]["ErrorCode"];

/** A code's parameters as the server sends them; each sentence reads what it needs. */
export type ErrorParams = Record<string, unknown>;

/** What a sentence uses to write its parameters in the language. */
export interface Say {
  /** A `YYYY-MM-DD` day: `18 Dec 2026`, `18 дек. 2026`. */
  date: (day: unknown) => string;
  /** The shifts in the way and how many more: `P1, 14 Dec 2026, 08:00–12:00; and 2 more`. */
  shifts: (params: ErrorParams) => string;
  /** The absences in the way and how many more: `14 Dec 2026 – 16 Dec 2026`. */
  absences: (params: ErrorParams) => string;
  /** A parameter as text, empty when it is not one. */
  text: (value: unknown) => string;
  /** A list as it is, or "—" when the server named nothing. */
  listed: (list: string) => string;
}

/**
 * The sentences of one language: one for every code of the contract's enum, so a code missing a
 * sentence fails the type check. A sentence with parameters is a function of them.
 */
export type Sentences = {
  [code in ErrorCode]: string | ((params: ErrorParams, say: Say) => string);
};

/** The words a language puts around the lists. */
export interface ListWords {
  more: (n: number) => string;
  somethingWentWrong: string;
  locale: string;
}

export type ErrorLanguage = "en" | "ru";

const LANGUAGES: Record<
  ErrorLanguage,
  { sentences: Sentences; words: ListWords }
> = {
  en: errorsEn,
  ru: errorsRu,
};

function text(value: unknown): string {
  return typeof value === "string" || typeof value === "number"
    ? String(value)
    : "";
}

function record(value: unknown): ErrorParams {
  return typeof value === "object" && value !== null
    ? (value as ErrorParams)
    : {};
}

function say(words: ListWords): Say {
  const date = (day: unknown) => {
    const d = text(day);
    const moment = new Date(`${d}T00:00:00Z`);
    return Number.isNaN(moment.getTime())
      ? d
      : formatDate(moment, words.locale, "UTC");
  };
  const more = (params: ErrorParams, names: string[]) => {
    const n = typeof params.more === "number" ? params.more : 0;
    return [...names, ...(n > 0 ? [words.more(n)] : [])].join("; ");
  };
  return {
    date,
    text,
    listed: (list) => (list === "" ? "—" : list),
    shifts: (params) =>
      more(
        params,
        (Array.isArray(params.shifts) ? params.shifts : []).map((s) => {
          const shift = record(s);
          return [
            text(shift.point),
            date(shift.date),
            `${text(shift.from)}–${text(shift.to)}`,
            ...(text(shift.employee) === "" ? [] : [text(shift.employee)]),
          ].join(", ");
        }),
      ),
    absences: (params) =>
      more(
        params,
        (Array.isArray(params.absences) ? params.absences : []).map((a) => {
          const days = record(a);
          return days.first === days.last
            ? date(days.first)
            : `${date(days.first)} – ${date(days.last)}`;
        }),
      ),
  };
}

/** Whether the web has a sentence for the code. */
export function isKnownCode(code: string): code is ErrorCode {
  return Object.hasOwn(LANGUAGES.en.sentences, code);
}

/** The sentence for a code in the language; "Something went wrong" for a code the web does not know. */
export function sentence(
  language: ErrorLanguage,
  code: string,
  params: ErrorParams = {},
): string {
  const { sentences, words } = LANGUAGES[language];
  if (!isKnownCode(code)) {
    return words.somethingWentWrong;
  }
  const written = sentences[code];
  return typeof written === "string" ? written : written(params, say(words));
}

/** The code and its parameters of an answer that is not a success; undefined for one with text. */
export function codeOf(
  body: unknown,
): { code: string; params: ErrorParams } | undefined {
  if (
    typeof body === "object" &&
    body !== null &&
    "code" in body &&
    typeof body.code === "string"
  ) {
    return {
      code: body.code,
      params: "params" in body ? record(body.params) : {},
    };
  }
  return undefined;
}

/** A refused request whose answer carries a code: the screen writes its sentence when it shows it. */
export class CodedError extends Error {
  constructor(
    readonly code: string,
    readonly params: ErrorParams,
  ) {
    super(code);
    this.name = "CodedError";
  }
}

// The language the interface speaks now; LanguageScope keeps it, so the screens' message() writes
// a sentence without each of them asking for the language.
let current: ErrorLanguage = "en";

/** Sets the language the sentences are written in; called by LanguageScope. */
export function speak(language: ErrorLanguage) {
  current = language;
}

/**
 * What a refused answer's body says, in the language of the interface: the code's sentence, or the
 * server's text while it still answers with text.
 */
export function explain(body: unknown, language: ErrorLanguage = current) {
  const coded = codeOf(body);
  if (coded !== undefined) {
    return sentence(language, coded.code, coded.params);
  }
  if (
    typeof body === "object" &&
    body !== null &&
    "error" in body &&
    typeof body.error === "string"
  ) {
    return body.error;
  }
  return LANGUAGES[language].words.somethingWentWrong;
}

/**
 * Throws a refused request's answer: a CodedError for a code, the server's text otherwise (the
 * languages feature off).
 */
// The response is kept in the signature the screens call it with; the status says nothing a person reads.
export function refused(_response: Response, error: unknown): never {
  const coded = codeOf(error);
  if (coded !== undefined) {
    throw new CodedError(coded.code, coded.params);
  }
  const text =
    typeof error === "object" &&
    error !== null &&
    "error" in error &&
    typeof error.error === "string"
      ? error.error
      : LANGUAGES[current].words.somethingWentWrong;
  throw new Error(text);
}

/** What a failed request says to the person: a code's sentence in the current language, or the text. */
export function message(error: unknown, language: ErrorLanguage = current) {
  if (error instanceof CodedError) {
    return sentence(language, error.code, error.params);
  }
  return error instanceof Error
    ? error.message
    : LANGUAGES[language].words.somethingWentWrong;
}
