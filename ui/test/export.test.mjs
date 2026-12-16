import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { flush, makeContext, spyApi } from './helpers/app.mjs';
import { render as activity } from '../pages/activity.js';
import { createFakeServer } from '../api/fake-server.js';
import { ApiError, CSRF_HEADER, createHttpApi, exportParams } from '../api/api.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

const DAY = 86400000;

/** The client over the fake server, with every request recorded. */
function client() {
  const server = createFakeServer({ live: false });
  /** @type {string[]} */
  const urls = [];
  const api = createHttpApi({ fetch: async (input, init) => { urls.push(String(input)); return server.fetch(input, init); }, csrf: () => 'tok', now: () => clock.now(), eventSource: server.eventSource });
  void CSRF_HEADER;
  return { api, urls, server };
}

test('export: the request carries the filters and the range but no page, and names the format', () => {
  const q = exportParams({ rangeMs: DAY, q: 'git', filters: { verdict: ['ask'] }, cursor: '120', limit: 50 }, 'csv', Date.UTC(2026, 11, 10));
  const p = new URLSearchParams(q);
  assert.deepEqual([p.get('verdict'), p.get('q'), p.get('format'), p.get('event'), p.get('since')], ['ask', 'git', 'csv', 'pre', '2026-12-09T00:00:00.000Z']);
  assert.equal(p.has('cursor') || p.has('limit'), false);
});

test('export: the file holds every matching row, not only the loaded ones, and says how many', async () => {
  const { api, urls } = client();
  const page = await api.audit({ rangeMs: 14 * DAY, filters: { verdict: ['deny'] }, limit: 5 });
  const file = await api.exportAudit({ rangeMs: 14 * DAY, filters: { verdict: ['deny'] } }, 'jsonl');
  assert.ok(page.rows.length === 5 && page.total > 5);
  assert.deepEqual([file.rows, file.total, file.truncated, file.filename], [page.total, page.total, false, 'zaslon-activity.jsonl']);
  const lines = file.text.trim().split('\n');
  assert.equal(lines.length, page.total);
  assert.ok(lines.every((l) => JSON.parse(l).verdict === 'deny'));
  assert.match(urls.at(-1) ?? '', /\/api\/v1\/activity\/export\?.*format=jsonl/);
});

test('export: a selection past the cap says it was cut, with both counts', async () => {
  const { api } = client();
  const file = await api.exportAudit({ rangeMs: 14 * DAY }, 'csv');
  assert.equal(file.truncated, true);
  assert.ok(file.total > file.rows && file.rows > 0);
  assert.equal(file.text.trim().split('\n').length, file.rows + 1, 'a CSV header and one line per row');
  assert.match(file.text, /^id,time,session,tool,verdict,rule,preview\n/);
  assert.equal(file.filename, 'zaslon-activity.csv');
});

test('export: a refusal of the server reaches the caller as an error', async () => {
  const { api } = client();
  await assert.rejects(() => api.exportAudit({ rangeMs: DAY }, /** @type {any} */ ('xml')), /format is jsonl, csv or bundle|rejected|bad/i);
});

test('Activity page: the export buttons ask the server with the current filters and hand the file to the browser', async () => {
  const spy = spyApi();
  const ctx = makeContext({ api: spy.api });
  /** @type {{ name: string, text: string, mime: string }[]} */
  const saved = [];
  ctx.download = (name, text, mime) => void saved.push({ name, text, mime });
  const page = activity(ctx);
  document.body.appendChild(page.el);
  await flush();
  /** @type {HTMLElement} */ (page.el.querySelector('[data-id="verdict"][data-value="deny"]')).click();
  await flush();
  const buttons = [...page.el.querySelectorAll('.z-button')];
  const csv = /** @type {HTMLElement} */ (buttons.find((b) => b.textContent === 'Export CSV'));
  assert.ok(buttons.some((b) => b.textContent === 'Export JSONL'));
  csv.click();
  await flush();
  const call = spy.calls.find(([n]) => n === 'exportAudit');
  assert.deepEqual([call?.[1][0].filters, call?.[1][1]], [{ verdict: ['deny'] }, 'csv']);
  assert.equal(call?.[1][0].cursor, undefined, 'the export is not a page');
  assert.deepEqual([saved[0].name, saved[0].mime], ['zaslon-activity.csv', 'text/csv']);
  const total = Number((page.el.querySelector('.z-text[data-num]')?.textContent ?? '').replace(/[^0-9]/g, ''));
  assert.equal(saved[0].text.trim().split('\n').length, total + 1, 'every matching row, not the loaded page');
  assert.match(ctx.toasts.at(-1)?.[0] ?? '', /^Exported [\d,]+ rows, everything that matches/);
  page.destroy?.();
});

