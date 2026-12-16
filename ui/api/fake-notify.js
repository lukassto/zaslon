/**
 * The notification settings of the fake admin API. It keeps the rules of the server (internal/uiapp/notify.go and
 * internal/notify): a credential is a reference, a document that the guard would refuse is refused with the key path,
 * and a test goes only through a saved, enabled channel.
 */
import { ApiError } from './api.js';

const NAME = /^[A-Za-z0-9._-]{1,64}$/;
const TIME = /^([01]\d|2[0-3]):[0-5]\d$/;
const KINDS = Object.freeze(['ask_waiting', 'secret_redacted', 'release_expiring', 'approval_suspended']);
/** Kinds the quiet hours can name. The weekly digest has no route, each channel has its own schedule. */
const QUIET_KINDS = Object.freeze([...KINDS, 'weekly_digest']);
const WEEKDAYS = Object.freeze(['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun']);
const DIGEST_OFF = Object.freeze({ enabled: false, weekday: 'mon', hour: 8 });
const TYPES = Object.freeze([
  { type: 'webhook', required: ['url'], optional: ['token', 'allow_http'] },
  { type: 'slack', required: ['url'], optional: [] },
  { type: 'ntfy', required: ['server', 'topic'], optional: ['token', 'allow_http'] },
  { type: 'telegram', required: ['token', 'chat_id'], optional: [] },
  { type: 'command', required: ['command'], optional: [] },
]);
const BOUNDS = Object.freeze({ rate_max: { min: 1, max: 1000 }, min_wait_seconds: { min: 0, max: 3600 }, lead_seconds: { min: 60, max: 86400 }, timeout_ms: { min: 500, max: 30000 } });
const NO_CRED = Object.freeze({ kind: 'none', ref: '' });
/** Failure kinds that `zaslon notify test` can report. */
export const TEST_FAILURES = Object.freeze(['transient', 'rate_limited', 'forbidden', 'not_found', 'bad_request', 'ambiguous', 'credential']);

/** @param {Record<string, any>} fields @returns {any} */
const channel = (fields) => ({ digest: { ...DIGEST_OFF }, enabled: false, url: NO_CRED, token: NO_CRED, allow_http: false, server: '', topic: '', chat_id: '', command: '', ...fields });
/** @param {string} kind @param {Partial<{ to: string[], lead_seconds: number, min_wait_seconds: number }>} [rest] */
const route = (kind, rest = {}) => ({ kind, to: [], lead_seconds: 0, min_wait_seconds: 0, ...rest });
const clone = (/** @type {any} */ x) => JSON.parse(JSON.stringify(x));

/** @param {number} now */
export function createNotifyWorld(now) {
  return {
    version: 1, present: true,
    doc: {
      channels: [
        channel({ name: 'phone', type: 'ntfy', enabled: true, server: 'https://ntfy.example.org', topic: 'zaslon-7f3k', token: { kind: 'keychain', ref: 'phone' }, digest: { enabled: true, weekday: 'mon', hour: 8 } }),
        channel({ name: 'team', type: 'slack', url: { kind: 'file', ref: '~/.config/zaslon/slack.url' } }),
      ],
      routes: [route('ask_waiting', { to: ['phone'], min_wait_seconds: 60 }), route('secret_redacted', { to: ['phone'] }), route('release_expiring', { to: ['phone'], lead_seconds: 600 }), route('approval_suspended')],
      quiet: { enabled: true, from: '22:00', to: '07:00', allow: ['secret_redacted'] },
      rate_limit: { max: 10, per_seconds: 3600 }, dedupe_seconds: 600, timeout_ms: 5000,
    },
    last: /** @type {Record<string, { at: string, ok: boolean, reason: string }>} */ ({ phone: { at: new Date(now - 2 * 3600000).toISOString(), ok: true, reason: '' } }),
    paused: /** @type {Record<string, boolean>} */ ({}),
  };
}

/** @param {ReturnType<typeof createNotifyWorld>} w @param {number} now */
function view(w, now) {
  return {
    ...clone(w.doc), path: '~/.config/zaslon/notify.yml', present: w.present, problem: '', hash: `n${w.version}`,
    state: w.doc.channels.map((c) => ({ name: c.name, paused: Boolean(w.paused[c.name]), last: w.last[c.name] ?? { at: '', ok: false, reason: '' } })),
    kinds: [...QUIET_KINDS], weekdays: [...WEEKDAYS], types: clone(TYPES), bounds: clone(BOUNDS), queued: 0, last_flush: new Date(now - 3600000).toISOString(), dropped: 0, keychain_service: 'zaslon-notify',
  };
}

/** @param {string} path @param {string} message */
const refuse = (path, message) => new ApiError(400, 'bad_request', `notify.yml: ${path}: ${message}`);

