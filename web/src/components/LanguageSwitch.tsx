import { Check } from "lucide-react";

import { ALL_LANGUAGES, NAMES, useLanguage, useT } from "../lib/language";
import { Icon } from "./Icon";
import { Segmented } from "./ui/Segmented";

// The language switch, "English · Русский", the current one marked, in the three places of the
// mock-ups: at the bottom of the pages before signing in, in the user's menu under the avatar on a
// desktop, and at the bottom of the ☰ menu on a phone. Shown only with the languages feature. See
// docs/web/languages.md#which-language-is-shown.

/** Before signing in: the languages as links in a line, the current one in plain text. */
export function LanguageLinks() {
  const { on, language, setLanguage } = useLanguage();
  const t = useT();
  if (!on) {
    return null;
  }
  return (
    <div
      role="group"
      aria-label={t.language.choose}
      className="flex items-center gap-2 text-small"
    >
      {ALL_LANGUAGES.map((l, i) => (
        <span key={l} className="flex items-center gap-2">
          {i > 0 && (
            <span aria-hidden="true" className="text-text-muted">
              ·
            </span>
          )}
          <button
            type="button"
            lang={l}
            aria-pressed={l === language}
            onClick={() => setLanguage(l)}
            className={
              l === language ? "text-text-primary" : "text-accent-text"
            }
          >
            {NAMES[l]}
          </button>
        </span>
      ))}
    </div>
  );
}

/** In the user's menu on a desktop: a heading and the languages, the current one ticked. */
export function LanguageList() {
  const { on, language, setLanguage } = useLanguage();
  const t = useT();
  if (!on) {
    return null;
  }
  return (
    <div
      role="group"
      aria-label={t.language.choose}
      className="flex flex-col gap-0.5 border-b border-border-default px-2 py-2"
    >
      <span className="px-2 pb-1 text-micro text-text-muted uppercase">
        {t.language.title}
      </span>
      {ALL_LANGUAGES.map((l) => (
        <button
          key={l}
          type="button"
          lang={l}
          aria-pressed={l === language}
          onClick={() => setLanguage(l)}
          className={`flex h-8 items-center justify-between rounded-control px-2 text-left text-body ${
            l === language
              ? "bg-accent-subtle text-accent-text"
              : "text-text-primary hover:bg-bg-subtle"
          }`}
        >
          {NAMES[l]}
          {l === language && <Icon icon={Check} />}
        </button>
      ))}
    </div>
  );
}

/** At the bottom of the phone's ☰ menu: a heading and a segmented switch. */
export function LanguageSegmented() {
  const { on, language, setLanguage } = useLanguage();
  const t = useT();
  if (!on) {
    return null;
  }
  return (
    <div className="flex flex-col gap-2 px-4 pb-4">
      <span className="text-micro text-text-muted uppercase">
        {t.language.title}
      </span>
      <Segmented
        label={t.language.choose}
        value={language}
        options={ALL_LANGUAGES.map((l) => ({ value: l, label: NAMES[l] }))}
        onChange={setLanguage}
      />
    </div>
  );
}
