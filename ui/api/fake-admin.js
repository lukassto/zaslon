/**
 * The fake admin server: implements `AdminApi` over deterministic sample data for page tests and local development.
 * It follows the JSON shapes of the contract, including its errors (`ApiError` with the status of the code).
 */
import { clock } from '../lib/clock.js';
import { ApiError } from './api.js';
import { RULES, evaluate, wireRule, wireRuleDetail } from './fake-rules.js';
import { DAY, FAKE_VERSION, HOUR, makeAudit, makeReleases } from './fake-data.js';
import { DRAFT_EXAMPLES, HELD_BACK, USER_POLICY, makeLog, makeSuggestions } from './fake-admin-data.js';
import { draftFromText, judge, validatePolicy } from './fake-policy.js';
import { fakeRuleFromEvent } from './fake-rule-draft.js';
import { runSql } from './fake-sql.js';
import { createNotifyWorld, notifyMethods } from './fake-notify.js';
import { createGrantWorld, grantMethods } from './fake-grants.js';
import { createTrustWorld, trustMethods } from './fake-trust.js';
import { requestLang } from './fake-text.js';
import { wireChecks } from './fake-needs.js';

const MAX_ROWS = 1000;
const TIMEOUT_MS = 2000;
const MAX_LOGO = 262144;

/** @param {string} text @returns {string} Not a cryptographic hash: a stable stand-in. */
const hashOf = (text) => [...text].reduce((h, c) => (Math.imul(h, 31) + c.charCodeAt(0)) >>> 0, 7).toString(16);

/** @param {Record<string, unknown>} fields */
const approval = (fields) => ({ kind: 'typed', scope: { kind: 'rule', value: '' }, shape: '', project: '', suggestion: '', release: null, evidence: null, ...fields });

/** @param {Record<string, any>} a @param {number} now */
const stampAt = (a, now) => ({ ...a, seconds_left: Math.max(0, Math.floor((Date.parse(a.expires) - now) / 1000)), in_force: a.active && Date.parse(a.expires) > now });

/** @param {any} s @param {ReturnType<typeof makeAudit>} audit @param {number} now */
function evidenceOf(s, audit, now) {
  const events = Array.from({ length: s.runs }, (_, i) => ({ id: `e-${i}`, time: new Date(now - i * 0.55 * DAY).toISOString(), session: audit.sessions[i % 4].id, event: 'call', tool: s.tool, verdict: 'ask', rule: s.rule, monitored: false, reason: '', input_sha256: '', preview: s.shape, shape: i % 3 === 2 ? `${s.shape} --verbose` : s.shape, host: 'claude-code', project: audit.sessions[i % 3].cwd, tainted: false, approval: '', confirmed_by: 'human', tool_use: '' }));
  const perDay = Array.from({ length: 7 }, (_, d) => ({ day: new Date(now - (6 - d) * DAY).toISOString().slice(0, 10), count: Math.max(0, Math.round((s.runs / 7) * (0.5 + ((d * 37) % 10) / 10))) }));
  return { events, perDay };
}

/** @param {string} text @param {number} days @param {ReturnType<typeof makeAudit>} audit @param {number} now */
function replayOf(text, days, audit, now) {
  const current = { allow: 0, ask: 0, deny: 0 };
  const draft = { allow: 0, ask: 0, deny: 0 };
  /** @type {Map<string, { shape: string, from: string, to: string, rule: string }>} */
  const changed = new Map();
  for (const e of audit.entries.filter((x) => x.ts > now - days * DAY)) {
    const cur = evaluate(e.cmd).rule;
    const j = judge(text, e.cmd, cur);
    current[/** @type {'allow'} */ (cur.verdict)]++;
    draft[/** @type {'allow'} */ (j.verdict)]++;
    if (j.verdict !== cur.verdict) changed.set(e.cmd, { shape: e.cmd, from: cur.verdict, to: j.verdict, rule: j.rule });
  }
  return { since_days: days, calls: audit.entries.length, current, draft, changed: changed.size, examples: [...changed.values()].slice(0, 20) };
}

