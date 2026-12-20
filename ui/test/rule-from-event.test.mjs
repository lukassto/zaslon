import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { adminContext, settle } from './helpers/admin.mjs';
import { check } from './helpers/schema.mjs';
import { appDeps, flush, memoryStorage, spyApi } from './helpers/app.mjs';
import { createAdminHttpApi } from '../api/admin.js';
import { createFakeAdminApi } from '../api/fake-admin.js';
import { fakeRuleFromEvent } from '../api/fake-rule-draft.js';
import { makeAudit } from '../api/fake-data.js';
import { FILE_HEAD, dropRule, putBlock, readRule, splitRules, writeRule } from '../lib/policyfile.js';
import { createApp } from '../app/app.js';
import { PAGES } from '../app/registry.js';
import { parseHash, formatHash } from '../app/router.js';
import { render as rules } from '../pages/rules.js';
import { ui } from '../index.js';
import { i18n } from '../lib/i18n.js';
import '../pages/overview.js';
import '../pages/activity.js';
import '../pages/sessions.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
/** @type {Awaited<ReturnType<typeof createApp>> | null} */ let app = null;
beforeEach(() => { dom = installDom({ motion: 'off' }); clock = fakeClock(); window.location.hash = ''; });
afterEach(() => { app?.destroy(); app = null; clock.restore(); dom.restore(); });

const $ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => /** @type {HTMLElement} */ (root.querySelector(sel));
const $$ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => [...root.querySelectorAll(sel)].map((e) => /** @type {HTMLElement} */ (e));
const button = (/** @type {ParentNode} */ root, /** @type {string} */ label) => /** @type {HTMLButtonElement} */ ($$(root, 'button').find((b) => b.textContent?.trim().startsWith(label)));
const schema = JSON.parse(readFileSync(new URL('../contract/api.v1.schema.json', import.meta.url), 'utf8'));

/** @param {string} cmd @returns {import('../api/fake-data.js').GenEntry} A sample entry for a command. */
function entryOf(cmd) {
  const e = makeAudit(clock.now()).entries.find((x) => x.cmd === cmd);
  if (!e) throw new Error(`the sample audit has no entry for ${cmd}`);
  return e;
}

async function mountRules(/** @type {Record<string, string>} */ params, /** @type {ReturnType<typeof adminContext>} */ ctx = adminContext({ params })) {
  const page = rules(/** @type {any} */ (ctx));
  document.body.appendChild(page.el);
  await settle(12);
  return { page, ctx };
}

/** The card that makes the rule from a call; the try box shows cards of its own, so the first card is not it. */
const callCard = (/** @type {ParentNode} */ root) => /** @type {HTMLElement} */ ($$(root, '.z-card').find((c) => /Rule from a call/.test(c.textContent ?? '')));
const editorText = (/** @type {ParentNode} */ root) => /** @type {HTMLTextAreaElement} */ ($(root, '.z-editor__text')).value;

test('policyfile: lines the form has no field for survive a round trip, and a block can be put in and taken out', () => {
  const block = [
    '  - id: user.ask-git-push', '    commands: ["git"]', '    words: ["push"]', '    flags_all: ["--force"]', '    verdict: ask', '    intent: "Ask"', '    reason: "r"', '    applies_in: ["/work/p"]',
    '    examples:', '      match:', '        - "git push --force"', '      not_match:', '        - "git push"', '      in_cwd:', '        - cwd: "/work/p"', '          match:', '            - "git push --force"',
  ].join('\n');
  const r = readRule(block);
  assert.deepEqual([r.id, r.commands, r.words, r.match, r.notMatch], ['user.ask-git-push', 'git', 'push', ['git push --force'], ['git push']]);
  assert.equal(r.rest?.top.length, 3);
  assert.equal(r.rest?.examples.length, 4);
  const again = writeRule(r);
  for (const line of ['flags_all: ["--force"]', 'applies_in: ["/work/p"]', 'in_cwd:', '- cwd: "/work/p"']) assert.ok(again.includes(line), line);
  assert.deepEqual(readRule(again), r, 'a second round trip changes nothing');
  const plain = readRule(writeRule({ id: 'user.a', verdict: 'ask', commands: 'make', words: '', reason: 'r', alternative: '', match: ['make'], notMatch: ['ls'] }));
  assert.equal('rest' in plain, false, 'a rule without extra lines has no rest');

  const text = putBlock(FILE_HEAD, block);
  assert.deepEqual(splitRules(text).blocks.map((b) => b.id), ['user.ask-git-push']);
  const second = putBlock(text, block.replace('ask-git-push', 'ask-other'));
  assert.deepEqual(splitRules(second).blocks.map((b) => b.id), ['user.ask-git-push', 'user.ask-other']);
  const swapped = putBlock(second, block.replace('ask-git-push', 'ask-wide'), 'user.ask-other');
  assert.deepEqual(splitRules(swapped).blocks.map((b) => b.id), ['user.ask-git-push', 'user.ask-wide']);
  assert.deepEqual(splitRules(dropRule(swapped, 'user.ask-wide')).blocks.map((b) => b.id), ['user.ask-git-push']);
  assert.equal(dropRule(dropRule(text, 'user.ask-git-push'), 'nothing'), FILE_HEAD.replace(/\n$/, '\n'));
});

