/**
 * The one client module for the dashboard server. Pages and the app shell only know the `Api` interface below:
 * the fake in `fake.js` and the HTTP client here both implement it, and `test/api-contract.test.mjs` holds both to
 * the same behaviour. Routes live in `ROUTES`, so a change of the server's paths is a change in this file only.
 */

/** @typedef {import('./types.js').Entry} Entry */
/** @typedef {import('./types.js').AuditQuery} AuditQuery */

/**
 * @typedef {{ type: 'entry', entry: Entry } | { type: 'needs' } | { type: 'status' }} ServerEvent
 */

/**
 * @typedef {object} Api
 * @property {() => Promise<import('./types.js').Status>} status
 * @property {() => Promise<import('./types.js').Overview>} overview
 * @property {() => Promise<readonly import('./types.js').Need[]>} needs
 * @property {(id: string, decision: 'approve' | 'dismiss') => Promise<import('./types.js').WriteResult>} decideNeed
 * @property {(query: AuditQuery) => Promise<import('./types.js').AuditResult>} audit
 * @property {(query: AuditQuery) => string} auditExportUrl A download address for the rows that match, never a data fetch.
 * @property {(id: string) => Promise<import('./types.js').Explanation | null>} explain
 * @property {(cmd: string) => Promise<import('./types.js').Evaluation>} evaluate Dry run: no audit entry is written.
 * @property {() => Promise<readonly import('./types.js').Session[]>} sessions
 * @property {(id: string) => Promise<import('./types.js').SessionDetail | null>} sessionDetail
 * @property {(rangeMs: number) => Promise<readonly import('./types.js').LaneSession[]>} lanes
 * @property {(q: string, group: 'rule' | 'session') => Promise<import('./types.js').SearchResult>} search
 * @property {() => Promise<import('./types.js').PaletteData>} paletteData
 * @property {(code?: string) => Promise<import('./types.js').WriteResult & { graceMs: number }>} enableChanges
 * @property {() => Promise<void>} disableChanges
 * @property {(code?: string) => Promise<import('./types.js').WriteResult & { graceMs: number }>} confirmWrite Checks the possession factor for one write.
 * @property {() => Promise<void>} endGrace
 * @property {(onEvent: (event: ServerEvent) => void) => () => void} watch Server events; the return value stops listening.
 */

/** Paths of the server, one table. `{name}` parts are filled from the call. */
export const ROUTES = Object.freeze({
  status: '/api/status',
  overview: '/api/overview',
  needs: '/api/needs',
  decideNeed: '/api/needs/{id}/{decision}',
  audit: '/api/audit',
  auditExport: '/api/audit/export',
  explain: '/api/entries/{id}/explain',
  evaluate: '/api/evaluate',
  sessions: '/api/sessions',
  sessionDetail: '/api/sessions/{id}',
  lanes: '/api/lanes',
  search: '/api/search',
  palette: '/api/palette',
  enable: '/api/changes/enable',
  disable: '/api/changes/disable',
  confirm: '/api/changes/confirm',
  endGrace: '/api/changes/end-grace',
  events: '/api/events',
});

/** Header that carries the anti-forgery token on every write. */
export const CSRF_HEADER = 'X-Zaslon-Csrf';

/**
 * @param {string} template
 * @param {Record<string, string>} values
 * @returns {string}
 */
export function fill(template, values) {
  return template.replace(/\{(\w+)\}/g, (_, name) => encodeURIComponent(values[name] ?? ''));
}

/**
 * @param {AuditQuery} query
 * @returns {string} Query string without the leading `?`.
 */
export function auditParams(query) {
  const p = new URLSearchParams();
  p.set('range_ms', String(query.rangeMs));
  if (query.q) p.set('q', query.q);
  if (query.limit) p.set('limit', String(query.limit));
  for (const [facet, values] of Object.entries(query.filters ?? {})) for (const v of values) p.append(facet, v);
  return p.toString();
}

/** Raised for a non-2xx answer; `message` is safe to show. */
export class ApiError extends Error {
  /**
   * @param {number} status
   * @param {string} message
   */
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

/**
 * @typedef {object} HttpOptions
 * @property {typeof fetch} fetch
 * @property {() => string} csrf Current anti-forgery token.
 * @property {(url: string) => { addEventListener: (type: string, fn: (e: { data: string }) => void) => void, close: () => void }} [eventSource]
 * @property {string} [base]
 */

/**
 * @param {HttpOptions} options
 * @returns {Api}
 */
export function createHttpApi({ fetch: doFetch, csrf, eventSource, base = '' }) {
  /**
   * @param {string} path
   * @param {{ method?: string, body?: unknown }} [init]
   */
  async function call(path, { method = 'GET', body } = {}) {
    /** @type {Record<string, string>} */
    const headers = { accept: 'application/json' };
    if (method !== 'GET') headers[CSRF_HEADER] = csrf();
    if (body !== undefined) headers['content-type'] = 'application/json';
    const res = await doFetch(base + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body), credentials: 'same-origin' });
    if (!res.ok) throw new ApiError(res.status, (await res.text().catch(() => '')) || `HTTP ${res.status}`);
    return res.status === 204 ? null : res.json();
  }
  const get = (/** @type {string} */ path) => call(path);
  const post = (/** @type {string} */ path, /** @type {unknown} */ body = {}) => call(path, { method: 'POST', body });
  return {
    status: () => get(ROUTES.status),
    overview: () => get(ROUTES.overview),
    needs: () => get(ROUTES.needs),
    decideNeed: (id, decision) => post(fill(ROUTES.decideNeed, { id, decision })),
    audit: (query) => get(`${ROUTES.audit}?${auditParams(query)}`),
    auditExportUrl: (query) => `${base}${ROUTES.auditExport}?${auditParams(query)}`,
    explain: (id) => get(fill(ROUTES.explain, { id })).catch((e) => (e instanceof ApiError && e.status === 404 ? null : Promise.reject(e))),
    evaluate: (cmd) => post(ROUTES.evaluate, { cmd }),
    sessions: () => get(ROUTES.sessions),
    sessionDetail: (id) => get(fill(ROUTES.sessionDetail, { id })).catch((e) => (e instanceof ApiError && e.status === 404 ? null : Promise.reject(e))),
    lanes: (rangeMs) => get(`${ROUTES.lanes}?range_ms=${rangeMs}`),
    search: (q, group) => get(`${ROUTES.search}?${new URLSearchParams({ q, group })}`),
    paletteData: () => get(ROUTES.palette),
    enableChanges: (code) => post(ROUTES.enable, { code }),
    disableChanges: async () => {
      await post(ROUTES.disable);
    },
    confirmWrite: (code) => post(ROUTES.confirm, { code }),
    endGrace: async () => {
      await post(ROUTES.endGrace);
    },
    watch(onEvent) {
      const source = eventSource?.(base + ROUTES.events);
      source?.addEventListener('message', (e) => onEvent(JSON.parse(e.data)));
      return () => source?.close();
    },
  };
}
