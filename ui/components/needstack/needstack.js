import { clock } from '../../lib/clock.js';
import { h, hasState, retrigger, toggleState } from '../../lib/dom.js';
import { motionFull } from '../../lib/motion.js';
import { Allclear } from '../allclear/index.js';
import { Kbd } from '../kbd/index.js';
import { NeedCard } from '../needcard/index.js';
import { Rail } from '../rail/index.js';
import { Resolved, UNDO_MS } from '../resolved/index.js';
import { Queue } from './queue.js';

/** Approve stays inactive this long after a card appears, so a reflex key press cannot approve. */
export const ARM_MS = 600;
export { UNDO_MS };
/** Letter shortcuts shown under the stack. */
export const KEYS = /** @type {readonly (readonly [string, string])[]} */ (Object.freeze([['a', 'approve'], ['d', 'dismiss'], ['l', 'later'], ['e', 'details'], ['c', 'console']]));
const LABELS = Object.freeze({ approve: 'Approved', dismiss: 'Dismissed', later: 'Moved to later' });
const HINT_LIFE_MS = 2000;
const TITLE_IN_TOAST = 48;

/** @typedef {import('../needcard/needcard.js').NeedItem} NeedItem */
/** @typedef {import('./queue.js').Decision} Decision */

/**
 * @typedef {object} NeedStackProps
 * @property {string} [title]
 * @property {() => readonly NeedItem[]} getItems Current open items; called again by `sync()`.
 * @property {(item: NeedItem, decision: 'approve') => Promise<boolean>} confirm Approve needs changes enabled and a confirmation.
 * @property {(message: string, options: { kind: 'info' | 'ok' | 'warn', life?: number, undo?: () => void }) => void} notify
 * @property {(decision: Decision, item: NeedItem) => void} [onFinalized] Called when the undo window ended and the decision is sent.
 * @property {(item: NeedItem) => void} [onDetails]
 * @property {(item: NeedItem) => void} [onOpen] The main button of a card that has no Approve: go to the page that decides it.
 * @property {(item: NeedItem) => void} [onConsole]
 * @property {string} [empty]
 * @property {Node} [cli]
 * @property {(item: NeedItem) => Node | string} [caseOf] The full case of one card, built when the card is created.
 */

/** @param {NeedItem} item @param {string} kind @returns {boolean} Whether the card offers this decision; a card that names no actions offers all. */
const offers = (item, kind) => !item.actions || item.actions.includes(/** @type {any} */ (kind));

/**
 * The key legend of one card: only the keys that do something on it, and `a` is named after what it does.
 * @param {NeedItem | null} item
 * @returns {readonly (readonly [string, string])[]}
 */
export function keysFor(item) {
  if (!item) return KEYS;
  /** @type {[string, string][]} */
  const out = [];
  for (const [k, label] of KEYS) {
    if (k === 'a') out.push([k, offers(item, 'approve') ? label : 'open']);
    else if (k === 'd' || k === 'l') {
      if (offers(item, k === 'd' ? 'dismiss' : 'later')) out.push([k, label]);
    } else out.push([k, label]);
  }
  return out;
}

/** @param {number} n */
const waitingText = (n) => (n ? `${n} decision${n > 1 ? 's' : ''} will be sent in a few seconds. Use Undo to take it back.` : '');

class NeedStackView {
  /** @type {Map<string, HTMLElement>} */ #wraps = new Map();
  /** @type {Map<string, unknown>} */ #timers = new Map();
  /** @type {unknown} */ #armTimer = null;
  /** @type {number | null} */ #lastCount = null;
  #dead = false;
  #props;
  #queue;
  #counter = h('span', { class: 'z-needstack__counter', data: { num: true } });
  #stage = h('div', { class: 'z-needstack__stage', attrs: { 'aria-live': 'polite' } });
  #resolved = Resolved();
  #rail = Rail();
  #allclear;
  #keys = h('div', { class: 'z-needstack__keys' }, KEYS.map(([k, label]) => h('span', {}, [Kbd(k), label])));
  el;

