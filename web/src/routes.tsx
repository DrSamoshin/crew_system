import type { RouteObject } from "react-router";

import { App } from "./App";
import { LanguageScope } from "./lib/language";
import { MoneyScope } from "./lib/money";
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
import { DesignChooseSchedule, DesignSchedule } from "./pages/DesignSchedule";
import { DesignOrgs, DesignSignIn, LegalPage } from "./pages/Welcome";
import { DesignInvite, DesignRegister } from "./pages/WelcomeInvite";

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
  deleteEmployee: boolean;
  shiftsEveryPay: boolean;
}

/**
 * The pages. Signing in sits behind its flag: while it is off the web shows what it showed
 * before. The organisation pages sit behind orgs; their screens come with their own tasks.
 */
export function routes(flags: Flags): RouteObject[] {
  if (!flags.signIn) {
    return [{ path: "/", element: <App /> }];
  }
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
        element: <DesignOrgFrame me={flags.me} />,
        children: [
          {
            index: true,
            element: <OrgLanding landing={flags.landing} />,
          },
          ...(flags.points
            ? [
                {
                  path: "points",
                  element: <DesignPoints />,
                },
                {
                  path: "points/:pointId",
                  element: (
                    <DesignPointCard
                      namesEmployee={flags.pointCloseNamesEmployee}
                    />
                  ),
                },
              ]
            : []),
          ...(flags.settings
            ? [
                {
                  path: "settings",
                  element: <DesignSettings />,
                },
              ]
            : []),
          ...(flags.roles
            ? [
                {
                  path: "roles",
                  element: (
                    <DesignRoles shiftsEveryPay={flags.shiftsEveryPay} />
                  ),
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
                      shiftsEveryPay={flags.shiftsEveryPay}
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
                    <DesignChooseSchedule details={flags.scheduleDetails} />
                  ),
                },
                {
                  path: "points/:pointId/schedule",
                  element: (
                    <DesignSchedule
                      details={flags.scheduleDetails}
                      shiftsEveryPay={flags.shiftsEveryPay}
                    />
                  ),
                },
              ]
            : []),
          ...(flags.payroll
            ? [
                {
                  path: "payroll",
                  element: <DesignPayroll parts={flags.payrollParts} />,
                },
                {
                  path: "me/payroll",
                  element: (
                    <DesignMyPay shiftsEveryPay={flags.shiftsEveryPay} />
                  ),
                },
                {
                  path: "staff/:employeeId/payroll",
                  element: (
                    <DesignEmployeePay
                      parts={flags.payrollParts}
                      shiftsEveryPay={flags.shiftsEveryPay}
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
                    <DesignMyCalendar
                      balance={flags.myVacationBalance}
                      shiftsEveryPay={flags.shiftsEveryPay}
                    />
                  ),
                },
                {
                  path: "staff/:employeeId/calendar",
                  element: (
                    <DesignEmployeeCalendar
                      absences={flags.absences}
                      clears={flags.absenceClearsShifts}
                      shiftsEveryPay={flags.shiftsEveryPay}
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
        { element: <MoneyScope on={flags.currency} />, children: pages },
      ],
    },
  ];
}
