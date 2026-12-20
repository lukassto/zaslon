/**
 * New decisions on the Activity list. A decision that happens while the reader looks at the top slides in. While the
 * reader is further down, it waits behind a "N new decisions" pill instead, so no row ever moves under their eyes.
 */
import { t } from '../lib/i18n.js';
import { motionOn } from '../lib/motion.js';
import { matchesLive } from './activity-model.js';

/** Scrolled further than this past the top of the list counts as reading. */
const READING_PX = 40;
/** The scroll container of every page; the list has no scroll box of its own. */
const SCROLLER = '.z-shell__view';

/**
 * @param {object} o
 * @param {import('../api/api.js').Api} o.api
 * @param {ReturnType<typeof import('../index.js').ui.Feed>} o.feed
 * @param {ReturnType<typeof import('./activity-list.js').createRowList>} o.list
 * @param {() => { selected: import('./activity-model.js').Selection, q: string }} o.filters What the list is filtered by right now.
 * @param {() => void} o.onArrive Called for every decision that joins the list, shown or waiting.
 * @returns {{ flush: () => void, drop: () => void, dispose: () => void }} `flush` shows what waits and scrolls to it; `drop` forgets what waits, for a list that starts over.
 */
export function createLive({ api, feed, list, filters, onArrive }) {
  /** @type {import('../api/types.js').Entry[]} */ let waiting = [];
  const view = () => feed.el.closest(SCROLLER);

  /** @returns {boolean} Whether the top of the list is out of sight. */
  function reading() {
    const box = view();
    return Boolean(box) && feed.list.getBoundingClientRect().top < /** @type {Element} */ (box).getBoundingClientRect().top - READING_PX;
  }

  function pill() {
    feed.setPending(waiting.length, waiting.length ? t('activity.new_count', { count: waiting.length }) : undefined);
  }

  /** @param {boolean} fresh */
  function show(fresh) {
    // Oldest first, so the newest ends up on top.
    for (const e of waiting.reverse()) list.prepend(e, { fresh });
    waiting = [];
    pill();
  }

  function flush() {
    show(false);
    view()?.scrollTo({ top: Math.max(0, feed.el.getBoundingClientRect().top - /** @type {Element} */ (view()).getBoundingClientRect().top + /** @type {Element} */ (view()).scrollTop - READING_PX), behavior: motionOn() ? 'smooth' : 'auto' });
  }

  const stop = api.watch((event) => {
    if (event.type !== 'entry' || event.entry.event !== 'pre' || !matchesLive(event.entry, filters())) return;
    onArrive();
    if (reading()) {
      waiting.push(event.entry);
      pill();
    } else list.prepend(event.entry);
  });

  /** @param {Event} e A reader who scrolls back to the top gets what waited, without a click. Scroll does not bubble, so the document listens in the capture phase. */
  const onScroll = (e) => {
    if (waiting.length && e.target === view() && !reading()) show(true);
  };
  document.addEventListener('scroll', onScroll, { capture: true, passive: true });

  return {
    flush,
    drop() {
      waiting = [];
      pill();
    },
    dispose() {
      stop();
      document.removeEventListener('scroll', onScroll, { capture: true });
    },
  };
}
