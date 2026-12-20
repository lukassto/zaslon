// What the Activity page tests share: the header menu mounted next to the page, the filter chips and the period.

/**
 * The header of the page is placed by the shell, not by the page, so a test mounts its menu itself.
 * @param {{ headers: any[] }} ctx
 * @returns {HTMLElement} A box with the menu of the last header the page set.
 */
export function headerOf(ctx) {
  const bar = document.createElement('div');
  const menu = ctx.headers.at(-1)?.menu;
  if (menu) bar.append(menu);
  document.body.appendChild(bar);
  return bar;
}

/**
 * Opens the chip of a filter group and picks one of its values, the way a person does.
 * @param {ParentNode} root @param {string} group @param {string} value
 */
export function chooseFilter(root, group, value) {
  const chip = /** @type {HTMLElement} */ (root.querySelector(`.z-filterbar__chip[data-id="${group}"]`));
  if (chip.getAttribute('aria-expanded') !== 'true') chip.click();
  /** @type {HTMLElement} */ (root.querySelector(`.z-filterbar__option[data-id="${group}"][data-value="${value}"]`)).click();
}

/** @param {ParentNode} root @param {number} rangeMs Presses the period button for this range. */
export function choosePeriod(root, rangeMs) {
  /** @type {HTMLElement} */ (root.querySelector(`.z-segmented__item[data-value="${rangeMs}"]`)).click();
}

/** @param {ParentNode} root @returns {Element | undefined} The line that counts the entries of the list. */
export const countOf = (root) => [...root.querySelectorAll('.z-text[data-num]')].find((t) => /entr/.test(t.textContent ?? ''));

/**
 * The requests that fetch pages of the list. The summary asks for one more thing with a limit of one, the denies of
 * the range, and that is not a page.
 * @param {{ calls: [string, any[]][] }} spy
 * @returns {[string, any[]][]}
 */
export const pageAudits = (spy) => spy.calls.filter(([n, args]) => n === 'audit' && args[0].limit !== 1);
