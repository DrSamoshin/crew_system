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
import { Input } from "../components/ui/Input";
import { Segmented } from "../components/ui/Segmented";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { RowTitle, Table, TableCell, TableRow } from "../components/ui/Table";
import { Toggle } from "../components/ui/Toggle";
import { client } from "../lib/client";
import { type Money, useMoney } from "../lib/money";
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

const LEVELS: Record<Level, string> = {
  org: "Organisation",
  point: "Point",
};

// The features of the catalogue by their names on the screens.
const FEATURES: Record<string, string> = {
  points: "Points",
  settings: "Settings",
  roles: "Roles",
  staff: "Employees",
  absences: "Absences",
  events: "Events",
  payroll: "Payroll",
  shifts: "Shifts",
};

// What a point feature covers, under its name in a point role's editor.
const POINT_FEATURES: Record<string, string> = {
  staff: "Employees and their roles at the point",
  shifts: "The point’s schedule",
  payroll: "Pay and labour of the point",
};

type Pay = "salary" | "hourly" | "none";

/** A role's default pay: a salary a month, a rate an hour, or none. */
function payOf(r: Role, money: Money): string | undefined {
  if (r.default_salary !== undefined) {
    return `${money(r.default_salary)} / month`;
  }
  if (r.default_hourly_rate !== undefined) {
    return `${money(r.default_hourly_rate)} / h`;
  }
  return undefined;
}

