/**
 * What sits below a list that loads page by page, shared by Activity, Sessions and Search: an error with retry, a quiet
 * loading word, the end, or a button. The button shows without an observer, and past the auto-load cap, where a note
 * also says how to find things instead of scrolling.
 */
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { mayAutoLoad } from './activity-model.js';

/** How far before the end of a list the next page is asked for. */
export const LOOKAHEAD = '600px 0px';

/**
 * @typedef {object} FootWords The words of one list: they name its rows, so they come from its own catalogue keys.
 * @property {(n: number) => string} cap Note past the auto-load cap, with the count of loaded rows.
 * @property {string} capMore Label of the button past the cap.
 * @property {(n: number) => string} more Label of the button when no observer can do the loading, with the rows still to come.
 * @property {(n: number) => string} end The last line of a list that is fully loaded, with the total.
 * @property {string} [loading] The word while a later page loads; a first page always says "Loading".
 */

/**
 * @param {import('./activity-pager.js').PagerState} s
 * @param {{ observed: boolean, cap: number, more: () => void, retry: () => void }} on
 * @param {FootWords} words
 * @returns {Node | null}
 */
export function footOf(s, on, words) {
  if (s.status === 'error') return ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Text({ text: s.error, tone: 'note' }), ui.Button({ label: t('common.retry'), size: 'sm', onClick: on.retry })] });
  if (s.status === 'loading') return ui.Text({ text: s.loaded && words.loading ? words.loading : t('common.loading'), tone: 'dim' });
  if (s.next && !mayAutoLoad(s.rows.length, on.cap)) return ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Text({ text: words.cap(s.rows.length), tone: 'dim' }), ui.Button({ label: words.capMore, size: 'sm', onClick: on.more })] });
  if (s.next) return on.observed ? null : ui.Button({ label: words.more(s.total - s.rows.length), onClick: on.more });
  return s.rows.length ? ui.Text({ text: words.end(s.total), tone: 'dim' }) : null;
}

/**
 * Loads the next page when the end marker of a list comes near the window.
 * @param {{ pager: ReturnType<typeof import('./activity-pager.js').createPager>, cap: number }} options
 * @returns {{ observed: boolean, watch: (el: Element) => void, refresh: () => void, dispose: () => void }}
 */
export function createAutoLoad({ pager, cap }) {
  const watcher = typeof IntersectionObserver === 'function' ? new IntersectionObserver((hits) => { if (hits.some((x) => x.isIntersecting) && mayAutoLoad(pager.state.rows.length, cap)) void pager.more(); }, { rootMargin: LOOKAHEAD }) : null;
  /** @type {Element | null} */ let watched = null;
  return {
    observed: Boolean(watcher),
    /** @param {Element} el The end marker. */
    watch(el) { watched = el; watcher?.observe(el); },
    /** A fresh look at the end marker: it may still be in view after a short page, which the observer would not report again. */
    refresh() { if (watcher && watched) { watcher.unobserve(watched); watcher.observe(watched); } },
    dispose() { watcher?.disconnect(); },
  };
}