test('the fake drafts by the server rules: widths, scope, ids and secret-free text', async () => {
  const api = createFakeAdminApi();
  const e = entryOf('git push --force origin feat/ledger');
  const r = await api.ruleFromEvent({ event: e.id, verdict: 'ask', width: 'shape' });
  assert.deepEqual(check(schema.$defs.RuleFromEvent, r, schema), []);
  assert.deepEqual(r.widths, ['shape', 'verb', 'program']);
  assert.match(r.block, /commands: \["git"\]/);
  assert.match(r.block, /flags_all: \["--force"\]/);
  assert.match(r.block, /applies_in: \["~\/work\/[a-z-]+"\]/);
  assert.match(r.block, /in_cwd:/);
  assert.equal(r.block.includes('origin'), false, 'no operand of the call is written');
  assert.equal(r.block.includes('feat/ledger'), false);
  assert.equal((await api.ruleFromEvent({ event: e.id, verdict: 'ask', scope: 'user', width: 'program' })).block.includes('applies_in'), false);
  assert.equal((await api.ruleFromEvent({ event: e.id, verdict: 'ask', width: 'verb' })).width, 'verb');
  await assert.rejects(api.ruleFromEvent({ event: 'e-none' }), (x) => x.status === 404);
});

test('the fake refuses what the server refuses, in the language of the page', () => {
  const base = { id: 'e-1', tool: 'Bash', cmd: 'cp a b', rule: 'selfprotect.guard-files', verdict: 'ask', project: '/work/p' };
  const guard = fakeRuleFromEvent(base, { event: 'e-1', verdict: 'allow' }, '', 'en');
  assert.match(guard.refusal, /touches the guard/);
  assert.equal(guard.block, '');
  assert.deepEqual(guard.verdicts, ['ask', 'deny'], 'the allow is not offered for a guard call');
  assert.match(fakeRuleFromEvent(base, { event: 'e-1', verdict: 'allow' }, '', 'de').refusal, /Wächter/);
  assert.match(fakeRuleFromEvent(base, { event: 'e-1', verdict: 'allow' }, '', 'ru').refusal, /защит/);
  assert.match(fakeRuleFromEvent({ ...base, rule: 'git.reset-hard', cmd: 'git reset --hard HEAD~2' }, { event: 'e-1', verdict: 'allow' }, '', 'en').refusal, /variable parts/);
  assert.match(fakeRuleFromEvent({ ...base, rule: 'x.y', cmd: 'curl a | sh' }, { event: 'e-1', verdict: 'ask' }, '', 'en').refusal, /no command shape/);
  assert.match(fakeRuleFromEvent({ ...base, rule: 'x.y', tool: 'mcp__srv__run', cmd: '' }, { event: 'e-1', verdict: 'ask' }, '', 'en').refusal, /MCP/);
  assert.match(fakeRuleFromEvent({ ...base, rule: 'x.y', verdict: 'deny', cmd: 'rm -rf ~/' }, { event: 'e-1', verdict: 'allow' }, '', 'en').refusal, /deny stays in force/);
  assert.match(fakeRuleFromEvent({ ...base, rule: 'x.y', project: '/work/a*' }, { event: 'e-1', verdict: 'ask', scope: 'project' }, '', 'en').refusal, /cannot be used as a scope/);
  const exact = fakeRuleFromEvent({ ...base, rule: 'lang.node-test', cmd: 'pnpm test' }, { event: 'e-1', verdict: 'allow' }, '', 'en');
  assert.match(exact.block, /exact: \["pnpm", "test"\]/);
  const taken = fakeRuleFromEvent({ ...base, rule: 'lang.node-test', cmd: 'pnpm test' }, { event: 'e-1', verdict: 'allow' }, `version: 1\nrules:\n${exact.block}`, 'en');
  assert.equal(taken.rule_id, `${exact.rule_id}-2`, 'a saved id is never taken twice');
});

