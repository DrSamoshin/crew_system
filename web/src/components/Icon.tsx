import type { LucideIcon } from "lucide-react";

// Icons come only from Lucide (docs/web/design.md, Components): 16 px in text and controls, 20 px
// in the top bar and menus, stroke 1.75, in the colour of the text beside them (currentColor).
export const ICON_SIZE = { text: 16, bar: 20 } as const;
export const ICON_STROKE = 1.75;

export function Icon({
  icon: Glyph,
  place = "text",
  label,
  className,
}: {
  icon: LucideIcon;
  place?: keyof typeof ICON_SIZE;
  // A label when the icon stands alone; without it the icon is decoration beside its text.
  label?: string;
  className?: string;
}) {
  return (
    <Glyph
      size={ICON_SIZE[place]}
      strokeWidth={ICON_STROKE}
      color="currentColor"
      className={className}
      aria-label={label}
      aria-hidden={label === undefined ? true : undefined}
      role={label === undefined ? undefined : "img"}
      focusable={false}
    />
  );
}
