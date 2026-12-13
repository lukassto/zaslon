import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createAdminHttpApi } from '../api/admin.js';
import { ApiError, CSRF_HEADER, ROUTES } from '../api/api.js';
import { createFakeAdminApi } from '../api/fake-admin.js';
import { fakeClock, installDom } from './helpers/dom.mjs';

/** A fetch that records requests and answers with the given status and JSON. */
function recorder(status = 200, body = {}) {
  /** @type {{ url: string, init: any }[]} */
  const calls = [];
  const fetch = async (/** @type {string} */ url, /** @type {any} */ init) => {
    calls.push({ url, init });
    return { ok: status < 400, status, json: async () => (status < 400 ? body : { error: { code: 'denied', message: 'refused' } }), text: async () => 'refused' };
  };
  return { calls, fetch: /** @type {any} */ (fetch) };
}

test('the HTTP client sends each call to its route; writes carry the anti-forgery header, reads do not', async () => {
  const r = recorder();
  const api = createAdminHttpApi({ fetch: r.fetch, csrf: () => 'tok' });
  await api.approvals(true);
  await api.revoke('a b');
  await api.createRelease({ dir: '~/x', for_seconds: 3600, subagents: false });
  await api.savePolicy({ text: 't', base_hash: 'h' });
  await api.dismissSuggestion('ln-1', 0);
  await api.logTail('warn', 40);
  const seen = r.calls.map((c) => `${c.init.method} ${c.url}`);
  assert.deepEqual(seen, ['GET /api/v1/approvals?all=1', 'DELETE /api/v1/approvals/a%20b', 'POST /api/v1/releases', 'PUT /api/v1/rules/policy', 'POST /api/v1/learn/ln-1/dismiss', 'GET /api/v1/health/log?level=warn&lines=40']);
  assert.equal(r.calls[0].init.headers[CSRF_HEADER], undefined);
  assert.equal(r.calls[1].init.headers[CSRF_HEADER], 'tok');
  assert.deepEqual(JSON.parse(r.calls[4].init.body), { for_days: 0 });
  assert.ok(Object.values(ROUTES).every((p) => p.startsWith('/api/v1/')));
});

test('a refused request becomes an ApiError with the status; drafting says when the server has no analyst agent', async () => {
  const api = createAdminHttpApi({ fetch: recorder(403).fetch, csrf: () => '' });
  await assert.rejects(api.revoke('x'), (e) => e instanceof ApiError && e.status === 403 && e.message === 'refused');
  const draft = createAdminHttpApi({ fetch: recorder(200, { available: false, message: '' }).fetch, csrf: () => '' });
  await assert.rejects(draft.draftRule('x'), /analyst agent/);
});

test('the fake follows the same contract: shapes, errors and the write rules', async () => {
  const dom = installDom();
  const clock = fakeClock();
  try {
    const api = createFakeAdminApi();
    const { items } = await api.approvals();
    assert.ok(items.every((a) => a.in_force && typeof a.seconds_left === 'number' && a.scope.kind));
    await assert.rejects(api.createRelease({ for_seconds: 60, subagents: false }), (e) => e.status === 400);
    await assert.rejects(api.revoke('nope'), (e) => e.status === 404);
    const policy = await api.policy();
    await assert.rejects(api.savePolicy({ text: policy.text, base_hash: 'stale' }), (e) => e.status === 409);
    assert.equal((await api.savePolicy({ text: policy.text, base_hash: policy.hash })).repinned, true);
    await assert.rejects(api.query('DELETE FROM calls'), (e) => e.status === 400);
    const views = await api.queryViews();
    assert.ok(views.max_rows > 0 && views.views.every((v) => v.columns.every((c) => c.name && c.type)));
    await assert.rejects(api.uploadLogo({ size: 999999, type: 'image/png', name: 'x.png', text: async () => '' }), (e) => e.status === 413);
    await assert.rejects(api.uploadLogo({ size: 10, type: 'image/svg+xml', name: 'x.svg', text: async () => '<svg onload="x()"/>' }), (e) => e.status === 400);
  } finally {
    clock.restore();
    dom.restore();
  }
});
