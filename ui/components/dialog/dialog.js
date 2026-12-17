import { t } from '../../lib/i18n.js';
import { clock } from '../../lib/clock.js';
import { h, setLocal, toggleState } from '../../lib/dom.js';
import { Button } from '../button/index.js';

/** The confirm button stays locked for this long after the dialog opens, so a reflex click cannot approve. */
export const LOCK_MS = 1500;

/**
 * @typedef {object} DialogProps
 * @property {string} title
 * @property {readonly string[]} [lines]
 * @property {string} [loosens] What this loosens in policy; marks the dialog as a loosening one.
 * @property {string} [never] What is never lowered.
 * @property {string} [grace] Remembered-confirmation notice.
 * @property {string} [cap] Daily cap line.
 * @property {Node} [extra] Extra field, for example the possession factor code.
 * @property {() => string | null | Promise<string | null>} [validate] Returns an error message that blocks confirming; may ask the server first.
 * @property {string} [cta] Confirm label.
 * @property {number} [lockMs]
 */

/** @param {Pick<DialogProps, 'title' | 'lines' | 'loosens' | 'never' | 'grace' | 'extra' | 'cap'> & { error: Node }} p */
function dialogBody({ title, lines, loosens, never, grace, extra, cap, error }) {
  return h('div', { class: 'z-dialog__body' }, [
    h('h2', { text: title }),
    lines?.length ? h('ul', { class: 'z-dialog__lines' }, lines.map((l) => h('li', { text: l }))) : null,
    loosens ? h('p', { class: 'z-dialog__warn' }, [t('dialog.loosens'), loosens]) : null,
    never ? h('p', { class: 'z-dialog__never' }, [h('strong', { text: t('dialog.never_lowered') }), never]) : null,
    grace ? h('p', { class: 'z-dialog__grace', text: grace }) : null,
    extra,
    cap ? h('p', { class: 'z-dialog__cap', text: cap }) : null,
    error,
  ]);
}

/**
 * Modal confirmation. `show()` resolves true on confirm and false on cancel or Escape.
 * @param {DialogProps} props
 * @returns {{ el: HTMLDialogElement, show: () => Promise<boolean>, confirm: HTMLButtonElement, cancel: HTMLButtonElement }}
 */
export function Dialog({ title, lines, loosens, never, grace, cap, extra, validate, cta = t('common.confirm'), lockMs = LOCK_MS }) {
  const error = h('p', { class: 'z-dialog__error', attrs: { role: 'alert' } });
  const lockbar = h('span', { class: 'z-dialog__lockbar' });
  setLocal(lockbar, 'lock', `${lockMs}ms`);
  const confirm = h('button', { class: 'z-button z-dialog__confirm', data: { variant: 'primary', size: 'md' }, attrs: { type: 'button', disabled: true } }, [lockbar, h('span', { text: cta })]);
  const cancel = Button({ label: t('common.cancel') });
  const el = h('dialog', { class: 'z-dialog', data: { state: loosens ? 'loosen' : undefined } }, [
    dialogBody({ title, lines, loosens, never, grace, extra, cap, error }),
    h('div', { class: 'z-dialog__foot' }, [cancel, confirm]),
  ]);

  function show() {
    return new Promise((resolve) => {
      let done = false;
      /** @param {boolean} value */
      const finish = (value) => {
        if (done) return;
        done = true;
        clock().clearTimeout(timer);
        window.removeEventListener('hashchange', onLeave);
        if (el.open) el.close();
        el.remove();
        resolve(value);
      };
      // A dialog belongs to the page that asked: moving to another page (link, back button, palette) cancels it.
      const onLeave = () => finish(false);
      window.addEventListener('hashchange', onLeave);
      cancel.addEventListener('click', () => finish(false));
      el.addEventListener('cancel', (e) => {
        e.preventDefault();
        finish(false);
      });
      /** @param {string | null} message */
      const settle = (message) => {
        confirm.disabled = false;
        error.textContent = message ?? '';
        if (!message) finish(true);
      };
      confirm.addEventListener('click', () => {
        const verdict = validate?.() ?? null;
        if (verdict instanceof Promise) {
          confirm.disabled = true;
          void verdict.then(settle);
        } else settle(verdict);
      });
      document.body.appendChild(el);
      el.showModal();
      toggleState(confirm, 'locking', true);
      const timer = clock().setTimeout(() => {
        confirm.disabled = false;
        toggleState(confirm, 'locking', false);
      }, lockMs);
      cancel.focus();
    });
  }
  return { el, show, confirm, cancel };
}