/** @param {Record<string, { description: string, columns: string[], rows: Record<string, any>[] }>} views */
const viewsOf = (views) => Object.entries(views).map(([name, v]) => ({ name, description: v.description, columns: v.columns.map((c) => ({ name: c, type: v.rows.some((r) => typeof r[c] === 'number') ? 'number' : 'text' })) }));

/**
 * @typedef {object} FakeAdminOptions
 * @property {boolean} [failSave] Answer policy and settings saves with a conflict, to test the error path.
 * @property {string} [failTest] Let every notification test fail with this failure kind.
 */

/** @param {number} ms */
const iso = (ms) => new Date(ms).toISOString();

/** @param {boolean} failSave */
function createWorld(failSave) {
  const now = () => clock().now();
  const audit = makeAudit(now());
  const w = {
    failSave, now, audit, nextId: 40, policy: USER_POLICY, suggestions: makeSuggestions(now()), dismissed: /** @type {Record<string, any>[]} */ ([]),
    items: /** @type {Record<string, any>[]} */ ([
      approval({ id: 'a-0411', kind: 'typed', scope: { kind: 'rule', value: 'git.push-force' }, shape: 'git push --force-with-lease origin feat/*', created: iso(now() - 3 * HOUR), expires: iso(now() + 21 * HOUR), active: true }),
      approval({ id: 'l-0030', kind: 'learned', scope: { kind: 'project', value: '~/work/payments-api' }, shape: 'pnpm install', created: iso(now() - 6 * DAY), expires: iso(now() + 8 * DAY), active: true }),
      ...makeReleases(now()).map((r, i) => approval({ id: r.id, kind: 'release', scope: { kind: i ? 'session' : 'dir', value: i ? 's-7f3a2c' : '~/work/zaslon-demo' }, shape: r.title, created: iso(r.createdAt), expires: iso(r.expiresAt), active: true })),
      approval({ id: 'a-0388', kind: 'typed', shape: 'kubectl rollout restart', created: iso(now() - 5 * DAY), expires: iso(now() - 3 * DAY), active: false }),
    ]),
    settings: { idle_timeout_minutes: 30, log_level: 'warn', language: 'system', default_range_days: 7, theme: { preset: 'gate', mode: 'dark', density: 'default', motion: 'full', tokens: {}, app_name: 'Zaslon' }, logo: { present: false, name: '' }, about: { version: FAKE_VERSION, state_dir: '~/.local/state/zaslon', audit_file: '~/.local/state/zaslon/audit.jsonl', config_dir: '~/.config/zaslon', policy_file: '~/.config/zaslon/policy.yml' } },
    stamp: (/** @type {Record<string, any>} */ a) => stampAt(a, now()),
  };
  return w;
}
/** @typedef {ReturnType<typeof createWorld>} World */

/** @param {World} w */
const approvalMethods = (w) => ({
  approvals: async (all = false) => {
    const stamped = w.items.map(w.stamp).map((/** @type {any} */ a) => ({ ...a, lowered: a.kind === 'release' ? 12 : 4, by: a.kind === 'learned' ? 'cli' : 'ui' }));
    const gone = stamped.filter((a) => !a.in_force).map((a) => ({ id: a.id, kind: a.kind, title: a.shape || a.scope.value, project: a.project, state: Date.parse(a.expires) > w.now() ? 'revoked' : 'expired', lowered: a.lowered, by: a.by, created: a.created, ended: a.expires }));
    return { items: stamped.filter((a) => all || a.in_force), history: all ? gone : [] };
  },
  async createRelease(/** @type {any} */ body) {
    if (!body.dir === !body.session) throw new ApiError(400, 'invalid', 'Give a directory or a session.');
    const made = approval({ id: `r-${w.nextId++}`, kind: 'release', scope: body.dir ? { kind: 'dir', value: body.dir } : { kind: 'session', value: body.session }, shape: body.dir ?? body.session, created: iso(w.now()), expires: iso(w.now() + body.for_seconds * 1000), active: true, release: { scope: body.dir ? 'dir' : 'session', dir: body.dir ?? '', session: body.session ?? '', subagents: body.subagents } });
    w.items = [made, ...w.items];
    return { approval: w.stamp(made), grace_expires: null };
  },
  async revoke(/** @type {string} */ id) {
    if (!w.items.some((a) => a.id === id)) throw new ApiError(404, 'not_found', 'No such approval.');
    w.items = w.items.map((a) => (a.id === id ? { ...a, active: false } : a));
    return { revoked: id };
  },
});

