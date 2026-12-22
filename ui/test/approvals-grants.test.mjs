// The Grants tab of Asks: order of the rows, the add sheet with refused folders and broad globs, the forever step that
// cannot be pasted, extend, revoke with undo, and short ids that copy whole.
import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { adminContext, settle } from './helpers/admin.mjs';
import { fakeClock, installDom } from './helpers/dom.mjs';
import { $, $$, button, type } from './helpers/notify.mjs';
import { LOCK_MS } from '../components/dialog/index.js';
import { Shortid } from '../components/shortid/index.js';
import { render as approvals } from '../pages/approvals.js';
import { sortGrants } from '../pages/grants-list.js';
import { isBroad } from '../api/fake-grants.js';

/** @type {ReturnType<typeof installDom>} */
let dom;
/** @type {ReturnType<typeof fakeClock>} */
let clock;
beforeEach(() => { dom = installDom({ motion: 'off' }); clock = fakeClock(); });
afterEach(() => { document.body.replaceChildren(); clock.restore(); dom.restore(); });

/** @param {Record<string, any>} [extra] */
async function open(extra = {}) {
  const ctx = adminContext({ params: { tab: 'grants' }, realDialogs: true, ...extra });
  /** @type {string[]} */
  const copied = [];
  ctx.copy = (/** @type {string} */ text) => void copied.push(text);
  const page = approvals(ctx);
  document.body.appendChild(page.el);
  await settle();
  return { ctx, page, copied };
}
const primary = (/** @type {any} */ ctx) => /** @type {HTMLElement} */ (ctx.headers.at(-1).primary);
const dialog = () => /** @type {HTMLDialogElement} */ (document.querySelector('dialog.z-dialog'));
const confirmButton = () => /** @type {HTMLButtonElement} */ (dialog().querySelector('.z-dialog__confirm'));
const field = (/** @type {string} */ label) => /** @type {HTMLInputElement} */ (dialog().querySelector(`input[aria-label="${label}"]`));
const rows = (/** @type {HTMLElement} */ root) => $$(root, '.z-grantrow:not([data-state~=head]):not([data-state~=leaving]):not([data-state~=expired])');
const scopes = (/** @type {HTMLElement} */ root) => rows(root).map((r) => $(r, '.z-grantrow__scope').textContent);

/** Types into the sheet, waits for the server check and for the button to unlock. */
async function fill(/** @type {string} */ folder, /** @type {string[]} */ globs) {
  type(field('Folder'), folder);
  for (const g of globs) {
    const input = field('Add');
    type(input, g);
    input.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
  }
  clock.tick(300);
  await settle();
  clock.tick(LOCK_MS);
}

test('grants: the tab sits after Trusted hosts and the rows come soonest end first, forever last', async () => {
  const { ctx, page } = await open();
  assert.deepEqual($$(page.el, '.z-tabs__tab').map((b) => b.textContent).slice(-3), ['Trusted hosts', 'Grants', 'History']);
  assert.deepEqual(scopes(page.el).map((s) => s?.split('/').pop()), ['worktrees', 'infra-k8s', 'payments-api', 'snippets']);
  assert.equal(primary(ctx).textContent, 'Add grant');
  assert.match(page.el.textContent ?? '', /4 active grants/);
  assert.match($(page.el, '.z-grantrow:not([data-state~=head]) .z-grantrow__abs').textContent ?? '', /today/, 'the absolute end is a second line');
  page.destroy?.();
});

test('grants: sorting puts forever grants last, newest first, and the others by end', () => {
  const g = (/** @type {string} */ id, /** @type {boolean} */ forever, /** @type {string} */ expires, /** @type {string} */ created) => ({ id, forever, expires, created });
  const sorted = sortGrants([g('a', true, '', '2026-01-02T00:00:00Z'), g('b', false, '2026-01-05T00:00:00Z', '2026-01-01T00:00:00Z'), g('c', true, '', '2026-01-03T00:00:00Z'), g('d', false, '2026-01-04T00:00:00Z', '2026-01-01T00:00:00Z')]);
  assert.deepEqual(sorted.map((x) => x.id), ['d', 'b', 'c', 'a']);
});

test('grants: ended grants sit in a folded group and the lowers column uses plain words with rule ids in a tooltip', async () => {
  const { page } = await open();
  assert.match(page.el.textContent ?? '', /Expired/);
  const first = rows(page.el)[0];
  assert.match($(first, '.z-grantrow__lowers').textContent ?? '', /config files/);
  assert.match($(first, '.z-grantrow__lowers').getAttribute('title') ?? '', /\./, 'rule ids are in the tooltip');
  assert.doesNotMatch($(first, '.z-grantrow__lowers').textContent ?? '', /persistence\./);
  page.destroy?.();
});

