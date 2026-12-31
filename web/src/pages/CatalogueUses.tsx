import { ChevronDown, ChevronRight } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Badge } from "../components/ui/Badge";
import { PeriodPopover } from "../components/ui/PeriodPicker";
import { useT } from "../lib/language";

// What a card goes into, or the products a consumable goes with (the catalogue_card_clear feature,
// #1247): how many, and pressed it lists them by name, each with its category; a press on one opens its
// card. Under the field on a desktop, a bottom sheet on a phone. See docs/web/catalogue.md#a-card.

type CardUse = components["schemas"]["CardUse"];

function UsesList({
  orgId,
  uses,
  onOpen,
}: {
  orgId: string;
  uses: CardUse[];
  onOpen: () => void;
}) {
  const t = useT();
  const first = useRef<HTMLAnchorElement>(null);
  // Opened from the keyboard, the list is walked from its first product.
  useEffect(() => {
    first.current?.focus();
  }, []);
  return (
    <ul className="flex max-h-[60vh] flex-col gap-2 overflow-y-auto text-left md:max-h-104 md:gap-0 md:pb-3">
      {uses.map((use, i) => (
        <li key={use.id}>
          <Link
            ref={i === 0 ? first : undefined}
            to={`/orgs/${orgId}/catalogue/${use.id}`}
            onClick={onOpen}
            className="flex items-center justify-between gap-3 rounded-card border border-border-default px-4 py-2 hover:bg-bg-subtle focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent-default md:rounded-control md:border-0 md:px-1"
          >
            <span className="flex min-w-0 flex-col">
              <span className="text-body text-text-primary">{use.name}</span>
              {use.category_name !== undefined && (
                <span className="text-caption text-text-muted">
                  {use.category_name}
                </span>
              )}
            </span>
            <span className="flex items-center gap-2 text-text-primary">
              {use.hidden === true && (
                <Badge tone="warning">{t.catalogue.hidden}</Badge>
              )}
              <Icon icon={ChevronRight} />
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}

export function CardUses({
  orgId,
  title,
  uses,
  count,
  nothing,
  phone = false,
  side = "left",
}: {
  orgId: string;
  /** The field's name, and the title of the sheet: "Goes into". */
  title: string;
  uses: CardUse[];
  /** "2 recipes": what is pressed. */
  count: string;
  /** Plain text when there is nothing: "No recipe". */
  nothing: string;
  /** The chevron points right on a phone, where a sheet opens. */
  phone?: boolean;
  /** The edge of the field the list keeps to on a desktop: "right" in the last column. */
  side?: "left" | "right";
}) {
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  if (uses.length === 0) {
    return <>{nothing}</>;
  }
  return (
    <span className="relative inline-flex">
      <button
        ref={button}
        type="button"
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        className="inline-flex items-center gap-1 rounded-control text-accent-text focus-visible:outline-2 focus-visible:outline-accent-default"
      >
        {count}
        <Icon icon={phone ? ChevronRight : ChevronDown} />
      </button>
      {open && (
        <PeriodPopover
          title={title}
          anchor={button}
          side={side}
          onClose={() => {
            setOpen(false);
            button.current?.focus();
          }}
          footer={null}
        >
          <UsesList orgId={orgId} uses={uses} onOpen={() => setOpen(false)} />
        </PeriodPopover>
      )}
    </span>
  );
}
