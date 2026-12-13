/**
 * Read-only by default. "Enable changes" and every write ask for a confirmation: a dialog with a locked button and,
 * when a possession factor is on, a code. The server checks the code; a remembered confirmation (grace) skips it for a
 * while. The switch turns itself off after idle time.
 */
import { clock } from '../lib/clock.js';
import { formatLeft } from '../lib/format.js';
import { ui } from '../index.js';

const TICK_MS = 1000;
const CODE_LENGTH = 6;
const ENABLE_LINES = Object.freeze([
  'Write actions: create release, approve, revoke, apply suggestion, save policy.',
  'Every write asks again and is audited with confirmed_by: ui.',
  'Switches off by itself after idle time.',
]);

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

  /** Reads the server state and starts the idle timer. */
  async start() {
    const status = await this.#api.status();
    this.#idleMs = status.idleStopMs;
    this.#graceUntil = clock().now() + status.graceMs;
    this.#setArmed(status.armed);
    this.#timer = clock().setInterval(() => this.#tick(), TICK_MS);
    this.#tick();
  }

  stop() {
    clock().clearInterval(this.#timer);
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
      void this.#api.disableChanges();
      this.#setArmed(false);
      this.#toast('Changes disabled after idle time.', { kind: 'warn' });
    }
    if (this.#graceUntil && this.graceLeft() === 0) {
      this.#graceUntil = 0;
      this.#listeners.forEach((fn) => fn());
    }
  }

  /**
   * The switch was pressed.
   * @param {boolean} want
   */
  async toggle(want) {
    if (!want) {
      await this.#api.disableChanges();
      this.#setArmed(false);
      this.#toast('Read-only again.', { kind: 'info' });
      return;
    }
    const yes = await this.#confirm({ title: 'Enable changes for this browser session?', lines: ENABLE_LINES, cta: 'Enable changes' }, (code) => this.#api.enableChanges(code));
    if (!yes) return;
    this.#setArmed(true);
    this.#toast('Changes enabled. Each write still asks.', { kind: 'info' });
  }

  /** Ends the remembered confirmation, so the next write asks for the code again. */
  async endGrace() {
    await this.#api.endGrace();
    this.#graceUntil = 0;
    this.#listeners.forEach((fn) => fn());
    this.#toast('Confirmation ended. The next write asks for the code again.', { kind: 'info' });
  }

  /**
   * Asks for a write. False when changes are not enabled or the person declined.
   * @param {{ title: string, lines?: readonly string[], loosens?: string, never?: string, cta?: string }} options
   * @returns {Promise<boolean>}
   */
  async ask(options) {
    if (!this.#armed) {
      this.#view.nudge();
      this.#toast('Read-only. Switch on "Enable changes" first.', { kind: 'warn' });
      return false;
    }
    return this.#confirm(options, (code) => this.#api.confirmWrite(code));
  }

  /**
   * @param {{ title: string, lines?: readonly string[], loosens?: string, never?: string, cta?: string }} options
   * @param {(code: string) => Promise<import('../api/types.js').WriteResult & { graceMs: number }>} check
   */
  async #confirm(options, check) {
    const status = await this.#api.status();
    const remembered = this.graceLeft() > 0;
    const code = status.factor && !remembered ? ui.Input({ kind: 'code', label: 'Possession factor code', placeholder: '000000', maxLength: CODE_LENGTH }) : null;
    const dialog = ui.Dialog({
      ...options,
      grace: remembered ? `No code needed: confirmation is remembered for this UI session, ${formatLeft(this.graceLeft())} left. The terminal CLI never reuses it.` : undefined,
      extra: code ? ui.Field({ label: 'Possession factor code', control: code, hint: 'Enter the 6 digit code of your authenticator.' }) : undefined,
      cap: `UI approvals in the last 24 h: ${status.writesToday} of ${status.writeCap}. Recorded as confirmed_by: ui.`,
      validate: async () => {
        const result = await check(code instanceof HTMLInputElement ? code.value.trim() : '');
        if (result.ok) this.#graceUntil = clock().now() + result.graceMs;
        this.#listeners.forEach((fn) => fn());
        return result.ok ? null : (result.error ?? 'Not confirmed.');
      },
    });
    return dialog.show();
  }
}
