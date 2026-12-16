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
  /** @type {string[]} */ #railIds;
  /** @type {Map<string, import('../needcard/needcard.js').NeedItem>} */ items;
  /** @type {Map<string, Decision>} */ #decided = new Map();
  /** @type {Set<string>} */ #inflight = new Set();
  /** @type {Set<string>} */ #later = new Set();
  /** @type {Map<string, string>} */ #titles = new Map();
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
    this.#railIds = this.#order.slice();
    this.items = new Map(initial.map((c) => [c.id, c]));
    for (const c of initial) this.#titles.set(c.id, c.title);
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
      this.#titles.set(item.id, item.title);
      if (!this.items.has(item.id)) added.push(item);
      this.items.set(item.id, item);
      if (!this.#railIds.includes(item.id)) this.#railIds.push(item.id);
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
    this.#decided.set(item.id, kind);
    return item;
  }

  /** @param {string} id */
  cancel(id) {
    this.#inflight.delete(id);
    this.#decided.delete(id);
  }

  /**
   * The undo window ended. "Later" goes to the back of the queue; the others are final.
   * @param {string} id
   * @param {Decision} kind
   */
  finish(id, kind) {
    this.#inflight.delete(id);
    if (kind === 'later') {
      this.#decided.delete(id);
      this.#later.add(id);
      this.#order = [...this.#order.filter((x) => x !== id), id];
      return;
    }
    this.#done.add(id);
    this.#order = this.#order.filter((x) => x !== id);
    this.items.delete(id);
  }

  /** @returns {{ id: string, title: string, state?: Decision }[]} */
  rail() {
    return this.#railIds.map((id) => ({ id, title: this.#titles.get(id) ?? id, state: this.#decided.get(id) ?? (this.#later.has(id) ? 'later' : undefined) }));
  }
}
