import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { adminContext, settle } from './helpers/admin.mjs';
import { fakeClock, installDom } from './helpers/dom.mjs';
import { render as settings } from '../pages/settings.js';
import { AUTOSAVE_MS } from '../lib/autosave.js';

/** @type {ReturnType<typeof installDom>} */
let dom;
/** @type {ReturnType<typeof fakeClock>} */
let clock;
beforeEach(() => { dom = installDom({ motion: 'off' }); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

const $ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => /** @type {HTMLElement} */ (root.querySelector(sel));
const $$ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => [...root.querySelectorAll(sel)].map((e) => /** @type {HTMLElement} */ (e));
/** Lets the pause after the last edit pass, so the page saves, and waits for the save to end. */
const autosave = async () => {
  clock.tick(AUTOSAVE_MS);
  await settle(12);
};
const button = (/** @type {ParentNode} */ root, /** @type {string} */ label) => /** @type {HTMLButtonElement} */ ($$(root, 'button').find((b) => b.textContent?.trim().startsWith(label)));
/** Mounts a page into the document and lets its first loads settle. */
async function open(/** @type {(ctx: any) => { el: HTMLElement, destroy?: () => void }} */ mount, /** @type {any} */ ctx) {
  const page = mount(ctx);
  document.body.appendChild(page.el);
  await settle();
  return page;
}

test('settings: five sub-pages in a column, the one from the route, old addresses land on the page that holds them', async () => {
  const ctx = adminContext({ params: { tab: 'appearance' } });
  const page = await open(settings, ctx);
  assert.deepEqual($$(page.el, '.z-tabs__tab').map((t) => t.textContent), ['Appearance', 'Notifications', 'Approvals and security', 'Data and logs', 'About']);
  assert.equal($(page.el, '.z-tabs').dataset.dir, 'column');
  assert.equal($(page.el, '.z-tabs__tab[aria-selected="true"]').textContent, 'Appearance');
  assert.equal($$(page.el, '.z-presettile').length, 3);
  assert.equal($$(page.el, '.z-savebar').length, 0, 'no save bar: the forms save by themselves');
  page.destroy?.();
  for (const [old, now] of [['general', 'Appearance'], ['theme', 'Appearance'], ['approvals', 'Approvals and security'], ['notify', 'Notifications']]) {
    const p = await open(settings, adminContext({ params: { tab: old } }));
    assert.equal($(p.el, '.z-tabs__tab[aria-selected="true"]').textContent, now, old);
    p.destroy?.();
  }
});

test('settings about: the lockup, version, update and author link, hairline sections, safe external links and a link to Health', async () => {
  const ctx = adminContext({ params: { tab: 'about' } });
  const page = await open(settings, ctx);
  assert.equal($$(page.el, '.z-card').length, 0, 'sections, not cards');
  assert.equal($(page.el, '.z-logo[data-size="lockup"]').getAttribute('role'), 'img');
  assert.deepEqual($$(page.el, '.z-formrow__section h3').map((h) => h.textContent), ['Product', 'Network', 'Trust', 'Your files', 'Credits and links']);
  assert.match(page.el.textContent ?? '', new RegExp(`Zaslon ${(await ctx.admin.health()).version}`), 'one version for the footer and the page');
  const author = $$(page.el, 'a').find((a) => a.textContent === 'Lukas Stoll');
  assert.equal(author?.getAttribute('href'), 'https://lukasstoll.com');
  assert.equal(author?.getAttribute('target'), '_blank');
  assert.match(author?.getAttribute('rel') ?? '', /noopener/);
  assert.match(author?.parentElement?.textContent ?? '', /Made by/);
  const external = $$(page.el, 'a[target="_blank"]');
  assert.equal(external.length, 8, 'the author, four links of the credits and one proof link for each of three network claims');
  assert.ok(external.every((a) => a.getAttribute('rel') === 'noopener noreferrer' && /^https:\/\/(github\.com\/|lukasstoll\.com$)/.test(a.getAttribute('href') ?? '')));
  const proofs = external.filter((a) => a.textContent === 'How this is checked');
  assert.ok(proofs.length === 3 && proofs.every((a) => a.getAttribute('href').endsWith('/docs/explanation/architecture.md#the-network-precisely')), 'the hook, the dashboard and the telemetry claim each link to where they are checked');
  assert.equal($(page.el, 'a[href="#/health"]').textContent, 'Open Health');
  assert.ok($$(page.el, '.z-cli code').some((c) => c.textContent === 'zaslon licenses'));
  assert.ok($$(page.el, '.z-cli code').some((c) => c.textContent === 'zaslon update'));
  page.destroy?.();
});

test('settings appearance: a preset previews at once, saves after a pause through the confirmation, and a declined one goes back', async () => {
  const ctx = adminContext({ params: { tab: 'appearance' } });
  const page = await open(settings, ctx);
  $$(page.el, '.z-presettile').find((t) => t.textContent?.includes('Harbor'))?.click();
  assert.equal(document.documentElement.dataset.theme, 'harbor-light');
  assert.match(page.el.textContent ?? '', /Current: Harbor/);
  assert.equal(ctx.confirms.length, 0, 'nothing is asked while the person is still choosing');
  await autosave();
  assert.equal(ctx.confirms.length, 1);
  assert.equal((await ctx.admin.settings()).theme.preset, 'harbor');
  assert.equal(ctx.toasts.at(-1).message, 'Saved');
  page.destroy?.();
  const declined = adminContext({ params: { tab: 'appearance' }, confirm: false });
  const page2 = await open(settings, declined);
  $$(page2.el, '.z-presettile').find((t) => t.textContent?.includes('Harbor'))?.click();
  await autosave();
  assert.equal(document.documentElement.dataset.theme, 'dark', 'the stored look is back');
  assert.equal((await declined.admin.settings()).theme.preset, 'gate');
  page2.destroy?.();
});

test('settings appearance: the mode control, an accent and the app name change the live theme', async () => {
  const ctx = adminContext({ params: { tab: 'appearance' } });
  const page = await open(settings, ctx);
  button(page.el, 'Light').click();
  assert.equal(document.documentElement.dataset.theme, 'light');
  $$(page.el, '.z-swatchrow__swatch')[1].click();
  assert.equal(document.documentElement.style.getPropertyValue('--c-accent'), '#7C9CFF');
  const name = /** @type {HTMLInputElement} */ ($$(page.el, 'input').find((i) => i.getAttribute('aria-label') === 'App name'));
  name.value = 'Harbor <Guard>';
  name.dispatchEvent(new window.Event('input', { bubbles: true }));
  assert.equal(ctx.theme.get().appName, 'Harbor Guard');
  page.destroy?.();
});

test('settings appearance: a look that only the sidebar button changed is not saved on arrival or on leaving', async () => {
  const ctx = adminContext({ params: { tab: 'appearance' } });
  ctx.theme.setMode('light');
  const page = await open(settings, ctx);
  await autosave();
  page.destroy?.();
  await settle();
  assert.equal(ctx.confirms.length, 0, 'no write prompt for something the person did not do here');
});

test('settings appearance: a save that fails says why and keeps the look, the next change tries again', async () => {
  const failing = adminContext({ params: { tab: 'appearance' }, failSave: true });
  const page = await open(settings, failing);
  button(page.el, 'Light').click();
  await autosave();
  assert.match(failing.toasts.at(-1).message, /Not saved/);
  assert.equal(document.documentElement.dataset.theme, 'light', 'the look stays');
  page.destroy?.();
});

test('settings appearance: import applies a valid file and names the problem in a bad one; export fills the box', async () => {
  const ctx = adminContext({ params: { tab: 'appearance' } });
  const page = await open(settings, ctx);
  button(page.el, 'Export').click();
  const box = /** @type {HTMLTextAreaElement} */ ($$(page.el, 'textarea').find((t) => t.getAttribute('aria-label') === 'theme.yml'));
  assert.match(box.value, /^version: 1\npreset: gate/);
  box.value = box.value.replace('mode: dark', 'mode: light');
  button(page.el, 'Apply import').click();
  assert.equal(ctx.theme.get().mode, 'light');
  box.value = 'version: 2';
  button(page.el, 'Apply import').click();
  assert.match(page.el.textContent ?? '', /Import failed: version must be 1/);
  page.destroy?.();
});

test('settings: a form saves a moment after the last edit through the confirmation, and the analyst access is off by default', async () => {
  const ctx = adminContext({ params: { tab: 'security' } });
  const page = await open(settings, ctx);
  const idle = /** @type {HTMLInputElement} */ ($$(page.el, 'input').find((i) => i.getAttribute('aria-label') === 'Idle timeout (minutes)'));
  for (const v of ['4', '45']) {
    idle.value = v;
    idle.dispatchEvent(new window.Event('input', { bubbles: true }));
  }
  assert.equal(ctx.confirms.length, 0, 'nothing is asked mid-typing');
  await autosave();
  assert.equal(ctx.confirms.length, 1, 'one confirmation for the finished number');
  assert.match(ctx.confirms[0].lines[0], /idle: 30 to 45/);
  assert.equal((await ctx.admin.settings()).idle_timeout_minutes, 45);
  assert.equal(ctx.toasts.at(-1).message, 'Saved');
  page.destroy?.();
  const refused = adminContext({ params: { tab: 'security' }, confirm: false });
  const page3 = await open(settings, refused);
  const idle3 = /** @type {HTMLInputElement} */ ($$(page3.el, 'input').find((i) => i.getAttribute('aria-label') === 'Idle timeout (minutes)'));
  idle3.value = '45';
  idle3.dispatchEvent(new window.Event('input', { bubbles: true }));
  await autosave();
  assert.equal((await refused.admin.settings()).idle_timeout_minutes, 30);
  assert.equal(/** @type {HTMLInputElement} */ ($$(page3.el, 'input').find((i) => i.getAttribute('aria-label') === 'Idle timeout (minutes)')).value, '30', 'a declined change is not left in the field');
  page3.destroy?.();
  const data = adminContext({ params: { tab: 'data' } });
  const page2 = await open(settings, data);
  const sw = $(page2.el, '.z-switch');
  assert.equal(sw.getAttribute('aria-checked'), 'false');
  assert.match(page2.el.textContent ?? '', /Off by default/);
  sw.click();
  await settle();
  assert.equal(sw.getAttribute('aria-checked'), 'true');
  assert.match(data.confirms[0].loosens, /read the audit history/);
  page2.destroy?.();
});

test('settings: the language row saves through the confirmation and applies the language at once', async () => {
  const ctx = adminContext({ params: { tab: 'appearance' } });
  const page = await open(settings, ctx);
  const select = /** @type {HTMLSelectElement} */ ($$(page.el, 'select').find((i) => i.getAttribute('aria-label') === 'Language'));
  assert.deepEqual([...select.options].map((o) => o.textContent), ['System default', 'English', 'Deutsch', 'Русский']);
  assert.equal(select.value, 'system');
  select.value = 'de';
  select.dispatchEvent(new window.Event('change', { bubbles: true }));
  await autosave();
  assert.match(ctx.confirms[0].lines[0], /language: system to de/);
  assert.equal((await ctx.admin.settings()).language, 'de');
  assert.deepEqual(ctx.languages, ['de']);
  page.destroy?.();
});
