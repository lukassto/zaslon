/**
 * The decisions that can wait, shared by the Overview stack, the greeting and the badge on the nav. The store keeps
 * what the server last sent minus what was decided here, and tells listeners when the list changes.
 */

/** @typedef {import('../components/needcard/needcard.js').NeedItem} NeedItem */

export class NeedsStore {
  #api;
  #onFail;
  /** @type {readonly import('../api/types.js').Need[]} */ #all = [];
  /** @type {Set<string>} */ #decided = new Set();
  /** @type {Set<() => void>} */ #listeners = new Set();
  /** @type {NeedItem[]} */ #cache = [];

  /**
   * @param {import('../api/api.js').Api} api
   * @param {(message: string) => void} onFail Shown when the server did not take a decision.
   */
  constructor(api, onFail) {
    this.#api = api;
    this.#onFail = onFail;
  }

  /** Loads the list again. Decisions that are still in flight stay hidden. */
  async refresh() {
    this.#all = await this.#api.needs();
    this.#decided = new Set([...this.#decided].filter((id) => this.#all.some((n) => n.id === id)));
    this.#rebuild();
  }

  #rebuild() {
    this.#cache = this.#all.filter((n) => !this.#decided.has(n.id)).map((n) => ({
      ...n,
      apply: () => void this.#decide(n.id, 'approve'),
      drop: () => void this.#decide(n.id, 'dismiss'),
    }));
    this.#listeners.forEach((fn) => fn());
  }

  /**
   * @param {string} id
   * @param {'approve' | 'dismiss'} decision
   */
  async #decide(id, decision) {
    this.#decided.add(id);
    this.#rebuild();
    try {
      const result = await this.#api.decideNeed(id, decision);
      if (!result.ok) throw new Error(result.error);
    } catch (e) {
      this.#decided.delete(id);
      this.#onFail(e instanceof Error && e.message ? e.message : 'The decision was not saved.');
      await this.refresh();
    }
  }

  /** @returns {readonly NeedItem[]} Open decisions, stable between calls until the list changes. */
  items() {
    return this.#cache;
  }

  count() {
    return this.#cache.length;
  }

  /** @param {string} id @returns {import('../api/types.js').Entry | null} */
  subjectOf(id) {
    return this.#all.find((n) => n.id === id)?.subject ?? null;
  }

  /**
   * @param {() => void} fn
   * @returns {() => void}
   */
  subscribe(fn) {
    this.#listeners.add(fn);
    return () => {
      this.#listeners.delete(fn);
    };
  }
}
