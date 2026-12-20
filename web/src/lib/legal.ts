import privacy from "../legal/privacy.md?raw";
import terms from "../legal/terms.md?raw";

// Terms of Service and Privacy Policy (docs/web/sign-in.md#sign-in): each text is a Markdown file
// in the repository, in English only, so the real text replaces the placeholder without a code
// change. Until both are written the sign-in shows no consent line: agreeing to an empty document
// means nothing.

/** The text each file holds until the document is written. */
export const PLACEHOLDER = "This document is being prepared.";

// The pages' titles are the frame's, in the dictionaries (legal.terms, legal.privacy).
export const LEGAL = {
  terms: { text: terms },
  privacy: { text: privacy },
} as const;

export type LegalDocument = keyof typeof LEGAL;

/** Whether a document still holds the placeholder. */
export function isPlaceholder(text: string): boolean {
  return text.trim() === PLACEHOLDER;
}

/** Whether the consent line is shown: only once both documents have real text. */
export function consentShown(
  texts: { terms: string; privacy: string } = {
    terms: LEGAL.terms.text,
    privacy: LEGAL.privacy.text,
  },
): boolean {
  return !isPlaceholder(texts.terms) && !isPlaceholder(texts.privacy);
}
