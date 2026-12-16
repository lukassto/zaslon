/** The address of a page that holds its filters, so a filtered view can be bookmarked and shared. */
import { formatHash } from '../app/router.js';

/**
 * Writes the filters of the open page into the address without a new history entry and without a navigation: the page
 * already shows them, so the router must not build it again. Empty values drop out, so a cleared filter leaves a clean
 * address.
 * @param {string} page The id of the page.
 * @param {Record<string, string | undefined>} params
 */
export function syncParams(page, params) {
  /** @type {Record<string, string>} */
  const clean = {};
  for (const [k, v] of Object.entries(params)) if (v) clean[k] = v;
  const next = formatHash(page, clean);
  if (window.location.hash !== next) window.history.replaceState(window.history.state, '', next);
}
