import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useId, useState } from "react";
import { useParams } from "react-router";

import { SectionHeader } from "../components/DesignFrame";
import { Icon } from "../components/Icon";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Drawer, Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { pinnedFilters } from "../components/ui/pinned";
import { PinnedAction } from "../components/ui/PinnedAction";
import { Segmented } from "../components/ui/Segmented";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { Toggle } from "../components/ui/Toggle";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import {
  fill,
  type Language,
  pluralText,
  useLanguage,
  useT,
} from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { type Money, useMoney } from "../lib/money";
import { useIsPhone } from "../lib/phone";
import { useAccess } from "../lib/queries";
import {
  type Grant,
  grantOf,
  type Level,
  message,
  refused,
  type RightsFeature,
  rightsOf,
  type Role,
  useCatalogue,
  useRoles,
} from "./Roles";

// The Roles tab of the Employees section and the role editor, built from the mock-ups (the design
// flag). See docs/web/organisation.md#roles and docs/web/design.md.

// The features of the catalogue by their names on the screens, in t.roles.features; what a point
// feature covers, under its name in a point role's editor, in t.roles.pointFeatures.
function featureName(t: Dictionary, feature: string): string {
  return (t.roles.features as Record<string, string>)[feature] ?? feature;
}

type Pay = "salary" | "hourly" | "shift" | "none";

/** A role's default pay: a salary a month, a rate an hour, a rate a shift, or none. */
function payOf(r: Role, money: Money, t: Dictionary): string | undefined {
  if (r.default_salary !== undefined) {
    return fill(t.roles.perMonth, { amount: money(r.default_salary) });
  }
  if (r.default_hourly_rate !== undefined) {
    return fill(t.roles.perHour, { amount: money(r.default_hourly_rate) });
  }
  if (r.default_shift_rate !== undefined) {
    return fill(t.roles.perShift, { amount: money(r.default_shift_rate) });
  }
  return undefined;
}

/** How many hold the role now, as a phone card says it. */
function holders(n: number, t: Dictionary, language: Language): string {
  if (n === 0) {
    return t.roles.nobodyYet;
  }
  return pluralText(language, n, t.roles.holders);
}

/** An amount with what it counts per, styled as an Input. */
function AmountField({
  label,
  per,
  value,
  onChange,
}: {
  label: string;
  per: string;
  value: string;
  onChange: (v: string) => void;
}) {
  const id = useId();
  return (
    <div className="flex h-10 w-48 items-center gap-2 rounded-control border border-border-control bg-bg-canvas px-3 focus-within:border-accent-default focus-within:ring-2 focus-within:ring-accent-border">
      <input
        id={id}
        aria-label={label}
        inputMode="decimal"
        className="min-w-0 flex-1 bg-transparent text-body text-text-primary tabular-nums focus:outline-none"
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
      <span className="text-caption text-text-muted">{per}</span>
    </div>
  );
}

/** One feature's grant: None, View or Edit; a right the author does not hold is disabled. */
function FeatureRow({
  feature,
  rights,
  held,
  fixed,
  described,
  onGrant,
}: {
  feature: RightsFeature;
  rights: Set<string>;
  held: Set<string>;
  fixed: boolean;
  // A point role's editor says what each feature covers.
  described: boolean;
  onGrant: (g: Grant) => void;
}) {
  const t = useT();
  const name = featureName(t, feature.feature);
  const current = grantOf(feature, rights);
  const grants: Grant[] =
    feature.rights.length > 1 ? ["none", "view", "edit"] : ["none", "view"];
  const labels: Record<Grant, string> = t.roles.grants;
  const description = described
    ? (t.roles.pointFeatures as Record<string, string>)[feature.feature]
    : undefined;
  return (
    <div
      className={`flex items-center justify-between gap-4 ${
        described
          ? "rounded-small-card border border-border-default px-4 py-3"
          : "py-1"
      }`}
    >
      <div className="flex flex-col">
        <span className="text-body text-text-primary">{name}</span>
        {description !== undefined && (
          <span className="text-caption text-text-muted">{description}</span>
        )}
      </div>
      <Segmented
        label={fill(t.roles.featureLabel, {
          level: t.roles.levels[feature.level],
          feature: name,
        })}
        value={current}
        disabled={fixed}
        options={grants.map((g) => ({
          value: g,
          label: labels[g],
          // A right the author does not hold cannot be given; removing one is always allowed.
          disabled:
            current !== g && rightsOf(feature, g).some((r) => !held.has(r)),
        }))}
        onChange={onGrant}
      />
    </div>
  );
}

