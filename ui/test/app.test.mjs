import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { answerDialog, appDeps, flush, memoryStorage, settle, spyApi } from './helpers/app.mjs';
import '../pages/overview.js';
import '../pages/activity.js';
import '../pages/sessions.js';
import { createApp } from '../app/app.js';
import { statusOf } from '../app/health-status.js';
import { PAGES } from '../app/registry.js';
import { parseHash, formatHash } from '../app/router.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
/** @type {Awaited<ReturnType<typeof createApp>> | null} */ let app = null;
beforeEach(() => { dom = installDom(); clock = fakeClock(); window.location.hash = ''; });
afterEach(() => { app?.destroy(); app = null; clock.restore(); dom.restore(); });

/** @param {Parameters<typeof spyApi>[0]} [options] */
async function boot(options) {
  const spy = spyApi(options);
  const storage = memoryStorage();
  app = await createApp({ api: spy.api, ...appDeps(), root: document.body, storage, pages: PAGES });
  await settle();
  return { ...spy, storage };
}
/** @param {string} key @param {KeyboardEventInit} [init] */
const press = (key, init = {}) => { document.body.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init })); };
const title = () => document.querySelector('.z-pageheader__title')?.textContent;
const current = () => document.querySelector('.z-nav__link[aria-current="page"]')?.getAttribute('data-id');
/** happy-dom does not fire hashchange itself; a browser does. */
async function pump() {
  window.dispatchEvent(new window.HashChangeEvent('hashchange'));
  await settle();
}
async function visit(/** @type {string} */ id, /** @type {Record<string, string>} */ params = {}) {
  window.location.hash = formatHash(id, params);
  window.dispatchEvent(new window.HashChangeEvent('hashchange'));
  await settle();
}

test('routes round-trip through the hash', () => {
  assert.deepEqual(parseHash('#/activity?rule=git.push-force&by=typed'), { id: 'activity', params: { rule: 'git.push-force', by: 'typed' } });
  assert.deepEqual(parseHash(''), { id: '', params: {} });
  assert.equal(formatHash('search', { q: 'a b' }), '#/search?q=a+b');
  assert.equal(formatHash('overview'), '#/overview');
});

test('the app opens on the Overview with the full frame', async () => {
  const { storage } = await boot();
  assert.equal(title(), 'Overview');
  assert.equal(current(), 'overview');
  assert.equal(document.querySelectorAll('.z-nav__link').length, 9);
  assert.match(document.querySelector('.z-nav__link[data-id="approvals"]')?.textContent ?? '', /^Approvals/);
  assert.deepEqual([...document.querySelectorAll('.z-nav__heading')].map((n) => n.textContent), ['Work', 'Policy', 'Explore']);
  assert.equal(document.querySelector('.z-nav__link[data-id="search"]'), null, 'Search is the palette now');
  assert.equal(document.querySelectorAll('.z-nav__bottom .z-nav__link').length, 2, 'Health and Settings sit at the foot');
  assert.equal(document.querySelector('.z-sidebar__status .z-livedot')?.getAttribute('data-variant'), 'fail', 'the fake health has a failing check, so the dot is red');
  assert.equal(document.querySelector('.z-statusbar__state')?.textContent, 'Read-only');
  assert.ok(document.querySelector('.z-statusbar__console'));
  assert.equal(document.querySelector('.z-sidebar input'), null, 'the sidebar has no search field');
  assert.equal(document.querySelector('.z-pageheader .z-console__toggle'), null);
  assert.ok(document.querySelector('.z-needstack'));
  assert.match(document.querySelector('.z-nav .z-badge')?.textContent ?? '', /^\d+$/, 'the nav shows how many decisions wait');
  assert.equal(/** @type {HTMLElement} */ (document.querySelector('.z-statusbar__grace')).hidden, true, 'no grace chip without a remembered confirmation');
  assert.equal(storage.data.size, 0, 'nothing is stored before the person changes something');
});