/** @param {World} w */
const learnMethods = (w) => ({
  learn: async () => ({ suggestions: w.suggestions, dismissed: w.dismissed, approvals: w.items.filter((a) => a.kind === 'learned').map(w.stamp), held_back: HELD_BACK }),
  async learnEvidence(/** @type {string} */ id) {
    const s = w.suggestions.find((x) => x.id === id);
    if (!s) throw new ApiError(404, 'not_found', 'No such suggestion.');
    const { events, perDay } = evidenceOf(s, w.audit, w.now());
    const after = approval({ id: 'preview', kind: 'learned', scope: { kind: 'project', value: s.project }, shape: s.shape, created: iso(w.now()), expires: iso(w.now() + s.suggested_lifetime_seconds * 1000), active: true, suggestion: s.id });
    return { suggestion: s, per_day: perDay, events, approval_after: w.stamp(after), probation: { state: 'pending', runs: 20, message: 'Watched for 7 days or 20 calls. A call outside this shape, in a tainted session or next to a deny suspends it.' } };
  },
  async applySuggestion(/** @type {string} */ id) {
    const s = w.suggestions.find((x) => x.id === id);
    if (!s) throw new ApiError(404, 'not_found', 'No such suggestion.');
    w.suggestions = w.suggestions.filter((x) => x.id !== id);
    const made = approval({ id: `l-00${w.nextId++}`, kind: 'learned', scope: { kind: 'project', value: s.project }, shape: s.shape, created: iso(w.now()), expires: iso(w.now() + s.suggested_lifetime_seconds * 1000), active: true, suggestion: id });
    w.items = [made, ...w.items];
    return { approval: w.stamp(made), grace_expires: null };
  },
  async dismissSuggestion(/** @type {string} */ id, /** @type {number} */ forDays) {
    const s = w.suggestions.find((x) => x.id === id);
    if (!s) throw new ApiError(404, 'not_found', 'No such suggestion.');
    w.suggestions = w.suggestions.filter((x) => x.id !== id);
    w.dismissed.push({ id, rule: s.rule, shape: s.shape, project: s.project, at: iso(w.now()), until: iso(w.now() + forDays * DAY), active: true });
    return { suggestions: w.suggestions, dismissed: w.dismissed, approvals: [], held_back: HELD_BACK };
  },
});

