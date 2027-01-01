import type { RouteObject } from "react-router";

import { App } from "./App";
import { LanguageScope } from "./lib/language";
import { MoneyScope } from "./lib/money";
import { VatScope } from "./lib/vat";
import { DesignOrgFrame } from "./components/DesignFrame";
import { OrgLanding } from "./components/Frame";
import { Home } from "./pages/Home";
import {
  DesignPlatformFrame,
  PlatformAdministrators,
  PlatformAuditLog,
  PlatformInvitations,
  PlatformOrganisations,
} from "./pages/DesignPlatform";
import { DesignPointCard, DesignPoints } from "./pages/DesignPoints";
import { DesignSettings } from "./pages/DesignSettings";
import { DesignRoles } from "./pages/DesignRoles";
import { DesignEmployeeCard, DesignStaff } from "./pages/DesignStaff";
import {
  DesignEmployeeCalendar,
  DesignMyCalendar,
} from "./pages/DesignCalendar";
import {
  DesignEmployeePay,
  DesignMyPay,
  DesignPayroll,
} from "./pages/DesignPayroll";
import { DesignAllPoints, DesignSchedule } from "./pages/DesignSchedule";
import { DesignCosts } from "./pages/DesignCosts";
import { DesignEquipment } from "./pages/DesignEquipment";
import { EquipmentCard } from "./pages/EquipmentCard";
import { Catalogue } from "./pages/Catalogue";
import { SalesLanding, SalesNewAddress, SalesPage } from "./pages/Sales";
import { SalesPointOrder } from "./pages/SalesPointOrder";
import { CatalogueCard } from "./pages/CatalogueCard";
import { CatalogueCategories } from "./pages/CatalogueCategories";
import { CatalogueCategory } from "./pages/CatalogueCategory";
import { ShipmentsScope, StockBalances, StockLanding } from "./pages/Stock";
import { StockCount, StockCounts } from "./pages/StockCounts";
import { StockNewOrder, StockOrder, StockOrders } from "./pages/StockOrders";
import { StockProduct } from "./pages/StockProduct";
import { StockPointLimits } from "./pages/StockLimits";
import { StockPurchasing } from "./pages/StockPurchasing";
import { StockRequests } from "./pages/StockRequests";
import { StockShipments } from "./pages/StockShipments";
import { DesignOrgs, DesignSignIn, LegalPage } from "./pages/Welcome";
import { DesignInvite, DesignRegister } from "./pages/WelcomeInvite";
import { ClaudeConsent } from "./pages/ClaudeConsent";
import { MonthProfit } from "./pages/MonthProfit";
import { MyClaude, MyClaudeFrame } from "./pages/MyClaude";

/** Which features the pages are built with; production passes the constants of lib/feature. */
export interface Flags {
  signIn: boolean;
  orgs: boolean;
  platformAdmin: boolean;
  points: boolean;
  settings: boolean;
  roles: boolean;
  staff: boolean;
  shifts: boolean;
  payroll: boolean;
  calendar: boolean;
  absences: boolean;
  payrollParts: boolean;
  currency: boolean;
  me: boolean;
  meEmail: boolean;
  pointCloseNamesEmployee: boolean;
  landing: boolean;
  languages: boolean;
  myVacationBalance: boolean;
  absenceClearsShifts: boolean;
  scheduleDetails: boolean;
  schedulePinnedDays: boolean;
  scheduleOneRole: boolean;
  costs: boolean;
  equipment: boolean;
  monthReport: boolean;
  costPointsOffered: boolean;
  claude: boolean;
  payTaxes: boolean;
  catalogue: boolean;
  stock: boolean;
  ordersToStock: boolean;
  shipments: boolean;
  packContents: boolean;
  conversion: boolean;
  stockLimits: boolean;
  restocking: boolean;
  consumables: boolean;
  discountsAndTags: boolean;
  sales: boolean;
  limitsTabAndCard: boolean;
  selectOwnList: boolean;
  catalogueListScrolls: boolean;
  monthEconomics: boolean;
  vat: boolean;
  categoryFields: boolean;
  deleteEmployee: boolean;
}

/**
 * The pages. Signing in sits behind its flag: while it is off the web shows what it showed
 * before. The organisation pages sit behind orgs; their screens come with their own tasks.
 */