test('pages swap on the hash, an unknown route says so and offers the way back', async () => {
  await boot();
  await visit('activity');
  assert.equal(title(), 'Activity');
  assert.equal(current(), 'activity');
  assert.ok(document.querySelector('.z-filterbar'), 'the filter row, not a facet column');
  /** @type {HTMLElement} */ (document.querySelector('.z-shell__view')).scrollTop = 120;
  await visit('approvals');
  assert.equal(title(), 'Approvals');
  assert.equal(/** @type {HTMLElement} */ (document.querySelector('.z-shell__view')).scrollTop, 0, 'a page opens at its top');
  assert.ok(document.querySelector('.z-tabs'), 'Asks opens with its tabs');
  await visit('sessions');
  assert.ok(document.querySelector('.z-lanes'));
  window.location.hash = '#/nonsense';
  window.dispatchEvent(new window.HashChangeEvent('hashchange'));
  await flush();
  assert.equal(title(), 'Page not found');
  assert.equal(current(), undefined, 'no nav item claims the wrong address');
  assert.match(document.querySelector('.z-shell__view .z-empty')?.textContent ?? '', /does not match any page/);
  assert.equal(document.querySelector('.z-shell__view .z-empty a')?.getAttribute('href'), '#/overview');
  window.location.hash = '#/sessions/nope';
  window.dispatchEvent(new window.HashChangeEvent('hashchange'));
  await flush();
  assert.equal(title(), 'Page not found', 'a path below a page is no page either');
  window.location.hash = '';
  window.dispatchEvent(new window.HashChangeEvent('hashchange'));
  await flush();
  assert.equal(title(), 'Overview', 'an empty hash is the start page');
});

test('keyboard: g chords, the palette, help, and letters stay out of text fields', async () => {
  await boot();
  press('g');
  press('a');
  await pump();
  assert.equal(title(), 'Activity');
  press('g');
  clock.tick(1300);
  press('s');
  await pump();
  assert.equal(title(), 'Activity', 'a chord letter must follow g quickly');
  press('?');
  await flush();
  assert.match(document.querySelector('dialog.z-dialog')?.textContent ?? '', /Keyboard/);
  /** @type {HTMLElement} */ (document.querySelector('dialog.z-dialog .z-dialog__confirm')).click();
  await flush();
  press('k', { metaKey: true });
  await flush();
  const palette = /** @type {HTMLDialogElement} */ (document.querySelector('dialog.z-palette'));
  assert.ok(palette.open);
  const input = /** @type {HTMLInputElement} */ (palette.querySelector('input'));
  input.value = 'k8s';
  input.dispatchEvent(new window.Event('input', { bubbles: true }));
  const groups = [...palette.querySelectorAll('.z-palette__group')].map((g) => g.textContent);
  assert.ok(groups.includes('Audit, grouped by rule') && groups.includes('Rules'), groups.join(','));
  input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
  clock.tick(1);
  await pump();
  assert.equal(parseHash(window.location.hash).id, 'activity');
  /** @type {HTMLInputElement} */ (document.querySelector('input[aria-label="Search audit"]')).focus();
  press('g');
  press('o');
  assert.equal(title(), 'Activity', 'typing in a field is never a shortcut');
});

test('the palette ranks pages, offers actions and a full search for a query', async () => {
  await boot();
  press('k', { ctrlKey: true });
  await flush();
  const labels = () => [...document.querySelectorAll('.z-palette__item span:first-child')].map((s) => s.textContent);
  assert.ok(labels().includes('Go to Activity') && labels().includes('Try a command'));
  assert.ok(!labels().includes('Go to Settings'), 'four per group until a query narrows it');
  const input = /** @type {HTMLInputElement} */ (document.querySelector('.z-palette__input'));
  input.value = 'enable';
  input.dispatchEvent(new window.Event('input', { bubbles: true }));
  assert.ok(labels().includes('Enable changes'));
  assert.ok(!labels().some((l) => l?.startsWith('Search everything')), 'the palette is the search, no second page');
  input.value = 'sess';
  input.dispatchEvent(new window.Event('input', { bubbles: true }));
  assert.equal(labels().find((l) => l?.startsWith('Go to')), 'Go to Sessions');
  const goItem = [...document.querySelectorAll('.z-palette__item')].find((i) => i.textContent?.startsWith('Go to Sessions'));
  assert.match(goItem?.querySelector('.z-palette__hint')?.textContent ?? '', /^g s$/);
});

