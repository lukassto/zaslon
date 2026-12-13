// A fetch that answers like the dashboard server, backed by the fake API, so the HTTP client is held to the same contract.
import { ROUTES } from '../../api/api.js';

/** @param {string} template @param {string} path @returns {Record<string, string> | null} */
function match(template, path) {
  const names = [...template.matchAll(/\{(\w+)\}/g)].map((m) => m[1]);
  const m = new RegExp(`^${template.replace(/\{\w+\}/g, '([^/]+)')}$`).exec(path);
  return m ? Object.fromEntries(names.map((n, i) => [n, decodeURIComponent(m[i + 1])])) : null;
}

/** @param {URLSearchParams} p @returns {import('../../api/types.js').AuditQuery} */
function queryOf(p) {
  /** @type {Record<string, string[]>} */
  const filters = {};
  for (const [k, v] of p) if (!['range_ms', 'q', 'limit'].includes(k)) (filters[k] ??= []).push(v);
  return { rangeMs: Number(p.get('range_ms')), q: p.get('q') ?? undefined, limit: p.get('limit') ? Number(p.get('limit')) : undefined, filters };
}

/**
 * @param {import('../../api/api.js').Api} fake
 * @param {{ calls: { method: string, url: string, csrf: string | null }[] }} [log]
 * @returns {typeof fetch}
 */
export function httpFake(fake, log = { calls: [] }) {
  return /** @type {typeof fetch} */ (async (input, init) => {
    const url = new URL(String(input), 'http://127.0.0.1');
    const method = init?.method ?? 'GET';
    const headers = /** @type {Record<string, string>} */ (init?.headers ?? {});
    log.calls.push({ method, url: url.pathname + url.search, csrf: headers['X-Zaslon-Csrf'] ?? null });
    const body = init?.body ? JSON.parse(String(init.body)) : {};
    const p = url.pathname;
    const need = match(ROUTES.decideNeed, p);
    const entry = match(ROUTES.explain, p);
    const session = match(ROUTES.sessionDetail, p);
    /** @type {unknown} */
    let out;
    if (need) out = await fake.decideNeed(need.id, /** @type {'approve' | 'dismiss'} */ (need.decision));
    else if (entry) out = await fake.explain(entry.id);
    else if (session) out = await fake.sessionDetail(session.id);
    else if (p === ROUTES.status) out = await fake.status();
    else if (p === ROUTES.overview) out = await fake.overview();
    else if (p === ROUTES.needs) out = await fake.needs();
    else if (p === ROUTES.audit) out = await fake.audit(queryOf(url.searchParams));
    else if (p === ROUTES.evaluate) out = await fake.evaluate(body.cmd);
    else if (p === ROUTES.sessions) out = await fake.sessions();
    else if (p === ROUTES.lanes) out = await fake.lanes(Number(url.searchParams.get('range_ms')));
    else if (p === ROUTES.search) out = await fake.search(url.searchParams.get('q') ?? '', /** @type {'rule' | 'session'} */ (url.searchParams.get('group')));
    else if (p === ROUTES.palette) out = await fake.paletteData();
    else if (p === ROUTES.enable) out = await fake.enableChanges(body.code);
    else if (p === ROUTES.confirm) out = await fake.confirmWrite(body.code);
    else if (p === ROUTES.disable) out = (await fake.disableChanges(), null);
    else if (p === ROUTES.endGrace) out = (await fake.endGrace(), null);
    else return new Response('not found', { status: 404 });
    if (out === null && (entry || session)) return new Response('not found', { status: 404 });
    return out === null ? new Response(null, { status: 204 }) : new Response(JSON.stringify(out), { status: 200, headers: { 'content-type': 'application/json' } });
  });
}
