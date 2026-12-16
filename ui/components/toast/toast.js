import { t } from '../../lib/i18n.js';
import { clock } from '../../lib/clock.js';
import { h, setLocal, toggleState } from '../../lib/dom.js';
import { motionOn } from '../../lib/motion.js';

export const KINDS = Object.freeze({ info: 1, ok: 1, warn: 1 });

/** Lifetimes in milliseconds: plain toasts, toasts with Undo, the minimum left after hovering. */
export const LIFE = Object.freeze({ plain: 6000, undo: 10000, rest: 1500 });
/** Fade out before the node is removed. */
const LEAVE_MS = 130;

/**
 * @typedef {object} ToastOptions
 * @property {keyof typeof KINDS} [kind]
 * @property {number} [life] Milliseconds.
 * @property {() => void} [undo] Adds an Undo button and the running bar.
 */

/**
 * Stack of toasts at the bottom right. Hovering pauses the timer.
 * @returns {{ el: HTMLDivElement, show: (message: string, options?: ToastOptions) => { close: () => void } }}
 */
export function Toasts() {
  const el = h('div', { class: 'z-toasts', attrs: { popover: 'manual', 'aria-live': 'polite' } });
  let popoverReady = false;
  const ensurePopover = () => {
    if (popoverReady) return;
    popoverReady = true;
    try {
      el.showPopover();
    } catch {
      el.setAttribute('data-popover', 'off');
    }
  };

  /**
   * @param {string} message
   * @param {ToastOptions} [options]
   */
  function show(message, options = {}) {
    ensurePopover();
    const life = options.life ?? (options.undo ? LIFE.undo : LIFE.plain);
    let left = life;
    let started = clock().now();
    /** @type {unknown} */
    let timer;
    const toast = h('div', { class: 'z-toast', data: { state: options.kind } }, h('span', { class: 'z-toast__message', text: message }));
    const close = () => {
      clock().clearTimeout(timer);
      if (!toast.parentNode) return;
      toggleState(toast, 'leaving', true);
      clock().setTimeout(() => toast.remove(), motionOn() ? LEAVE_MS : 0);
    };
    if (options.undo) {
      const undo = options.undo;
      toast.appendChild(h('button', { class: 'z-toast__undo', attrs: { type: 'button' }, text: t('common.undo'), on: { click: () => { undo(); close(); } } }));
    }
    toast.appendChild(h('button', { class: 'z-toast__close', attrs: { type: 'button', 'aria-label': t('toast.dismiss') }, text: '×', on: { click: close } }));
    if (options.undo) {
      const bar = h('span', { class: 'z-toast__bar' });
      setLocal(bar, 'life', `${life}ms`);
      toast.appendChild(bar);
    }
    toast.addEventListener('mouseenter', () => {
      clock().clearTimeout(timer);
      left -= clock().now() - started;
      toggleState(toast, 'paused', true);
    });
    toast.addEventListener('mouseleave', () => {
      started = clock().now();
      timer = clock().setTimeout(close, Math.max(LIFE.rest, left));
      toggleState(toast, 'paused', false);
    });
    el.appendChild(toast);
    timer = clock().setTimeout(close, life);
    return { close };
  }
  return { el, show };
}