/** How many hold the role now, as a phone card says it. */
function holders(n: number): string {
  if (n === 0) {
    return "Nobody yet";
  }
  return n === 1 ? "1 employee" : `${n} employees`;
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
  const name = FEATURES[feature.feature] ?? feature.feature;
  const current = grantOf(feature, rights);
  const grants: Grant[] =
    feature.rights.length > 1 ? ["none", "view", "edit"] : ["none", "view"];
  const labels: Record<Grant, string> = {
    none: "None",
    view: "View",
    edit: "Edit",
  };
  const description = described ? POINT_FEATURES[feature.feature] : undefined;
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
        label={`${LEVELS[feature.level]} ${name}`}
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
        removal.outcome === "deleted"
          ? `${role.name} is deleted: nobody ever held it.`
          : `${role.name} is archived: it is no longer offered, and the assignments holding it run on.`,
      );
    },
  });
  return (
    <Modal
      kind="confirm"
      title={`Remove ${role.name}?`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            variant="danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            Remove role
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-body text-text-secondary">
          A role nobody has ever held is deleted. A role with a history is
          archived: it is no longer offered when roles are given, and the
          assignments holding it run on to their end.
        </p>
        {remove.isError && (
          <Banner tone="error">{message(remove.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

/**
 * The role editor, a drawer: name, level (chosen at creation, fixed after), default pay — Salary,
 * Hourly rate or No pay — and rights by feature for the level and below. A right the author does
 * not hold is disabled: a role is assembled only from rights its author holds.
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
  const queryClient = useQueryClient();
  const money = useMoney();
  const formId = useId();
  const [name, setName] = useState(role?.name ?? "");
  const [level, setLevel] = useState<Level>(role?.level ?? "point");
  const [rights, setRights] = useState(new Set(role?.rights ?? []));
  const [pay, setPay] = useState<Pay>(
    role?.default_salary !== undefined
      ? "salary"
      : role?.default_hourly_rate !== undefined
        ? "hourly"
        : role === undefined
          ? "salary"
          : "none",
  );
  const [amount, setAmount] = useState(
    role?.default_salary ?? role?.default_hourly_rate ?? "",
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
        // Never a salary and a rate together.
        ...(pay === "salary" && { default_salary: amount.trim() }),
        ...(pay === "hourly" && { default_hourly_rate: amount.trim() }),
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
            label: "Organisation",
            features: features.filter((f) => f.level === "org"),
          },
          {
            label: "At every point",
            features: features.filter((f) => f.level === "point"),
          },
        ]
      : [{ label: undefined, features }];

  return (
    <Drawer
      title={role === undefined ? "New role" : role.name}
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
              Remove role
            </Button>
          )}
          <Button onClick={onClose}>Cancel</Button>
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
            {role === undefined ? "Create" : "Save"}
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
            {role.employees === 1
              ? "1 employee holds this role"
              : `${role.employees} employees hold this role`}{" "}
            — new rights apply to them at once
          </Banner>
        )}
        <div className="grid gap-4 md:grid-cols-[1fr_auto]">
          <Input
            label="Name"
            maxLength={100}
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          {role === undefined ? (
            <div className="flex flex-col gap-1">
              <span className="text-body-strong text-text-primary">Level</span>
              <Segmented
                label="Level"
                value={level}
                options={[
                  { value: "org", label: "Organisation" },
                  { value: "point", label: "Point" },
                ]}
                onChange={setLevel}
              />
            </div>
          ) : (
            <Input
              label="Level"
              locked
              value={LEVELS[role.level]}
              hint="Fixed after the role is created"
            />
          )}
        </div>
        {role === undefined && (
          <p className="-mt-4 text-caption text-text-muted">
            {level === "org"
              ? "Reaches every point, including future ones. Fixed after creation"
              : "Given at points; reaches only those points. Fixed after creation"}
          </p>
        )}
        <div className="flex flex-col gap-3">
          <div className="flex flex-col gap-0.5">
            <span className="text-body-strong text-text-primary">
              Default pay
            </span>
            <span className="text-caption text-text-muted">
              For new assignments only — changes nobody’s current pay
            </span>
          </div>
          <div className="flex flex-wrap items-center gap-3">
            <Segmented
              label="Default pay"
              value={pay}
              options={[
                { value: "salary", label: "Salary" },
                { value: "hourly", label: "Hourly rate" },
                { value: "none", label: "No pay" },
              ]}
              onChange={setPay}
            />
            {pay !== "none" && (
              <AmountField
                label={pay === "salary" ? "Salary" : "Hourly rate"}
                per={pay === "salary" ? "per month" : "per hour"}
                value={amount}
                onChange={setAmount}
              />
            )}
          </div>
        </div>
        <div className="flex flex-col gap-3">
          <div className="flex flex-col gap-0.5">
            <span className="text-body-strong text-text-primary">Rights</span>
            {fixed ? (
              <span className="text-caption text-text-muted">
                Owner’s rights do not change
              </span>
            ) : (
              level === "point" && (
                <span className="text-caption text-text-muted">
                  A point role reaches only the points it is given at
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
            Edit includes view. A right you do not hold yourself is shown
            disabled.
          </p>
        </div>
        {lacking.length > 0 && (
          <Banner tone="error">
            You do not hold every right of this role, so you cannot save it: a
            role is assembled only from rights its author holds.
          </Banner>
        )}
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
 * default pay; Owner first, its rights fixed; archived roles behind a toggle. roles.view to see,
 * roles.edit to change. See docs/web/organisation.md#roles.
 */
export function DesignRoles() {
  const { orgId = "" } = useParams();
  const money = useMoney();
  const access = useAccess(orgId);
  const held = new Set(access.data?.rights.map((r) => r.right) ?? []);
  const view = held.has("org.roles.view");
  const edit = held.has("org.roles.edit");
  const roles = useRoles(orgId, view);
  const catalogue = useCatalogue(orgId, edit);
  const [archived, setArchived] = useState(false);
  // The role being edited: "new", a role's id, or none.
  const [editing, setEditing] = useState<string | null>(null);
  const [removed, setRemoved] = useState<string | null>(null);

  if (!view) {
    return (
      <p className="text-body text-text-secondary">
        You may not see the organisation&apos;s roles.
      </p>
    );
  }
  const all = roles.data ?? [];
  const list = all.filter((r) => archived || !r.archived);
  const open = (r: Role) =>
    edit && !r.archived ? () => setEditing(r.id) : undefined;
  const editedRole =
    editing === null || editing === "new"
      ? undefined
      : all.find((r) => r.id === editing);
  const secondary = (r: Role) =>
    [LEVELS[r.level], r.owner ? "rights fixed" : undefined]
      .filter(Boolean)
      .join(" · ");

  let body;
  if (roles.isError) {
    body = (
      <ErrorPanel
        title="Roles could not be loaded"
        onRetry={() => void roles.refetch()}
      />
    );
  } else if (roles.data === undefined) {
    body = <SkeletonRows rows={4} />;
  } else {
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            columns={[
              { label: "Role" },
              { label: "Employees now", align: "right" },
              { label: "Default pay", align: "right" },
            ]}
            opensRows={edit}
          >
            {list.map((r) => (
              <TableRow key={r.id} onOpen={open(r)}>
                <TableCell>
                  <div className="flex items-center gap-2">
                    <RowTitle title={r.name} secondary={secondary(r)} />
                    {r.archived && <Badge>Archived</Badge>}
                  </div>
                </TableCell>
                <TableCell align="right">{r.employees}</TableCell>
                <TableCell align="right">
                  {payOf(r, money) ?? (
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
                    {r.archived ? "Archived" : LEVELS[r.level]}
                  </span>
                </div>
                <span className="text-small text-text-secondary">
                  {holders(r.employees)} ·{" "}
                  {r.owner ? "rights fixed" : (payOf(r, money) ?? "—")}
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

  return (
    <section>
      <SectionHeader
        action={
          edit ? (
            <Button variant="primary" onClick={() => setEditing("new")}>
              <Icon icon={Plus} />
              New role
            </Button>
          ) : undefined
        }
      />
      <div className="mb-4">
        <Toggle
          checked={archived}
          onChange={setArchived}
          label="Show archived roles"
        />
      </div>
      {removed !== null && (
        <div className="mb-4">
          <Banner tone="success">{removed}</Banner>
        </div>
      )}
      {body}
      {editing !== null &&
        (catalogue.data === undefined ? (
          catalogue.isError ? (
            <Drawer title="Role" onClose={() => setEditing(null)}>
              <ErrorPanel
                title="The rights could not be loaded"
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
