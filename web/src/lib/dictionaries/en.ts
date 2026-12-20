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
    tryAgain: "Try again",
    loadHelp:
      "Check the connection and try again. Nothing you entered was lost.",
    loading: "Loading",
    signOut: "Sign out",
  },
  // The screens before entering an organisation (docs/web/sign-in.md). {name} marks a value
  // filled in by fill().
  signIn: {
    title: "Sign in to Crew",
    subtitle: "Shifts, payroll and your team in one place",
    google: "Continue with Google",
    apple: "Continue with Apple",
    noPassword: "No password needed — use your Google or Apple account",
    consent: "By continuing, you agree to the",
    consentTerms: "Terms of Service",
    consentAnd: "and",
    consentPrivacy: "Privacy Policy",
    // Where the consent line breaks, as each language's mock-up does: "afterIntro" or "afterTerms".
    consentBreak: "afterIntro",
    invited: "Got an invitation? Open the link you were sent.",
    providersFailed: "Sign-in could not be loaded",
  },
  legal: {
    terms: "Terms of Service",
    privacy: "Privacy Policy",
    back: "‹ Back to sign-in",
  },
  noAccess: {
    title: "No organisation yet",
    text: "Your account has no access to any organisation. Ask your manager for an invitation and open the link they send you.",
    signedInAs: "Signed in as",
    anotherAccount: "Sign in with another account",
    loadFailed: "Your organisations could not be loaded",
  },
  orgs: {
    title: "Choose an organisation",
    platform: "Every organisation of the platform",
    switchLater: "You can switch later from the top bar",
    search: "Search organisations",
    searchPlaceholder: "Search by name",
    loadFailed: "Organisations could not be loaded",
    noneFound: "No organisation found",
    tryAnother: "Try another name.",
    yours: "Yours",
    others: "Other organisations",
    asPlatform: "You enter as the platform",
  },
  invitation: {
    loadFailed: "The invitation could not be loaded",
    join: "Join {organisation}",
    invites:
      "{organisation} invites you as {employee}. Sign in to accept — your account will be linked to this employee.",
    linkFailed: "Your account could not be linked",
    linking: "Linking your account…",
    opensSoon: "{organisation} will open in a moment",
    goToSignIn: "Go to sign-in",
    anotherAccount: "Sign in with another account",
    missingTitle: "This link doesn’t work",
    missingBody:
      "Check that you opened the whole link, or ask your manager for a new one.",
    expiredTitle: "This invitation has expired",
    expiredBody:
      "Invitations work for 7 days. Ask your manager to send you a new one.",
    usedTitle: "This invitation has been used",
    usedBody: "Someone has already accepted it. If it was you, just sign in.",
    revokedTitle: "This invitation was withdrawn",
    revokedBody: "Your manager cancelled it. Ask them to send you a new one.",
    deactivatedTitle: "This organisation is not available",
    deactivatedBody: "It can’t be joined at the moment. Ask your manager.",
    linkedTitle: "Already linked to an account",
    linkedBody:
      "This employee already has an account. If it’s yours, just sign in.",
    otherEmployeeTitle: "This account is already in the organisation",
    otherEmployeeBody:
      "You signed in with an account that belongs to another employee here. Sign in with another account or ask your manager.",
  },
  registration: {
    title: "Create your organisation",
    text: "You are invited to run your coffee business in Crew. Sign in to start — you will be its owner.",
    nameTitle: "Name your organisation",
    nameText:
      "You will be its owner. Next you add your points, then roles and employees.",
    nameLabel: "Organisation name",
    nameHint: "Up to 100 characters. Employees see this name.",
    nameError: "Enter a name of up to 100 characters.",
    createFailed: "The organisation could not be created",
    create: "Create organisation",
    missingTitle: "This link doesn’t work",
    missingBody:
      "Check that you opened the whole link, or ask the Crew team for a new one.",
    expiredTitle: "This invitation has expired",
    expiredBody:
      "Invitations to create an organisation work for 14 days. Ask the Crew team for a new one.",
    usedTitle: "This invitation has been used",
    usedBody:
      "An organisation has already been created with it. If it was you, just sign in.",
    revokedTitle: "This invitation was withdrawn",
    revokedBody: "Ask the Crew team to send you a new one.",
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