/** @param {any} c the channel @param {string} name @param {'url' | 'token'} f */
function credProblem(c, name, f) {
  const r = c[f];
  if (r.kind === 'keychain' && !NAME.test(r.ref)) return refuse(`channels.${name}.${f}`, 'the keychain name may hold letters, digits, dot, dash and underscore only');
  if (r.kind === 'file' && !r.ref.startsWith('/') && !r.ref.startsWith('~/')) return refuse(`channels.${name}.${f}`, 'the file must be an absolute path or start with ~/');
  return null;
}

/** @param {any} c Throws for a digest day or hour that the guard would refuse. */
function checkDigest(c) {
  if (!WEEKDAYS.includes(c.digest.weekday)) throw refuse(`channels.${c.name}.digest.weekday`, 'must be mon, tue, wed, thu, fri, sat or sun');
  if (!Number.isInteger(c.digest.hour) || c.digest.hour < 0 || c.digest.hour > 23) throw refuse(`channels.${c.name}.digest.hour`, 'must be 0 to 23');
}

/** @param {any} c @param {Set<string>} names Throws for a channel the guard would refuse. */
function checkChannel(c, names) {
  if (!NAME.test(c.name) || names.has(c.name)) throw refuse(`channels.${c.name}`, 'the channel name may hold letters, digits, dot, dash and underscore only, once');
  names.add(c.name);
  const spec = TYPES.find((x) => x.type === c.type);
  if (!spec) throw refuse(`channels.${c.name}.type`, 'unknown type');
  const given = /** @type {Record<string, boolean>} */ ({ url: c.url.kind !== 'none', token: c.token.kind !== 'none', allow_http: c.allow_http, server: c.server !== '', topic: c.topic !== '', chat_id: c.chat_id !== '', command: c.command !== '' });
  const stray = Object.keys(given).find((f) => given[f] && !spec.required.includes(f) && !spec.optional.includes(f));
  if (stray) throw refuse(`channels.${c.name}.${stray}`, `is not a setting of a ${c.type} channel`);
  const lacking = spec.required.find((f) => !given[f]);
  if (lacking) throw refuse(`channels.${c.name}.${lacking}`, `is required for a ${c.type} channel`);
  const bad = credProblem(c, c.name, 'url') ?? credProblem(c, c.name, 'token');
  if (bad) throw bad;
  if (c.command && !c.command.startsWith('/')) throw refuse(`channels.${c.name}.command`, 'must be an absolute path');
  checkDigest(c);
}

/** @param {any} r @param {Set<string>} names */
function checkRoute(r, names) {
  if (r.to.some((/** @type {string} */ n) => !names.has(n))) throw refuse(`routes.${r.kind}.to`, 'names a channel that is not defined');
  if (r.min_wait_seconds && (r.kind !== 'ask_waiting' || r.min_wait_seconds > BOUNDS.min_wait_seconds.max)) throw refuse(`routes.${r.kind}.min_wait`, 'is outside the allowed range');
}

/** @param {any} doc Throws what the server would answer for a document the guard refuses. */
function validate(doc) {
  const names = new Set();
  for (const c of doc.channels) checkChannel(c, names);
  for (const r of doc.routes) checkRoute(r, names);
  checkLimits(doc);
}

/** @param {any} doc */
function checkLimits(doc) {
  const q = doc.quiet;
  if (q.enabled && !(TIME.test(q.from) && TIME.test(q.to))) throw refuse('quiet_hours', 'from and to must be HH:MM');
  if (doc.rate_limit.max < BOUNDS.rate_max.min || doc.rate_limit.max > BOUNDS.rate_max.max) throw refuse('rate_limit', 'max or per is outside the allowed range');
}

/**
 * @param {ReturnType<typeof createNotifyWorld>} w
 * @param {{ now: () => number, failSave: boolean, failTest: string }} o
 */
export const notifyMethods = (w, o) => ({
  notify: async () => view(w, o.now()),
  async saveNotify(/** @type {any} */ body) {
    if (o.failSave || body.base_hash !== `n${w.version}`) throw new ApiError(409, 'conflict', 'notify.yml changed on disk since you opened it.');
    const { base_hash: _base, ...doc } = body;
    validate(doc);
    w.doc = clone(doc);
    w.present = true;
    w.version += 1;
    return view(w, o.now());
  },
  async testNotify(/** @type {string} */ name, /** @type {boolean} */ _digest = false) {
    const c = w.doc.channels.find((x) => x.name === name);
    if (!c) throw new ApiError(404, 'not_found', 'No such saved channel.');
    if (!c.enabled) throw new ApiError(403, 'refused', 'The channel is off.');
    const ok = !o.failTest;
    w.last[name] = { at: new Date(o.now()).toISOString(), ok, reason: o.failTest };
    if (ok) w.paused[name] = false;
    else if (['forbidden', 'not_found', 'bad_request', 'credential'].includes(o.failTest)) w.paused[name] = true;
    return { ok, message: o.failTest };
  },
});
