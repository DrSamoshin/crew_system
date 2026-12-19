/** A moment as a `datetime-local` value on the browser's clock. */
export function localInput(moment: string): string {
  const d = new Date(moment);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** A `datetime-local` value on the browser's clock as a moment. */
export function moment(local: string): string {
  return new Date(local).toISOString();
}
