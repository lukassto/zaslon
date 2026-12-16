import { t } from '../../lib/i18n.js';
import { h, toggleState } from '../../lib/dom.js';
import { Button } from '../button/index.js';
import { LiveDot } from '../livedot/index.js';
import { Spacer } from '../spacer/index.js';

export const VARIANTS = Object.freeze({ live: 1, audit: 1, mini: 1 });
const LIST_CLASS = Object.freeze({ live: 'z-feed__list', audit: 'z-feed__audit', mini: 'z-feed__mini' });

/**
 * @typedef {object} FeedProps
 * @property {keyof typeof VARIANTS} [variant] List density: live feed, audit list, mini list.
 * @property {string} [status] Status text beside the live dot.
 * @property {() => void} [onFlush] Called when the "N new" pill is pressed.
 * @property {(paused: boolean) => void} [onPause] Adds a Pause and Resume button; called with the state it asks for.
 */

/**
 * Live list: newest first, no auto-scroll, a pill when entries wait.
 * @param {FeedProps} [props]
 */
export function Feed({ variant = 'live', status = t('feed.live'), onFlush, onPause } = {}) {
  const dot = LiveDot();
  const statusEl = h('span', { class: 'z-feed__status', text: status });
  const pill = h('button', { class: 'z-feed__new', attrs: { type: 'button' }, on: { click: () => onFlush?.() } });
  pill.hidden = true;
  const list = h('ul', { class: LIST_CLASS[variant], data: { variant } });
  let isPaused = false;
  const pauseButton = onPause ? Button({ label: t('feed.pause'), size: 'sm', onClick: () => onPause(!isPaused) }) : null;
  /** @type {HTMLElement | null} */
  let footEl = null;
  const el = h('div', { class: 'z-feed', data: { variant } }, [h('div', { class: 'z-feed__bar' }, [dot, statusEl, pill, pauseButton ? Spacer() : null, pauseButton]), list]);
  return {
    el,
    list,
    /**
     * @param {Node} row
     * @param {{ fresh?: boolean }} [options]
     */
    prepend(row, { fresh = false } = {}) {
      const item = h('li', { class: 'z-feed__item' }, h('div', { class: 'z-feed__itemin' }, row));
      if (fresh) toggleState(item, 'new', true);
      list.prepend(item);
      return item;
    },
    /**
     * An older row at the end of the list, for audit lists that page backwards.
     * @param {Node} row
     */
    append(row) {
      const item = h('li', { class: 'z-feed__item' }, h('div', { class: 'z-feed__itemin' }, row));
      list.appendChild(item);
      return item;
    },
    /** @param {string} text */
    dayhead(text) {
      const li = h('li', { class: 'z-feed__dayhead', text });
      list.appendChild(li);
      return li;
    },
    /**
     * @param {string} label
     * @param {() => void} onClick
     */
    more(label, onClick) {
      const b = h('button', { class: 'z-button z-feed__more', data: { variant: 'default', size: 'md' }, attrs: { type: 'button' }, text: label, on: { click: () => onClick() } });
      el.appendChild(b);
      return b;
    },
    /**
     * The strip below an audit list that pages: loading, an error with retry, the end. It keeps one height whatever
     * it holds, so a state change never moves the rows above it. Passing nothing leaves it empty but in place.
     * @param {Node | null} [content]
     */
    foot(content = null) {
      if (!footEl) {
        footEl = h('div', { class: 'z-feed__foot' });
        el.appendChild(footEl);
      }
      footEl.replaceChildren(...(content ? [content] : []));
      return footEl;
    },
    /** Empties the list and drops the "show more" button, before a list is built again. */
    reset() {
      list.replaceChildren();
      el.querySelector('.z-feed__more')?.remove();
    },
    /** @param {boolean} paused */
    setPaused(paused) {
      isPaused = paused;
      if (pauseButton) pauseButton.firstChild && (pauseButton.firstChild.textContent = paused ? t('feed.resume') : t('feed.pause'));
      toggleState(el, 'paused', paused);
      statusEl.textContent = paused ? t('feed.paused') : status;
    },
    /** @param {number} count */
    setPending(count) {
      pill.hidden = !count;
      pill.textContent = count ? t('feed.new_count', { count }) : '';
    },
  };
}