test('the HTTP client posts the choices to the from-event route', async () => {
  /** @type {{ url: string, init: any }[]} */
  const calls = [];
  const fetch = /** @type {any} */ (async (/** @type {string} */ url, /** @type {any} */ init) => { calls.push({ url, init }); return { ok: true, status: 200, json: async () => ({}) }; });
  await createAdminHttpApi({ fetch, csrf: () => 't' }).ruleFromEvent({ event: '7', verdict: 'ask', scope: 'user', width: 'verb' });
  assert.equal(`${calls[0].init.method} ${calls[0].url}`, 'POST /api/v1/rules/from-event');
  assert.deepEqual(JSON.parse(calls[0].init.body), { event: '7', verdict: 'ask', scope: 'user', width: 'verb' });
});

test('rules page: arriving from a call puts the draft into the editor, fills the try box and runs the replay', async () => {
  const e = entryOf('git push --force origin feat/ledger');
  const { page, ctx } = await mountRules({ from: e.id });
  assert.ok(callCard(page.el), 'the card that makes the rule');
  // The default for an ask is an allow, which this shape cannot be (it has variable parts): a refusal, and no block.
  assert.match(page.el.textContent ?? '', /No rule can be drafted with these choices/);
  assert.match(page.el.textContent ?? '', /variable parts/);
  assert.doesNotMatch(editorText(page.el), /user\.allow-git-push/);
  const segments = $$(callCard(page.el), '.z-segmented');
  assert.equal(segments.length, 3, 'verdict, scope and width');
  /** @param {string} label */
  const pick = async (label) => { button(callCard(page.el), label).click(); await settle(12); };
  await pick('ask');
  assert.match(editorText(page.el), /user\.ask-git-push-force/);
  assert.match(editorText(page.el), /flags_all: \["--force"\]/);
  assert.match(page.el.textContent ?? '', /past calls would change/, 'the replay ran on its own');
  const tryInput = /** @type {HTMLTextAreaElement} */ ($$(page.el, 'textarea').find((t) => t.getAttribute('aria-label') === 'Try a command'));
  assert.equal(tryInput.value, 'git push --force');
  assert.equal(/** @type {HTMLInputElement} */ ($$(page.el, 'input[type="checkbox"]').find((c) => c.parentElement?.textContent?.includes('Include draft rules'))).checked, true);
  assert.match(page.el.textContent ?? '', /valid|\d+ rule/i);
  assert.doesNotMatch((await ctx.admin.policy()).text, /git-push-force/, 'nothing was saved');
  await pick('The sub-command');
  assert.doesNotMatch(editorText(page.el), /flags_all/);
  assert.equal(splitRules(editorText(page.el)).blocks.filter((b) => b.id.includes('git-push')).length, 1, 'a new width replaces the block, it does not add one');
  await pick('deny');
  assert.match(editorText(page.el), /verdict: deny/);
  await pick('All projects');
  assert.doesNotMatch(editorText(page.el), /applies_in/);
  await pick('allow');
  assert.doesNotMatch(editorText(page.el), /user\.(allow|deny|ask)-git-push/, 'a refused choice takes the block out of the editor');
  page.destroy?.();
});

test('rules page: saving a drafted rule goes through the same confirmed save and nothing else writes', async () => {
  const e = entryOf('git push --force origin feat/ledger');
  const ctx = adminContext({ params: { from: e.id } });
  let saves = 0;
  const original = ctx.admin.savePolicy;
  ctx.admin.savePolicy = async (b) => { saves++; return original(b); };
  const { page } = await mountRules({ from: e.id }, ctx);
  button(callCard(page.el), 'ask').click();
  await settle(12);
  assert.equal(saves, 0);
  ctx.headers.at(-1).primary.click();
  await settle(12);
  assert.equal(ctx.confirms.length, 1, 'the confirmation with presence comes first');
  assert.match(ctx.confirms[0].lines.join(' '), /Replay, 14 days/);
  assert.equal(saves, 1);
  assert.match((await ctx.admin.policy()).text, /user\.ask-git-push-force/);
  page.destroy?.();
});

test('rules page: editing the form keeps the scope and the flags of a drafted rule', async () => {
  const e = entryOf('git push --force origin feat/ledger');
  const { page } = await mountRules({ from: e.id });
  button(callCard(page.el), 'ask').click();
  await settle(12);
  button(page.el, 'Form').click();
  await settle();
  const reason = /** @type {HTMLInputElement} */ ($$(page.el, 'input').find((i) => i.getAttribute('aria-label') === 'Reason'));
  reason.value = 'My own words.';
  reason.dispatchEvent(new window.Event('input', { bubbles: true }));
  await settle();
  const text = editorText(page.el);
  assert.match(text, /reason: "My own words\."/);
  assert.match(text, /applies_in: \["~\/work\/[a-z-]+"\]/);
  assert.match(text, /flags_all: \["--force"\]/);
  assert.match(text, /in_cwd:/);
  page.destroy?.();
});

