import { ChevronDown, Lock } from "lucide-react";
import { type SelectHTMLAttributes, useId } from "react";

import { Icon } from "../Icon";
import { useT } from "../../lib/language";

// Select (docs/web/design.md, Components): one component for every choice from a list, with the
// states of Input — Default, Focus, Error, Locked, Placeholder. Its own chevron-down stands 12 px
// from the right edge in text/muted; the browser's arrow is never shown, and a long name is cut
// before the chevron. A locked choice shows a lock and a hint why, as Input does.
export function Select({
  label,
  hint,
  error,
  locked = false,
  placeholder,
  compact = false,
  className = "",
  id,
  children,
  ...props
}: SelectHTMLAttributes<HTMLSelectElement> & {
  label?: string;
  // A line under the field; for a locked field, why it cannot be changed.
  hint?: string;
  // What is wrong with the value; the field turns red.
  error?: string;
  locked?: boolean;
  // The first choice, empty, asking to choose; shown muted while it is chosen.
  placeholder?: string;
  // The height of a filter bar (36 px) instead of a form's (40 px).
  compact?: boolean;
}) {
  const t = useT();
  const ownId = useId();
  const selectId = id ?? ownId;
  const noteId = `${selectId}-note`;
  const note = error ?? hint;
  const prompting = placeholder !== undefined && (props.value ?? "") === "";
  const border = error
    ? "border-status-danger-outline focus:border-status-danger-strong"
    : "border-border-control focus:border-accent-default";
  const describedBy =
    [props["aria-describedby"], note ? noteId : undefined]
      .filter((x) => x !== undefined)
      .join(" ") || undefined;
  return (
    <div className={`flex flex-col gap-1 ${className}`}>
      {label !== undefined && (
        <label
          htmlFor={selectId}
          className="text-body-strong text-text-primary"
        >
          {label}
        </label>
      )}
      <div className="relative">
        <select
          {...props}
          id={selectId}
          disabled={locked || props.disabled}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          className={`${compact ? "h-9" : "h-10"} w-full appearance-none truncate rounded-control border pr-9 pl-3 text-body focus:ring-2 [&>option]:text-text-primary focus:ring-accent-border focus:outline-none ${
            locked
              ? "cursor-not-allowed border-border-control bg-bg-subtle text-text-muted"
              : `bg-bg-canvas ${border} ${prompting ? "text-text-muted" : "text-text-primary"}`
          }`}
        >
          {placeholder !== undefined && <option value="">{placeholder}</option>}
          {children}
        </select>
        <span className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-text-muted">
          {locked ? (
            <Icon icon={Lock} label={t.common.locked} />
          ) : (
            <Icon icon={ChevronDown} />
          )}
        </span>
      </div>
      {note && (
        <p
          id={noteId}
          className={`text-caption ${error ? "text-status-missed-text" : "text-text-muted"}`}
        >
          {note}
        </p>
      )}
    </div>
  );
}
