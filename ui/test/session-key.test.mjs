import assert from 'node:assert/strict';
import { test } from 'node:test';
import { CSRF_HEADER, KEY_PARAM, createHttpApi } from '../api/api.js';
import { KEY_STORAGE, takeSessionKey } from '../api/session-key.js';

/** @returns {{ store: Storage, data: Map<string, string> }} A sessionStorage stand-in. */
function memory() {
  /** @type {Map<string, string>} */ const data = new Map();
  const store = /** @type {Storage} */ (/** @type {unknown} */ ({ getItem: (/** @type {string} */ k) => data.get(k) ?? null, setItem: (/** @type {string} */ k, /** @type {string} */ v) => void data.set(k, v) }));
  return { store, data };
}

test('the key comes from the fragment of the redirect, is kept for the tab and leaves the address', () => {
  const { store, data } = memory();
  let cleared = 0;
  assert.equal(takeSessionKey({ hash: '#zk=ab12', store, clear: () => void cleared++ }), 'ab12');
  assert.equal(data.get(KEY_STORAGE), 'ab12');
  assert.equal(cleared, 1);
  // A reload has no fragment: the tab remembers.
  assert.equal(takeSessionKey({ hash: '', store, clear: () => void cleared++ }), 'ab12');
  assert.equal(cleared, 1);
});

test('a router fragment or a malformed one is no key, and a tab without a key has none', () => {
  const { store } = memory();
  for (const hash of ['#/activity', '#zk=', '#zk=XYZ', '#zk=ab12&x=1', '#x=zk=ab12']) {
    assert.equal(takeSessionKey({ hash, store, clear: () => assert.fail('cleared') }), '', hash);
  }
});

test('a store that throws still gives the key for this page load, and none afterwards', () => {
  const broken = /** @type {Storage} */ (/** @type {unknown} */ ({ getItem: () => { throw new Error('denied'); }, setItem: () => { throw new Error('denied'); } }));
  assert.equal(takeSessionKey({ hash: '#zk=ab12', store: broken, clear: () => {} }), 'ab12');
  assert.equal(takeSessionKey({ hash: '', store: broken, clear: () => {} }), '');
});

test('reads, writes, downloads and the live feed all carry the key', async () => {
  /** @type {{ url: string, headers: any }[]} */ const calls = [];
  const fetch = /** @type {typeof globalThis.fetch} */ (/** @type {unknown} */ (async (/** @type {string} */ url, /** @type {any} */ init) => {
    calls.push({ url, headers: init.headers });
    return { ok: true, status: 200, json: async () => ({ items: [], events: [], lanes: [] }), text: async () => '', headers: new Headers() };
  }));
  /** @type {string[]} */ const feeds = [];
  const api = createHttpApi({ fetch, csrf: () => 'k1', now: () => 0, eventSource: (url) => { feeds.push(url); return { addEventListener: () => {}, close: () => {} }; } });
  await api.session();
  await api.setChanges(true);
  await api.exportAudit({ rangeMs: 1000 }, 'csv');
  api.watch(() => {})();
  assert.equal(calls.length, 3);
  for (const c of calls) assert.equal(c.headers[CSRF_HEADER], 'k1', c.url);
  assert.deepEqual(feeds, [`/api/v1/events?${KEY_PARAM}=k1`]);
});
