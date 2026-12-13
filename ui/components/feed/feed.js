import { h, toggleState } from '../../lib/dom.js';
import { LiveDot } from '../livedot/index.js';

export const VARIANTS = Object.freeze({ live: 1, audit: 1, mini: 1 });
const LIST_CLASS = Object.freeze({ live: 'z-feed__list', audit: 'z-feed__audit', mini: 'z-feed__mini' });

/**
 * @typedef {object} FeedProps
 * @property {keyof typeof VARIANTS} [variant] List density: live feed, audit list, mini list.
 * @property {string} [status] Status text beside the live dot.
 * @property {() => void} [onFlush] Called when the "N new" pill is pressed.
 */

/**
 * Live list: newest first, no auto-scroll, a pill when entries wait.
 * @param {FeedProps} [props]
 */
export function Feed({ variant = 'live', status = 'Live', onFlush } = {}) {
  const dot = LiveDot();
  const statusEl = h('span', { class: 'z-feed__status', text: status });
  const pill = h('button', { class: 'z-feed__new', attrs: { type: 'button' }, on: { click: () => onFlush?.() } });
  pill.hidden = true;
  const list = h('ul', { class: LIST_CLASS[variant], data: { variant } });
  const el = h('div', { class: 'z-feed' }, [h('div', { class: 'z-feed__bar' }, [dot, statusEl, pill]), list]);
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
      const b = h('button', { class: 'z-button z-feed__more', data: { variant: 'default', size: 'sm' }, attrs: { type: 'button' }, text: label, on: { click: () => onClick() } });
      el.appendChild(b);
      return b;
    },
    /** @param {boolean} paused */
    setPaused(paused) {
      toggleState(el, 'paused', paused);
      statusEl.textContent = paused ? 'Paused' : status;
    },
    /** @param {number} count */
    setPending(count) {
      pill.hidden = !count;
      pill.textContent = count ? `${count} new` : '';
    },
  };
}
