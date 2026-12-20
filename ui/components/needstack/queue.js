/**
 * The queue behind the Needs-you stack: what is open, what is in its undo window, what was decided.
 * Pure state, no DOM and no timers, so the rules are testable on their own.
 */

/** @typedef {import('../needcard/needcard.js').NeedItem} NeedItem */
/** @typedef {'approve' | 'dismiss' | 'later'} Decision */

/**
 * @typedef {object} QueueOptions
 * @property {() => number} now
 * @property {number} armMs Approve is locked this long after the front changes.
 */

export class Queue {
  /** @type {string[]} */ #order;
  /** @type {Map<string, import('../needcard/needcard.js').NeedItem>} */ items;
  /** @type {Set<string>} */ #inflight = new Set();
  /** @type {Set<string>} */ #done = new Set();
  /** @type {string | null} */ #frontId = null;
  #readyAt = 0;
  #options;

  /**
   * @param {readonly NeedItem[]} initial
   * @param {QueueOptions} options
   */
  constructor(initial, options) {
    this.#options = options;
    this.#order = initial.map((c) => c.id);
    this.items = new Map(initial.map((c) => [c.id, c]));
  }

  /** @returns {string[]} Open ids in order: not in flight and not decided. */
  visible() {
    return this.#order.filter((id) => !this.#inflight.has(id) && this.items.has(id));
  }

  inflightCount() {
    return this.#inflight.size;
  }

  /** @param {string} id */
  isInflight(id) {
    return this.#inflight.has(id);
  }

  front() {
    return this.#frontId ? this.items.get(this.#frontId) ?? null : null;
  }

  frontId() {
    return this.#frontId;
  }

  ready() {
    return this.#options.now() >= this.#readyAt;
  }

  /**
   * Reconcile with the provider: add new items, drop vanished ones that are not in flight.
   * @param {readonly NeedItem[]} current
   * @returns {{ added: NeedItem[], removed: string[] }}
   */
  sync(current) {
    /** @type {NeedItem[]} */ const added = [];
    for (const item of current) {
      if (this.#done.has(item.id)) continue;
      if (!this.items.has(item.id)) added.push(item);
      this.items.set(item.id, item);
      if (!this.#order.includes(item.id)) this.#order.push(item.id);
    }
    const ids = current.filter((c) => !this.#done.has(c.id)).map((c) => c.id);
    const removed = this.#order.filter((id) => !ids.includes(id) && !this.#inflight.has(id));
    this.#order = this.#order.filter((id) => !removed.includes(id));
    for (const id of removed) this.items.delete(id);
    return { added, removed };
  }

  /**
   * Moves the front to the first visible item. Approve is locked for `armMs` after the front changes.
   * @returns {boolean} Whether the front changed.
   */
  retarget() {
    const next = this.visible()[0] ?? null;
    if (next === this.#frontId) return false;
    this.#frontId = next;
    if (next) this.#readyAt = this.#options.now() + this.#options.armMs;
    return true;
  }

  /**
   * Puts the front item into its undo window.
   * @param {Decision} kind
   * @returns {NeedItem | null}
   */
  begin(kind) {
    const item = this.front();
    if (!item) return null;
    this.#inflight.add(item.id);
    return item;
  }

  /** @param {string} id */
  cancel(id) {
    this.#inflight.delete(id);
  }

  /**
   * The undo window ended. "Later" goes to the back of the queue; the others are final.
   * @param {string} id
   * @param {Decision} kind
   */
  finish(id, kind) {
    this.#inflight.delete(id);
    if (kind === 'later') {
      this.#order = [...this.#order.filter((x) => x !== id), id];
      return;
    }
    this.#done.add(id);
    this.#order = this.#order.filter((x) => x !== id);
    this.items.delete(id);
  }

  /**
   * Where the front card sits among the open ones, for the "1 of 3" of the pager.
   * @returns {{ index: number, total: number }} `index` counts from 1; 0 when nothing is open.
   */
  position() {
    const open = this.visible();
    return { index: this.#frontId ? open.indexOf(this.#frontId) + 1 : 0, total: open.length };
  }

  /**
   * Shows the next or the previous open card without deciding anything. The order is a ring: paging past the last
   * card comes back to the first, and "Later" is the same move with a toast and an undo window.
   * @param {1 | -1} step
   * @returns {boolean} False when there is no other card to show.
   */
  page(step) {
    const open = this.visible();
    if (open.length < 2) return false;
    const moved = step === 1 ? open[0] : open[open.length - 1];
    this.#order = step === 1 ? [...this.#order.filter((id) => id !== moved), moved] : [moved, ...this.#order.filter((id) => id !== moved)];
    return true;
  }
}
