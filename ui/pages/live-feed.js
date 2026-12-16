/**
 * The live decision feed: newest on top, no auto-scroll. While the list is scrolled down or paused, new entries wait
 * behind a "N new" pill instead of pushing the rows under the reader's eyes.
 */
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { entryRow } from '../app/entryrow.js';

const DAY_MS = 86400000;
/** Scrolled further than this from the top counts as reading. */
const READING_SCROLL = 40;
const KEEP_FACTOR = 2;

/**
 * @typedef {object} LiveFeedOptions
 * @property {import('../api/api.js').Api} api
 * @property {(entry: import('../api/types.js').Entry) => void} onOpen
 * @property {number} limit Rows shown at first; twice as many are kept.
 */

/**
 * @param {LiveFeedOptions} options
 * @returns {{ el: HTMLElement, summary: string, destroy: () => void }}
 */
export function createLiveFeed({ api, onOpen, limit }) {
  /** @type {import('../api/types.js').Entry[]} */ let waiting = [];
  let paused = false;
  let dead = false;
  const feed = ui.Feed({ onFlush: () => flush(), onPause: (next) => { paused = next; feed.setPaused(next); if (!next) flush(); } });
  /** @param {import('../api/types.js').Entry} e @param {boolean} fresh */
  const insert = (e, fresh) => {
    feed.prepend(entryRow(e, { onOpen }), { fresh });
    while (feed.list.children.length > limit * KEEP_FACTOR) feed.list.lastElementChild?.remove();
  };
  function flush() {
    for (const e of waiting) insert(e, false);
    waiting = [];
    feed.setPending(0);
  }
  void api.audit({ rangeMs: DAY_MS, limit }).then(({ rows }) => {
    if (dead) return;
    for (const e of [...rows].reverse()) insert(e, false);
  });
  const stop = api.watch((event) => {
    if (event.type !== 'entry' || event.entry.event !== 'pre') return;
    if (paused || feed.list.scrollTop > READING_SCROLL) {
      waiting.push(event.entry);
      feed.setPending(waiting.length);
    } else insert(event.entry, true);
  });
  return { el: feed.el, summary: t('feed.summary'), destroy: () => { dead = true; stop(); } };
}