  /** @param {NeedStackProps} props */
  constructor(props) {
    this.#props = props;
    this.#queue = new Queue(props.getItems(), { now: () => clock().now(), armMs: ARM_MS });
    this.#allclear = Allclear({ title: 'All clear', text: props.empty ?? 'No decisions are waiting.', action: props.cli });
    this.#allclear.el.hidden = true;
    this.el = h('section', { class: 'z-needstack', attrs: { 'aria-label': props.title ?? 'Needs you' } }, [
      h('div', { class: 'z-needstack__head' }, [h('h2', { text: props.title ?? 'Needs you' }), this.#counter]),
      h('div', { class: 'z-needstack__body' }, [this.#rail.el, h('div', { class: 'z-needstack__main' }, [this.#resolved.el, this.#stage, this.#allclear.el])]),
      this.#keys,
    ]);
    for (const item of this.#queue.items.values()) this.#build(item);
    this.#layout();
  }

  /** @param {string} id */
  #cardOf(id) {
    return /** @type {HTMLElement} */ (this.#wraps.get(id)?.querySelector('.z-needcard'));
  }

  /** @param {NeedItem} item */
  #build(item) {
    const card = NeedCard({ item, onAct: (kind) => this.act(kind), onDetails: () => this.details(), body: this.#props.caseOf?.(item) });
    const wrap = h('div', { class: 'z-needstack__wrap', attrs: { 'aria-hidden': 'true' }, data: { id: item.id } }, h('div', { class: 'z-needstack__wrapin' }, card));
    this.#wraps.set(item.id, wrap);
    this.#stage.appendChild(wrap);
  }

  #layoutWraps() {
    const front = this.#queue.visible()[0];
    for (const [id, wrap] of this.#wraps) {
      const open = id === front;
      const was = hasState(wrap, 'open');
      toggleState(wrap, 'open', open);
      wrap.setAttribute('aria-hidden', String(!open));
      if (open && !was) retrigger(wrap, 'in');
      if (!open) toggleState(wrap, 'in', false);
    }
  }

  #layoutFront() {
    if (!this.#queue.retarget()) return;
    clock().clearTimeout(this.#armTimer);
    for (const id of this.#wraps.keys()) toggleState(this.#cardOf(id), 'arming', false);
    const id = this.#queue.frontId();
    if (!id) return;
    const card = this.#cardOf(id);
    toggleState(card, 'arming', true);
    this.#armTimer = clock().setTimeout(() => toggleState(card, 'arming', false), ARM_MS);
  }

  #layoutCounter() {
    const count = this.#queue.visible().length;
    const text = count ? `1 of ${count}` : '';
    if (text !== this.#counter.textContent) {
      this.#counter.textContent = text;
      if (this.#lastCount !== null && motionFull()) retrigger(this.#counter, 'tick');
    }
    this.#lastCount = count;
    this.#allclear.el.hidden = count > 0;
    this.#stage.hidden = count === 0;
    this.#keys.hidden = count === 0;
    this.#allclear.setSub(waitingText(this.#queue.inflightCount()));
    this.#keys.replaceChildren(...keysFor(this.#queue.front()).map(([k, label]) => h('span', {}, [Kbd(k), label])));
  }

  #layout() {
    this.#layoutWraps();
    this.#layoutFront();
    this.#layoutCounter();
    this.#rail.update(this.#queue.rail(), this.#queue.frontId());
  }

  /** Reconcile with the provider. */
  sync() {
    if (this.#dead) return;
    const { added, removed } = this.#queue.sync(this.#props.getItems());
    for (const item of added) this.#build(item);
    for (const id of removed) this.#removeWrap(id);
    this.#layout();
  }

  /** @param {string} id */
  #removeWrap(id) {
    this.#wraps.get(id)?.remove();
    this.#wraps.delete(id);
  }

  /** @param {Decision} kind */
  #commit(kind) {
    const item = this.#queue.begin(kind);
    if (!item) return;
    const id = item.id;
    const line = this.#resolved.add({ kind, title: item.title, onUndo: () => this.#undo(id, line) });
    this.#timers.set(id, clock().setTimeout(() => {
      line.drop();
      this.#finalize(id, kind, item);
    }, UNDO_MS));
    this.#layout();
    const suffix = kind === 'later' ? '' : `. Sent in ${UNDO_MS / 1000} s`;
    this.#props.notify(`${LABELS[kind]}: ${item.title.slice(0, TITLE_IN_TOAST)}${suffix}`, {
      kind: kind === 'dismiss' ? 'warn' : 'info',
      life: UNDO_MS,
      undo: () => { if (this.#queue.isInflight(id)) this.#undo(id, line); },
    });
  }

  /**
   * @param {string} id
   * @param {{ drop: () => void }} line
   */
  #undo(id, line) {
    clock().clearTimeout(this.#timers.get(id));
    this.#timers.delete(id);
    this.#queue.cancel(id);
    line.drop();
    this.#layout();
    this.#props.notify('Undone. Nothing was sent.', { kind: 'ok' });
  }

  /**
   * @param {string} id
   * @param {Decision} kind
   * @param {NeedItem} item
   */
  #finalize(id, kind, item) {
    this.#timers.delete(id);
    this.#queue.finish(id, kind);
    if (kind !== 'later') {
      (kind === 'approve' ? item.apply : item.drop)?.();
      this.#removeWrap(id);
    }
    this.#layout();
    if (kind !== 'later') this.#props.onFinalized?.(kind, item);
  }

  /**
   * @param {Decision} kind
   * @returns {boolean} False when there was nothing to decide or approve was not ready.
   */
  act(kind) {
    const item = this.#queue.front();
    if (!item) return false;
    if (kind === 'approve' && !offers(item, 'approve')) {
      this.#props.onOpen?.(item);
      return true;
    }
    if (kind !== 'approve' && !offers(item, kind)) return false;
    if (kind !== 'approve') {
      this.#commit(kind);
      return true;
    }
    if (!this.#queue.ready()) {
      if (motionFull()) retrigger(this.#cardOf(item.id), 'shake');
      this.#props.notify('Just a moment: approve unlocks 0.6 s after a card appears.', { kind: 'info', life: HINT_LIFE_MS });
      return false;
    }
    void this.#props.confirm(item, 'approve').then((yes) => {
      if (yes && this.#queue.front()?.id === item.id) this.#commit('approve');
    });
    return true;
  }

  details() {
    const item = this.#queue.front();
    if (item) this.#props.onDetails?.(item);
  }

  /**
   * Letter shortcuts of the stack. Returns true when the key was used.
   * @param {string} key
   * @returns {boolean}
   */
  handleKey(key) {
    const item = this.#queue.front();
    const k = key.toLowerCase();
    if (!item || !['a', 'd', 'l', 'e', 'c'].includes(k)) return false;
    if (k === 'a') {
      if (!offers(item, 'approve')) this.#props.notify('Opened the page that decides this card. Deciding there needs Enable changes.', { kind: 'info', life: HINT_LIFE_MS });
      this.act('approve');
    }
    else if (k === 'd') this.act('dismiss');
    else if (k === 'l') this.act('later');
    else if (k === 'e') this.details();
    else this.#props.onConsole?.(item);
    return true;
  }

  front() {
    return this.#queue.front();
  }

  ready() {
    return this.#queue.ready();
  }

  pending() {
    return this.#queue.inflightCount();
  }

  destroy() {
    this.#dead = true;
    clock().clearTimeout(this.#armTimer);
    for (const timer of this.#timers.values()) clock().clearTimeout(timer);
  }
}

/**
 * The Needs-you queue. One card at a time, three decisions. Every decision can be undone for UNDO_MS before it
 * is sent, and Approve is inactive for ARM_MS after a card appears. A decided card collapses in place into a
 * one-line confirmation, the counter ticks, and the next card unfolds in the same spot.
 * @param {NeedStackProps} props
 * @returns {NeedStackView}
 */
export function NeedStack(props) {
  return new NeedStackView(props);
}
