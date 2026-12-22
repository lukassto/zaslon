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
 * @property {boolean} [linesLast] Puts `lines` after the warning instead of before the intro.
 * @property {Node} [intro] Content before the warning, for a summary that the warning then qualifies.
 * @property {string} [warn] A warning in the loosening style without the lead-in of `loosens`; also marks the dialog.
 * @property {string} [never] What is never lowered.
 * @property {string} [grace] Remembered-confirmation notice.
 * @property {string} [cap] Daily cap line.
 * @property {Node} [extra] Extra field, for example the possession factor code.
 * @property {() => string | null | Promise<string | null>} [validate] Returns an error message that blocks confirming; may ask the server first.
 * @property {string} [cta] Confirm label.
 * @property {string} [cancelLabel] Label of the cancel button, for a step that offers Back.
 * @property {number} [lockMs]
 * @property {() => boolean} [ready] Keeps the confirm button off while it says false. It is asked again after the lock ends and on every input inside the dialog, so a typed confirmation can unlock it.
 */

/** @param {Pick<DialogProps, 'title' | 'lines' | 'intro' | 'warn' | 'loosens' | 'never' | 'grace' | 'extra' | 'cap' | 'linesLast'> & { error: Node }} p */
function dialogBody({ title, lines, linesLast, intro, warn, loosens, never, grace, extra, cap, error }) {
  const list = lines?.length ? h('ul', { class: 'z-dialog__lines' }, lines.map((l) => h('li', { text: l }))) : null;
  return h('div', { class: 'z-dialog__body' }, [
    h('h2', { text: title }),
    linesLast ? null : list,
    intro,
    warn ? h('p', { class: 'z-dialog__warn', text: warn }) : null,
    linesLast ? list : null,
    loosens ? h('p', { class: 'z-dialog__warn' }, [t('dialog.loosens'), loosens]) : null,
    never ? h('p', { class: 'z-dialog__never' }, [h('strong', { text: t('dialog.never_lowered') }), never]) : null,
    grace ? h('p', { class: 'z-dialog__grace', text: grace }) : null,
    extra,
    cap ? h('p', { class: 'z-dialog__cap', text: cap }) : null,
    error,
  ]);
}

/** Return in a typed confirmation confirms, as long as the button would allow it. @param {HTMLElement} el @param {HTMLButtonElement} confirm */
function enterConfirms(el, confirm) {
  el.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && e.target instanceof HTMLInputElement && !confirm.disabled) {
      e.preventDefault();
      confirm.click();
    }
  });
}

/**
 * Modal confirmation. `show()` resolves true on confirm and false on cancel or Escape.
 * @param {DialogProps} props
 * @returns {{ el: HTMLDialogElement, show: () => Promise<boolean>, confirm: HTMLButtonElement, cancel: HTMLButtonElement, refresh: () => void }}
 */
export function Dialog({ title, lines, linesLast, intro, warn, loosens, never, grace, cap, extra, validate, cta = t('common.confirm'), cancelLabel = t('common.cancel'), lockMs = LOCK_MS, ready = () => true }) {
  const error = h('p', { class: 'z-dialog__error', attrs: { role: 'alert' } });
  const confirm = Button({ label: cta, variant: 'primary', fill: true, disabled: true });
  confirm.classList.add('z-dialog__confirm');
  setLocal(confirm, 'lock', `${lockMs}ms`);
  const cancel = Button({ label: cancelLabel, variant: 'ghost' });
  const el = h('dialog', { class: 'z-dialog', data: { state: loosens || warn ? 'loosen' : undefined } }, [
    dialogBody({ title, lines, linesLast, intro, warn, loosens, never, grace, extra, cap, error }),
    h('div', { class: 'z-dialog__foot' }, [cancel, confirm]),
  ]);

  let locked = true;
  const sync = () => {
    confirm.disabled = locked || !ready();
  };
  el.addEventListener('input', sync);
  enterConfirms(el, confirm);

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
        sync();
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
        locked = false;
        sync();
        toggleState(confirm, 'locking', false);
      }, lockMs);
      cancel.focus();
    });
  }
  return { el, show, confirm, cancel, refresh: sync };
}
