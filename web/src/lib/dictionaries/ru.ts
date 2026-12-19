import type { Dictionary } from "./en";

// The Russian dictionary. Typed as the English one, so a key missing here, or one English does not
// have, fails the type check; a test checks that no text is left empty. Terms follow the glossary
// of docs/web/languages.md#glossary.
export const ru: Dictionary = {
  language: {
    title: "Язык",
    choose: "Язык",
  },
  common: {
    somethingWentWrong: "Что-то пошло не так",
  },
  signInFailed: {
    expiredTitle: "Время входа истекло",
    expiredBody: "Прошло больше 10 минут. Попробуйте ещё раз.",
  },
};
