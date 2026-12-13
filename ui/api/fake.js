/**
 * The fake server: implements `Api` over deterministic sample data, for the pages' tests and for local development
 * before the real server is in the loop. Same shapes as the real answers (see types.js).
 */
import { clock } from '../lib/clock.js';
import { RULES, SYNONYMS, DAY, makeAudit, makeReleases } from './fake-data.js';
import { makeChecks, makeNeeds } from './fake-needs.js';
import { auditOf, lanesOf, searchOf, statsOf } from './fake-queries.js';
import { blastOf, evaluate } from './fake-rules.js';

const LIVE_EVENT_MS = 4200;
const IDLE_STOP_MS = 30 * 60000;
const WRITE_CAP = 5;
const GRACE_MS = 5 * 60000;
const HOOK_P50_MS = 3.4;
const REJECTED_CODE = '000000';
const PALETTE_ENTRIES = 400;
const RECENT_COMMANDS = 10;
const RECENT_WINDOW = 80;

/**
 * @typedef {object} FakeOptions
 * @property {boolean} [live] Emit a new audit entry now and then (default true).
 * @property {boolean} [factor] Ask for a possession factor code (default true).
 * @property {number} [graceMs] Length of a remembered confirmation (default five minutes, 0 turns it off).
 */

/** @param {import('./fake-rules.js').FakeRule} r @returns {import('./types.js').RuleInfo} */
const info = (r) => ({ id: r.id, verdict: r.verdict, layer: r.layer, desc: r.desc, tags: r.tags });

/** @typedef {import('./api.js').Api} Api */

/** @implements {Api} */
class FakeServer {
  #audit = makeAudit(clock().now());
  #releases = makeReleases(clock().now());
  #checks = makeChecks();
  #needs;
  #state = { armed: false, graceUntil: 0, writes: 2 };
  #factor;
  #graceMs;
  /** @type {Set<(e: import('./api.js').ServerEvent) => void>} */ #listeners = new Set();

  /** @param {Required<FakeOptions>} options */
  constructor({ live, factor, graceMs }) {
    this.#factor = factor;
    this.#graceMs = graceMs;
    this.#needs = makeNeeds({ now: this.#now(), sessions: this.#sessions(), releases: this.#releases, checks: this.#checks });
    if (live) clock().setInterval(() => this.emitEntry(), LIVE_EVENT_MS);
  }