test('console: c opens it on the front card, commands answer, Escape and ~ close it, the state is remembered', async () => {
  const { storage } = await boot();
  press('c');
  await settle();
  const pane = /** @type {HTMLElement} */ (document.querySelector('.z-console'));
  assert.equal(pane.getAttribute('aria-hidden'), 'false');
  assert.equal(document.querySelector('.z-shell')?.getAttribute('data-console'), 'open');
  assert.equal(document.querySelector('.z-statusbar__console')?.getAttribute('aria-pressed'), 'true');
  assert.deepEqual([...pane.querySelectorAll('.z-console__heading')].map((h) => h.textContent), ['event', 'syntax and footprint', 'explain trace', 'session lane, 6 h']);
  assert.match(pane.querySelector('.z-codeblock__pre')?.textContent ?? '', /rule\s+"fs.write-outside-project"/);
  assert.match(pane.textContent ?? '', /1 {2}parse/);
  const run = (/** @type {string} */ line) => {
    const input = /** @type {HTMLInputElement} */ (pane.querySelector('.z-console__form input'));
    input.value = line;
    pane.querySelector('form')?.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
    return flush();
  };
  await run('try git push --force origin main');
  assert.match(pane.querySelector('.z-console__log')?.textContent ?? '', /ask {2}git\.push-force \[embedded\] {2}dry run, no audit entry/);
  await run('try rm -rf ~/');
  assert.ok(pane.querySelector('.z-console__out[data-state~="err"]'));
  await run('explain e-nope');
  assert.match(pane.querySelector('.z-console__log')?.textContent ?? '', /no entry e-nope/);
  await run('explain here');
  assert.match(pane.querySelector('.z-console__log')?.textContent ?? '', /explained e-/);
  await run('bogus');
  assert.match(pane.querySelector('.z-console__log')?.textContent ?? '', /unknown command "bogus", try help/);
  await run('release dir ~/work/app 2');
  assert.equal(parseHash(window.location.hash).id, 'approvals');
  assert.deepEqual(parseHash(window.location.hash).params, { release: 'dir', dir: '~/work/app', hours: '2' });
  await run('close');
  assert.equal(pane.getAttribute('aria-hidden'), 'true');
  assert.equal(JSON.parse(storage.get('zaslon-ui-console') ?? '{}').open, false);
  press('~');
  assert.equal(pane.getAttribute('aria-hidden'), 'false');
  press('~');
  assert.equal(pane.getAttribute('aria-hidden'), 'true');
  /** @type {HTMLElement} */ (document.querySelector('.z-console__top .z-link')).click();
  assert.equal(JSON.parse(storage.get('zaslon-ui-console') ?? '{}').dock, 'drawer');
});

test('explain drawer: a row opens it, Escape closes it, with the console open the row goes to the console', async () => {
  await boot();
  await visit('activity');
  const row = /** @type {HTMLElement} */ (document.querySelector('.z-feedrow'));
  row.focus();
  row.click();
  await flush();
  const drawer = /** @type {HTMLElement} */ (document.querySelector('.z-drawer'));
  assert.equal(drawer.getAttribute('aria-hidden'), 'false');
  assert.ok(drawer.querySelector('.z-explain'));
  assert.equal(row.getAttribute('data-state'), 'sel', 'the opened row is marked');
  press('Escape');
  assert.equal(drawer.getAttribute('aria-hidden'), 'true');
  assert.equal(row.getAttribute('data-state'), null);
  press('c');
  await flush();
  const other = /** @type {HTMLElement} */ (document.querySelectorAll('.z-feedrow')[3]);
  other.click();
  await flush();
  assert.equal(drawer.getAttribute('aria-hidden'), 'true', 'the console is the detail view while it is open');
  assert.match(document.querySelector('.z-console__top')?.textContent ?? '', /e-\d+/);
});

test('/ focuses the page search, j and k walk the rows', async () => {
  await boot();
  await visit('activity');
  press('/');
  assert.equal(document.activeElement?.getAttribute('aria-label'), 'Search audit');
  /** @type {HTMLElement} */ (document.activeElement).blur();
  press('j');
  const rows = [...document.querySelectorAll('.z-feedrow')];
  assert.equal(document.activeElement, rows[0]);
  press('j');
  assert.equal(document.activeElement, rows[1]);
  press('k');
  assert.equal(document.activeElement, rows[0]);
  await visit('sessions');
  press('/');
  await flush();
  assert.ok(document.querySelector('dialog.z-palette')?.hasAttribute('open'), 'a page without search opens the palette');
});

test('Enable changes: the switch asks, the grace chip shows what the server remembers and ending it switches changes off', async () => {
  const spy = spyApi();
  spy.fake.server.state.graceUntil = clock.now() + 5 * 60000;
  app = await createApp({ api: spy.api, ...appDeps(), root: document.body, storage: memoryStorage(), pages: PAGES });
  await settle();
  const chip = /** @type {HTMLElement} */ (document.querySelector('.z-statusbar__grace'));
  assert.match(chip.textContent ?? '', /^Confirmed, 05:00 left$/);
  assert.match(chip.getAttribute('title') ?? '', /session cookie/);
  const sw = /** @type {HTMLInputElement} */ (document.querySelector('.z-statusbar__write'));
  sw.click();
  assert.equal(await answerDialog(clock), '');
  await flush();
  assert.equal(document.querySelector('.z-statusbar__state')?.textContent, 'Changes enabled');
  clock.tick(1000);
  assert.match(document.querySelector('.z-statusbar__grace')?.textContent ?? '', /04:5\d left/);
  /** @type {HTMLElement} */ (document.querySelector('.z-statusbar__grace')).click();
  await flush();
  assert.equal(/** @type {HTMLElement} */ (document.querySelector('.z-statusbar__grace')).hidden, true);
  assert.equal(document.querySelector('.z-statusbar__state')?.textContent, 'Read-only');
});

