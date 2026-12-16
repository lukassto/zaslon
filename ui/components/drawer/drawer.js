import { t } from '../../lib/i18n.js';
import { h, hasState, toggleState } from '../../lib/dom.js';
import { IconButton } from '../iconbutton/index.js';
import { Link } from '../link/index.js';

/**
 * @typedef {object} DrawerProps
 * @property {string} title
 * @property {string} [linkLabel] Quiet link in the header, for example "Open in Console".
 * @property {() => void} [onLink]
 * @property {() => void} [onClose]
 */

/**
 * Side panel. Slides in with transform only; focus returns to the opener on close.
 * @param {DrawerProps} props
 * @returns {{ el: HTMLElement, body: HTMLDivElement, open: () => void, close: () => void, isOpen: () => boolean }}
 */
export function Drawer({ title, linkLabel, onLink, onClose }) {
  const body = h('div', { class: 'z-drawer__body' });
  const el = h('aside', { class: 'z-drawer', attrs: { 'aria-hidden': 'true', 'aria-label': title } }, [
    h('div', { class: 'z-drawer__head' }, [
      h('b', { text: title }),
      linkLabel ? Link({ label: linkLabel, variant: 'quiet', onClick: () => onLink?.() }) : null,
      IconButton({ label: t('drawer.close', { title: title.toLowerCase() }), onClick: () => api.close() }),
    ]),
    body,
  ]);
  /** @type {Element | null} */
  let opener = null;
  const api = {
    el,
    body,
    isOpen: () => hasState(el, 'open'),
    open() {
      opener = document.activeElement;
      toggleState(el, 'open', true);
      el.setAttribute('aria-hidden', 'false');
      body.scrollTop = 0;
    },
    close() {
      if (!api.isOpen()) return;
      toggleState(el, 'open', false);
      el.setAttribute('aria-hidden', 'true');
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus({ preventScroll: true });
      onClose?.();
    },
  };
  el.addEventListener('keydown', (e) => {
    if (/** @type {KeyboardEvent} */ (e).key === 'Escape') api.close();
  });
  return api;
}