/** @param {World} w */
const policyMethods = (w) => ({
  rules: async () => ({ rules: RULES.map((r) => wireRule(r, requestLang(new URLSearchParams()))), packs: [...new Set(RULES.map((r) => r.id.split('.')[0]))].map((name) => ({ name, source: 'builtin', rules: RULES.filter((r) => r.id.startsWith(`${name}.`)).length })), policy: { path: '~/.config/zaslon/policy.yml', exists: true, hash: hashOf(w.policy), pinned: true } }),
  async ruleDetail(/** @type {string} */ id) {
    const r = RULES.find((x) => x.id === id);
    if (!r) throw new ApiError(404, 'not_found', 'No such rule.');
    return wireRuleDetail(r, requestLang(new URLSearchParams()));
  },
  policy: async () => ({ path: '~/.config/zaslon/policy.yml', text: w.policy, hash: hashOf(w.policy), pinned: true, exists: true }),
  validateRule: async (/** @type {string} */ text) => validatePolicy(text),
  async tryRule(/** @type {{ text: string, command: string, taint?: string }} */ { text, command, taint }) {
    const cur = evaluate(command);
    const j = judge(text, command, cur.rule, taint);
    return { verdict: j.verdict, rule: j.rule, reason: j.reason, message: j.reason, current_verdict: cur.rule.verdict, current_rule: cur.rule.id, changed: j.verdict !== cur.rule.verdict };
  },
  replayDiff: async (/** @type {{ text: string, since_days?: number }} */ { text, since_days: days = 14 }) => replayOf(text, days, w.audit, w.now()),
  async savePolicy(/** @type {{ text: string, base_hash: string }} */ { text, base_hash: base }) {
    if (w.failSave || base !== hashOf(w.policy)) throw new ApiError(409, 'conflict', 'The file changed on disk since you opened it.');
    const v = validatePolicy(text);
    if (!v.ok) throw new ApiError(400, 'invalid', v.errors[0].message);
    w.policy = text;
    return { hash: hashOf(text), backup: `policy-versions/user.${iso(w.now()).replace(/[-:]/g, '').slice(0, 13)}Z.yml`, repinned: true, grace_expires: null };
  },
  draftRule: async (/** @type {string} */ description) => draftFromText(description, DRAFT_EXAMPLES),
  async ruleFromEvent(/** @type {{ event: string, verdict?: string, scope?: string, width?: string }} */ body) {
    const e = w.audit.entries.find((x) => x.id === body.event);
    if (!e) throw new ApiError(404, 'not_found', 'No such event.');
    return fakeRuleFromEvent(e, body, w.policy, requestLang(new URLSearchParams()));
  },
});

const PROJECT_COLUMNS = ['project', 'calls', 'allow', 'ask', 'deny', 'sessions', 'first_seen', 'last_seen'];

/** @param {readonly Record<string, any>[]} calls The rows of the `calls` view. @returns {Record<string, any>[]} The rows of the `projects` view, like the server derives them. */
function projectRows(calls) {
  /** @type {Map<string, Record<string, any>[]>} */
  const by = new Map();
  for (const c of calls) if (c.project) by.set(c.project, [...(by.get(c.project) ?? []), c]);
  const count = (/** @type {Record<string, any>[]} */ rows, /** @type {string} */ v) => rows.filter((r) => r.verdict === v).length;
  return [...by].map(([project, rows]) => ({ project, calls: rows.length, allow: count(rows, 'allow'), ask: count(rows, 'ask'), deny: count(rows, 'deny'), sessions: new Set(rows.map((r) => r.session)).size, first_seen: rows.reduce((m, r) => (r.ts < m ? r.ts : m), rows[0].ts), last_seen: rows.reduce((m, r) => (r.ts > m ? r.ts : m), rows[0].ts) }));
}

