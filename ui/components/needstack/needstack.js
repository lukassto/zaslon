import { clock } from '../../lib/clock.js';
import { h, hasState, retrigger, toggleState } from '../../lib/dom.js';
import { motionFull } from '../../lib/motion.js';
import { Allclear } from '../allclear/index.js';
import { t } from '../../lib/i18n.js';
import { Badge } from '../badge/index.js';
import { IconButton } from '../iconbutton/index.js';
import { NeedCard } from '../needcard/index.js';
import { Resolved, UNDO_MS } from '../resolved/index.js';
import { Spacer } from '../spacer/index.js';
import { Queue } from './queue.js';

/** Approve stays inactive this long after a card appears, so a reflex key press cannot approve. */
export const ARM_MS = 600;
export { UNDO_MS };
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

/** @param {number} n */
const waitingText = (n) => (n ? t('needstack.waiting', { n }) : '');

class NeedStackView {
  /** @type {Map<string, HTMLElement>} */ #wraps = new Map();
  /** @type {Map<string, unknown>} */ #timers = new Map();
  /** @type {unknown} */ #armTimer = null;
  /** @type {number | null} */ #lastCount = null;
  #dead = false;
  #props;
  #queue;
  #count = Badge(0);
  #position = h('span', { class: 'z-needstack__position', data: { num: true } });
  #prev = IconButton({ label: t('needstack.prev'), icon: 'chevl', onClick: () => this.page(-1) });
  #next = IconButton({ label: t('needstack.next'), icon: 'chevr', onClick: () => this.page(1) });
  #pager = h('div', { class: 'z-needstack__pager' }, [this.#position, this.#prev, this.#next]);
  #stage = h('div', { class: 'z-needstack__stage', attrs: { 'aria-live': 'polite' } });
  #resolved = Resolved();
  #allclear;
  el;

  /** @param {NeedStackProps} props */
  constructor(props) {
    this.#props = props;
    this.#queue = new Queue(props.getItems(), { now: () => clock().now(), armMs: ARM_MS });
    this.#allclear = Allclear({ title: t('needstack.all_clear'), text: props.empty ?? t('needstack.no_decisions'), action: props.cli });
    this.#allclear.el.hidden = true;
    this.el = h('section', { class: 'z-needstack', attrs: { 'aria-label': props.title ?? t('needstack.title') } }, [
      h('div', { class: 'z-needstack__head' }, [h('h2', { text: props.title ?? t('needstack.title') }), this.#count, Spacer(), this.#pager]),
      h('div', { class: 'z-needstack__main' }, [this.#resolved.el, this.#stage, this.#allclear.el]),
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
    const { index, total } = this.#queue.position();
    const text = total ? t('needstack.position', { index, total }) : '';
    if (text !== this.#position.textContent) {
      this.#position.textContent = text;
      if (this.#lastCount !== null && motionFull()) retrigger(this.#position, 'tick');
    }
    this.#lastCount = total;
    this.#count.textContent = total ? String(total) : '';
    this.#count.hidden = !total;
    this.#pager.hidden = total < 2;
    this.#allclear.el.hidden = total > 0;
    this.#stage.hidden = total === 0;
    this.#allclear.setSub(waitingText(this.#queue.inflightCount()));
  }

  #layout() {
    this.#layoutWraps();
    this.#layoutFront();
    this.#layoutCounter();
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
    const toast = { label: t(`resolved.label.${kind}`), title: item.title.slice(0, TITLE_IN_TOAST), s: UNDO_MS / 1000 };
    this.#props.notify(t(kind === 'later' ? 'needstack.toast' : 'needstack.toast_sent', toast), {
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
    this.#props.notify(t('needstack.undone'), { kind: 'ok' });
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
      this.#props.notify(t('needstack.too_soon'), { kind: 'info', life: HINT_LIFE_MS });
      return false;
    }
    void this.#props.confirm(item, 'approve').then((yes) => {
      if (yes && this.#queue.front()?.id === item.id) this.#commit('approve');
    });
    return true;
  }

  /**
   * Shows the next or the previous card without deciding anything.
   * @param {1 | -1} step
   * @returns {boolean} False when there is only one card.
   */
  page(step) {
    if (!this.#queue.page(step)) return false;
    this.#layout();
    return true;
  }

  details() {
    const item = this.#queue.front();
    if (item) this.#props.onDetails?.(item);
  }

  /**
   * Letter shortcuts of the stack and the arrow keys that page it. Returns true when the key was used.
   * @param {string} key
   * @returns {boolean}
   */
  handleKey(key) {
    const item = this.#queue.front();
    const run = item ? this.#keyActions(item).get(key.toLowerCase()) : undefined;
    if (!run) return false;
    run();
    return true;
  }

  /** @param {NeedItem} item @returns {Map<string, () => void>} What each key does on the front card. */
  #keyActions(item) {
    return new Map([
      ['arrowleft', () => void this.page(-1)],
      ['arrowright', () => void this.page(1)],
      ['a', () => {
        if (!offers(item, 'approve')) this.#props.notify(t('needstack.opened_page'), { kind: 'info', life: HINT_LIFE_MS });
        this.act('approve');
      }],
      ['d', () => void this.act('dismiss')],
      ['l', () => void this.act('later')],
      ['e', () => this.details()],
      ['c', () => this.#props.onConsole?.(item)],
    ]);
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
