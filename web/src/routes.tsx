import type { RouteObject } from "react-router";

import { App } from "./App";
import { LanguageScope } from "./lib/language";
import { MoneyScope } from "./lib/money";
import { DesignOrgFrame } from "./components/DesignFrame";
import { OrgFrame, OrgLanding } from "./components/Frame";
import { EmployeeCalendarPage, MyCalendar } from "./pages/Calendar";
import { Home } from "./pages/Home";
import { Invite } from "./pages/Invite";
import { Orgs } from "./pages/Orgs";
import { EmployeePay, MineNav, MyPay } from "./pages/Pay";
import { Payroll } from "./pages/Payroll";
import { Platform } from "./pages/Platform";
import {
  DesignPlatformFrame,
  PlatformAdministrators,
  PlatformAuditLog,
  PlatformInvitations,
  PlatformOrganisations,
} from "./pages/DesignPlatform";
import { DesignPointCard, DesignPoints } from "./pages/DesignPoints";
import { PointCard, Points } from "./pages/Points";
import { DesignSettings } from "./pages/DesignSettings";
import { Settings } from "./pages/Settings";
import { Register } from "./pages/Register";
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
import { Roles } from "./pages/Roles";
import { DesignChooseSchedule, DesignSchedule } from "./pages/DesignSchedule";
import { ChooseSchedule, Schedule } from "./pages/Schedule";
import { SignIn } from "./pages/SignIn";
import { DesignOrgs, DesignSignIn, LegalPage } from "./pages/Welcome";
import { DesignInvite, DesignRegister } from "./pages/WelcomeInvite";
import { EmployeeCard } from "./pages/EmployeeCard";
import { Staff } from "./pages/Staff";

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
  design: boolean;
  currency: boolean;
  me: boolean;
  meEmail: boolean;
  pointCloseNamesEmployee: boolean;
  landing: boolean;
  languages: boolean;
  myVacationBalance: boolean;
  absenceClearsShifts: boolean;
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
          design={flags.design}
          meEmail={flags.meEmail}
        />
      ),
    },
    { path: "/sign-in", element: flags.design ? <DesignSignIn /> : <SignIn /> },
    // The public Terms of Service and Privacy Policy come with the design.
    ...(flags.design
      ? [
          { path: "/terms", element: <LegalPage document="terms" /> },
          { path: "/privacy", element: <LegalPage document="privacy" /> },
        ]
      : []),
  ];
  if (flags.orgs) {
    pages.push(
      {
        path: "/register/:code",
        element: flags.design ? <DesignRegister /> : <Register />,
      },
      ...(flags.staff
        ? [
            {
              path: "/invite/:code",
              element: flags.design ? <DesignInvite /> : <Invite />,
            },
          ]
        : []),
      { path: "/orgs", element: flags.design ? <DesignOrgs /> : <Orgs /> },
      flags.design
        ? {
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
                    { path: "audit-log", element: <PlatformAuditLog /> },
                  ]
                : []),
            ],
          }
        : {
            path: "/platform",
            element: <Platform admins={flags.platformAdmin} />,
          },
      {
        path: "/orgs/:orgId",
        element: flags.design ? <DesignOrgFrame me={flags.me} /> : <OrgFrame />,
        children: [
          {
            index: true,
            element: (
              <OrgLanding landing={flags.landing} design={flags.design} />
            ),
          },
          ...(flags.points
            ? [
                {
                  path: "points",
                  element: flags.design ? <DesignPoints /> : <Points />,
                },
                {
                  path: "points/:pointId",
                  element: flags.design ? (
                    <DesignPointCard
                      namesEmployee={flags.pointCloseNamesEmployee}
                    />
                  ) : (
                    <PointCard />
                  ),
                },
              ]
            : []),
          ...(flags.settings
            ? [
                {
                  path: "settings",
                  element: flags.design ? <DesignSettings /> : <Settings />,
                },
              ]
            : []),
          ...(flags.roles
            ? [
                {
                  path: "roles",
                  element: flags.design ? <DesignRoles /> : <Roles />,
                },
              ]
            : []),
          ...(flags.staff
            ? [
                {
                  path: "staff",
                  element: flags.design ? <DesignStaff /> : <Staff />,
                },
                {
                  path: "staff/:employeeId",
                  element: flags.design ? (
                    <DesignEmployeeCard />
                  ) : (
                    <EmployeeCard />
                  ),
                },
              ]
            : []),
          ...(flags.shifts
            ? [
                {
                  path: "schedule",
                  element: flags.design ? (
                    <DesignChooseSchedule />
                  ) : (
                    <ChooseSchedule />
                  ),
                },
                {
                  path: "points/:pointId/schedule",
                  element: flags.design ? <DesignSchedule /> : <Schedule />,
                },
              ]
            : []),
          ...(flags.payroll
            ? [
                {
                  path: "payroll",
                  element: flags.design ? (
                    <DesignPayroll parts={flags.payrollParts} />
                  ) : (
                    <Payroll parts={flags.payrollParts} />
                  ),
                },
                {
                  path: "me/payroll",
                  element: flags.design ? <DesignMyPay /> : <MyPay />,
                },
                // While the calendar is off, Mine opens on its two tabs, so My pay is reached
                // from the menu.
                ...(flags.calendar
                  ? []
                  : [{ path: "me/calendar", element: <MineNav /> }]),
                {
                  path: "staff/:employeeId/payroll",
                  element: flags.design ? (
                    <DesignEmployeePay parts={flags.payrollParts} />
                  ) : (
                    <EmployeePay parts={flags.payrollParts} />
                  ),
                },
              ]
            : []),
          ...(flags.calendar
            ? [
                {
                  path: "me/calendar",
                  element: flags.design ? (
                    <DesignMyCalendar balance={flags.myVacationBalance} />
                  ) : (
                    <MyCalendar />
                  ),
                },
                {
                  path: "staff/:employeeId/calendar",
                  element: flags.design ? (
                    <DesignEmployeeCalendar
                      absences={flags.absences}
                      clears={flags.absenceClearsShifts}
                    />
                  ) : (
                    <EmployeeCalendarPage absences={flags.absences} />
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