export function routes(flags: Flags): RouteObject[] {
  if (!flags.signIn) {
    return [{ path: "/", element: <App /> }];
  }
  // The tab Profit, where Economics opens with costs (month_report, month_economics).
  const profit = flags.monthReport && flags.monthEconomics;
  const pages: RouteObject[] = [
    {
      path: "/",
      element: (
        <Home
          orgs={flags.orgs}
          landing={flags.landing}
          meEmail={flags.meEmail}
        />
      ),
    },
    { path: "/sign-in", element: <DesignSignIn /> },
    { path: "/terms", element: <LegalPage document="terms" /> },
    { path: "/privacy", element: <LegalPage document="privacy" /> },
  ];
  if (flags.orgs) {
    pages.push(
      {
        path: "/register/:code",
        element: <DesignRegister />,
      },
      ...(flags.staff
        ? [
            {
              path: "/invite/:code",
              element: <DesignInvite />,
            },
          ]
        : []),
      { path: "/orgs", element: <DesignOrgs /> },
      // The consent page Claude opens (docs/web/claude.md#consent).
      // My Claude (docs/web/claude.md#my-claude), in the frame of the organisation the user came
      // from, as the mock-up draws it.
      ...(flags.claude
        ? [
            { path: "/oauth/authorize", element: <ClaudeConsent /> },
            {
              path: "/me/claude",
              element: (
                <MyClaudeFrame
                  me={flags.me}
                  costs={flags.costs}
                  report={profit}
                  equipment={flags.equipment}
                />
              ),
              children: [{ index: true, element: <MyClaude /> }],
            },
          ]
        : []),
      {
        path: "/platform",
        element: (
          <DesignPlatformFrame admins={flags.platformAdmin} me={flags.me} />
        ),
        children: [
          { index: true, element: <PlatformOrganisations /> },
          { path: "invitations", element: <PlatformInvitations /> },
          ...(flags.platformAdmin
            ? [
                {
                  path: "administrators",
                  element: <PlatformAdministrators />,
                },
                {
                  path: "audit-log",
                  element: <PlatformAuditLog />,
                },
              ]
            : []),
        ],
      },
      {
        path: "/orgs/:orgId",
        element: (
          <DesignOrgFrame
            me={flags.me}
            costs={flags.costs}
            report={profit}
            equipment={flags.equipment}
            catalogue={flags.catalogue}
            stock={flags.stock}
            purchasing={flags.restocking}
            sales={flags.sales}
            claude={flags.claude}
          />
        ),
        children: [
          {
            index: true,
            element: (
              <OrgLanding
                landing={flags.landing}
                costs={flags.costs}
                report={profit}
              />
            ),
          },
          ...(flags.points
            ? [
                {
                  path: "points",
                  element: (
                    <DesignPoints
                      orderTypes={flags.ordersToStock}
                      shipments={flags.shipments}
                      sales={flags.sales}
                    />
                  ),
                },
                {
                  path: "points/:pointId",
                  element: (
                    <DesignPointCard
                      namesEmployee={flags.pointCloseNamesEmployee}
                      costs={flags.costs}
                      equipment={flags.costs && flags.equipment}
                      orderTypes={flags.ordersToStock}
                      shipments={flags.shipments}
                      sales={flags.sales}
                    />
                  ),
                },
              ]
            : []),
          ...(flags.settings
            ? [
                {
                  path: "settings",
                  element: (
                    <DesignSettings
                      payTaxes={flags.payTaxes}
                      discountsAndTags={flags.discountsAndTags}
                      monthEconomics={flags.monthEconomics}
                      vat={flags.vat}
                    />
                  ),
                },
              ]
            : []),
          ...(flags.roles
            ? [
                {
                  path: "roles",
                  element: <DesignRoles />,
                },
              ]
            : []),
          ...(flags.staff
            ? [
                {
                  path: "staff",
                  element: <DesignStaff />,
                },
                {
                  path: "staff/:employeeId",
                  element: (
                    <DesignEmployeeCard
                      deleteEmployee={flags.deleteEmployee}
                      claude={flags.claude}
                    />
                  ),
                },
              ]
            : []),
          ...(flags.shifts
            ? [
                {
                  path: "schedule",
                  element: (
                    <DesignAllPoints
                      details={flags.scheduleDetails}
                      pinned={flags.schedulePinnedDays}
                      oneRole={flags.scheduleOneRole}
                    />
                  ),
                },
                {
                  path: "points/:pointId/schedule",
                  element: (
                    <DesignSchedule
                      details={flags.scheduleDetails}
                      pinned={flags.schedulePinnedDays}
                      oneRole={flags.scheduleOneRole}
                    />
                  ),
                },
              ]
            : []),
          ...(flags.payroll
            ? [
                {
                  path: "payroll",
                  element: (
                    <DesignPayroll
                      parts={flags.payrollParts}
                      taxes={flags.payTaxes}
                    />
                  ),
                },
                {
                  path: "me/payroll",
                  element: <DesignMyPay taxes={flags.payTaxes} />,
                },
                {
                  path: "staff/:employeeId/payroll",
                  element: (
                    <DesignEmployeePay
                      parts={flags.payrollParts}
                      taxes={flags.payTaxes}
                    />
                  ),
                },
              ]
            : []),
          ...(flags.costs
            ? [
                {
                  path: "costs",
                  element: (
                    <DesignCosts
                      pointsOffered={flags.costPointsOffered}
                      equipment={flags.equipment}
                    />
                  ),
                },
                ...(profit
                  ? [
                      {
                        path: "costs/report",
                        element: <MonthProfit />,
                      },
                    ]
                  : []),
                ...(flags.equipment
                  ? [
                      { path: "equipment", element: <DesignEquipment /> },
                      {
                        path: "equipment/:equipmentId",
                        element: <EquipmentCard />,
                      },
                    ]
                  : []),
              ]
            : []),
          ...(flags.stock
            ? [
                {
                  // The shipments feature reaches the tabs of every Stock page (#813).
                  element: (
                    <ShipmentsScope
                      on={flags.shipments}
                      restocking={flags.restocking}
                      limitsTab={flags.restocking && flags.limitsTabAndCard}
                    />
                  ),
                  children: [
                    { path: "stock", element: <StockLanding /> },
                    ...(flags.restocking
                      ? [{ path: "purchasing", element: <StockPurchasing /> }]
                      : []),
                    {
                      path: "points/:pointId/stock",
                      element: (
                        <StockBalances
                          conversion={flags.conversion}
                          limits={flags.stockLimits}
                          restocking={flags.restocking}
                        />
                      ),
                    },
                    {
                      path: "points/:pointId/stock/:productId",
                      element: (
                        <StockProduct
                          conversion={flags.conversion}
                          limits={flags.stockLimits}
                        />
                      ),
                    },
                    {
                      path: "points/:pointId/counts",
                      element: <StockCounts />,
                    },
                    // Limits as a tab of a point (#1233).
                    ...(flags.restocking && flags.limitsTabAndCard
                      ? [
                          {
                            path: "points/:pointId/limits",
                            element: <StockPointLimits />,
                          },
                        ]
                      : []),
                    ...(flags.ordersToStock
                      ? [
                          {
                            path: "points/:pointId/orders",
                            element: <StockOrders />,
                          },
                          {
                            path: "points/:pointId/orders/new",
                            element: <StockNewOrder />,
                          },
                          {
                            path: "points/:pointId/orders/:orderId",
                            element: <StockOrder />,
                          },
                        ]
                      : []),
                    {
                      path: "points/:pointId/counts/:countId",
                      element: <StockCount />,
                    },
                    ...(flags.shipments
                      ? [
                          {
                            path: "points/:pointId/requests",
                            element: (
                              <StockRequests restocking={flags.restocking} />
                            ),
                          },
                          {
                            path: "points/:pointId/shipments",
                            element: <StockShipments />,
                          },
                        ]
                      : []),
                  ],
                },
              ]
            : []),
          // The Sales section: a chosen point, its tabs and the window New order (#1128, #1366).
          ...(flags.sales
            ? [
                { path: "sales", element: <SalesLanding /> },
                {
                  path: "points/:pointId/sales",
                  element: <SalesPage tab="inProgress" />,
                },
                {
                  path: "points/:pointId/sales/new",
                  element: <SalesNewAddress />,
                },
                // What other points ask this one for (#1369).
                {
                  path: "points/:pointId/sales/requests",
                  element: <SalesPage tab="requests" />,
                },
                // What leaves the point and has not ended (#1368).
                {
                  path: "points/:pointId/sales/shipments",
                  element: <SalesPage tab="shipments" />,
                },
                {
                  path: "points/:pointId/sales/completed",
                  element: <SalesPage tab="completed" />,
                },
                // An order for another point, while it is open (#1367).
                {
                  path: "points/:pointId/sales/orders/:orderId",
                  element: <SalesPointOrder />,
                },
              ]
            : []),
          ...(flags.catalogue
            ? [
                {
                  path: "catalogue",
                  element: (
                    <Catalogue
                      packContents={flags.packContents}
                      consumables={flags.consumables}
                      sales={flags.sales}
                      scrolls={flags.catalogueListScrolls}
                      categoryFields={flags.categoryFields}
                    />
                  ),
                },
                {
                  path: "catalogue/categories",
                  element: <CatalogueCategories />,
                },
                ...(flags.categoryFields
                  ? [
                      {
                        path: "catalogue/categories/:categoryId",
                        element: (
                          <CatalogueCategory
                            packContents={flags.packContents}
                          />
                        ),
                      },
                    ]
                  : []),
                {
                  path: "catalogue/:productId",
                  element: (
                    <CatalogueCard
                      packContents={flags.packContents}
                      consumables={flags.consumables}
                      sales={flags.sales}
                      limits={flags.limitsTabAndCard}
                      categoryFields={flags.categoryFields}
                    />
                  ),
                },
              ]
            : []),
          ...(flags.calendar
            ? [
                {
                  path: "me/calendar",
                  element: (
                    <DesignMyCalendar balance={flags.myVacationBalance} />
                  ),
                },
                {
                  path: "staff/:employeeId/calendar",
                  element: (
                    <DesignEmployeeCalendar
                      absences={flags.absences}
                      clears={flags.absenceClearsShifts}
                    />
                  ),
                },
              ]
            : []),
          // The sections' screens come with their own tasks; until then the frame alone.
          { path: "*", element: null },
        ],
      },
    );
  }
  // Amounts on every page follow the currency feature (lib/money.tsx); texts and formats the
  // language, with the languages feature (lib/language.tsx).
  return [
    {
      element: <LanguageScope on={flags.languages} />,
      children: [
        {
          element: <MoneyScope on={flags.currency} />,
          children: [{ element: <VatScope on={flags.vat} />, children: pages }],
        },
      ],
    },
  ];
}
