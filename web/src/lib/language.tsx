import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useState,
} from "react";
import { Outlet } from "react-router";

import { type Dictionary, en } from "./dictionaries/en";
import { speak } from "./errors";
import { ru } from "./dictionaries/ru";

// The language of the web: English or Russian, chosen in the browser only — nothing is sent to the
// API — with a typed dictionary per language and the browser's Intl for formats and plurals. No
// translation library. Behind the languages feature: while it is off the web is English and no
// switch is shown. See docs/web/languages.md.

export type Language = "en" | "ru";

export const ALL_LANGUAGES: readonly Language[] = ["en", "ru"];

/** Each language written in itself, for the switch. */
export const NAMES: Record<Language, string> = {
  en: "English",
  ru: "Русский",
};

/** The Intl locale of each language: 24-hour time in both, dates as the mock-ups write them. */
export const LOCALES: Record<Language, string> = {
  en: "en-GB",
  ru: "ru-RU",
};

export const DICTIONARIES: Record<Language, Dictionary> = { en, ru };

/** Where the browser keeps the choice. */
export const STORAGE_KEY = "crew.language";

function stored(): Language | undefined {
  try {
    const v = window.localStorage.getItem(STORAGE_KEY);
    return v === "en" || v === "ru" ? v : undefined;
  } catch {
    return undefined;
  }
}

function store(language: Language) {
  try {
    window.localStorage.setItem(STORAGE_KEY, language);
  } catch {
    // A browser that keeps nothing asks again on the next visit.
  }
}

/**
 * The language of a first visit: Russian for a Russian browser — one whose first language is
 * Russian — English for any other. A choice made before wins.
 */
export function initialLanguage(
  browser: readonly string[] = typeof navigator === "undefined"
    ? []
    : navigator.languages,
): Language {
  const chosen = stored();
  if (chosen !== undefined) {
    return chosen;
  }
  const first = browser[0]?.toLowerCase() ?? "";
  return first === "ru" || first.startsWith("ru-") ? "ru" : "en";
}

interface LanguageState {
  // The languages feature: whether the switch is shown and the choice counts.
  on: boolean;
  language: Language;
  setLanguage: (language: Language) => void;
}

const Context = createContext<LanguageState>({
  on: false,
  language: "en",
  setLanguage: () => undefined,
});

/** The pages under it speak the chosen language while the languages feature is on. */
export function LanguageScope({
  on,
  children,
}: {
  on: boolean;
  children?: ReactNode;
}) {
  const [chosen, setChosen] = useState<Language>(() =>
    on ? initialLanguage() : "en",
  );
  const language = on ? chosen : "en";
  // The server's codes are written in the same language (lib/errors.ts).
  speak(language);
  useEffect(() => {
    if (on) {
      document.documentElement.lang = language;
    }
  }, [on, language]);
  const setLanguage = (l: Language) => {
    store(l);
    setChosen(l);
  };
  return (
    <Context.Provider value={{ on, language, setLanguage }}>
      {children ?? <Outlet />}
    </Context.Provider>
  );
}

export function useLanguage(): LanguageState {
  return useContext(Context);
}

/** A text with its `{name}` marks filled in: fill("Join {organisation}", { organisation }). */
export function fill(text: string, values: Record<string, string>): string {
  return text.replace(
    /\{(\w+)\}/g,
    (mark: string, name: string) => values[name] ?? mark,
  );
}

/**
 * A text in the language's plural form for n, its `{count}` filled in: the forms come from the
 * dictionary, one, few, many and other, as Intl.PluralRules names them.
 */
export function pluralText(
  language: Language,
  n: number,
  forms: { one: string; few: string; many: string; other: string },
): string {
  const rule = new Intl.PluralRules(LOCALES[language]).select(n);
  const form =
    rule === "one" || rule === "few" || rule === "many"
      ? forms[rule]
      : forms.other;
  return fill(form, {
    count: new Intl.NumberFormat(LOCALES[language]).format(n),
  });
}

/** The Intl locale of the interface. */
export function useLocale(): string {
  return LOCALES[useLanguage().language];
}

/** The dictionary of the interface's language. */
export function useT(): Dictionary {
  return DICTIONARIES[useLanguage().language];
}

/**
 * A count with its word in the language's plural form, through Intl.PluralRules: "1 смена,
 * 2 смены, 5 смен". `forms` names the forms the language has; `other` is always given.
 */
export function plural(
  language: Language,
  n: number,
  forms: Partial<Record<Intl.LDMLPluralRule, string>> & { other: string },
): string {
  const rule = new Intl.PluralRules(LOCALES[language]).select(n);
  return `${new Intl.NumberFormat(LOCALES[language]).format(n)} ${forms[rule] ?? forms.other}`;
}
