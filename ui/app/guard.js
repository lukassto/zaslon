/**
 * Read-only by default. "Enable changes" arms the session; every write then asks for a confirmation in the page, and the
 * server asks once more with a system prompt that a script cannot answer (the proof of presence). A strong proof opens a
 * grace window, so several changes in a row ask once. The switch turns itself off after idle time.
 */
import { clock } from '../lib/clock.js';
import { formatLeft } from '../lib/format.js';
import { ui } from '../index.js';

const TICK_MS = 1000;
const ENABLE_LINES = Object.freeze([
  'Write actions: create release, approve, revoke, apply suggestion, save policy.',
  'Every write asks again and is audited with confirmed_by: ui.',
  'Switches off by itself after idle time.',
]);
const PRESENCE_LINE = 'Your system asks once more with a prompt that a script cannot answer.';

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

/** @typedef {{ title: string, lines?: readonly string[], loosens?: string, never?: string, cta?: string }} AskOptions */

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

  #tick() {
    const left = this.#idleMs - (clock().now() - this.#lastActive);
    this.#view.setIdle(`idle stop ${formatLeft(left)}`);
    if (left <= 0 && this.#armed) {
      this.touch();
      void this.#api.setChanges(false);
      this.#setArmed(false);
      this.#toast('Changes disabled after idle time.', { kind: 'warn' });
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
      this.#toast('Read-only again.', { kind: 'info' });
      return;
    }
    if (!(await this.#confirm({ title: 'Enable changes for this browser session?', lines: ENABLE_LINES, cta: 'Enable changes' }))) return;
    try {
      this.#read(await this.#api.setChanges(true));
      this.#toast('Changes enabled. Each write still asks.', { kind: 'info' });
    } catch (e) {
      this.#toast(e instanceof Error ? e.message : 'Changes could not be enabled.', { kind: 'warn' });
    }
  }

  /** Ends the remembered confirmation. The contract has no route for that alone, so changes go off with it. */
  async endGrace() {
    this.#read(await this.#api.setChanges(false));
    this.#toast('Confirmation ended and changes are off. Switch them on again to continue.', { kind: 'info' });
  }

  /**
   * Asks for a write. False when changes are not enabled or the person declined. The write itself, and the system
   * prompt behind it, happen after this returns true.
   * @param {AskOptions} options
   * @returns {Promise<boolean>}
   */
  async ask(options) {
    return this.quick() && this.#confirm(options);
  }

  /**
   * The Enable-changes check alone, for a write that asks nothing because it can be undone (a revoke). When changes are
   * off it nudges the switch and says so.
   * @returns {boolean}
   */
  quick() {
    if (!this.#armed) {
      this.#view.nudge();
      this.#toast('Read-only. Switch on "Enable changes" first.', { kind: 'warn' });
    }
    return this.#armed;
  }

  /** @param {AskOptions} options */
  #confirm(options) {
    const remembered = this.graceLeft() > 0;
    const lines = [...(options.lines ?? []), ...(remembered ? [] : [PRESENCE_LINE])];
    const dialog = ui.Dialog({
      ...options,
      lines,
      grace: remembered ? `No system prompt while the confirmation is remembered, ${formatLeft(this.graceLeft())} left. The terminal CLI never reuses it.` : undefined,
    });
    return dialog.show();
  }
}
