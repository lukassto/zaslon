import { t } from '../../lib/i18n.js';
import { h, toggleState } from '../../lib/dom.js';
import { Button } from '../button/index.js';
import { Spacer } from '../spacer/index.js';

/**
 * @typedef {object} SavebarProps
 * @property {() => void} onSave
 * @property {() => void} onDiscard
 */

/**
 * Sticky bar that slides in while a form has unsaved changes.
 * @param {SavebarProps} props
 * @returns {{ el: HTMLDivElement, setCount: (count: number) => void }}
 */
export function Savebar({ onSave, onDiscard }) {
  const count = h('b', { data: { num: true } });
  const el = h('div', { class: 'z-savebar', attrs: { 'aria-hidden': 'true' } }, [
    h('span', { class: 'z-savebar__message' }, [count, t('savebar.unsaved')]),
    Spacer(),
    Button({ label: t('common.discard'), size: 'sm', onClick: () => onDiscard() }),
    Button({ label: t('common.save'), size: 'sm', variant: 'primary', write: true, onClick: () => onSave() }),
  ]);
  return {
    el,
    setCount(n) {
      count.textContent = String(n);
      toggleState(el, 'on', n > 0);
      el.setAttribute('aria-hidden', String(n === 0));
    },
  };
}
