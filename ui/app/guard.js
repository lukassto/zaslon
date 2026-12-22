/**
 * Read-only by default. "Enable changes" arms the session; every write then asks for a confirmation in the page, and the
 * server asks once more with a system prompt that a script cannot answer (the proof of presence). A strong proof opens a
 * grace window, so several changes in a row ask once. The switch turns itself off after idle time.
 */
import { clock } from '../lib/clock.js';
import { formatLeft } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { ui } from '../index.js';

const TICK_MS = 1000;
/** @returns {string[]} The lines of the Enable-changes dialog, looked up when it opens so they follow the language. */
const enableLines = () => [t('guard.enable.write_actions'), t('guard.enable.audited'), t('guard.enable.idle')];

/**
 * @typedef {object} GuardView
 * @property {(armed: boolean) => void} setArmed
 * @property {(text: string) => void} setIdle
 * @property {() => void} nudge
 */

/**
 * @typedef {object} GuardOptions
 * @property {import('../api/api.js').Api} api
 * @property {GuardView} view
 * @property {(message: string, options?: { kind?: 'info' | 'ok' | 'warn' }) => void} toast
 */

/** @typedef {{ title: string, lines?: readonly string[], loosens?: string, never?: string, cta?: string, intro?: Node, warn?: string, linesLast?: boolean, extra?: Node, cap?: string, cancelLabel?: string, ready?: () => boolean, validate?: () => string | null | Promise<string | null> }} AskOptions */

export class Guard {
  #api;
  #view;
  #toast;
  #armed = false;
  #graceUntil = 0;
  #lastActive = clock().now();
  #idleMs = 0;
  /** @type {unknown} */ #timer = null;
  /** @type {Set<() => void>} */ #listeners = new Set();

  /** @param {GuardOptions} options */
  constructor({ api, view, toast }) {
    this.#api = api;
    this.#view = view;
    this.#toast = toast;
  }

  /** Reads the session state and starts the idle timer. */
  async start() {
    this.#read(await this.#api.session());
    this.#timer = clock().setInterval(() => this.#tick(), TICK_MS);
    this.#tick();
  }

  stop() {
    clock().clearInterval(this.#timer);
  }

  /** @param {import('../api/types.js').SessionInfo} info */
  #read(info) {
    this.#idleMs = info.idle_timeout_seconds * 1000;
    this.noteGrace(info.grace_expires);
    this.#setArmed(info.changes_enabled);
  }

  /** Call on any user activity: keeps the switch on. */
  touch() {
    this.#lastActive = clock().now();
  }

  isArmed() {
    return this.#armed;
  }

  graceLeft() {
    return Math.max(0, this.#graceUntil - clock().now());
  }

  /** @param {() => void} fn @returns {() => void} */
  onChange(fn) {
    this.#listeners.add(fn);
    return () => {
      this.#listeners.delete(fn);
    };
  }

  /** @param {string | null | undefined} until The server's end of the remembered confirmation. */
  noteGrace(until) {
    this.#graceUntil = until ? Date.parse(until) : 0;
    this.#listeners.forEach((fn) => fn());
  }

  /** @param {boolean} armed */
  #setArmed(armed) {
    this.#armed = armed;
    if (armed) document.documentElement.dataset.armed = '1';
    else delete document.documentElement.dataset.armed;
    this.#view.setArmed(armed);
    this.#listeners.forEach((fn) => fn());
  }

  /** @returns {number} Milliseconds until the switch turns itself off; shows them in the bar. */
  #paintIdle() {
    const left = this.#idleMs - (clock().now() - this.#lastActive);
    this.#view.setIdle(t('guard.idle_stop', { left: formatLeft(left) }));
    return left;
  }

  /** Pushes the state into the view again, for a view that was built anew (a language change rebuilds the frame). */
  repaint() {
    this.#view.setArmed(this.#armed);
    this.#paintIdle();
  }

  #tick() {
    const left = this.#paintIdle();
    if (left <= 0 && this.#armed) {
      this.touch();
      void this.#api.setChanges(false);
      this.#setArmed(false);
      this.#toast(t('guard.toast.idle_off'), { kind: 'warn' });
    }
    if (this.#graceUntil && this.graceLeft() === 0) this.noteGrace(null);
  }

  /**
   * The switch was pressed.
   * @param {boolean} want
   */
  async toggle(want) {
    if (!want) {
      this.#read(await this.#api.setChanges(false));
      this.#toast(t('guard.toast.read_only_again'), { kind: 'info' });
      return;
    }
    if (!(await this.#confirm({ title: t('guard.enable.title'), lines: enableLines(), cta: t('guard.enable.cta') }))) return;
    try {
      this.#read(await this.#api.setChanges(true));
      this.#toast(t('guard.toast.enabled'), { kind: 'info' });
    } catch (e) {
      this.#toast(e instanceof Error ? e.message : t('guard.toast.enable_failed'), { kind: 'warn' });
    }
  }

  /** Ends the remembered confirmation. The contract has no route for that alone, so changes go off with it. */
  async endGrace() {
    this.#read(await this.#api.setChanges(false));
    this.#toast(t('guard.toast.grace_ended'), { kind: 'info' });
  }

  /**
   * Asks for a write. False when changes are not enabled or the person declined. The write itself, and the system
   * prompt behind it, happen after this returns true.
   * @param {AskOptions} options
   * @returns {Promise<boolean>}
   */
  async ask(options) {
    return this.quick() && this.prepare(options).show();
  }

  /**
   * The confirmation dialog of `ask`, not yet shown, for a page that needs to reach into it (a second button, for
   * example). Callers check `quick()` first.
   * @param {AskOptions} options
   * @returns {ReturnType<typeof ui.Dialog>}
   */
  prepare(options) {
    return this.#build(options);
  }

  /**
   * The Enable-changes check alone, for a write that asks nothing because it can be undone (a revoke). When changes are
   * off it nudges the switch and says so.
   * @returns {boolean}
   */
  quick() {
    if (!this.#armed) {
      this.#view.nudge();
      this.#toast(t('guard.toast.read_only_first'), { kind: 'warn' });
    }
    return this.#armed;
  }

  /**
   * A write button was pressed while changes are off: says so, offers to enable them and, once they are on, runs the
   * action that was interrupted. Nothing happens when the person says not now.
   * @param {() => void} resume
   * @returns {Promise<void>}
   */
  async need(resume) {
    if (this.#armed) return resume();
    const go = await ui.Dialog({ title: t('guard.off.title'), lines: [t('guard.off.text')], cta: t('guard.enable.cta'), cancelLabel: t('guard.off.not_now'), lockMs: 0 }).show();
    if (go) await this.toggle(true);
    return this.#armed ? resume() : undefined;
  }

  /** @param {AskOptions} options */
  #confirm(options) {
    return this.#build(options).show();
  }

  /** @param {AskOptions} options */
  #build(options) {
    const remembered = this.graceLeft() > 0;
    const lines = [...(options.lines ?? []), ...(remembered ? [] : [t('guard.presence')])];
    return ui.Dialog({
      ...options,
      lines,
      grace: remembered ? t('guard.grace', { left: formatLeft(this.graceLeft()) }) : undefined,
    });
  }
}
