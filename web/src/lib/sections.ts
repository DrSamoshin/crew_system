import type { components } from "../api/schema";

export type MyAccess = components["schemas"]["MyAccess"];

/** A section of the side menu and the page it opens. */
export interface Section {
  key: "mine" | "schedule" | "staff" | "payroll" | "organisation" | "platform";
  label: string;
  to: string;
}

// A right is `<level>.<feature>.<view|edit>`; `edit` lists its `view` too, so a section needs only
// the feature. See docs/operations/access/rights-and-roles.md#rights.
function feature(right: string): string {
  return right.split(".")[1] ?? "";
}

/** Every right the user holds in the organisation, whatever its scope. */
function allRights(access: MyAccess): string[] {
  return [
    ...access.rights.map((r) => r.right),
    ...access.points.flatMap((p) => p.rights),
  ];
}

/**
 * The sections of the side menu, in the order of docs/web/_index.md#the-frame, each only when the
 * user holds a right for it. The server checks every action regardless.
 */
export function sections(
  orgId: string,
  access: MyAccess,
  platform: boolean,
): Section[] {
  const org = `/orgs/${orgId}`;
  const held = new Set(allRights(access).map(feature));
  const result: Section[] = [];

  if (access.employee_id !== undefined) {
    result.push({ key: "mine", label: "Mine", to: `${org}/me/calendar` });
  }
  if (held.has("shifts")) {
    // A point is chosen inside the screen; whoever has shifts at one point only sees it at once.
    const orgWide = access.rights.some((r) => feature(r.right) === "shifts");
    const points = access.points.filter((p) =>
      p.rights.some((r) => feature(r) === "shifts"),
    );
    const only = points.length === 1 ? points[0] : undefined;
    const to =
      !orgWide && only !== undefined
        ? `${org}/points/${only.point_id}/schedule`
        : `${org}/schedule`;
    result.push({ key: "schedule", label: "Schedule", to });
  }
  if (held.has("staff")) {
    result.push({ key: "staff", label: "Employees", to: `${org}/staff` });
  }
  if (held.has("payroll")) {
    result.push({ key: "payroll", label: "Payroll", to: `${org}/payroll` });
  }
  const organisation = (["points", "roles", "settings"] as const).find((f) =>
    held.has(f),
  );
  if (organisation !== undefined) {
    result.push({
      key: "organisation",
      label: "Organisation",
      to: `${org}/${organisation}`,
    });
  }
  // `platform` comes with platform.orgs.view; a right only a platform role grants shows one too.
  const platformRole =
    platform ||
    access.rights.some(
      (r) => r.via_platform_role || r.right.startsWith("platform."),
    );
  if (platformRole) {
    result.push({ key: "platform", label: "Platform", to: "/platform" });
  }
  return result;
}

/**
 * Where entering an organisation lands: Mine when that is all the user has, otherwise the first
 * section they may see. See docs/web/sign-in.md#sign-in.
 */
export function landing(list: Section[]): Section | undefined {
  return list.find((s) => s.key !== "mine") ?? list[0];
}