/** @param {World} w */
function systemMethods(w) {
  // The columns of the server's `calls` view (internal/uidata schema), so a query that runs here runs there.
  const calls = w.audit.entries.map((e, seq) => ({ seq, ts: iso(e.ts), day: iso(e.ts).slice(0, 10), session: e.session, tool: e.tool, verdict: e.verdict, rule: e.rule, monitored: e.monitored ? 1 : 0, reason: e.by, shape: e.cmd, preview: e.cmd, project: e.project, host: e.agent, tainted: e.tainted ? 1 : 0, approval: e.approvalId ?? e.releaseId ?? '', tool_use: `tu-${e.id}` }));
  const views = {
    calls: { description: 'every call, from audit.jsonl', columns: Object.keys(calls[0]), rows: calls },
    projects: { description: 'one row per project: calls, verdicts and sessions', columns: PROJECT_COLUMNS, rows: projectRows(calls) },
    rules: { description: 'embedded, user and project rules', columns: ['id', 'pack', 'layer', 'verdict', 'hits_30d'], rows: RULES.map((r) => ({ id: r.id, pack: r.id.split('.')[0], layer: r.layer, verdict: r.verdict, hits_30d: r.hits })) },
    approvals: { description: 'typed, learned and release approvals', columns: ['id', 'kind', 'shape', 'created', 'expires'], rows: w.items.map((a) => ({ id: a.id, kind: a.kind, shape: a.shape, created: Date.parse(a.created), expires: Date.parse(a.expires) })) },
  };
  return {
    queryViews: async () => ({ views: viewsOf(views), max_rows: MAX_ROWS, timeout_ms: TIMEOUT_MS }),
    async query(/** @type {string} */ sql) {
      const t0 = w.now();
      try {
        return { ...runSql(sql, views, { maxRows: MAX_ROWS, now: w.now() }), elapsed_ms: Math.max(1, w.now() - t0) };
      } catch (e) {
        throw new ApiError(400, 'invalid', e instanceof Error ? e.message : 'Query failed');
      }
    },
    health: async () => {
      // The checks are worded in the language of the page, like the real server words the doctor.
      const checks = wireChecks(requestLang(new URLSearchParams()));
      const count = (/** @type {string} */ status) => checks.filter((c) => c.status === status).length;
      return { checks, summary: { ok: count('ok'), warn: count('warn'), fail: count('fail') }, latency: { samples: 4821, p50_ms: 3.4, p95_ms: 8.9 }, version: FAKE_VERSION, zaslon_version: FAKE_VERSION, index: { state: 'stale', entries: calls.length, indexed_until: null, chain_ok: true, message: '14 entries behind' }, chain: { ok: true, entries: calls.length, problem: '' } };
    },
    async logTail(/** @type {string} */ level, /** @type {number} */ lines) {
      const order = ['debug', 'info', 'warn', 'error'];
      return { lines: makeLog(w.now()).filter((l) => order.indexOf(l.level) >= order.indexOf(level)).slice(-lines), path: 'zaslon.log' };
    },
    settings: async () => w.settings,
    async saveSettings(/** @type {any} */ body) {
      if (w.failSave) throw new ApiError(409, 'conflict', 'The settings changed on disk since you opened them.');
      w.settings = { ...w.settings, ...body, theme: { ...w.settings.theme, ...body.theme } };
      return w.settings;
    },
    async uploadLogo(/** @type {File} */ file) {
      if (file.size > MAX_LOGO) throw new ApiError(413, 'too_large', `${Math.round(file.size / 1024)} KiB is over the 256 KiB cap.`);
      if (!/^image\/(svg\+xml|png)$/.test(file.type)) throw new ApiError(400, 'invalid', 'Only SVG or PNG.');
      const text = await file.text();
      if (file.type.includes('svg') && /<script|\son\w+=|href=["']?https?:/i.test(text)) throw new ApiError(400, 'invalid', 'The SVG has scripts or outside references; they were not accepted.');
      w.settings = { ...w.settings, logo: { present: true, name: file.name } };
      return { dataUrl: `data:${file.type};utf8,${encodeURIComponent(text)}`, note: 'Accepted. The server serves it as an image only.' };
    },
  };
}

/** @param {FakeAdminOptions} [options] @returns {import('./admin.js').AdminApi} */
export function createFakeAdminApi({ failSave = false, failTest = '' } = {}) {
  const w = createWorld(failSave);
  const notify = createNotifyWorld(w.now());
  const trust = createTrustWorld(w.now());
  const grants = createGrantWorld(w.now());
  return { ...trustMethods(trust, { now: w.now }), ...grantMethods(grants, { now: w.now }), ...approvalMethods(w), ...learnMethods(w), ...policyMethods(w), ...systemMethods(w), ...notifyMethods(notify, { now: w.now, failSave, failTest }) };
}
