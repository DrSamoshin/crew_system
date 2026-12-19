// design: the screens rebuilt from the mock-ups draw in Inter on the canvas colour (index.css,
// html.design). While the flag is off the page keeps the look it had.
export function applyDesign(
  on: boolean,
  root: HTMLElement = document.documentElement,
): void {
  root.classList.toggle("design", on);
}
