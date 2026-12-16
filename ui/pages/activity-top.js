/**
 * The "Back to top" control of the Activity list. The list scrolls inside the shell view, so the control watches that
 * scroll container and appears once the reader is about a screen down.
 */
import { t } from '../lib/i18n.js';
import { h } from '../lib/dom.js';
import { motionOn } from '../lib/motion.js';
import { ui } from '../index.js';

/** The scroll container of every page; the list has no scroll box of its own. */
const SCROLLER = '.z-shell__view';

/**
 * @param {number} scrollTop
 * @param {number} viewHeight
 * @returns {boolean} Whether the reader is far enough down for the control: more than one screen.
 */
export const farEnough = (scrollTop, viewHeight) => scrollTop > viewHeight;

/**
 * @param {object} o
 * @param {Element} o.host The feed element; the control is the first child, sticky in the line of the day divider that sticks to the top.
 * @returns {{ el: HTMLElement, button: HTMLButtonElement, dispose: () => void }}
 */
export function createBackToTop({ host }) {
  const button = ui.Button({ label: t('activity.top'), size: 'sm', onClick: () => toTop() });
  button.prepend(h('span', { attrs: { 'aria-hidden': 'true' }, text: '↑' }));
  button.tabIndex = -1;
  const el = h('div', { class: 'z-feed__top' }, button);

  /** @returns {Element | null} */
  const scroller = () => host.closest(SCROLLER);

  /** @param {Element | null} box */
  function sync(box) {
    const shown = Boolean(box) && farEnough(/** @type {Element} */ (box).scrollTop, /** @type {Element} */ (box).clientHeight);
    el.dataset.state = shown ? 'shown' : '';
    // Hidden means out of the tab order as well, so a keyboard user never lands on an invisible button.
    button.tabIndex = shown ? 0 : -1;
  }

  function toTop() {
    const box = scroller();
    if (!box) return;
    box.scrollTo({ top: 0, behavior: motionOn() ? 'smooth' : 'auto' });
    // The button hides itself on arrival; keep the keyboard position in the page instead of losing it.
    /** @type {HTMLElement} */ (box).focus({ preventScroll: true });
  }

  /** @param {Event} e Scroll does not bubble, so the document listens in the capture phase and picks its own container. */
  const onScroll = (e) => {
    const box = scroller();
    if (box && e.target === box) sync(box);
  };
  sync(null);
  document.addEventListener('scroll', onScroll, { capture: true, passive: true });
  return { el, button, dispose: () => document.removeEventListener('scroll', onScroll, { capture: true }) };
}
