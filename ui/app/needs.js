/**
 * The decisions that can wait, shared by the Overview stack, the greeting and the badge on the nav. The store keeps
 * what the server last sent minus what was decided here, and tells listeners when the list changes.
 */

import { t } from '../lib/i18n.js';

/** @typedef {import('../components/needcard/needcard.js').NeedItem} NeedItem */

export class NeedsStore {
  #api;
  #onFail;
  #onGrace;
  /** @type {readonly import('../api/types.js').Need[]} */ #all = [];
  /** @type {Set<string>} */ #decided = new Set();
  /** @type {Set<() => void>} */ #listeners = new Set();
  /** @type {NeedItem[]} */ #cache = [];

  /**
   * @param {import('../api/api.js').Api} api
   * @param {{ onFail: (message: string) => void, onGrace: (until: string | null | undefined) => void }} hooks `onFail` is shown when the server did not take a decision; `onGrace` gets a new end of the remembered confirmation.
   */
  constructor(api, { onFail, onGrace }) {
    this.#api = api;
    this.#onFail = onFail;
    this.#onGrace = onGrace;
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
      apply: () => void this.#decide(n, 'approve'),
      drop: () => void this.#decide(n, 'dismiss'),
    }));
    this.#listeners.forEach((fn) => fn());
  }

  /**
   * @param {import('../api/types.js').Need} need
   * @param {'approve' | 'dismiss'} decision
   */
  async #decide(need, decision) {
    const { id } = need;
    this.#decided.add(id);
    this.#rebuild();
    try {
      const result = await this.#api.decideNeed(need, decision);
      if (!result.ok) throw new Error(result.error);
      if (result.graceExpires !== undefined) this.#onGrace(result.graceExpires);
    } catch (e) {
      this.#decided.delete(id);
      this.#onFail(e instanceof Error && e.message ? e.message : t('need.decision_not_saved'));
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

  /** @param {string} type A need type, for example `learn`. @returns {number} How many open decisions are of that type. */
  countOf(type) {
    return this.#cache.filter((n) => n.type === type).length;
  }

  /** @param {string} id @returns {import('../api/types.js').Need | null} */
  get(id) {
    return this.#all.find((n) => n.id === id) ?? null;
  }

  /** @param {string} id @returns {import('../api/types.js').Entry | null} */
  subjectOf(id) {
    return this.get(id)?.subject ?? null;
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
