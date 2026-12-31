import { Lock } from "lucide-react";
import { type InputHTMLAttributes, useId } from "react";

import { Icon } from "../Icon";
import { useT } from "../../lib/language";

// Input (docs/web/design.md, Components): Default, Focus, Error, Locked, Placeholder. A locked field
// shows a lock and a hint why.
export function Input({
  label,
  hint,
  error,
  locked = false,
  lead,
  className = "",
  id,
  ...props
}: InputHTMLAttributes<HTMLInputElement> & {
  label?: string;
  // A line under the field; for a locked field, why it cannot be changed.
  hint?: string;
  // What is wrong with the value; the field turns red.
  error?: string;
  locked?: boolean;
  // A word inside the field before its value, for one with no label over it: `VAT`.
  lead?: string;
}) {
  const t = useT();
  const ownId = useId();
  const inputId = id ?? ownId;
  const noteId = `${inputId}-note`;
  const note = error ?? hint;
  const border = error
    ? "border-status-danger-outline focus:border-status-danger-strong"
    : "border-border-control focus:border-accent-default";
  return (
    <div className={`flex flex-col gap-1 ${className}`}>
      {label !== undefined && (
        <label htmlFor={inputId} className="text-body-strong text-text-primary">
          {label}
        </label>
      )}
      <div className="relative">
        {lead !== undefined && (
          <span
            aria-hidden="true"
            className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-body text-text-primary"
          >
            {lead}
          </span>
        )}
        <input
          {...props}
          id={inputId}
          readOnly={locked || props.readOnly}
          aria-invalid={error ? true : undefined}
          aria-describedby={note ? noteId : props["aria-describedby"]}
          className={`h-10 w-full rounded-control border px-3 text-body text-text-primary placeholder:text-text-muted focus:outline-none focus:ring-2 focus:ring-accent-border ${
            locked
              ? "cursor-not-allowed border-border-control bg-bg-subtle pr-9 text-text-muted"
              : `bg-bg-canvas ${border}`
          } ${lead === undefined ? "" : "pl-12"}`}
        />
        {locked && (
          <span className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-text-muted">
            <Icon icon={Lock} label={t.common.locked} />
          </span>
        )}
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
