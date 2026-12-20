/**
 * The newest decisions as a short list on the Overview: newest on top, no auto-scroll. While the page is scrolled
 * down, new entries wait behind a "N new" button instead of pushing the rows under the reader's eyes.
 */
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { entryRow } from '../app/entryrow.js';

const DAY_MS = 86400000;

/**
 * @typedef {object} LiveFeedOptions
 * @property {import('../api/api.js').Api} api
 * @property {(entry: import('../api/types.js').Entry) => void} onOpen
 * @property {number} limit Rows shown; the list never grows past it.
 * @property {() => boolean} isReading True while the reader is scrolled away from the top, so new rows wait.
 * @property {() => void} onAll Opens the whole list, which is Activity.
 */

/**
 * @param {LiveFeedOptions} options
 * @returns {{ el: HTMLElement, tail: HTMLElement, destroy: () => void }} `tail` goes in the section header: the "N new" button and the link to all activity.
 */
export function createLiveFeed({ api, onOpen, limit, isReading, onAll }) {
  /** @type {import('../api/types.js').Entry[]} */ let waiting = [];
  let dead = false;
  const feed = ui.Feed({ variant: 'mini' });
  const tail = ui.Stack({ dir: 'row', gap: 'sm', align: 'center', children: [] });
  /** @param {import('../api/types.js').Entry} e @param {boolean} fresh */
  const insert = (e, fresh) => {
    feed.prepend(entryRow(e, { onOpen }), { fresh });
    while (feed.list.children.length > limit) feed.list.lastElementChild?.remove();
  };
  function paintTail() {
    tail.replaceChildren(...[
      waiting.length ? ui.Button({ label: t('feed.new_count', { count: waiting.length }), size: 'sm', onClick: flush }) : null,
      ui.Link({ label: t('overview.recent.all'), onClick: onAll }),
    ].filter((n) => n !== null));
  }
  function flush() {
    const next = waiting;
    waiting = [];
    for (const e of next) insert(e, false);
    paintTail();
  }
  paintTail();
  void api.audit({ rangeMs: DAY_MS, limit }).then(({ rows }) => {
    if (dead) return;
    for (const e of [...rows].reverse()) insert(e, false);
  });
  const stop = api.watch((event) => {
    if (event.type !== 'entry' || event.entry.event !== 'pre') return;
    if (isReading()) {
      waiting.push(event.entry);
      paintTail();
    } else insert(event.entry, true);
  });
  return { el: feed.el, tail, destroy: () => { dead = true; stop(); } };
}
