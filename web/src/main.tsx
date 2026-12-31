import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, RouterProvider } from "react-router";

import "./index.css";
import {
  ABSENCE_CLEARS_SHIFTS,
  ABSENCES,
  CALENDAR,
  CATALOGUE,
  CATALOGUE_LIST_SCROLLS,
  CLAUDE,
  CONSUMABLES,
  CONVERSION,
  COSTS,
  COST_POINTS_OFFERED,
  CURRENCY,
  DELETE_EMPLOYEE,
  DESIGN,
  DISCOUNTS_AND_TAGS,
  EQUIPMENT,
  INGREDIENTS_REPORT,
  LANDING,
  LANGUAGES,
  LIMITS_TAB_AND_CARD,
  ME,
  ME_EMAIL,
  CATEGORY_FIELDS,
  MONTH_ECONOMICS,
  VAT,
  MONTH_REPORT,
  MY_VACATION_BALANCE,
  ORDERS_TO_STOCK,
  ORGS,
  PACK_CONTENTS,
  PAYROLL,
  PAYROLL_PARTS,
  PAY_TAXES,
  PLATFORM_ADMIN,
  POINT_CLOSE_NAMES_EMPLOYEE,
  POINTS,
  RESTOCKING,
  ROLES,
  SALES,
  SCHEDULE_DETAILS,
  SCHEDULE_ONE_ROLE,
  SCHEDULE_PINNED_DAYS,
  SELECT_OWN_LIST,
  SETTINGS,
  SHIFTS,
  SHIPMENTS,
  SIGN_IN,
  STAFF,
  STOCK,
  STOCK_LIMITS,
} from "./lib/feature";
import { applyDesign } from "./lib/design";
import { installSession } from "./lib/session";
import { routes } from "./routes";

const queryClient = new QueryClient();

// Signing in sits behind its flag: while it is off the web shows what it showed before and sends
// no access token.
if (SIGN_IN) {
  installSession();
}

applyDesign(DESIGN);

const router = createBrowserRouter(
  routes({
    signIn: SIGN_IN,
    orgs: ORGS,
    platformAdmin: PLATFORM_ADMIN,
    points: POINTS,
    settings: SETTINGS,
    roles: ROLES,
    staff: STAFF,
    shifts: SHIFTS,
    payroll: PAYROLL,
    calendar: CALENDAR,
    absences: ABSENCES,
    payrollParts: PAYROLL_PARTS,
    currency: CURRENCY,
    me: ME,
    meEmail: ME_EMAIL,
    pointCloseNamesEmployee: POINT_CLOSE_NAMES_EMPLOYEE,
    landing: LANDING,
    languages: LANGUAGES,
    myVacationBalance: MY_VACATION_BALANCE,
    absenceClearsShifts: ABSENCE_CLEARS_SHIFTS,
    scheduleDetails: SCHEDULE_DETAILS,
    schedulePinnedDays: SCHEDULE_PINNED_DAYS,
    scheduleOneRole: SCHEDULE_ONE_ROLE,
    costs: COSTS,
    equipment: EQUIPMENT,
    monthReport: MONTH_REPORT,
    costPointsOffered: COST_POINTS_OFFERED,
    claude: CLAUDE,
    payTaxes: PAY_TAXES,
    catalogue: CATALOGUE,
    stock: STOCK,
    ordersToStock: ORDERS_TO_STOCK,
    shipments: SHIPMENTS,
    ingredientsReport: INGREDIENTS_REPORT,
    packContents: PACK_CONTENTS,
    conversion: CONVERSION,
    stockLimits: STOCK_LIMITS,
    restocking: RESTOCKING,
    consumables: CONSUMABLES,
    discountsAndTags: DISCOUNTS_AND_TAGS,
    sales: SALES,
    limitsTabAndCard: LIMITS_TAB_AND_CARD,
    selectOwnList: SELECT_OWN_LIST,
    catalogueListScrolls: CATALOGUE_LIST_SCROLLS,
    monthEconomics: MONTH_ECONOMICS,
    vat: VAT,
    categoryFields: CATEGORY_FIELDS,
    deleteEmployee: DELETE_EMPLOYEE,
  }),
);

const root = document.getElementById("root");
if (root === null) {
  throw new Error("no #root element");
}

createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
);
