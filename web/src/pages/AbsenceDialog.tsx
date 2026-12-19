/** Calendar days from the first to the last, inclusive; zero when the last is before the first. */
export function daysOf(first: string, last: string): number {
  const ms = Date.parse(`${last}T00:00:00Z`) - Date.parse(`${first}T00:00:00Z`);
  return Number.isNaN(ms) || ms < 0 ? 0 : ms / 86_400_000 + 1;
}

/**
 * What is left after a vacation: the server's figure, less nothing twice. A paid vacation being
 * changed that started before the new first day is already counted as used there, so its own
 * days are given back. See docs/operations/staff/absence.md#the-vacation-balance.
 */
export function leftAfter(
  serverLeft: number,
  first: string,
  own?: { kind: string; starts_on: string; ends_on: string },
): number {
  if (
    own === undefined ||
    own.kind !== "paid_vacation" ||
    own.starts_on >= first
  ) {
    return serverLeft;
  }
  return (
    Math.round((serverLeft + daysOf(own.starts_on, own.ends_on)) * 100) / 100
  );
}
