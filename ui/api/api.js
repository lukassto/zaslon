/**
 * The one client module for the dashboard server. Pages and the app only know the `Api` interface below. It speaks the
 * JSON API of the contract (`ui/contract/api.v1.schema.json`) over `fetch`; the fake server in `fake-server.js` answers
 * the same routes, so the pages run on either. Routes live in `ROUTES`: a change of the server's paths is a change here.
 */
import { DECISION_EVENT, countMap, entryOf, errorText, evaluationOf, needOf, releaseOf, runningRelease, searchGroupOf, sessionOf } from './contract.js';
import { composeExplain, composeLanes, composePalette } from './compose.js';

/** @typedef {import('./types.js').Entry} Entry */
/** @typedef {import('./types.js').AuditQuery} AuditQuery */

/** @typedef {{ type: 'entry', entry: Entry } | { type: 'status', index: import('./types.js').WireIndex }} ServerEvent */

/**
 * @typedef {object} Api
 * @property {() => Promise<import('./types.js').SessionInfo>} session
 * @property {(enabled: boolean) => Promise<import('./types.js').SessionInfo>} setChanges Arms or disarms the session. Not a write itself.
 * @property {() => Promise<import('./types.js').Health>} health
 * @property {(days: number) => Promise<import('./types.js').Overview>} overview
 * @property {() => Promise<readonly import('./types.js').WireApproval[]>} approvals Typed and learned approvals and releases.
 * @property {() => Promise<readonly import('./types.js').Need[]>} needs
 * @property {(need: import('./types.js').Need, decision: 'approve' | 'dismiss') => Promise<import('./types.js').WriteResult>} decideNeed
 * @property {(query: AuditQuery) => Promise<import('./types.js').AuditResult>} audit Decisions only; the facets come from the server.
 * @property {(subject: string | Entry) => Promise<import('./types.js').Explanation | null>} explain An entry that the log does not hold is explained from a dry run.
 * @property {(cmd: string) => Promise<import('./types.js').Evaluation>} evaluate Dry run: no audit entry is written.
 * @property {() => Promise<readonly import('./types.js').Session[]>} sessions The newest sessions in one go, for the lanes and the palette.
 * @property {(page?: { cursor?: string, limit?: number, signal?: AbortSignal, project?: string }) => Promise<import('./types.js').SessionPage>} sessionsPage One page of the session list over the server's cursor; `project` keeps the sessions with a call in that project.
 * @property {(id: string) => Promise<import('./types.js').SessionDetail | null>} sessionDetail
 * @property {(rangeMs: number) => Promise<readonly import('./types.js').LaneSession[]>} lanes
 * @property {(q: string, group: 'rule' | 'session', page?: { cursor?: string, project?: string }) => Promise<import('./types.js').SearchResult>} search One page of search groups; `next` is the cursor of the following page. `project` narrows the calls of the groups.
 * @property {(query: AuditQuery, format: 'csv' | 'jsonl' | 'bundle') => Promise<import('./types.js').ExportFile>} exportAudit Every row the filters select, not only the loaded ones, up to the server's cap.
 * @property {() => Promise<import('./types.js').PaletteData>} paletteData
 * @property {(onEvent: (event: ServerEvent) => void) => () => void} watch Live decisions and index changes; the return value stops listening.
 */