test('grants: a refused folder disables Review and says why in plain words', async () => {
  const { ctx, page } = await open();
  primary(ctx).click();
  await settle();
  await fill('~/.claude', ['AGENTS.md']);
  assert.equal(confirmButton().disabled, true);
  assert.match(dialog().textContent ?? '', /Agents must not edit their own settings/);
  type(field('Folder'), '~/work/worktrees');
  clock.tick(300);
  await settle();
  clock.tick(LOCK_MS);
  assert.equal(confirmButton().disabled, false, 'a good folder unlocks it again');
  button(dialog(), 'Cancel').click();
  await settle();
  page.destroy?.();
});

test('grants: a broad glob gets a calm warning in step 1 and a matches / does not match pair in the review', async () => {
  const { ctx, page } = await open();
  primary(ctx).click();
  await settle();
  await fill('~/work/worktrees', ['*.md']);
  assert.match(dialog().textContent ?? '', /names no particular file/);
  assert.equal(confirmButton().disabled, false, 'a broad glob is allowed');
  confirmButton().click();
  await settle();
  assert.match(dialog().textContent ?? '', /names no particular file/, 'the review repeats it');
  assert.match(dialog().textContent ?? '', /matches/);
  assert.match(dialog().textContent ?? '', /no match/);
  button(dialog(), 'Back').click();
  await settle();
  page.destroy?.();
});

test('grants: broad globs are those without a literal file name', () => {
  for (const g of ['*', '**', '*.md', '**/*.yml']) assert.equal(isBroad(g), true, g);
  for (const g of ['AGENTS.md', '.husky/*', 'lefthook.yml', 'a/**/CLAUDE.md']) assert.equal(isBroad(g), false, g);
});

test('grants: review opens with a plain sentence and shows no internal wording', async () => {
  const { ctx, page } = await open();
  primary(ctx).click();
  await settle();
  await fill('~/work/worktrees', ['AGENTS.md', '.husky/*']);
  confirmButton().click();
  await settle();
  const text = dialog().textContent ?? '';
  assert.match(text, /The agent can write AGENTS\.md and \.husky\/\* anywhere under ~\/work\/worktrees until .*, without asking\./);
  assert.doesNotMatch(text, /confirmed_by|used:|zaslon grant/);
  clock.tick(LOCK_MS);
  confirmButton().click();
  await settle();
  assert.equal(ctx.toasts.at(-1)?.message, 'Created a grant for ~/work/worktrees.');
  page.destroy?.();
});

/** Opens the sheet for a forever grant and goes through step 1 and the review, so the typed step is on screen. */
async function toForeverStep() {
  const opened = await open();
  primary(opened.ctx).click();
  await settle();
  await fill('~/work/worktrees', ['AGENTS.md']);
  button(dialog(), 'Forever').click();
  clock.tick(300);
  await settle();
  clock.tick(LOCK_MS);
  confirmButton().click();
  await settle();
  clock.tick(LOCK_MS);
  confirmButton().click();
  await settle();
  return opened;
}

test('grants: the forever step blocks paste and drop, shows a check mark on a match and unlocks only then', async () => {
  const { ctx, page } = await toForeverStep();
  clock.tick(LOCK_MS);
  const input = field('Type the folder:');
  assert.ok(input, 'the typed step is open');
  for (const name of ['paste', 'drop']) {
    const ev = new window.Event(name, { bubbles: true, cancelable: true });
    input.dispatchEvent(ev);
    assert.equal(ev.defaultPrevented, true, `${name} is blocked`);
  }
  assert.equal(confirmButton().disabled, true);
  type(input, '~/work/worktre');
  assert.equal(confirmButton().disabled, true);
  assert.equal($(dialog(), '.z-icon').hasAttribute('hidden'), true, 'no check mark yet');
  type(input, '~/work/worktrees');
  assert.equal(confirmButton().disabled, false);
  assert.equal($(dialog(), '.z-icon').hasAttribute('hidden'), false, 'the check mark shows');
  confirmButton().click();
  await settle();
  const made = (await ctx.admin.grants()).items.find((/** @type {any} */ g) => g.forever && g.globs.includes('AGENTS.md'));
  assert.ok(made, 'the forever grant was written');
  page.destroy?.();
});

test('grants: the server refuses a forever grant without both confirmations', async () => {
  const { admin } = adminContext();
  const base = { under: '~/work/worktrees', globs: ['AGENTS.md'], for_seconds: 0, forever: true };
  await assert.rejects(() => admin.addGrant({ ...base, confirm_forever: false, confirm: '~/work/worktrees' }), /confirmed/);
  await assert.rejects(() => admin.addGrant({ ...base, confirm_forever: true, confirm: '~/work/wrong' }), /confirmed/);
  const ok = await admin.addGrant({ ...base, confirm_forever: true, confirm: '~/work/worktrees' });
  assert.equal(ok.grant.forever, true);
});

