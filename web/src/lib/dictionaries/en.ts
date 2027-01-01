import { calendarEn } from "./sections/calendar";
import { claudeEn } from "./sections/claude";
import { costsEn } from "./sections/costs";
import { catalogueEn } from "./sections/catalogue";
import { stockEn } from "./sections/stock";
import { economicsEn } from "./sections/economics";
import { vatEn } from "./sections/vat";
import { profitEn } from "./sections/profit";
import { reportEn } from "./sections/report";
import { equipmentEn } from "./sections/equipment";
import { payrollEn } from "./sections/payroll";
import { scheduleEn } from "./sections/schedule";
import { pointsEn } from "./sections/points";
import { rolesEn } from "./sections/roles";
import { staffEn } from "./sections/staff";
import { discountsEn } from "./sections/discounts";
import { salesEn } from "./sections/sales";
import { tagsEn } from "./sections/tags";
import { taxesEn } from "./sections/taxes";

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
    yourMenu: "Your menu",
    close: "Close",
    back: "Back",
    locked: "Locked",
    open: "Open",
    // No choice of a list has the text typed in its search.
    nothingFound: "Nothing found",
    // The last row of a list where a new value may be added, and the cross of a chip.
    addTyped: "Add “{name}”",
    takeOff: "Remove {name}",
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
  // Platform administration (docs/web/platform.md). A count's texts come in the plural forms
  // either language has; English uses one and other.
  // The frame inside an organisation: the menu's sections and tabs by their key
  // (docs/web/_index.md#the-frame).
  // The kinds of absence (docs/web/languages.md#glossary).
  kinds: {
    paid_vacation: "Paid vacation",
    unpaid_vacation: "Unpaid vacation",
    sick_leave: "Sick leave",
  },
  absencePay: {
    waiting: "waiting for an amount",
    differs: "Calculated {calculated}, set to {set}.",
  },
  menu: {
    mine: "Mine",
    schedule: "Schedule",
    sales: "Sales",
    employees: "Employees",
    stock: "Stock",
    catalogue: "Catalogue",
    economics: "Economics",
    points: "Points",
    settings: "Settings",
    platform: "Platform",
    roles: "Roles",
    payroll: "Payroll",
    costs: "Costs",
    profit: "Profit",
    equipment: "Equipment",
    cards: "Cards",
    categories: "Categories",
  },
  frame: {
    menu: "Menu",
    openMenu: "Open the menu",
    closeMenu: "Close the menu",
    sections: "Sections",
    switchOrganisation: "Switch organisation",
    nameSwitch: "{name}, switch organisation",
    notAvailable: "This organisation is not available.",
  },
  settings: {
    name: "Name",
    organisationName: "Organisation name",
    needsRight: "Changing it needs the right to edit settings",
    save: "Save",
    saved: "Saved.",
    changeNorm: "Change the vacation norm",
    cancel: "Cancel",
    from: "From",
    daysAYear: "Days a year",
    changeHint:
      "Counts only from its date: balances before it stay as they were. Replaces a norm already planned for a later day",
    vacationNorm: "Vacation norm",
    changeFromDate: "Change from a date",
    noNorm: "No norm in force today.",
    inForce: "In force since {date} · every employee’s balance accrues by it",
    planned: "Planned: from {date} · {days}",
    history: "History",
    now: "now",
    newNormHint:
      "A new norm counts only from its date: balances before it stay as they were",
    noRight: "You may not see the organisation's settings.",
    loadFailed: "Settings could not be loaded",
    deactivatedByCrew:
      "An organisation is deactivated by the Crew team, not here",
    days: {
      one: "{count} day a year",
      few: "{count} days a year",
      many: "{count} days a year",
      other: "{count} days a year",
    },
  },
  platform: {
    nav: "Platform",
    noRight: "This page is for the platform's administrators who {what}.",
    noRightOrganisations: "see the organisations",
    noRightManage: "manage organisations",
    noRightAdministrators: "manage administrators",
    noRightAudit: "read the audit log",
    organisations: "Organisations",
    invitations: "Invitations",
    administrators: "Administrators",
    auditLog: "Audit log",
    menu: "Menu",
    openMenu: "Open the menu",
    closeMenu: "Close the menu",
    brand: "Crew Platform",
    everyOrganisation: "Every organisation · actions are recorded",
    workIn: "Organisations I work in",
    administrator: "Administrator",
    platformAdministrator: "Platform administrator",
    loadFailed: "The platform could not be loaded",
    actingAsPlatform:
      "You are acting as the platform in this organisation. Your actions are recorded.",
    cancel: "Cancel",
    deactivateTitle: "Deactivate {name}?",
    deactivate: "Deactivate",
    deactivateMenu: "Deactivate…",
    typeToConfirm: "Type {name} to confirm",
    tryAgain: "Something went wrong. Try again.",
    moreFor: "More for {name}",
    reactivate: "Reactivate",
    notReactivated: "Not reactivated. Try again.",
    working: "Working",
    deactivated: "Deactivated",
    organisationsFailed: "Organisations could not be loaded",
    noOrganisation: "No organisation",
    noOrganisationHelp: "A registration invitation lets a business create one.",
    noOrganisationFound: "No organisation has this name.",
    organisation: "Organisation",
    employees: "Employees",
    status: "Status",
    organisationCreated: "Created {date}",
    open: "Open",
    deactivatedPrefix: "Deactivated · ",
    since: "since {date}",
    searchByName: "Search by name",
    valid: "Valid",
    used: "Used",
    expired: "Expired",
    revoked: "Revoked",
    copy: "Copy",
    copied: "Copied",
    copyThe: "Copy the {label}",
    copyFailed: "Could not copy — select and copy it by hand",
    notCreated: "The invitation was not created. Try again.",
    notRevoked: "The invitation was not revoked. Try again.",
    createInvitation: "Create invitation",
    invitationsFailed: "Invitations could not be loaded",
    noInvitations: "No invitations yet",
    noInvitationsHelp:
      "An invitation lets one business create its organisation.",
    revoke: "Revoke",
    invitationCreated: "Created {date}",
    invitationExpiresLater: " · expires {date}",
    code: "Code",
    link: "Link",
    invitationsTitle: "Registration invitations",
    invitationsSubtitle:
      "A link lets one business create its organisation. Valid for 14 days",
    invitationMade: "Invitation created — send this link to the future owner",
    expires: "Expires {date}",
    revokeTitle: "Revoke {code}?",
    revokeText:
      "Its link and code stop working at once; nobody can create an organisation with them. The invitation stays in the list as revoked.",
    notRemoved: "Not removed. Try again.",
    removeTitle: "Remove {name}?",
    remove: "Remove",
    removeText:
      "They lose the platform at once. Their account stays, and the audit log keeps what they did.",
    notAppointed: "Not appointed. Try again.",
    appointTitle: "Appoint an administrator",
    appointHelp:
      "Only people who have signed in to Crew at least once can be found",
    searchUsers: "Search by name or email",
    searchFailed: "The search failed. Try again.",
    nobodyFound: "Nobody found.",
    appoint: "Appoint",
    administratorsFailed: "Administrators could not be loaded",
    you: "You",
    cannotRemoveSelf: "Cannot remove yourself",
    lastStays: "The last administrator stays",
    administratorsSubtitle:
      "They see and do everything on the platform; every action is in the audit log",
    noFieldChanged: "No field changed.",
    field: "Field",
    before: "Before",
    after: "After",
    removedValue: "— (removed)",
    hideRequest: "Hide the request",
    showRequest: "Show the request",
    noRequestBody: "No request body",
    auditFailed: "The audit log could not be read",
    checkFilters: "Check the filters and try again.",
    noRecords: "No records",
    noMatch: "Nothing matches these filters.",
    when: "When",
    who: "Who",
    action: "Action",
    target: "Target",
    system: "System",
    auditSubtitle:
      "Every write in every organisation, newest first. Reading the log is recorded too",
    filters: "Filters",
    allOrganisations: "All organisations",
    anyone: "Anyone",
    allActions: "All actions",
    targetId: "Target id",
    from: "From",
    to: "To",
    whoActedName: "Who acted",
    onlyThisUser: "Only {name}’s records",
    onlyThisTarget: "Only this target’s history",
    period: "Period",
    anyTime: "Any time",
    today: "Today",
    last7Days: "Last 7 days",
    last30Days: "Last 30 days",
    thisMonth: "This month",
    previousMonth: "Previous month",
    nextMonth: "Next month",
    deactivateText: {
      one: "Its {count} employee loses access at once; nothing is deleted and it can be reactivated. Recorded in the audit log.",
      few: "Its {count} employees lose access at once; nothing is deleted and it can be reactivated. Recorded in the audit log.",
      many: "Its {count} employees lose access at once; nothing is deleted and it can be reactivated. Recorded in the audit log.",
      other:
        "Its {count} employees lose access at once; nothing is deleted and it can be reactivated. Recorded in the audit log.",
    },
    employeeCount: {
      one: "{count} employee",
      few: "{count} employees",
      many: "{count} employees",
      other: "{count} employees",
    },
  },
  points: pointsEn,
  roles: rolesEn,
  staff: staffEn,
  schedule: scheduleEn,
  calendar: calendarEn,
  payroll: payrollEn,
  costs: costsEn,
  catalogue: catalogueEn,
  stock: stockEn,
  report: reportEn,
  economics: economicsEn,
  vat: vatEn,
  profit: profitEn,
  equipment: equipmentEn,
  claude: claudeEn,
  taxes: taxesEn,
  discounts: discountsEn,
  tags: tagsEn,
  sales: salesEn,
};

/** A dictionary: the shape of the English one, every text a string. */
export type Dictionary = typeof en;
