import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronRight } from "lucide-react";
import { type FormEvent, useId, useState } from "react";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { ListBlock } from "../components/ui/ListBlock";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import { fill, useT } from "../lib/language";
import { message, refused } from "./Staff";

// The tags of the organisation in Settings (the discounts_and_tags feature, #1114), built from the
// mock-up "settings discounts and tags": each tag with its name; with settings.edit Add, Rename, Hide,
// Delete while no order carries it, and Show again for a hidden one, which the server lists at the end.
// On a phone a row opens the tag, whose dialog carries Hide or Show again and Delete. Without
// settings.edit the list is read only. See docs/web/organisation.md#settings and
// docs/operations/selling/tags.md.

type Tag = components["schemas"]["Tag"];

function TagDialog({
  orgId,
  editing,
  onClose,
}: {
  orgId: string;
  // The tag being changed; none to add one.
  editing?: Tag;
  onClose: () => void;
}) {
  const t = useT();
  const formId = useId();
  const queryClient = useQueryClient();
  const [name, setName] = useState(editing?.name ?? "");
  const [deleting, setDeleting] = useState(false);
  const done = async () => {
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "tags"],
    });
    onClose();
  };
  const save = useMutation({
    mutationFn: async (hidden?: boolean) => {
      const body = { name: name.trim() };
      const { data, error, response } =
        editing === undefined
          ? await client.POST("/v1/orgs/{org_id}/tags", {
              params: { path: { org_id: orgId } },
              body,
            })
          : await client.PUT("/v1/orgs/{org_id}/tags/{tag_id}", {
              params: { path: { org_id: orgId, tag_id: editing.id } },
              body: { ...body, hidden: hidden ?? editing.hidden },
            });
      return data ?? refused(response, error);
    },
    onSuccess: done,
  });
  const ready = name.trim() !== "";
  const busy = save.isPending;
  if (deleting && editing !== undefined) {
    return <DeleteTag orgId={orgId} tag={editing} onClose={onClose} />;
  }
  return (
    <Modal
      title={editing === undefined ? t.tags.newTag : t.tags.renameTag}
      onClose={onClose}
      footer={
        <>
          {editing !== undefined && (
            // On a phone the row opens this dialog: hiding and deleting are here.
            <span className="mr-auto flex gap-2 md:hidden">
              <Button
                disabled={busy}
                onClick={() => save.mutate(!editing.hidden)}
              >
                {editing.hidden ? t.tags.showAgain : t.tags.hide}
              </Button>
              {!editing.used && (
                <Button
                  variant="danger"
                  disabled={busy}
                  onClick={() => setDeleting(true)}
                >
                  {t.tags.delete}
                </Button>
              )}
            </span>
          )}
          <Button className="max-md:hidden" onClick={onClose}>
            {t.tags.cancel}
          </Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={busy || !ready}
          >
            {editing === undefined ? t.tags.add : t.tags.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-5"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          save.mutate(undefined);
        }}
      >
        <Input
          label={t.tags.name}
          value={name}
          required
          maxLength={50}
          onChange={(e) => {
            setName(e.target.value);
            save.reset();
          }}
        />
        {save.error !== null && (
          <Banner tone="error">{message(save.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/** The Tags section of Settings; without settings.edit it is read only. */
export function SettingsTags({
  orgId,
  edit,
}: {
  orgId: string;
  edit: boolean;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const [adding, setAdding] = useState(false);
  const [changing, setChanging] = useState<Tag | null>(null);
  const [deleting, setDeleting] = useState<Tag | null>(null);
  const list = useQuery({
    queryKey: ["orgs", orgId, "tags"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/tags",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const hide = useMutation({
    mutationFn: async ({ d, hidden }: { d: Tag; hidden: boolean }) => {
      const { error, response } = await client.PUT(
        "/v1/orgs/{org_id}/tags/{tag_id}",
        {
          params: { path: { org_id: orgId, tag_id: d.id } },
          body: { name: d.name, hidden },
        },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: ["orgs", orgId, "tags"] }),
  });

  const link = (label: string, onClick: () => void, danger = false) => (
    <button
      type="button"
      disabled={hide.isPending}
      className={`text-small ${danger ? "text-status-danger-strong" : "text-accent-text"} hover:underline disabled:opacity-50`}
      onClick={onClick}
    >
      {label}
    </button>
  );

  let body;
  if (list.isError) {
    body = (
      <ErrorPanel
        title={t.tags.loadFailed}
        onRetry={() => void list.refetch()}
      />
    );
  } else if (list.data === undefined) {
    body = <SkeletonRows rows={3} />;
  } else if (list.data.length === 0) {
    body = <p className="text-body text-text-secondary">{t.tags.none}</p>;
  } else {
    body = (
      <ListBlock className="flex flex-col">
        {list.data.map((d) => (
          <li
            key={d.id}
            className="flex items-center gap-4 border-t border-border-default py-3"
          >
            <span
              className={`flex-1 text-body-strong ${d.hidden ? "text-text-muted" : "text-text-primary"}`}
            >
              {d.name}
              {d.hidden && (
                <span className="ml-2 text-caption text-text-muted">
                  {t.tags.hidden}
                </span>
              )}
            </span>
            {edit && (
              <>
                <span className="flex items-center gap-8 max-md:hidden">
                  {link(t.tags.rename, () => setChanging(d))}
                  {link(d.hidden ? t.tags.showAgain : t.tags.hide, () =>
                    hide.mutate({ d, hidden: !d.hidden }),
                  )}
                  {!d.used && link(t.tags.delete, () => setDeleting(d), true)}
                </span>
                <button
                  type="button"
                  aria-label={fill(t.tags.opens, { name: d.name })}
                  className="text-text-muted md:hidden"
                  onClick={() => setChanging(d)}
                >
                  <Icon icon={ChevronRight} />
                </button>
              </>
            )}
          </li>
        ))}
      </ListBlock>
    );
  }

  return (
    <Card
      title={t.tags.title}
      action={
        edit ? (
          <>
            <Button className="max-md:hidden" onClick={() => setAdding(true)}>
              {t.tags.add}
            </Button>
            <button
              type="button"
              className="text-small text-accent-text md:hidden"
              onClick={() => setAdding(true)}
            >
              {t.tags.add}
            </button>
          </>
        ) : undefined
      }
    >
      {body}
      {hide.error !== null && (
        <Banner tone="error">{message(hide.error)}</Banner>
      )}
      {adding && <TagDialog orgId={orgId} onClose={() => setAdding(false)} />}
      {changing !== null && (
        <TagDialog
          orgId={orgId}
          editing={changing}
          onClose={() => setChanging(null)}
        />
      )}
      {deleting !== null && (
        <DeleteTag
          orgId={orgId}
          tag={deleting}
          onClose={() => setDeleting(null)}
        />
      )}
    </Card>
  );
}

/** Delete asks first; a tag an order took is refused by the server and stays. */
function DeleteTag({
  orgId,
  tag,
  onClose,
}: {
  orgId: string;
  tag: Tag;
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const remove = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/tags/{tag_id}",
        { params: { path: { org_id: orgId, tag_id: tag.id } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "tags"],
      });
      onClose();
    },
  });
  return (
    <Modal
      kind="confirm"
      title={fill(t.tags.deleteTitle, { name: tag.name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.tags.cancel}</Button>
          <Button
            variant="danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            {t.tags.delete}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-body text-text-secondary">{t.tags.deleteText}</p>
        {remove.error !== null && (
          <Banner tone="error">{message(remove.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}
