// Segmented (docs/web/design.md, Components): a choice of one value among two or three — kind of
// absence, pay, None / View / Edit.
export function Segmented<T extends string>({
  options,
  value,
  onChange,
  label,
  disabled = false,
}: {
  // An option can be disabled on its own, such as a right the user does not hold.
  options: readonly { value: T; label: string; disabled?: boolean }[];
  value: T;
  onChange: (value: T) => void;
  label: string;
  disabled?: boolean;
}) {
  return (
    <div
      role="radiogroup"
      aria-label={label}
      className="inline-flex rounded-small-card border border-border-default bg-bg-muted p-0.5"
    >
      {options.map((option) => {
        const selected = option.value === value;
        return (
          <button
            key={option.value}
            type="button"
            role="radio"
            aria-checked={selected}
            disabled={disabled || option.disabled === true}
            onClick={() => onChange(option.value)}
            className={`h-8 min-w-20 rounded-control px-3 text-small focus-visible:outline-2 focus-visible:outline-accent-default disabled:cursor-not-allowed disabled:opacity-50 ${
              selected
                ? "bg-bg-canvas font-semibold text-text-primary shadow-sm"
                : "text-text-secondary"
            }`}
          >
            {option.label}
          </button>
        );
      })}
    </div>
  );
}