  #now() {
    return clock().now();
  }

  #sessions() {
    return this.#audit.sessions.map((s) => ({ ...s, stats: statsOf(this.#audit.entries, s.id) }));
  }

  /** @param {import('./api.js').ServerEvent} event */
  #emit(event) {
    this.#listeners.forEach((fn) => fn(event));
  }

  #graceLeft() {
    return Math.max(0, this.#state.graceUntil - this.#now());
  }

  /** @param {string | undefined} code @returns {import('./types.js').WriteResult & { graceMs: number }} */
  #checkFactor(code) {
    if (this.#factor && this.#graceLeft() === 0) {
      if (!/^\d{6}$/.test(code ?? '')) return { ok: false, error: 'Enter the 6 digit code.', graceMs: 0 };
      if (code === REJECTED_CODE) return { ok: false, error: 'Code rejected. Nothing was changed.', graceMs: 0 };
      this.#state.graceUntil = this.#graceMs ? this.#now() + this.#graceMs : 0;
    }
    this.#state.writes = Math.min(WRITE_CAP, this.#state.writes + 1);
    return { ok: true, graceMs: this.#graceLeft() };
  }

  async status() {
    const s = this.#state;
    return { product: 'Zaslon 0.4.2 · local ui', hookOk: true, armed: s.armed, factor: this.#factor, graceMs: this.#graceLeft(), idleStopMs: IDLE_STOP_MS, writesToday: s.writes, writeCap: WRITE_CAP };
  }

  /** @returns {Promise<import('./types.js').Overview>} */
  async overview() {
    const day = this.#audit.entries.filter((e) => e.ts > this.#now() - DAY);
    const count = (/** @type {string} */ v) => day.filter((e) => e.verdict === v).length;
    /** @type {Map<import('./types.js').DecidedBy, number>} */
    const by = new Map();
    for (const e of day) by.set(e.by, (by.get(e.by) ?? 0) + 1);
    return { day: { allow: count('allow'), ask: count('ask'), deny: count('deny') }, decidedBy: [...by].map(([key, n]) => ({ key, count: n })), releases: this.#releases.filter((r) => r.expiresAt > this.#now()), taintedLive: this.#audit.sessions.filter((s) => s.taint && s.live).length, hookP50Ms: HOOK_P50_MS, checks: this.#checks };
  }

  async needs() {
    return this.#needs;
  }

  /** @param {string} id */
  async decideNeed(id) {
    this.#needs = this.#needs.filter((n) => n.id !== id);
    this.#emit({ type: 'needs' });
    return { ok: true };
  }

  /** @param {import('./types.js').AuditQuery} query */
  async audit(query) {
    return auditOf(this.#audit.entries, query, this.#now());
  }

  /** @param {import('./types.js').AuditQuery} query */
  auditExportUrl(query) {
    const rows = auditOf(this.#audit.entries, { ...query, limit: undefined }, this.#now()).rows.map((e) => JSON.stringify({ id: e.id, ts: new Date(e.ts).toISOString(), session: e.session, tool: e.tool, rule: e.rule, verdict: e.verdict, decided_by: e.by }));
    return `data:application/x-ndjson;charset=utf-8,${encodeURIComponent(`${rows.join('\n')}\n`)}`;
  }

  /** @param {string} id @returns {Promise<import('./types.js').Explanation | null>} */
  async explain(id) {
    const entry = this.#audit.entries.find((e) => e.id === id) ?? this.#needs.find((n) => n.subject.id === id)?.subject;
    if (!entry) return null;
    const evaluation = evaluate(entry.cmd);
    const own = RULES.find((r) => r.id === entry.rule);
    return { entry, session: this.#sessions().find((s) => s.id === entry.session) ?? null, evaluation: own ? { ...evaluation, rule: info(own) } : evaluation, blast: blastOf(own ?? evaluation.rule), redactions: /@|\.env/.test(entry.cmd) ? 1 : 0 };
  }

  /** @param {string} cmd */
  async evaluate(cmd) {
    return evaluate(cmd);
  }

  async sessions() {
    return this.#sessions();
  }

  /** @param {string} id */
  async sessionDetail(id) {
    const session = this.#sessions().find((s) => s.id === id);
    if (!session) return null;
    const release = this.#releases.find((r) => r.expiresAt > this.#now() && (r.title.includes(session.id) || r.title.includes(session.cwd))) ?? null;
    return { session, release, recent: this.#audit.entries.filter((e) => e.session === id).slice(0, 8), fingerprints: session.taint ? 3 : 0 };
  }

  /** @param {number} rangeMs */
  async lanes(rangeMs) {
    return lanesOf({ entries: this.#audit.entries, sessions: this.#sessions(), releases: this.#releases, rangeMs, now: this.#now() });
  }

  /** @param {string} q @param {'rule' | 'session'} group */
  async search(q, group) {
    return searchOf(this.#audit.entries, this.#sessions(), q, group);
  }

  async paletteData() {
    const entries = this.#audit.entries;
    return {
      rules: RULES.map(info),
      sessions: this.#audit.sessions.map(({ id, agent, cwd }) => ({ id, agent, cwd })),
      recent: [...new Map(entries.slice(0, RECENT_WINDOW).map((e) => [e.cmd, { id: e.id, cmd: e.cmd, verdict: e.verdict }])).values()].slice(0, RECENT_COMMANDS),
      entries: entries.slice(0, PALETTE_ENTRIES).map(({ cmd, rule, session }) => ({ cmd, rule, session })),
      synonyms: SYNONYMS,
    };
  }

  /** @param {string} [code] */
  async enableChanges(code) {
    const result = this.#checkFactor(code);
    this.#state.armed = result.ok || this.#state.armed;
    return result;
  }

  async disableChanges() {
    this.#state.armed = false;
  }

  /** @param {string} [code] */
  async confirmWrite(code) {
    return this.#checkFactor(code);
  }

  async endGrace() {
    this.#state.graceUntil = 0;
  }

  /** @param {(e: import('./api.js').ServerEvent) => void} onEvent */
  watch(onEvent) {
    this.#listeners.add(onEvent);
    return () => {
      this.#listeners.delete(onEvent);
    };
  }

  /** Test hook and live source: a new audit entry arrives. */
  emitEntry() {
    const entry = this.#audit.next();
    entry.ts = this.#now();
    this.#audit.entries.unshift(entry);
    this.#emit({ type: 'entry', entry });
    return entry;
  }
}

/**
 * @param {FakeOptions} [options]
 * @returns {FakeServer}
 */
export function createFakeApi({ live = true, factor = true, graceMs = GRACE_MS } = {}) {
  return new FakeServer({ live, factor, graceMs });
}
