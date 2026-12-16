/**
 * Page-by-page loading of the Activity list. The pager owns what is loaded and which request may still write to it,
 * so a filter change, a search or a range change can never be overtaken by a slow answer from the old question.
 */

import { t } from '../lib/i18n.js';

/**
 * @typedef {object} PagerState
 * @property {readonly import('../api/types.js').Entry[]} rows Everything loaded so far, newest first, no id twice.
 * @property {number} total Rows the server says match, not the loaded length.
 * @property {string} next Cursor of the next page, empty when the list is at its end.
 * @property {'idle' | 'loading' | 'error'} status
 * @property {string} error Words for the failure, when status is `error`.
 * @property {number} epoch Counts how often the list started over, so a view knows when to rebuild instead of extend.
 * @property {boolean} loaded True once a first page has arrived for the current question.
 */

/**
 * @typedef {object} PagerOptions
 * @property {(cursor: string | undefined, signal: AbortSignal) => Promise<import('../api/types.js').AuditResult>} fetchPage
 * @property {(state: PagerState, result: import('../api/types.js').AuditResult | null) => void} onChange Called after every change; `result` is the page that was just applied.
 */

/**
 * @param {PagerOptions} options
 */
export function createPager({ fetchPage, onChange }) {
  /** @type {PagerState} */
  let state = { rows: [], total: 0, next: '', status: 'idle', error: '', epoch: 0, loaded: false };
  /** @type {AbortController | null} */
  let inflight = null;
  let serial = 0;

  /** @param {Partial<PagerState>} patch @param {import('../api/types.js').AuditResult | null} [result] */
  function set(patch, result = null) {
    state = { ...state, ...patch };
    onChange(state, result);
  }

  /** @param {boolean} first Start over (true) or fetch the page after the loaded ones (false). */
  async function run(first) {
    inflight?.abort();
    const mine = ++serial;
    const controller = new AbortController();
    inflight = controller;
    set({ status: 'loading', error: '' });
    try {
      const result = await fetchPage(first ? undefined : state.next, controller.signal);
      // An answer to a question that is no longer asked is dropped, whether or not the transport honoured the abort.
      if (mine !== serial) return;
      const old = first ? [] : state.rows;
      const seen = new Set(old.map((e) => e.id));
      const fresh = result.rows.filter((e) => !seen.has(e.id));
      set({ rows: [...old, ...fresh], total: result.total, next: result.next, status: 'idle', epoch: first ? state.epoch + 1 : state.epoch, loaded: true }, result);
    } catch (e) {
      if (mine !== serial) return;
      set({ status: 'error', error: e instanceof Error && e.message ? e.message : t('activity.pager.failed') });
    }
  }

  return {
    get state() { return state; },
    /** Starts over at the first page and cancels whatever is in flight. The old rows stay until the new ones arrive. */
    reset: () => run(true),
    /** Fetches the page after the loaded ones; does nothing while a request runs or at the end. */
    async more() {
      if (state.status === 'loading' || !state.next || !state.loaded) return;
      await run(false);
    },
    /** Repeats the request that failed. */
    retry: () => (state.loaded ? run(false) : run(true)),
    /** Cancels everything in flight and silences late answers, for a page that goes away. */
    dispose() {
      serial += 1;
      inflight?.abort();
    },
  };
}