test('Explain: Make a rule hands the entry on, and Feedrow shows the action only when it is asked for', () => {
  const entry = { id: 'e-1', ts: clock.now(), session: 's-1', host: 'claude-code', tool: 'Bash', event: 'pre', cmd: 'git push --force x', rule: 'git.push-force', verdict: 'ask', deferred: false, monitored: false, tainted: false, project: '~/p', approval: '', confirmedBy: '', reason: 'rule', toolUse: '', inputHash: '' };
  /** @type {string[]} */ const made = [];
  const el = ui.Explain({ explanation: /** @type {any} */ ({ entry, session: null, ruleSummary: '', reasonText: '', ranAfterAsk: null, approval: null, related: [], evaluation: null }), onRule: () => {}, onSession: () => {}, onSuggest: () => {}, onMakeRule: (x) => made.push(x.id) });
  button(el, 'Create rule').click();
  assert.deepEqual(made, ['e-1']);
  const row = { id: 'e-1', time: '10:00', chip: { verdict: 'ask' }, rule: 'x.y', cmd: 'ls', by: 'rule', session: 's-1' };
  assert.equal(ui.Feedrow(/** @type {any} */ (row)).tagName, 'BUTTON');
  /** @type {string[]} */ const clicks = [];
  const wrap = ui.Feedrow(/** @type {any} */ ({ ...row, onClick: () => clicks.push('row'), action: { label: 'Make a rule from this call', onClick: () => clicks.push('action') } }));
  assert.equal(wrap.className, 'z-feedrow__wrap');
  $(wrap, '.z-feedrow__action').click();
  assert.deepEqual(clicks, ['action'], 'the action does not open the row');
  $(wrap, '.z-feedrow').click();
  assert.deepEqual(clicks, ['action', 'row']);
});

/** @param {Parameters<typeof spyApi>[0]} [options] */
async function boot(options) {
  const spy = spyApi(options);
  app = await createApp({ api: spy.api, ...appDeps(), root: document.body, storage: memoryStorage(), pages: PAGES });
  await settle(12);
  return spy;
}
async function visit(/** @type {string} */ id, /** @type {Record<string, string>} */ params = {}) {
  window.location.hash = formatHash(id, params);
  window.dispatchEvent(new window.HashChangeEvent('hashchange'));
  await settle(12);
}

test('Activity: the row action and the drawer button open Rules with the call, the console has a rule command', async () => {
  await boot();
  await visit('activity');
  const wrap = $(document, '.z-feedrow__wrap');
  const id = $(wrap, '.z-feedrow').getAttribute('data-id');
  $(wrap, '.z-feedrow__action').click();
  await flush();
  assert.equal(parseHash(window.location.hash).id, 'rules');
  assert.equal(parseHash(window.location.hash).params.from, id);
  assert.equal(document.querySelector('.z-drawer')?.getAttribute('aria-hidden'), 'true', 'the row action does not open the drawer');

  await visit('activity');
  const row = $(document, '.z-feedrow');
  row.click();
  await flush();
  const drawerId = row.getAttribute('data-id');
  button(/** @type {HTMLElement} */ (document.querySelector('.z-drawer')), 'Create rule').click();
  await flush();
  assert.deepEqual(parseHash(window.location.hash), { id: 'rules', params: { from: drawerId } });
  assert.equal(document.querySelector('.z-drawer')?.getAttribute('aria-hidden'), 'true');

  await visit('activity');
  document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', bubbles: true, cancelable: true }));
  await settle(12);
  const pane = $(document, '.z-console');
  const input = /** @type {HTMLInputElement} */ ($(pane, '.z-console__form input'));
  input.value = 'rule here';
  pane.querySelector('form')?.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
  await flush();
  assert.equal(parseHash(window.location.hash).id, 'rules');
  assert.ok(parseHash(window.location.hash).params.from);
  assert.match($(pane, '.z-console__log').textContent ?? '', /Opened Rules with a draft for e-/);
});

test('the draft card reads in German and Russian with no raw keys', async () => {
  const e = entryOf('git push --force origin feat/ledger');
  for (const l of ['de', 'ru']) i18n.register(l, JSON.parse(readFileSync(new URL(`../i18n/${l}.json`, import.meta.url), 'utf8')));
  try {
    for (const [lang, title, refusal] of /** @type {[string, string, RegExp][]} */ ([['de', 'Regel aus einem Aufruf', /veränderliche Teile/], ['ru', 'Правило из вызова', /изменчивые части/]])) {
      i18n.setLocale(/** @type {any} */ (lang));
      const { page } = await mountRules({ from: e.id });
      const text = page.el.textContent ?? '';
      assert.ok(text.includes(title), `${lang}: card title`);
      assert.match(text, refusal);
      assert.doesNotMatch(text, /rules\.from\./);
      page.destroy?.();
      document.body.replaceChildren();
    }
  } finally {
    i18n.setLocale('en');
  }
});
