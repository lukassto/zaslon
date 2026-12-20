import { settle } from './admin.mjs';
import { render as settings } from '../../pages/settings.js';
import { AUTOSAVE_MS } from '../../lib/autosave.js';

export const $ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => /** @type {HTMLElement} */ (root.querySelector(sel));
export const $$ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => [...root.querySelectorAll(sel)].map((e) => /** @type {HTMLElement} */ (e));
export const button = (/** @type {ParentNode} */ root, /** @type {string} */ label) => /** @type {HTMLButtonElement} */ ($$(root, 'button').find((b) => b.textContent?.trim().startsWith(label)));
export const section = (/** @type {ParentNode} */ root, /** @type {string} */ title) => $$(root, '.z-formrow__section').find((s) => s.querySelector('h3')?.textContent?.startsWith(title)) ?? /** @type {HTMLElement} */ (/** @type {unknown} */ (null));
export const rowOf = (/** @type {ParentNode} */ root, /** @type {string} */ label) => $$(root, '.z-formrow').find((r) => r.querySelector('.z-formrow__label b')?.textContent === label) ?? /** @type {HTMLElement} */ (/** @type {unknown} */ (null));
/** Types into a field the way a person does. */
export function type(/** @type {HTMLElement} */ el, /** @type {string} */ value) {
  /** @type {HTMLInputElement} */ (el).value = value;
  el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }));
}

/** Opens a folded channel and returns its section, the way a person clicks Show settings. A channel that is open already is returned as it is. */
export function unfolded(/** @type {ParentNode} */ root, /** @type {string} */ name) {
  const row = $$(root, '.z-formrow').find((r) => r.querySelector('.z-formrow__label b')?.textContent?.startsWith(`${name} \u00b7`));
  if (row) button(row, 'Show settings').click();
  return section(root, name);
}

/** @param {any} ctx */
export async function open(ctx) {
  const page = settings({ ...ctx, params: { tab: 'notifications' } });
  document.body.appendChild(page.el);
  await settle();
  return page;
}


/** Lets the pause after the last edit pass, so the page saves, and waits for the save to end. */
export async function autosave(/** @type {{ tick: (ms: number) => void }} */ clock) {
  clock.tick(AUTOSAVE_MS);
  await settle(12);
}
