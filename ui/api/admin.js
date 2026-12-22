/**
 * The admin pages' view of the dashboard server: approvals, learn, rules, query, health and settings.
 * Shapes follow `contract/api.v1.schema.json`; the fake in `fake-admin.js` and the HTTP client here both implement
 * `AdminApi`, and `test/admin-api.test.mjs` holds both to the same behaviour.
 */
import { ApiError, ROUTES, fill, transport } from './api.js';

/** @typedef {any} Json Server answers are plain JSON documents; the page code reads the fields the contract names. */

/**
 * @typedef {object} AdminApi
 * @property {(all?: boolean) => Promise<{ items: Json[], history: Json[] }>} approvals
 * @property {(body: { dir?: string, session?: string, for_seconds: number, subagents: boolean }) => Promise<Json>} createRelease
 * @property {(id: string) => Promise<{ revoked: string }>} revoke
 * @property {() => Promise<Json>} learn
 * @property {(id: string) => Promise<Json>} learnEvidence
 * @property {(id: string) => Promise<Json>} applySuggestion
 * @property {(id: string, forDays: number) => Promise<Json>} dismissSuggestion
 * @property {() => Promise<Json>} rules
 * @property {(id: string) => Promise<Json>} ruleDetail One rule with its text, golden examples and hits.
 * @property {() => Promise<Json>} policy
 * @property {(text: string) => Promise<Json>} validateRule
 * @property {(body: { text: string, command: string, taint?: string }) => Promise<Json>} tryRule
 * @property {(body: { text: string, since_days?: number }) => Promise<Json>} replayDiff
 * @property {(body: { text: string, base_hash: string }) => Promise<Json>} savePolicy
 * @property {(body: { event: string, verdict?: string, scope?: string, width?: string }) => Promise<Json>} ruleFromEvent A draft rule for one recorded call. Text only, nothing is written.
 * @property {(description: string) => Promise<{ text: string, notes: string[] }>} draftRule Returns text only; it never saves anything.
 * @property {() => Promise<Json>} queryViews
 * @property {(sql: string) => Promise<Json>} query
 * @property {() => Promise<Json>} health
 * @property {(level: string, lines: number) => Promise<Json>} logTail
 * @property {() => Promise<Json>} settings
 * @property {(body: Json) => Promise<Json>} saveSettings
 * @property {(file: File) => Promise<{ dataUrl: string, note: string }>} uploadLogo
 * @property {() => Promise<Json>} notify The channels, routes and limits of notify.yml; a credential is a reference, never a secret.
 * @property {(body: Json) => Promise<Json>} saveNotify
 * @property {(channel: string, digest?: boolean) => Promise<{ ok: boolean, message: string }>} testNotify Sends the fixed test message, or the digest of this moment; `message` is the failure kind.
 * @property {() => Promise<Json>} trustedHosts The entries of `taint.trusted_hosts` with note, added time and last use.
 * @property {(pattern: string) => Promise<Json>} checkTrustedHost What the server says about a pattern, with the rules of the hook. Writes nothing.
 * @property {(body: { pattern: string, note: string, confirm: string }) => Promise<Json>} addTrustedHost
 * @property {(pattern: string) => Promise<Json>} removeTrustedHost
 * @property {(pattern: string, note: string) => Promise<Json>} saveTrustedHostNote
 * @property {() => Promise<Json>} grants The active and the expired grants with their limits.
 * @property {(body: GrantRequest) => Promise<Json>} checkGrant What the server says about a grant request, with the rules of the hook. Writes nothing.
 * @property {(body: GrantRequest & { confirm_forever: boolean, confirm: string }) => Promise<Json>} addGrant A forever grant needs `confirm_forever` (the first yes) and `confirm`, the folder typed again; the server asks both questions again.
 * @property {(id: string, addSeconds: number) => Promise<Json>} extendGrant
 * @property {(id: string) => Promise<Json>} revokeGrant
 * @property {() => Promise<Json>} taintedSessions Sessions whose taint state still exists, with the sources that caused it.
 * @property {(id: string, confirm: string) => Promise<{ released: string }>} releaseSession Deletes the taint state, like `zaslon taint clear --session`. No undo.
 */