const V1 = '/api/v1';
/** Paths of the server, one table. `{name}` parts are filled from the call. */
export const ROUTES = Object.freeze({
  session: `${V1}/session`,
  changes: `${V1}/session/changes`,
  health: `${V1}/health`,
  overview: `${V1}/overview`,
  approvals: `${V1}/approvals`,
  needs: `${V1}/needs-you`,
  later: `${V1}/needs-you/{id}/later`,
  activity: `${V1}/activity`,
  event: `${V1}/activity/{id}`,
  sessions: `${V1}/sessions`,
  export: `${V1}/activity/export`,
  search: `${V1}/search`,
  sessionDetail: `${V1}/sessions/{id}`,
  learn: `${V1}/learn`,
  learnApply: `${V1}/learn/{id}/apply`,
  learnDismiss: `${V1}/learn/{id}/dismiss`,
  learnEvidence: `${V1}/learn/{id}/evidence`,
  rules: `${V1}/rules`,
  rule: `${V1}/rules/{id}`,
  rulesTry: `${V1}/rules/try`,
  rulesPolicy: `${V1}/rules/policy`,
  rulesValidate: `${V1}/rules/validate`,
  rulesReplay: `${V1}/rules/replay-diff`,
  rulesDraft: `${V1}/rules/draft`,
  rulesFromEvent: `${V1}/rules/from-event`,
  releases: `${V1}/releases`,
  approval: `${V1}/approvals/{id}`,
  queryViews: `${V1}/query/views`,
  query: `${V1}/query`,
  healthLog: `${V1}/health/log`,
  settings: `${V1}/settings`,
  settingsLogo: `${V1}/settings/logo`,
  notify: `${V1}/notify`,
  notifyTest: `${V1}/notify/test`,
  trustedHosts: `${V1}/trusted-hosts`,
  trustedHostsCheck: `${V1}/trusted-hosts/check`,
  trustedHostsRemove: `${V1}/trusted-hosts/remove`,
  trustedHostsNote: `${V1}/trusted-hosts/note`,
  grants: `${V1}/grants`,
  grantsCheck: `${V1}/grants/check`,
  grantsExtend: `${V1}/grants/extend`,
  grantsRevoke: `${V1}/grants/revoke`,
  taint: `${V1}/taint`,
  sessionRelease: `${V1}/sessions/{id}/release`,
  events: `${V1}/events`,
});

/** Header that carries the anti-forgery token on every write; the token is in a `meta` tag of the page. */
/** The session key, sent on every API request: the cookie alone is not enough (see api/session-key.js). */
export const CSRF_HEADER = 'X-Zaslon-CSRF';
/** The same key for the live feed, because an EventSource cannot set a header. */
export const KEY_PARAM = 'csrf';
const NOT_A_DECISION_HOURS = 168;
/** Groups per page of a search. */
const SEARCH_GROUPS = 8;

/**
 * @param {string} template
 * @param {Record<string, string>} values
 * @returns {string}
 */
export function fill(template, values) {
  return template.replace(/\{(\w+)\}/g, (_, name) => encodeURIComponent(values[name] ?? ''));
}

/**
 * Query string of an activity request. Decisions only unless the caller names another event kind.
 * @param {AuditQuery} q
 * @param {number} now
 * @returns {string} Without the leading `?`.
 */
export function activityParams(q, now) {
  const p = new URLSearchParams({ event: DECISION_EVENT });
  p.set('since', new Date(now - q.rangeMs).toISOString());
  if (q.q) p.set('q', q.q);
  if (q.limit) p.set('limit', String(q.limit));
  if (q.cursor) p.set('cursor', q.cursor);
  for (const [facet, values] of Object.entries(q.filters ?? {})) if (values.length) p.set(facet, values[0]);
  return p.toString();
}

/**
 * Query string of an export: the filters of the list, without a page.
 * @param {AuditQuery} q
 * @param {string} format
 * @param {number} now
 * @returns {string} Without the leading `?`.
 */
export function exportParams(q, format, now) {
  const p = new URLSearchParams(activityParams({ ...q, limit: undefined, cursor: undefined }, now));
  p.set('format', format);
  return p.toString();
}

/**
 * @param {'csv' | 'jsonl' | 'bundle'} format
 * @param {number} at Now, in milliseconds.
 * @returns {string} The file name with the day of the export in this computer's time, so two exports of different days do not overwrite each other.
 */
export function exportName(format, at) {
  const d = new Date(at);
  const day = [d.getFullYear(), d.getMonth() + 1, d.getDate()].map((n, i) => String(n).padStart(i ? 2 : 4, '0')).join('-');
  return format === 'bundle' ? `zaslon-audit-bundle-${day}.json` : `zaslon-activity-${day}.${format}`;
}

/** Headers of an export answer, named in `internal/uiserver/export.go`. */
const EXPORT_HEADERS = Object.freeze({ total: 'x-zaslon-export-total', rows: 'x-zaslon-export-rows', truncated: 'x-zaslon-export-truncated' });

/** Raised for a failed request; `message` is safe to show. */
export class ApiError extends Error {
  /**
   * @param {number} status
   * @param {string} code Code of the contract's Error definition.
   * @param {string} message
   * @param {string} [reason] The `details.reason` of the error, when the server names one, for a text of its own.
   */
  constructor(status, code, message, reason = '') {
    super(errorText(code, message));
    this.status = status;
    this.code = code;
    this.reason = reason;
  }
}

