// Toggle (docs/web/design.md, Components): On, Off — a setting that applies at once, or the
// filter of a list that shows only what is put away: hidden, closed, former, archived, out of use.
export function Toggle({
  checked,
  onChange,
  label,
  hideLabel = false,
  disabled = false,
}: {
  checked: boolean;
  onChange: (checked: boolean) => void;
  label: string;
  // The label is read by a screen reader only: the row shows what the toggle is for.
  hideLabel?: boolean;
  disabled?: boolean;
}) {
  return (
    <label className="inline-flex cursor-pointer items-center gap-2 text-body text-text-primary">
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        disabled={disabled}
        onClick={() => onChange(!checked)}
        className={`relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-default disabled:cursor-not-allowed disabled:opacity-50 ${
          checked ? "bg-accent-default" : "bg-border-control"
        }`}
      >
        <span
          className={`inline-block h-4 w-4 rounded-full bg-bg-canvas transition-transform ${
            checked ? "translate-x-4.5" : "translate-x-0.5"
          }`}
        />
      </button>
      {hideLabel ? <span className="sr-only">{label}</span> : label}
    </label>
  );
}