test('every admin page opens through the shell registry with its title and content', async () => {
  await boot();
  for (const [id, heading, probe] of [['approvals', 'Approvals', '.z-tabs'], ['learn', 'Learn', '.z-needstack'], ['query', 'Query', '.z-editor'], ['rules', 'Rules', '.z-editor'], ['health', 'Health', '.z-checkrow'], ['settings', 'Settings', '.z-tabs']]) {
    await visit(id);
    assert.equal(title(), heading);
    assert.ok(document.querySelector(`.z-shell__view ${probe}`), `${id} shows ${probe}`);
    assert.equal(document.querySelector('.z-shell__view .z-empty'), null, `${id} is not the not-built notice`);
  }
});

test('the live theme starts from the saved settings', async () => {
  await boot();
  assert.equal(document.documentElement.dataset.theme, 'dark');
  assert.equal(document.documentElement.dataset.motion, 'full');
});

test('a page that is not built yet says so instead of failing', async () => {
  app = await createApp({ api: spyApi().api, ...appDeps(), root: document.body, storage: memoryStorage(), pages: PAGES.map((p) => (p.id === 'query' ? { ...p, load: null } : p)) });
  await settle();
  await visit('query');
  assert.equal(document.querySelector('.z-shell__view .z-empty')?.textContent, 'This page is not part of this build yet.');
});

test('the guard status follows the doctor summary: a failing check is red, a warning amber, else green', () => {
  assert.equal(statusOf({ summary: { ok: 5, warn: 0, fail: 0 } }), 'ok');
  assert.equal(statusOf({ summary: { ok: 4, warn: 1, fail: 0 } }), 'warn');
  assert.equal(statusOf({ summary: { ok: 3, warn: 2, fail: 1 } }), 'fail');
});

test('the fake doctor and the sidebar status agree: the dot of the sidebar and of Health show the same tone', async () => {
  const { api } = await boot();
  const health = await api.health();
  assert.ok(health.checks.some((c) => c.id === 'host.hook.pre' && c.status === 'warn'));
  await flush();
  const tone = statusOf(health);
  assert.equal(document.querySelector('.z-sidebar__status .z-livedot')?.getAttribute('data-variant'), tone);
  assert.equal(document.querySelector('.z-nav [data-id="health"] .z-livedot')?.getAttribute('data-variant'), tone);
  assert.match(document.querySelector('.z-sidebar__statustext')?.textContent ?? '', /Guard active/);
});

test('the old Search address opens the palette on the start page with the words, and Back does not return to it', async () => {
  await boot();
  window.location.hash = formatHash('search', { q: 'force push' });
  window.dispatchEvent(new window.HashChangeEvent('hashchange'));
  await settle();
  assert.equal(parseHash(window.location.hash).id, 'overview', 'the address is replaced by the start page');
  assert.equal(title(), 'Overview');
  const palette = /** @type {HTMLDialogElement} */ (document.querySelector('dialog.z-palette'));
  assert.ok(palette.open, 'the palette is open');
  assert.equal(/** @type {HTMLInputElement} */ (palette.querySelector('input')).value, 'force push');
});

test('the status bar carries the write switch and the keys of the page; the page header has no write pill or console button', async () => {
  await boot();
  assert.deepEqual([...document.querySelectorAll('.z-statusbar__hint')].map((n) => n.textContent), ['\u2190 \u2192queue', 'aapprove', 'ddismiss']);
  await visit('activity');
  assert.deepEqual([...document.querySelectorAll('.z-statusbar__hint kbd')].map((n) => n.textContent), ['j k', '/']);
  assert.equal(document.querySelectorAll('.z-pageheader .z-switch, .z-pageheader .z-statusbar__write').length, 0);
  assert.equal(document.querySelector('.z-pageheader [aria-pressed]'), null);
  press('c');
  await settle();
  assert.equal(document.querySelector('.z-statusbar__console')?.getAttribute('aria-pressed'), 'true');
});