/**
 * @typedef {object} HttpOptions
 * @property {typeof fetch} fetch
 * @property {() => string} csrf The session key, also the anti-forgery token.
 * @property {() => number} now
 * @property {(url: string) => { addEventListener: (type: string, fn: (e: { data: string }) => void) => void, close: () => void }} [eventSource]
 * @property {string} [base]
 */

/** @param {Response} res A failed answer. @returns {Promise<ApiError>} The error of its body, with the reason when the server names one. */
async function failureOf(res) {
  const failure = await res.json().catch(() => ({}));
  return new ApiError(res.status, failure.error?.code ?? 'internal', failure.error?.message ?? '', failure.error?.details?.reason ?? '');
}

/**
 * JSON over fetch: the CSRF header on writes, the contract's error object turned into an `ApiError`.
 * @param {Pick<HttpOptions, 'fetch' | 'csrf' | 'base'>} o
 */
export function transport({ fetch: doFetch, csrf, base = '' }) {
  /** @param {string} method @param {unknown} body @param {{ raw?: BodyInit, signal?: AbortSignal }} extra `raw` is a file as it is, for an upload. */
  const request = (method, body, { raw, signal }) => ({
    signal,
    method,
    headers: { accept: 'application/json', [CSRF_HEADER]: csrf(), ...(body === undefined ? {} : { 'content-type': 'application/json' }) },
    body: raw ?? (body === undefined ? undefined : JSON.stringify(body)),
    credentials: /** @type {RequestCredentials} */ ('same-origin'),
  });
  /** @param {string} path @param {string} method @param {unknown} body @param {{ raw?: BodyInit, signal?: AbortSignal }} [extra] */
  async function call(path, method, body, extra = {}) {
    const res = await doFetch(base + path, request(method, body, extra));
    if (res.ok) return res.status === 204 ? null : res.json();
    throw await failureOf(res);
  }
  /** @param {string} path @returns {Promise<{ text: string, header: (name: string) => string }>} A file, not JSON: the body and the headers. */
  async function download(path) {
    const res = await doFetch(base + path, { ...request('GET', undefined, {}), headers: { [CSRF_HEADER]: csrf() } });
    if (!res.ok) {
      throw await failureOf(res);
    }
    return { text: await res.text(), header: (name) => res.headers.get(name) ?? '' };
  }
  return {
    download,
    get: (/** @type {string} */ path, /** @type {AbortSignal | undefined} */ signal = undefined) => call(path, 'GET', undefined, { signal }),
    post: (/** @type {string} */ path, /** @type {unknown} */ body = {}) => call(path, 'POST', body),
    put: (/** @type {string} */ path, /** @type {unknown} */ body) => call(path, 'PUT', body),
    del: (/** @type {string} */ path) => call(path, 'DELETE', undefined),
    upload: (/** @type {string} */ path, /** @type {BodyInit} */ file) => call(path, 'POST', undefined, { raw: file }),
  };
}

/** @param {unknown} e @returns {null} A 404 is an answer ("not there"), anything else is passed on. */
function missing(e) {
  if (e instanceof ApiError && e.status === 404) return null;
  throw e;
}

/** @param {unknown} e @returns {import('./types.js').WriteResult} */
function failed(e) {
  if (e instanceof ApiError) return { ok: false, error: e.message };
  throw e;
}

/**
 * @param {HttpOptions} options
 * @returns {Api}
 */