/** Removing: a role nobody has ever held is deleted, one with a history archived. */
function RemoveRole({
  orgId,
  role,
  onClose,
  onRemoved,
}: {
  orgId: string;
  role: Role;
  onClose: () => void;
  onRemoved: (said: string) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const remove = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/roles/{role_id}",
        { params: { path: { org_id: orgId, role_id: role.id } } },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async (removal) => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "roles"],
      });
      onRemoved(
        fill(
          removal.outcome === "deleted" ? t.roles.deleted : t.roles.archived,
          { name: role.name },
        ),
      );
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.roles.removeTitle, { name: role.name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.roles.cancel}</Button>
          <Button
            variant="danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            {t.roles.removeRole}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-body text-text-secondary">{t.roles.removeText}</p>
        {remove.isError && (
          <Banner tone="error">{message(remove.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/**
 * The role editor, a drawer: name, level (chosen at creation, fixed after), default pay — Salary,
 * Hourly, Per shift or No pay, one of them — and rights by feature for the level and below. A
 * right the author does not hold is disabled: a role is assembled only from rights its author
 * holds.
 */
function RoleEditor({
  orgId,
  role,
  catalogue,
  held,
  onClose,
  onRemoved,
}: {
  orgId: string;
  role?: Role;
  catalogue: RightsFeature[];
  held: Set<string>;
  onClose: () => void;
  onRemoved: (said: string) => void;
}) {
  const t = useT();
  const { language } = useLanguage();
  const queryClient = useQueryClient();
  const formId = useId();
  const [name, setName] = useState(role?.name ?? "");
  const [level, setLevel] = useState<Level>(role?.level ?? "point");
  const [rights, setRights] = useState(new Set(role?.rights ?? []));
  const [pay, setPay] = useState<Pay>(
    role?.default_salary !== undefined
      ? "salary"
      : role?.default_hourly_rate !== undefined
        ? "hourly"
        : role?.default_shift_rate !== undefined
          ? "shift"
          : role === undefined
            ? "salary"
            : "none",
  );
  const [amount, setAmount] = useState(
    role?.default_salary ??
      role?.default_hourly_rate ??
      role?.default_shift_rate ??
      "",
  );
  const [removing, setRemoving] = useState(false);
  // An organisation role gets organisation and point features; a point role point features only.
  const features = catalogue.filter(
    (f) => level === "org" || f.level === "point",
  );
  const offered = new Set(features.flatMap((f) => f.rights));
  const chosen = [...rights].filter((r) => offered.has(r)).sort();
  const fixed = role?.owner === true;
  // Saving sends every right of the role, and the author must hold each of them.
  const lacking = chosen.filter((r) => !held.has(r));
  const needsAmount = pay !== "none" && amount.trim() === "";

  const save = useMutation({
    mutationFn: async () => {
      const body = {
        name: name.trim(),
        rights: chosen,
        // One form of pay at most.
        ...(pay === "salary" && { default_salary: amount.trim() }),
        ...(pay === "hourly" && { default_hourly_rate: amount.trim() }),
        ...(pay === "shift" && { default_shift_rate: amount.trim() }),
      };
      const { data, error, response } =
        role === undefined
          ? await client.POST("/v1/orgs/{org_id}/roles", {
              params: { path: { org_id: orgId } },
              body: { ...body, level },
            })
          : await client.PUT("/v1/orgs/{org_id}/roles/{role_id}", {
              params: { path: { org_id: orgId, role_id: role.id } },
              body,
            });
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["orgs", orgId] });
      onClose();
    },
  });

  const grant = (f: RightsFeature, g: Grant) => {
    const next = new Set(rights);
    for (const r of f.rights) {
      next.delete(r);
    }
    for (const r of rightsOf(f, g)) {
      next.add(r);
    }
    setRights(next);
  };

  const groups =
    level === "org"
      ? [
          {
            label: t.roles.levels.org,
            features: features.filter((f) => f.level === "org"),
          },
          {
            label: t.roles.atEveryPoint,
            features: features.filter((f) => f.level === "point"),
          },
        ]
      : [{ label: undefined, features }];

  return (
    <Drawer
      title={role === undefined ? t.roles.newRole : role.name}
      onClose={onClose}
      footer={
        <>
          {role !== undefined && !role.owner && (
            // Deleted or archived: the server decides by the role's history, which the
            // screen does not know.
            <Button
              variant="danger-outline"
              className="md:mr-auto"
              onClick={() => setRemoving(true)}
            >
              {t.roles.removeRole}
            </Button>
          )}
          <Button onClick={onClose}>{t.roles.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={
              save.isPending ||
              lacking.length > 0 ||
              needsAmount ||
              name.trim() === ""
            }
          >
            {role === undefined ? t.roles.create : t.roles.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-6"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        {role !== undefined && role.employees > 0 && (
          <Banner tone="warning">
            {pluralText(language, role.employees, t.roles.holdersWarning)}
          </Banner>
        )}
        <div className="grid gap-4 md:grid-cols-[1fr_auto]">
          <Input
            label={t.roles.name}
            maxLength={100}
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          {role === undefined ? (
            <div className="flex flex-col gap-1">
              <span className="text-body-strong text-text-primary">
                {t.roles.level}
              </span>
              <Segmented
                label={t.roles.level}
                value={level}
                options={[
                  { value: "org", label: t.roles.levels.org },
                  { value: "point", label: t.roles.levels.point },
                ]}
                onChange={setLevel}
              />
            </div>
          ) : (
            <Input
              label={t.roles.level}
              locked
              value={t.roles.levels[role.level]}
              hint={t.roles.levelFixed}
            />
          )}
        </div>
        {role === undefined && (
          <p className="-mt-4 text-caption text-text-muted">
            {level === "org" ? t.roles.orgLevelHint : t.roles.pointLevelHint}
          </p>
        )}
        <div className="flex flex-col gap-3">
          <div className="flex flex-col gap-0.5">
            <span className="text-body-strong text-text-primary">
              {t.roles.defaultPay}
            </span>
            <span className="text-caption text-text-muted">
              {t.roles.defaultPayHint}
            </span>
          </div>
          <div className="flex flex-wrap items-center gap-3">
            <Segmented
              label={t.roles.defaultPay}
              value={pay}
              options={[
                { value: "salary", label: t.roles.salary },
                { value: "hourly", label: t.roles.hourlyShort },
                { value: "shift", label: t.roles.shiftShort },
                { value: "none", label: t.roles.noPay },
              ]}
              onChange={setPay}
            />
            {pay !== "none" && (
              <AmountField
                label={
                  pay === "salary"
                    ? t.roles.salary
                    : pay === "shift"
                      ? t.roles.shiftRate
                      : t.roles.hourlyRate
                }
                per={
                  pay === "salary"
                    ? t.roles.perMonthUnit
                    : pay === "shift"
                      ? t.roles.perShiftUnit
                      : t.roles.perHourUnit
                }
                value={amount}
                onChange={setAmount}
              />
            )}
          </div>
        </div>
        <div className="flex flex-col gap-3">
          <div className="flex flex-col gap-0.5">
            <span className="text-body-strong text-text-primary">
              {t.roles.rights}
            </span>
            {fixed ? (
              <span className="text-caption text-text-muted">
                {t.roles.ownerRightsFixed}
              </span>
            ) : (
              level === "point" && (
                <span className="text-caption text-text-muted">
                  {t.roles.pointRoleHint}
                </span>
              )
            )}
          </div>
          {groups.map((group) => (
            <div key={group.label ?? "point"} className="flex flex-col gap-2">
              {group.label !== undefined && group.features.length > 0 && (
                <h4 className="text-micro text-text-muted uppercase">
                  {group.label}
                </h4>
              )}
              {group.features.map((f) => (
                <FeatureRow
                  key={`${f.level}.${f.feature}`}
                  feature={f}
                  rights={rights}
                  held={held}
                  fixed={fixed}
                  described={level === "point"}
                  onGrant={(g) => grant(f, g)}
                />
              ))}
            </div>
          ))}
          <p className="text-caption text-text-muted">
            {t.roles.editIncludesView}
          </p>
        </div>
        {lacking.length > 0 && <Banner tone="error">{t.roles.lacking}</Banner>}
        {save.isError && <Banner tone="error">{message(save.error)}</Banner>}
      </form>
      {removing && role !== undefined && (
        <RemoveRole
          orgId={orgId}
          role={role}
          onClose={() => setRemoving(false)}
          onRemoved={(said) => {
            setRemoving(false);
            onRemoved(said);
            onClose();
          }}
        />
      )}
    </Drawer>
  );
}

/**
 * `/orgs/{org_id}/roles` from the mock-ups, a tab of Employees: name, level, holders now and
 * default pay; Owner first, its rights fixed; archived roles alone behind a toggle. roles.view to see,
 * roles.edit to change. A default pay is a salary, an hourly rate, a rate per shift or none.
 * See docs/web/organisation.md#roles.
 */
export function DesignRoles() {
  const t = useT();
  const { language } = useLanguage();
  const { orgId = "" } = useParams();
  const money = useMoney();
  const access = useAccess(orgId);
  const held = new Set(access.data?.rights.map((r) => r.right) ?? []);
  const view = held.has("org.roles.view");
  const edit = held.has("org.roles.edit");
  const roles = useRoles(orgId, view);
  const catalogue = useCatalogue(orgId, edit);
  const [{ archived }, set] = useListView({ archived: false });
  // The block of the list, which scrolls on a desktop.
  const [block, setBlock] = useState<HTMLElement | null>(null);
  useListPlace(roles.data !== undefined, block);
  // The role being edited: "new", a role's id, or none.
  const [editing, setEditing] = useState<string | null>(null);
  const [removed, setRemoved] = useState<string | null>(null);
  const phone = useIsPhone();

  if (!view) {
    return <p className="text-body text-text-secondary">{t.roles.mayNotSee}</p>;
  }
  const all = roles.data ?? [];
  const list = all.filter((r) => r.archived === archived);
  const open = (r: Role) =>
    edit && !r.archived ? () => setEditing(r.id) : undefined;
  const editedRole =
    editing === null || editing === "new"
      ? undefined
      : all.find((r) => r.id === editing);
  const secondary = (r: Role) =>
    [t.roles.levels[r.level], r.owner ? t.roles.rightsFixed : undefined]
      .filter(Boolean)
      .join(" · ");

  let body;
  if (roles.isError) {
    body = (
      <ErrorPanel
        title={t.roles.loadFailed}
        onRetry={() => void roles.refetch()}
      />
    );
  } else if (roles.data === undefined) {
    body = <SkeletonRows rows={4} />;
  } else if (archived && list.length === 0) {
    body = <EmptyState title={t.roles.noArchived} />;
  } else {
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            columns={[
              { label: t.roles.role },
              { label: t.roles.employeesNow, align: "right" },
              { label: t.roles.defaultPay, align: "right" },
            ]}
            opensRows={edit}
            scrolls
            onBlock={setBlock}
          >
            {list.map((r) => (
              <TableRow key={r.id} onOpen={open(r)}>
                <TableCell>
                  <div className="flex items-center gap-2">
                    <RowTitle title={r.name} secondary={secondary(r)} />
                    {r.archived && <Badge>{t.roles.archivedBadge}</Badge>}
                  </div>
                </TableCell>
                <TableCell align="right">{r.employees}</TableCell>
                <TableCell align="right">
                  {payOf(r, money, t) ?? (
                    <span className="text-text-muted">—</span>
                  )}
                </TableCell>
                {edit && open(r) === undefined && <td className="w-10" />}
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {list.map((r) => {
            const onOpen = open(r);
            const content = (
              <>
                <div className="flex items-start justify-between gap-3">
                  <span className="text-h3 text-text-primary">{r.name}</span>
                  <span className="text-caption text-text-muted">
                    {r.archived
                      ? t.roles.archivedBadge
                      : t.roles.levels[r.level]}
                  </span>
                </div>
                <span className="text-small text-text-secondary">
                  {holders(r.employees, t, language)} ·{" "}
                  {r.owner ? t.roles.rightsFixed : (payOf(r, money, t) ?? "—")}
                </span>
              </>
            );
            const card =
              "flex w-full flex-col gap-1 rounded-card border border-border-default bg-bg-canvas px-4 py-3 text-left";
            return (
              <li key={r.id}>
                {onOpen === undefined ? (
                  <div className={card}>{content}</div>
                ) : (
                  <button type="button" className={card} onClick={onOpen}>
                    {content}
                  </button>
                )}
              </li>
            );
          })}
        </ul>
      </>
    );
  }

  const newRole = edit ? (
    <Button
      variant="primary"
      large={phone}
      className={phone ? "w-full" : undefined}
      onClick={() => setEditing("new")}
    >
      <Icon icon={Plus} />
      {t.roles.newRole}
    </Button>
  ) : undefined;

  return (
    <section className={edit ? "max-md:pb-20" : undefined}>
      <SectionHeader action={phone ? undefined : newRole} />
      <div className="flex flex-col gap-4">
        <div className={pinnedFilters}>
          <Toggle
            checked={archived}
            onChange={(on) => set({ archived: on })}
            label={t.roles.showOnlyArchived}
          />
        </div>
        {removed !== null && <Banner tone="success">{removed}</Banner>}
        {body}
      </div>
      {phone && newRole && <PinnedAction>{newRole}</PinnedAction>}
      {editing !== null &&
        (catalogue.data === undefined ? (
          catalogue.isError ? (
            <Drawer title={t.roles.role} onClose={() => setEditing(null)}>
              <ErrorPanel
                title={t.roles.rightsLoadFailed}
                onRetry={() => void catalogue.refetch()}
              />
            </Drawer>
          ) : null
        ) : (
          (editing === "new" || editedRole !== undefined) && (
            <RoleEditor
              key={editing}
              orgId={orgId}
              role={editedRole}
              catalogue={catalogue.data}
              held={held}
              onClose={() => setEditing(null)}
              onRemoved={setRemoved}
            />
          )
        ))}
    </section>
  );
}