/** @typedef {{ under: string, globs: string[], for_seconds: number, forever: boolean }} GrantRequest */

/** The server holds no model: it answers a draft request with `available: false`, and the page says so instead of failing silently. */
const NO_DRAFT = 'Drafting needs the analyst agent, which this server does not offer.';

/**
 * @param {Pick<import('./api.js').HttpOptions, 'fetch' | 'csrf' | 'base'>} options
 * @returns {AdminApi}
 */
export function createAdminHttpApi(options) {
  const { get, post, put, del, upload } = transport(options);
  return {
    approvals: (all = false) => get(`${ROUTES.approvals}${all ? '?all=1' : ''}`),
    createRelease: (body) => post(ROUTES.releases, body),
    revoke: (id) => del(fill(ROUTES.approval, { id })),
    learn: () => get(ROUTES.learn),
    learnEvidence: (id) => get(fill(ROUTES.learnEvidence, { id })),
    applySuggestion: (id) => post(fill(ROUTES.learnApply, { id })),
    dismissSuggestion: (id, forDays) => post(fill(ROUTES.learnDismiss, { id }), { for_days: forDays }),
    rules: () => get(ROUTES.rules),
    ruleDetail: (id) => get(fill(ROUTES.rule, { id })),
    policy: () => get(ROUTES.rulesPolicy),
    validateRule: (text) => post(ROUTES.rulesValidate, { text }),
    tryRule: (body) => post(ROUTES.rulesTry, body),
    replayDiff: (body) => post(ROUTES.rulesReplay, body),
    savePolicy: (body) => put(ROUTES.rulesPolicy, body),
    ruleFromEvent: (body) => post(ROUTES.rulesFromEvent, body),
    draftRule: async (description) => {
      const r = await post(ROUTES.rulesDraft, { text: description });
      if (!r.available) throw new ApiError(501, 'not_implemented', r.message || NO_DRAFT);
      return { text: r.message, notes: [] };
    },
    queryViews: () => get(ROUTES.queryViews),
    query: (sql) => post(ROUTES.query, { sql }),
    health: () => get(ROUTES.health),
    logTail: (level, lines) => get(`${ROUTES.healthLog}?${new URLSearchParams({ level, lines: String(lines) })}`),
    settings: () => get(ROUTES.settings),
    saveSettings: (body) => put(ROUTES.settings, body),
    uploadLogo: (file) => upload(ROUTES.settingsLogo, file),
    notify: () => get(ROUTES.notify),
    saveNotify: (body) => put(ROUTES.notify, body),
    testNotify: (channel, digest = false) => post(ROUTES.notifyTest, { channel, digest }),
    trustedHosts: () => get(ROUTES.trustedHosts),
    checkTrustedHost: (pattern) => post(ROUTES.trustedHostsCheck, { pattern }),
    addTrustedHost: (body) => post(ROUTES.trustedHosts, body),
    removeTrustedHost: (pattern) => post(ROUTES.trustedHostsRemove, { pattern }),
    saveTrustedHostNote: (pattern, note) => put(ROUTES.trustedHostsNote, { pattern, note }),
    grants: () => get(ROUTES.grants),
    checkGrant: (body) => post(ROUTES.grantsCheck, body),
    addGrant: (body) => post(ROUTES.grants, body),
    extendGrant: (id, addSeconds) => post(ROUTES.grantsExtend, { id, add_seconds: addSeconds }),
    revokeGrant: (id) => post(ROUTES.grantsRevoke, { id }),
    taintedSessions: () => get(ROUTES.taint),
    releaseSession: (id, confirm) => post(fill(ROUTES.sessionRelease, { id }), { confirm }),
  };
}