test('Activity page: a capped export says so in the toast, and a failed one says that it failed', async () => {
  const spy = spyApi();
  const ctx = makeContext({ api: spy.api });
  ctx.download = () => {};
  const page = activity(ctx);
  document.body.appendChild(page.el);
  await flush();
  const range = /** @type {HTMLSelectElement} */ (page.el.querySelector('select'));
  range.value = String(14 * DAY);
  range.dispatchEvent(new window.Event('change', { bubbles: true }));
  range.dispatchEvent(new window.Event('input', { bubbles: true }));
  await flush();
  const jsonl = () => /** @type {HTMLElement} */ ([...page.el.querySelectorAll('.z-button')].find((b) => b.textContent === 'Export JSONL'));
  jsonl().click();
  await flush();
  assert.match(ctx.toasts.at(-1)?.[0] ?? '', /Exported the newest [\d,]+ of [\d,]+ matching rows\. One export holds at most/);
  assert.equal(ctx.toasts.at(-1)?.[1].kind, 'warn');
  spy.api.exportAudit = () => Promise.reject(new Error('Too many requests. Wait a moment.'));
  jsonl().click();
  await flush();
  assert.equal(ctx.toasts.at(-1)?.[0], 'Too many requests. Wait a moment.');
  assert.equal(jsonl().hasAttribute('disabled'), false, 'the buttons work again after a failure');
  page.destroy?.();
});

test('export: a verified bundle is a JSON file with its own name, over the same route and filters', async () => {
  const { api, urls } = client();
  const file = await api.exportAudit({ rangeMs: DAY, filters: { verdict: ['deny'] } }, 'bundle');
  assert.equal(file.filename, 'zaslon-audit-bundle.json');
  assert.equal(JSON.parse(file.text).format, 'zaslon-audit-bundle');
  assert.ok(file.rows > 0 && file.total >= file.rows);
  assert.match(urls.at(-1) ?? '', /\/api\/v1\/activity\/export\?.*verdict=deny.*format=bundle/);
});

test('export: the reason of a refusal reaches the caller', async () => {
  const body = { error: { code: 'conflict', message: 'no anchor exists yet', details: { reason: 'no_anchor' } } };
  const api = createHttpApi({ fetch: async () => new Response(JSON.stringify(body), { status: 409, headers: { 'content-type': 'application/json' } }), csrf: () => 'tok', now: () => clock.now() });
  await assert.rejects(() => api.exportAudit({ rangeMs: DAY }, 'bundle'), (e) => e instanceof ApiError && e.status === 409 && e.reason === 'no_anchor');
});

test('Activity page: the Verified bundle button asks for a bundle with the current filters and saves a JSON file', async () => {
  const spy = spyApi();
  const ctx = makeContext({ api: spy.api });
  /** @type {{ name: string, text: string, mime: string }[]} */
  const saved = [];
  ctx.download = (name, text, mime) => void saved.push({ name, text, mime });
  const page = activity(ctx);
  document.body.appendChild(page.el);
  await flush();
  /** @type {HTMLElement} */ (page.el.querySelector('[data-id="verdict"][data-value="deny"]')).click();
  await flush();
  const button = () => /** @type {HTMLElement} */ ([...page.el.querySelectorAll('.z-button')].find((b) => b.textContent === 'Export verified bundle'));
  assert.ok(button(), 'the button sits next to CSV and JSONL');
  button().click();
  await flush();
  const call = spy.calls.find(([n]) => n === 'exportAudit');
  assert.deepEqual([call?.[1][0].filters, call?.[1][1]], [{ verdict: ['deny'] }, 'bundle']);
  assert.deepEqual([saved[0].name, saved[0].mime], ['zaslon-audit-bundle.json', 'application/json']);
  assert.match(ctx.toasts.at(-1)?.[0] ?? '', /^Exported a verified bundle with [\d,]+ entr/);
  spy.api.exportAudit = () => Promise.reject(Object.assign(new Error('The server could not do that.'), { reason: 'no_anchor' }));
  button().click();
  await flush();
  assert.equal(ctx.toasts.at(-1)?.[0], 'There is no anchor yet. Run zaslon audit anchor, then export again.');
  assert.equal(ctx.toasts.at(-1)?.[1].kind, 'warn');
  assert.equal(button().hasAttribute('disabled'), false);
  page.destroy?.();
});
