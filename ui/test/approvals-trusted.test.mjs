// The tabs of Asks, the Trusted hosts tab with its two-step sheet, and releasing a tainted session.
import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { adminContext, settle } from './helpers/admin.mjs';
import { fakeClock, installDom } from './helpers/dom.mjs';
import { $, $$, button, type } from './helpers/notify.mjs';
import { LOCK_MS } from '../components/dialog/index.js';
import { render as approvals } from '../pages/approvals.js';
import { renderSessionDetail } from '../pages/session-detail.js';
import { makeContext } from './helpers/app.mjs';
import { describe, createTrustWorld, trustMethods } from '../api/fake-trust.js';

/** @type {ReturnType<typeof installDom>} */
let dom;
/** @type {ReturnType<typeof fakeClock>} */
let clock;
beforeEach(() => { dom = installDom({ motion: 'off' }); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

/** Mounts the Asks page and lets its loads settle. */
async function open(/** @type {any} */ ctx) {
  const page = approvals(ctx);
  document.body.appendChild(page.el);
  await settle();
  return page;
}
const tabLabels = (/** @type {HTMLElement} */ root) => $$(root, '.z-tabs__tab').map((b) => b.textContent);
/** The primary action the page put in its header last. */
const primary = (/** @type {any} */ ctx) => /** @type {HTMLElement} */ (ctx.headers.at(-1).primary);
const dialog = () => /** @type {HTMLDialogElement} */ (document.querySelector('dialog.z-dialog'));
const confirmButton = () => /** @type {HTMLButtonElement} */ (dialog().querySelector('.z-dialog__confirm'));
const field = (/** @type {string} */ label) => /** @type {HTMLInputElement} */ (dialog().querySelector(`input[aria-label="${label}"]`));
const patterns = (/** @type {HTMLElement} */ root) => $$(root, '.z-hostrow:not([data-state~=leaving]):not([data-state~=head]) .z-hostrow__pattern').map((e) => e.textContent);

/** Types a pattern into step 1, waits for the check and presses Review. */
async function stepOne(/** @type {string} */ pattern, /** @type {string} */ note = '') {
  type(field('Pattern'), pattern);
  if (note) type(field('Note (optional)'), note);
  clock.tick(200);
  await settle();
  clock.tick(LOCK_MS);
  confirmButton().click();
  await settle();
}

test('asks: the tabs are in the order of the page and Needs you carries the count', async () => {
  const page = await open(adminContext());
  assert.deepEqual(tabLabels(page.el), ['Needs you1', 'Releases', 'Typed approvals', 'Trusted hosts', 'Grants', 'History']);
  assert.equal($(page.el, '.z-tabs__tab[aria-selected="true"]').textContent, 'Needs you1', 'a waiting session opens Needs you');
  assert.match(page.el.textContent ?? '', /s-c2e8f1 · ~\/work\/infra-k8s · 14 calls/);
  assert.match(page.el.textContent ?? '', /Fetched web content \(docs\.example\.org\)/);
  page.destroy?.();
});

test('asks: the tab is in the address, a link wins, and without anything waiting Releases opens', async () => {
  const ctx = adminContext({ params: { tab: 'history' } });
  const page = await open(ctx);
  assert.equal($(page.el, '.z-tabs__tab[aria-selected="true"]').textContent, 'History');
  button(page.el, 'Trusted hosts').click();
  await settle();
  assert.match(window.location.hash, /tab=trusted/);
  assert.match(ctx.headers.at(-1).sub, /Servers you run\. Fetches from them do not mark a session untrusted\./, 'the subtitle follows the tab');
  assert.equal($$(page.el, '.z-approvalrow').length, 0, 'a tab shows only its own section');
  page.destroy?.();
  document.body.replaceChildren();

  const quiet = adminContext();
  await quiet.admin.releaseSession('s-c2e8f1', 'release');
  const second = await open(quiet);
  assert.equal($(second.el, '.z-tabs__tab[aria-selected="true"]').textContent, 'Releases');
  second.destroy?.();
});

test('asks: Needs you says so when nothing waits', async () => {
  const ctx = adminContext({ params: { tab: 'needs' } });
  await ctx.admin.releaseSession('s-c2e8f1', 'release');
  const page = await open(ctx);
  assert.match(page.el.textContent ?? '', /Nothing needs you\./);
  page.destroy?.();
});

test('release: the card opens a dialog that needs the typed word, then releases and says Released', async () => {
  const ctx = adminContext({ realDialogs: true });
  const page = await open(ctx);
  button(page.el, 'Release session').click();
  await settle();
  assert.match(dialog().textContent ?? '', /zaslon taint clear --session s-c2e8f1/);
  assert.match(dialog().textContent ?? '', /cannot be undone/);
  clock.tick(LOCK_MS);
  assert.equal(confirmButton().disabled, true, 'locked until the word is typed');
  type(field('Type release to release the session'), 'relea');
  assert.equal(confirmButton().disabled, true);
  type(field('Type release to release the session'), 'release');
  assert.equal(confirmButton().disabled, false);
  confirmButton().click();
  await settle();
  assert.equal(ctx.toasts.at(-1)?.message, 'Released');
  assert.equal((await ctx.admin.taintedSessions()).items.length, 0, 'the taint state is gone');
  assert.match(page.el.textContent ?? '', /Nothing needs you\./, 'the card leaves');
  page.destroy?.();
});

test('release: Open session goes to the session and a cancelled dialog changes nothing', async () => {
  const ctx = adminContext({ realDialogs: true });
  const page = await open(ctx);
  button(page.el, 'Open session').click();
  assert.deepEqual(ctx.visits.at(-1), { page: 'sessions', params: { session: 's-c2e8f1' } });
  button(page.el, 'Release session').click();
  await settle();
  clock.tick(LOCK_MS);
  button(dialog(), 'Cancel').click();
  await settle();
  assert.equal((await ctx.admin.taintedSessions()).items.length, 1);
  page.destroy?.();
});

test('release: the server refuses a wrong word and an unknown session', async () => {
  const { admin } = adminContext();
  await assert.rejects(() => admin.releaseSession('s-c2e8f1', 'now'), /confirm|word|match/i);
  await assert.rejects(() => admin.releaseSession('s-none', 'release'), /no taint/i);
});

/** A page context over the fake API with the admin fake and the dialogs of the admin tests, and the header the page set. */
function sessionContext(/** @type {Record<string, string>} */ params = {}) {
  const admin = adminContext({ realDialogs: true });
  const ctx = { ...makeContext({ params }), admin: admin.admin, guard: admin.guard };
  /** @param {HTMLElement | undefined} node */
  const bar = (node) => { const el = document.createElement('div'); if (node) el.append(node); document.body.appendChild(el); return el; };
  return { ctx, admin, header: () => /** @type {any} */ (ctx).headers.at(-1), bar };
}

test('session detail: a tainted session has the release as the one primary in the header, the reason and the command, and the scoped release is off', async () => {
  const { ctx, admin, header, bar } = sessionContext();
  const page = await renderSessionDetail(ctx, 's-c2e8f1');
  document.body.appendChild(page.el);
  assert.equal(header().title, 's-c2e8f1');
  assert.equal(header().primary.className.includes('z-button'), true);
  assert.equal(header().secondary.length, 0, 'no timed release while the session is untrusted');
  assert.match(page.el.textContent ?? '', /This session is untrusted/);
  assert.match(page.el.textContent ?? '', /Fetched web content \(docs\.example\.org\)/);
  assert.match(page.el.textContent ?? '', /Not available while the session is untrusted/);
  assert.match($(page.el, '.z-cli').textContent ?? '', /zaslon taint clear --session s-c2e8f1/);
  assert.match(page.el.textContent ?? '', /Since the taint/);
  button(bar(header().primary), 'Release session').click();
  await settle();
  clock.tick(LOCK_MS);
  type(field('Type release to release the session'), 'release');
  confirmButton().click();
  await settle();
  assert.equal((await admin.admin.taintedSessions()).items.length, 0);
  await settle();
  assert.equal(header().primary, undefined, 'the page loads again and the primary is gone');
  page.destroy?.();
});

test('session detail: a clean session has no primary and keeps its timed release as a quiet action', async () => {
  const { ctx, header, bar } = sessionContext();
  const page = await renderSessionDetail(ctx, 's-7f3a2c');
  document.body.appendChild(page.el);
  assert.equal(header().primary, undefined);
  assert.doesNotMatch(page.el.textContent ?? '', /This session is untrusted/);
  assert.match(page.el.textContent ?? '', /Recent calls/);
  const release = button(bar(header().secondary[0]), 'Release this session for 1 h');
  assert.equal(release.disabled, false);
  release.click();
  assert.deepEqual((/** @type {any} */ (ctx)).went.at(-1), ['approvals', { release: 'session', session: 's-7f3a2c' }]);
  await settle();
  page.destroy?.();
});

test('session detail: an id that is not in the audit says so and links back to the list', async () => {
  const { ctx, header } = sessionContext();
  const page = await renderSessionDetail(ctx, 's-nope');
  assert.match(page.el.textContent ?? '', /not in the audit any more/);
  assert.equal(header().crumb.getAttribute('href'), '#/sessions');
  assert.equal(header().primary, undefined);
  await settle();
});

test('trusted hosts: the rows show pattern, type, scope, note, added and last used', async () => {
  const page = await open(adminContext({ params: { tab: 'trusted' } }));
  assert.deepEqual(patterns(page.el), ['192.168.1.20', 'git.example.org', '10.66.0.0/16'], 'newest first');
  const row = $(page.el, '.z-hostrow:not([data-state~=head])');
  assert.deepEqual($$(page.el, '.z-hostrow[data-state~=head] span').map((c) => c.textContent), ['Pattern', 'Type', 'Scope', 'Note', 'Added', 'Last used', ''], 'the column names sit on the same grid as the rows');
  assert.match(row.textContent ?? '', /IP.*this address only.*Home NAS.*Added 9 d ago.*Never used/s);
  assert.match(page.el.textContent ?? '', /3 trusted hosts/);
  assert.match($(page.el, '.z-heading__info').getAttribute('title') ?? '', /Only you can change this list/, 'the guard note is a tooltip');
  assert.doesNotMatch(page.el.textContent ?? '', /Only you can change this list/, 'and no box');
  assert.equal($$(page.el, 'input[type="search"]').length, 0, 'no filter below eight rows');
  page.destroy?.();
});

test('trusted hosts: the sheet checks live, then asks to type the host again, then adds it with an undo', async () => {
  const ctx = adminContext({ params: { tab: 'trusted' }, realDialogs: true });
  const page = await open(ctx);
  primary(ctx).click();
  await settle();
  assert.match(dialog().textContent ?? '', /Fetches do not mark the session untrusted\. The secret egress guard still applies to it\./);

  type(field('Pattern'), 'localhost');
  clock.tick(200);
  await settle();
  clock.tick(LOCK_MS);
  assert.equal(confirmButton().disabled, false);
  type(field('Pattern'), '*');
  clock.tick(200);
  await settle();
  assert.match(dialog().textContent ?? '', /A bare \* would trust every host/);
  assert.equal(confirmButton().disabled, true, 'a refused pattern cannot go on');
  type(field('Pattern'), 'git.example.org');
  clock.tick(200);
  await settle();
  assert.match(dialog().textContent ?? '', /Already on the list/);
  assert.equal(confirmButton().disabled, true, 'a duplicate cannot go on');

  type(field('Pattern'), '10.77.7.9/24');
  clock.tick(200);
  await settle();
  assert.match(dialog().textContent ?? '', /256 addresses|Matches/);
  type(field('Note (optional)'), 'Build farm');
  confirmButton().click();
  await settle();

  assert.match(dialog().textContent ?? '', /Trust 10\.77\.7\.0\/24\?/, 'step two shows the canonical pattern');
  assert.match(dialog().textContent ?? '', /Fetches do not mark the session untrusted\. The secret egress guard still applies to it\./);
  assert.match(dialog().textContent ?? '', /Matches 256 addresses \(10\.77\.7\.0 to 10\.77\.7\.255\)/, 'the scope shows the range');
  assert.equal(field('Type the host again to trust it').placeholder, '', 'the answer is not a placeholder');
  clock.tick(LOCK_MS);
  assert.equal(confirmButton().disabled, true, 'the host has to be typed again');
  type(field('Type the host again to trust it'), '10.77.7.0/2');
  assert.doesNotMatch(dialog().textContent ?? '', /Matches\./);
  assert.equal(confirmButton().disabled, true);
  type(field('Type the host again to trust it'), '10.77.7.0/24');
  assert.match(dialog().textContent ?? '', /Matches\./);
  confirmButton().click();
  await settle();

  assert.deepEqual(patterns(page.el)[0], '10.77.7.0/24');
  assert.equal($(page.el, '.z-hostrow[data-state~="new"] .z-hostrow__pattern').textContent, '10.77.7.0/24', 'the new row is highlighted');
  const toast = ctx.toasts.at(-1);
  assert.match(toast?.message ?? '', /Trusted 10\.77\.7\.0\/24/);
  toast?.options.undo();
  await settle();
  assert.equal(patterns(page.el).includes('10.77.7.0/24'), false, 'undo removes it again');
  page.destroy?.();
});

test('trusted hosts: Back in step two returns to step one with what was typed', async () => {
  const ctx = adminContext({ params: { tab: 'trusted' }, realDialogs: true });
  const page = await open(ctx);
  primary(ctx).click();
  await settle();
  await stepOne('registry.example.org', 'Registry');
  assert.match(dialog().textContent ?? '', /Trust registry\.example\.org\?/);
  button(dialog(), 'Back').click();
  await settle();
  assert.equal(field('Pattern').value, 'registry.example.org');
  assert.equal(field('Note (optional)').value, 'Registry');
  page.destroy?.();
});

test('trusted hosts: the empty state offers examples that start the sheet, and a cancelled sheet adds nothing', async () => {
  const ctx = adminContext({ params: { tab: 'trusted' }, realDialogs: true });
  for (const h of (await ctx.admin.trustedHosts()).items) await ctx.admin.removeTrustedHost(h.pattern);
  const page = await open(ctx);
  assert.match(page.el.textContent ?? '', /No trusted hosts yet/);
  button(page.el, '10.66.66.0/24').click();
  await settle();
  assert.equal(field('Pattern').value, '10.66.66.0/24');
  clock.tick(LOCK_MS);
  button(dialog(), 'Cancel').click();
  await settle();
  assert.equal((await ctx.admin.trustedHosts()).items.length, 0);
  page.destroy?.();
});

test('trusted hosts: Remove leaves at once, undo brings it back, and the write goes out after the undo window', async () => {
  const ctx = adminContext({ params: { tab: 'trusted' } });
  const page = await open(ctx);
  const row = () => $$(page.el, '.z-hostrow').find((r) => r.textContent?.includes('git.example.org'));
  /** @type {HTMLElement} */ ($(/** @type {HTMLElement} */ (row()), 'button[aria-label="More actions"]')).click();
  button(/** @type {HTMLElement} */ (row()), 'Remove').click();
  await settle();
  assert.equal(patterns(page.el).includes('git.example.org'), false, 'the row leaves at once');
  ctx.toasts.at(-1)?.options.undo();
  await settle();
  assert.equal(patterns(page.el).includes('git.example.org'), true, 'undo restores the row');

  /** @type {HTMLElement} */ ($(/** @type {HTMLElement} */ (row()), 'button[aria-label="More actions"]')).click();
  button(/** @type {HTMLElement} */ (row()), 'Remove').click();
  assert.equal((await ctx.admin.trustedHosts()).items.length, 3, 'nothing is written inside the window');
  clock.tick(10000);
  await settle();
  assert.equal((await ctx.admin.trustedHosts()).items.length, 2);
  page.destroy?.();
});

test('trusted hosts: while changes are off nothing is removed or added', async () => {
  const ctx = adminContext({ params: { tab: 'trusted' }, armed: false });
  const page = await open(ctx);
  $(page.el, '.z-hostrow button[aria-label="More actions"]').click();
  button($(page.el, '.z-hostrow:not([data-state~=head])'), 'Remove').click();
  clock.tick(20000);
  await settle();
  assert.equal((await ctx.admin.trustedHosts()).items.length, 3);
  primary(ctx).click();
  await settle();
  assert.equal(document.querySelector('dialog'), null);
  page.destroy?.();
});

test('trusted hosts: the note edits in place and is saved', async () => {
  const ctx = adminContext({ params: { tab: 'trusted' } });
  const page = await open(ctx);
  const row = $$(page.el, '.z-hostrow').find((r) => r.textContent?.includes('Home NAS'));
  button(/** @type {HTMLElement} */ (row), 'Home NAS').click();
  const input = /** @type {HTMLInputElement} */ ($(page.el, 'input[aria-label="Note for 192.168.1.20"]'));
  type(input, 'Backup NAS');
  input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
  await settle();
  assert.equal((await ctx.admin.trustedHosts()).items.find((h) => h.pattern === '192.168.1.20')?.note, 'Backup NAS');
  assert.match(page.el.textContent ?? '', /Backup NAS/);
  page.destroy?.();
});

test('trusted hosts: from eight rows a search and a type filter appear', async () => {
  const ctx = adminContext({ params: { tab: 'trusted' } });
  for (const p of ['10.1.0.0/16', '10.2.0.0/16', '*.apps.example.net', 'mirror.example.net', '172.16.4.9']) {
    await ctx.admin.addTrustedHost({ pattern: p, note: p.startsWith('mirror') ? 'Package mirror' : '', confirm: p });
  }
  const page = await open(ctx);
  assert.equal(patterns(page.el).length, 8);
  type($(page.el, 'input[type="search"]'), 'mirror');
  assert.deepEqual(patterns(page.el), ['mirror.example.net']);
  type($(page.el, 'input[type="search"]'), 'package');
  assert.deepEqual(patterns(page.el), ['mirror.example.net'], 'notes are searched too');
  type($(page.el, 'input[type="search"]'), '');
  button(page.el, 'CIDR').click();
  assert.deepEqual(patterns(page.el).sort(), ['10.1.0.0/16', '10.2.0.0/16', '10.66.0.0/16']);
  type($(page.el, 'input[type="search"]'), 'zzz');
  assert.match(page.el.textContent ?? '', /No hosts match/);
  page.destroy?.();
});

test('fake trusted hosts: the rules of the server hold', async () => {
  const world = createTrustWorld(clock.now());
  const api = trustMethods(world, { now: clock.now });
  const cases = [
    ['', 'refused', 'empty'], ['a b', 'refused', 'space'], ['*', 'refused', 'any'], ['https://x.example', 'refused', 'url'], ['x.example:8080', 'refused', 'url'],
    ['*.com', 'refused', 'wildcard_narrow:2'], ['0.0.0.0/0', 'refused', 'network_wide:8'], ['fe80::/8', 'refused', 'network_wide:16'], ['exa_mple.org', 'refused', 'bad_host'],
    ['git.example.org', 'duplicate', ''], ['GIT.example.org', 'duplicate', ''], ['10.66.1.0/24', 'covered', '10.66.0.0/16'], ['db.example.org', '', ''],
  ];
  for (const [pattern, issue, detail] of cases) {
    const got = await api.checkTrustedHost(pattern);
    assert.equal(got.issue, issue, pattern);
    if (detail) assert.equal(got.detail, detail, pattern);
  }
  assert.equal(describe('10.66.66.77/24').canonical, '10.66.66.0/24', 'host bits are cleared');
  assert.equal(describe('10.66.66.0/24').addresses, 256);
  await assert.rejects(() => api.addTrustedHost({ pattern: 'db.example.org', note: '', confirm: 'db.example.com' }), /confirmation/);
  await assert.rejects(() => api.addTrustedHost({ pattern: 'git.example.org', note: '', confirm: 'git.example.org' }), /already/);
  await assert.rejects(() => api.addTrustedHost({ pattern: 'db.example.org', note: 'x'.repeat(81), confirm: 'db.example.org' }), /too long/);
});

test('asks: each tab puts its one primary action in the page header', async () => {
  const ctx = adminContext();
  const page = await open(ctx);
  const header = () => ctx.headers.at(-1);
  assert.equal(header().title, 'Approvals');
  assert.match(header().sub, /Untrusted sessions that are still running/);
  assert.equal(header().primary.textContent, 'Review next', 'Needs you: the next thing that waits');
  assert.equal($$(page.el, '.z-button[data-variant="primary"]').length, 0, 'no second primary in the body');
  const tabs = [['Releases', 'New release'], ['Typed approvals', undefined], ['Trusted hosts', 'Add trusted host'], ['History', undefined]];
  for (const [tab, label] of tabs) {
    button(page.el, tab).click();
    await settle();
    assert.equal(header().primary?.textContent, label, `${tab} tab`);
    assert.equal($$(page.el, '.z-button[data-variant="primary"]').length, 0, `${tab}: the primary is only in the header`);
  }
  page.destroy?.();
});

test('asks: Review next opens the session that waits, and without one the tab has no primary', async () => {
  const ctx = adminContext();
  const page = await open(ctx);
  primary(ctx).click();
  assert.deepEqual(ctx.visits.at(-1), { page: 'sessions', params: { session: 's-c2e8f1' } });
  page.destroy?.();
  document.body.replaceChildren();
  const quiet = adminContext({ params: { tab: 'needs' } });
  await quiet.admin.releaseSession('s-c2e8f1', 'release');
  const second = await open(quiet);
  assert.equal(quiet.headers.at(-1).primary, undefined);
  second.destroy?.();
});

test('asks: the header action of Releases opens the new release dialog, and Revoke is a quiet button on the row', async () => {
  const ctx = adminContext({ params: { tab: 'releases' }, realDialogs: true });
  const page = await open(ctx);
  const row = $(page.el, '.z-approvalrow');
  assert.equal($(row, '.z-approvalrow__revoke .z-button').getAttribute('data-variant'), 'ghost', 'Revoke is quiet until the row is hovered');
  primary(ctx).click();
  await settle();
  assert.match(dialog().textContent ?? '', /New scoped release/);
  page.destroy?.();
});