test('grants: revoke removes the row at once, waits for the undo window, and says what the agent asks again', async () => {
  const { ctx, page } = await open();
  const row = rows(page.el)[0];
  const folder = $(row, '.z-grantrow__scope').textContent;
  $(row, '.z-menu button').click();
  button(document.body, 'Revoke').click();
  await settle();
  assert.equal(scopes(page.el).includes(folder), false, 'the row leaves at once');
  const toast = ctx.toasts.at(-1);
  assert.match(toast?.message ?? '', new RegExp(`^Revoked: ${folder?.replace(/[~/]/g, '.')}, AGENTS\\.md, \\.husky/\\*\\. The agent asks again for these files\\.$`));
  assert.equal((await ctx.admin.grants()).items.length, 4, 'nothing is written yet');
  toast?.options.undo();
  await settle();
  assert.equal(ctx.toasts.at(-1)?.message, `Kept the grant for ${folder}.`, 'the restore toast names the folder');
  assert.equal(scopes(page.el).length, 4);
  page.destroy?.();
});

test('grants: a revoke that is not undone is written after the window, and leaving the tab sends it at once', async () => {
  const { ctx, page } = await open();
  $(rows(page.el)[0], '.z-menu button').click();
  button(document.body, 'Revoke').click();
  await settle();
  clock.tick(10000);
  await settle();
  assert.equal((await ctx.admin.grants()).items.length, 3);
  $(rows(page.el)[0], '.z-menu button').click();
  button(document.body, 'Revoke').click();
  await settle();
  page.destroy?.();
  await settle();
  assert.equal((await ctx.admin.grants()).items.length, 2, 'flushed on leaving');
});

test('grants: extend counts from the current end, is capped, and is not offered for forever grants', async () => {
  const { ctx, page } = await open();
  const forever = rows(page.el).find((r) => $(r, '.z-grantrow__ends').textContent === 'Forever');
  const menuOf = (/** @type {HTMLElement} */ row) => $$(row, '.z-menu__item, [role="menuitem"]').map((i) => i.textContent);
  $(/** @type {HTMLElement} */ (forever), '.z-menu button').click();
  assert.equal(menuOf(/** @type {HTMLElement} */ (forever)).includes('Extend'), false, 'no Extend for a forever grant');
  const first = (await ctx.admin.grants()).items[0];
  const row = rows(page.el)[0];
  $(row, '.z-menu button').click();
  assert.equal(menuOf(row).includes('Extend'), true);
  button(row, 'Extend').click();
  await settle();
  assert.doesNotMatch(dialog().textContent ?? '', /confirmed_by|Audited/);
  clock.tick(LOCK_MS);
  confirmButton().click();
  await settle();
  const after = (await ctx.admin.grants()).items.find((/** @type {any} */ g) => g.id === first.id);
  assert.ok(Date.parse(after.expires) > Date.parse(first.expires), 'the end moved later');
  assert.match(ctx.toasts.at(-1)?.message ?? '', /^Extended the grant for/);
  page.destroy?.();
});

test('grants: a short id shows seven characters, names the whole id in the tooltip and copies it whole', () => {
  const id = '9f2c4e81b7d3a605';
  const copied = [];
  const el = Shortid({ id, onCopy: (v) => copied.push(v) });
  document.body.appendChild(el);
  assert.equal($(el, '.z-shortid__head').textContent, id.slice(0, 7));
  assert.equal(el.getAttribute('title'), id);
  assert.equal(el.textContent, id, 'a selection of the text holds the whole id');
  el.click();
  assert.deepEqual(copied, [id]);
  const plain = Shortid({ id: 'abc' });
  assert.equal(plain.tagName, 'SPAN', 'without a copy action it is plain text');
});

test('grants: the row menu copies the whole id and the command', async () => {
  const { page, copied } = await open();
  const row = rows(page.el)[0];
  $(row, '.z-menu button').click();
  button(document.body, 'Copy ID').click();
  assert.equal(copied.at(-1)?.length, 16, 'the whole id, not the short one');
  $(row, '.z-menu button').click();
  button(document.body, 'Copy CLI command').click();
  assert.match(copied.at(-1) ?? '', /^zaslon grant add 'AGENTS\.md' '\.husky\/\*' --under ~\/work\/worktrees --for /);
  page.destroy?.();
});

test('grants: with no grants the tab offers two files to start from', async () => {
  const ctx = adminContext({ params: { tab: 'grants' }, realDialogs: true });
  for (const g of (await ctx.admin.grants()).items) await ctx.admin.revokeGrant(g.id);
  const page = approvals(ctx);
  document.body.appendChild(page.el);
  await settle();
  assert.match(page.el.textContent ?? '', /No grants/);
  assert.deepEqual($$(page.el, '.z-quickchip').map((c) => c.textContent), ['AGENTS.md', '.husky/*']);
  page.destroy?.();
});
