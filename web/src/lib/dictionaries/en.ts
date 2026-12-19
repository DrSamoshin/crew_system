// The English dictionary: every key the web writes exists here first. Russian must have each of
// them — the type of this object is the contract (docs/web/languages.md#in-the-code). The screens
// move their texts here with their own tasks; this one holds the language machinery's.
export const en = {
  language: {
    // The heading over the choice in the user's menu.
    title: "Language",
    // Shown to a screen reader for the switch.
    choose: "Language",
  },
  common: {
    somethingWentWrong: "Something went wrong",
  },
  // A sign-in that expired, above the buttons, as the mock-up writes it; any other code shows its
  // sentence alone.
  signInFailed: {
    expiredTitle: "That sign-in expired",
    expiredBody: "It took longer than 10 minutes. Try again.",
  },
};

/** A dictionary: the shape of the English one, every text a string. */
export type Dictionary = typeof en;
