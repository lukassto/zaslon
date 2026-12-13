/** @param {Element} view @param {1 | -1} dir Moves focus to the next or previous audit row in the view. */
export function moveRow(view, dir) {
  const rows = /** @type {HTMLElement[]} */ ([...view.querySelectorAll('.z-feedrow')]);
  const at = rows.indexOf(/** @type {HTMLElement} */ (document.activeElement));
  rows[dir === 1 ? Math.min(rows.length - 1, at + 1) : Math.max(0, at - 1)]?.focus();
}