export function createHttpApi(options) {
  const { get, post, download } = transport(options);
  const { now, eventSource, base = '', csrf } = options;
  /** @type {() => Promise<import('./types.js').WireApproval[]>} */
  const approvals = async () => (await get(ROUTES.approvals)).items;
  const sessions = async () => (await get(`${ROUTES.sessions}?limit=100`)).items.map((/** @type {any} */ s) => sessionOf(s, now()));
  const run = { get, post, now, sessions, approvals };

  /** @type {Api} */
  const api = {
    session: () => get(ROUTES.session),
    setChanges: (enabled) => post(ROUTES.changes, { enabled }),
    health: () => get(ROUTES.health),
    overview: (days) => get(`${ROUTES.overview}?days=${days}`),
    approvals,
    needs: () => needsOf(run),
    decideNeed: (need, decision) => decide(run, need, decision),
    async audit(query) {
      const r = await get(`${ROUTES.activity}?${activityParams(query, now())}`, query.signal);
      /** @type {Record<string, Record<string, number>>} */
      const facets = {};
      for (const [facet, rows] of Object.entries(r.facets)) facets[facet] = countMap(rows);
      return { rows: r.items.map(entryOf), total: r.total, facets, next: r.next_cursor, index: r.index, series: r.series };
    },
    explain: (subject) => composeExplain(run, api, subject, missing),
    evaluate: async (cmd) => evaluationOf(await post(ROUTES.rulesTry, { text: cmd, command: cmd, tool: 'Bash' })),
    sessions,
    async sessionsPage({ cursor, limit, signal, project } = {}) {
      const p = new URLSearchParams();
      if (project) p.set('project', project);
      if (limit) p.set('limit', String(limit));
      if (cursor) p.set('cursor', cursor);
      const r = await get(`${ROUTES.sessions}?${p}`, signal);
      return { rows: r.items.map((/** @type {any} */ x) => sessionOf(x, now())), total: r.total, next: r.next_cursor };
    },
    sessionDetail: (id) => detailOf(run, id, missing),
    lanes: (rangeMs) => composeLanes(run, rangeMs),
    async search(q, group, { cursor, project } = {}) {
      const p = new URLSearchParams({ q, group, limit: String(SEARCH_GROUPS) });
      if (project) p.set('project', project);
      if (cursor) p.set('cursor', cursor);
      const r = await get(`${ROUTES.search}?${p}`);
      return { rules: r.rules, groups: r.groups.map((/** @type {any} */ g) => searchGroupOf(g, now())), next: r.next_cursor, total: r.total_groups };
    },
    async exportAudit(query, format) {
      const { text, header } = await download(`${ROUTES.export}?${exportParams(query, format, now())}`);
      return { text, filename: exportName(format, now()), total: Number(header(EXPORT_HEADERS.total)), rows: Number(header(EXPORT_HEADERS.rows)), truncated: header(EXPORT_HEADERS.truncated) === 'true' };
    },
    paletteData: () => composePalette(run),
    watch(onEvent) {
      const source = eventSource?.(`${base}${ROUTES.events}?${KEY_PARAM}=${encodeURIComponent(csrf())}`);
      source?.addEventListener('audit', (e) => onEvent({ type: 'entry', entry: entryOf(JSON.parse(e.data).event) }));
      source?.addEventListener('status', (e) => onEvent({ type: 'status', index: JSON.parse(e.data).index }));
      return () => source?.close();
    },
  };
  return api;
}

/** @param {import('./compose.js').Run} run @returns {Promise<import('./types.js').Need[]>} */
async function needsOf({ get }) {
  const { items } = await get(ROUTES.needs);
  return items.map((/** @type {import('./types.js').WireNeed} */ n) => needOf(n));
}

/**
 * Approve and dismiss of a learn suggestion are the contract's apply and dismiss; for every other card a dismissal
 * hides it for the longest time the server allows, and approving is done on the page the card opens.
 * @param {import('./compose.js').Run} run
 * @param {import('./types.js').Need} need
 * @param {'approve' | 'dismiss'} decision
 * @returns {Promise<import('./types.js').WriteResult>}
 */
async function decide({ post }, need, decision) {
  try {
    if (need.kind === 'learn_suggestion' || need.kind === 'tool_classification') {
      const r = decision === 'approve' ? await post(fill(ROUTES.learnApply, { id: need.ref.id })) : await post(fill(ROUTES.learnDismiss, { id: need.ref.id }), { for_days: 0 });
      return { ok: true, graceExpires: r.grace_expires ?? null };
    }
    if (decision === 'approve') return { ok: false, error: 'This card is decided on its own page. Use Open.' };
    await post(fill(ROUTES.later, { id: need.id }), { hours: NOT_A_DECISION_HOURS });
    return { ok: true };
  } catch (e) {
    return failed(e);
  }
}

/**
 * @param {import('./compose.js').Run} run
 * @param {string} id
 * @param {(e: unknown) => null} onMissing
 * @returns {Promise<import('./types.js').SessionDetail | null>}
 */
async function detailOf({ get, approvals, now }, id, onMissing) {
  const [d, all] = await Promise.all([get(fill(ROUTES.sessionDetail, { id })).catch(onMissing), approvals()]);
  if (!d) return null;
  const session = sessionOf(d.session, now());
  const mine = all.find((a) => runningRelease(a) && (a.release?.session === id || session.projects.includes(a.release?.dir ?? '\u0000')));
  return { session, release: mine ? releaseOf(mine) : null, recent: d.events.filter((/** @type {any} */ e) => e.event === DECISION_EVENT).slice(0, 8).map(entryOf), tools: d.lanes, truncated: d.truncated };
}
