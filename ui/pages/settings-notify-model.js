/** The draft of the notification settings: copies, the flat view that counts and words changes, and the checks before a save. */
import { t } from '../lib/i18n.js';

export const CRED_FIELDS = Object.freeze(['url', 'token']);
export const TEXT_FIELDS = Object.freeze(['server', 'topic', 'chat_id', 'command']);
const TIME = /^([01]\d|2[0-3]):[0-5]\d$/;

/** @template T @param {T} x @returns {T} */
export const clone = (x) => JSON.parse(JSON.stringify(x));

/** @param {{ kind: string, ref: string }} c @returns {string} A reference, never a secret: it is shown in the confirmation. */
const credText = (c) => (c.kind === 'none' ? '' : `${c.kind}: ${c.ref}`);

/** @param {any} doc @returns {Record<string, string>} One entry per setting, named by its key path. */
export function flat(doc) {
  /** @type {Record<string, string>} */
  const out = {};
  for (const c of doc.channels) {
    out[`channels.${c.name}`] = c.type;
    out[`channels.${c.name}.enabled`] = String(c.enabled);
    out[`channels.${c.name}.allow_http`] = String(c.allow_http);
    for (const f of CRED_FIELDS) out[`channels.${c.name}.${f}`] = credText(c[f]);
    for (const f of TEXT_FIELDS) out[`channels.${c.name}.${f}`] = c[f];
    out[`channels.${c.name}.digest.enabled`] = String(c.digest.enabled);
    out[`channels.${c.name}.digest.weekday`] = c.digest.weekday;
    out[`channels.${c.name}.digest.hour`] = String(c.digest.hour);
  }
  for (const r of doc.routes) {
    out[`routes.${r.kind}.to`] = r.to.join(', ');
    out[`routes.${r.kind}.lead`] = String(r.lead_seconds);
    out[`routes.${r.kind}.min_wait`] = String(r.min_wait_seconds);
  }
  const q = doc.quiet;
  Object.assign(out, { 'quiet_hours.enabled': String(q.enabled), 'quiet_hours.from': q.from, 'quiet_hours.to': q.to, 'quiet_hours.allow': q.allow.join(', '), 'rate_limit.max': String(doc.rate_limit.max), 'rate_limit.per': String(doc.rate_limit.per_seconds), 'dedupe.window': String(doc.dedupe_seconds), timeout: String(doc.timeout_ms) });
  return out;
}

/** The fields that hold a secret: a confirmation says that they changed, never what they hold. */
const HIDDEN_KEY = /\.topic$/;

/** @param {string} key @param {string} value @returns {string} The value for a confirmation or a log line: the topic of an ntfy channel acts like a password, so it shows as dots. */
export const shown = (key, value) => (HIDDEN_KEY.test(key) && value ? '\u2022\u2022\u2022\u2022\u2022\u2022' : value);

/** @param {any} base @param {any} draft @returns {Record<string, { from: string, to: string }>} */
export function changes(base, draft) {
  const a = flat(base);
  const b = flat(draft);
  return Object.fromEntries([...new Set([...Object.keys(a), ...Object.keys(b)])].filter((k) => a[k] !== b[k]).map((k) => [k, { from: a[k] ?? '', to: b[k] ?? '' }]));
}

/** @param {any} draft @param {readonly { type: string, required: readonly string[] }[]} types @returns {string | null} The first thing that would make the server refuse, worded for a toast. */
export function problemOf(draft, types) {
  for (const c of draft.channels) {
    const need = types.find((x) => x.type === c.type)?.required ?? [];
    const missing = need.find((f) => (CRED_FIELDS.includes(f) ? c[f].kind === 'none' || !c[f].ref : !c[f]));
    if (missing) return t('settings.notify.problem.required', { channel: c.name, field: t(`settings.notify.field.${missing}.label`) });
    if (CRED_FIELDS.some((f) => c[f].kind !== 'none' && !c[f].ref)) return t('settings.notify.problem.reference', { channel: c.name });
  }
  const q = draft.quiet;
  if (q.enabled && !(TIME.test(q.from) && TIME.test(q.to))) return t('settings.notify.problem.time');
  return null;
}

/** @param {any} draft @param {string} name @returns {any} */
export const channelOf = (draft, name) => draft.channels.find((/** @type {any} */ c) => c.name === name);

/** The schedule a new channel starts with. It matches the defaults of the guard (internal/notify/data/notify.yml), and the digest is off. */
const DEFAULT_DIGEST = Object.freeze({ enabled: false, weekday: 'mon', hour: 8 });

/** @param {string} name @param {string} type @returns {any} A new channel is off, holds no credential and has no digest. */
export const newChannel = (name, type) => ({ name, type, enabled: false, url: { kind: 'none', ref: '' }, token: { kind: 'none', ref: '' }, allow_http: false, server: '', topic: '', chat_id: '', command: '', digest: { ...DEFAULT_DIGEST } });

/**
 * Removing a channel also takes it out of every route.
 * @param {any} draft @param {string} name
 * @returns {{ channel: any, index: number, routes: string[] } | null} What `restoreChannel` needs to put it back, or null when there is no such channel.
 */
export function removeChannel(draft, name) {
  const index = draft.channels.findIndex((/** @type {any} */ c) => c.name === name);
  if (index < 0) return null;
  const channel = draft.channels[index];
  const routes = draft.routes.filter((/** @type {any} */ r) => r.to.includes(name)).map((/** @type {any} */ r) => r.kind);
  draft.channels = draft.channels.filter((/** @type {any} */ c) => c.name !== name);
  for (const r of draft.routes) r.to = r.to.filter((/** @type {string} */ n) => n !== name);
  return { channel, index, routes };
}

/**
 * Puts a removed channel back where it was and into the routes it was in. Edits made in the meantime stay.
 * @param {any} draft @param {{ channel: any, index: number, routes: string[] }} removed
 */
export function restoreChannel(draft, { channel, index, routes }) {
  if (channelOf(draft, channel.name)) return;
  draft.channels.splice(Math.min(index, draft.channels.length), 0, channel);
  for (const r of draft.routes) if (routes.includes(r.kind) && !r.to.includes(channel.name)) r.to = [...r.to, channel.name];
}
