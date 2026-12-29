// Segmented (docs/web/design.md, Components): a choice of one value among two or three — kind of
// absence, pay, None / View / Edit.
//
// Sizing (#1004): an option prefers 80 px (`w-20`) and shrinks below that down to its label in a
// narrow place, never further (`min-w-max`, which counts the label in semibold reserved by the
// `::after`), so choosing another option does not change the control's width; the label stays on one
// line. The track never grows past its column; on a phone, when even the labels do not fit, it
// scrolls sideways instead of leaving the screen. A page that stretches the options with
// `*:*:flex-1` shares the width equally while the labels fit; a page must not override the
// options' minimum width.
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
      className="inline-flex max-w-full rounded-small-card border border-border-default bg-bg-muted p-0.5 max-md:overflow-x-auto"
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
            data-label={option.label}
            className={`inline-flex h-8 w-20 min-w-max flex-col items-center justify-center whitespace-nowrap rounded-control px-3 after:invisible after:h-0 after:overflow-hidden after:font-semibold after:content-[attr(data-label)] text-small focus-visible:outline-2 focus-visible:outline-accent-default disabled:cursor-not-allowed disabled:opacity-50 ${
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
