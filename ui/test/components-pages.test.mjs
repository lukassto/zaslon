import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { ui } from '../index.js';
import { hasState } from '../lib/dom.js';
import { formatAgo, formatDay, shortSession } from '../lib/format.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

const groups = [
  { id: 'verdict', label: 'Verdict', options: [{ value: 'allow', label: 'allow', count: 5, verdict: /** @type {'allow'} */ ('allow') }, { value: 'ask', label: 'ask', count: 2, verdict: /** @type {'ask'} */ ('ask') }] },
  { id: 'rule', label: 'Rule', options: ['a', 'b', 'c', 'd', 'e'].map((v, i) => ({ value: v, label: v, count: 10 - i })) },
];

test('Facets: groups open on a selection, extra options fold into Other, toggles report', () => {
  const calls = [];
  const f = ui.Facets({ topN: 2, onToggle: (g, v) => calls.push([g, v]) });
  document.body.appendChild(f.el);
  f.update(groups, {});
  assert.equal(f.el.querySelectorAll('.z-facets__option').length, 0, 'closed groups show no options');
  /** @type {HTMLElement} */ (f.el.querySelectorAll('.z-facets__toggle')[1]).click();
  assert.equal(f.el.querySelectorAll('.z-facets__option').length, 2, 'top two only');
  const other = /** @type {HTMLElement} */ (f.el.querySelector('.z-facets__other'));
  assert.match(other.textContent ?? '', /Other \(3\)/);
  other.click();
  assert.equal(f.el.querySelector('.z-facets__other')?.getAttribute('aria-expanded'), 'true');
  assert.equal(f.el.querySelectorAll('.z-facets__rest .z-facets__option').length, 3);
  /** @type {HTMLElement} */ (f.el.querySelector('[data-id="rule"][data-value="a"]')).click();
  assert.deepEqual(calls, [['rule', 'a']]);
  f.update(groups, { verdict: ['ask'], rule: ['e'] });
  assert.equal(f.el.querySelector('[data-id="verdict"][data-value="ask"]')?.getAttribute('aria-pressed'), 'true');
  assert.equal(f.el.querySelector('[data-id="rule"][data-value="e"]')?.getAttribute('aria-pressed'), 'true', 'a selection inside Other opens it');
  assert.equal(f.el.querySelector('.z-chip')?.textContent, 'allow', 'verdict options show the chip');
  const filters = /** @type {HTMLElement} */ (f.el.querySelector('.z-facets__filters'));
  assert.match(filters.textContent ?? '', /Filters2/, 'the narrow-screen button counts the active filters');
  assert.equal(filters.getAttribute('aria-expanded'), 'false');
  filters.click();
  assert.equal(f.el.querySelector('.z-facets__filters')?.getAttribute('aria-expanded'), 'true');
  assert.ok(f.el.getAttribute('data-state')?.includes('open'));
});

test('Facets: keyboard focus stays on the same option after a repaint', () => {
  const f = ui.Facets({ open: ['rule'], onToggle: () => {} });
  document.body.appendChild(f.el);
  f.update(groups, {});
  /** @type {HTMLElement} */ (f.el.querySelector('[data-id="rule"][data-value="b"]')).focus();
  f.update(groups, { rule: ['b'] });
  assert.equal(document.activeElement?.getAttribute('data-value'), 'b');
});

test('FilterChips: one chip per filter, pressing removes, empty list renders nothing', () => {
  const removed = [];
  const c = ui.FilterChips({ onRemove: (id) => removed.push(id) });
  c.update([{ id: 'a', label: 'Verdict: ask' }, { id: 'b', label: 'Rule: x' }]);
  assert.equal(c.el.children.length, 2);
  /** @type {HTMLElement} */ (c.el.children[1]).click();
  assert.deepEqual(removed, ['b']);
  c.update([]);
  assert.equal(c.el.children.length, 0);
});

test('Hourbars: stack heights are relative to the busiest hour', () => {
  const b = ui.Hourbars({ labels: ['a', 'b', 'c'] });
  b.update([{ allow: 4, ask: 0, deny: 0 }, { allow: 2, ask: 1, deny: 1 }]);
  const bins = b.el.querySelectorAll('.z-hourbars__bin');
  assert.equal(bins.length, 2);
  const h = (/** @type {number} */ bin, /** @type {string} */ v) => /** @type {HTMLElement} */ (bins[bin].querySelector(`[data-verdict="${v}"]`)).style.getPropertyValue('--_h');
  assert.equal(h(0, 'allow'), '100%');
  assert.equal(h(1, 'allow'), '50%');
  assert.equal(h(1, 'deny'), '25%');
  assert.equal(bins[1].getAttribute('title'), '0 h ago: 2 allow, 1 ask, 1 deny');
  b.update([{ allow: 1, ask: 0, deny: 0 }, { allow: 1, ask: 0, deny: 0 }], 4);
  assert.equal(b.el.querySelectorAll('.z-hourbars__bin')[0].getAttribute('title'), '4 to 8 h ago: 1 allow, 0 ask, 0 deny', 'a wider bar says which hours it covers');
});

test('Lanes: ticks, release bars and taint flags sit at their time; labels and ticks report', () => {
  const picked = [];
  const l = ui.Lanes({ ranges: [{ value: 1000, label: 'Short' }, { value: 2000, label: 'Long' }], range: 1000, onRange: (r) => picked.push(['range', r]), onSelect: (id) => picked.push(['lane', id]), onTick: (id) => picked.push(['tick', id]) });
  const now = clock.now();
  const session = { id: 's-abcdef', hosts: ['h'], projects: ['~/x'], first: now, last: now, live: true, tainted: true, stats: { calls: 1, asks: 0, denies: 0 } };
  l.update([{ session, ticks: [{ id: 'e-1', ts: now - 500, verdict: 'ask', outcome: 'stopped', cmd: 'c' }], releases: [{ id: 'r', title: 't', from: now - 800, to: now }], taintAt: now - 900 }], 1000);
  const tick = /** @type {HTMLElement} */ (l.el.querySelector('.z-lanes__tick'));
  assert.equal(tick.style.getPropertyValue('--_at'), '50%');
  assert.ok(hasState(tick, 'stopped'));
  assert.equal(/** @type {HTMLElement} */ (l.el.querySelector('.z-lanes__release')).style.getPropertyValue('--_w'), '80%');
  assert.equal(/** @type {HTMLElement} */ (l.el.querySelector('.z-lanes__taint')).style.getPropertyValue('--_at'), '10%');
  assert.equal(l.el.querySelectorAll('.z-lanes__mark').length, 5);
  tick.click();
  /** @type {HTMLElement} */ (l.el.querySelector('.z-lanes__label')).click();
  const select = /** @type {HTMLSelectElement} */ (l.el.querySelector('select'));
  select.value = 'Long';
  select.dispatchEvent(new window.Event('change', { bubbles: true }));
  assert.deepEqual(picked, [['tick', 'e-1'], ['lane', 's-abcdef'], ['range', 2000]]);
  assert.equal(l.el.querySelector('.z-lanes__label b')?.textContent, shortSession('s-abcdef'));
  assert.equal(l.el.querySelector('.z-lanes__label span')?.textContent, 'x', 'the label names the project folder, so two lanes of one agent differ');
  assert.match(l.el.querySelector('.z-lanes__label')?.getAttribute('title') ?? '', /h · ~\/x/, 'the tooltip keeps the agent and the full directory');
  l.update([{ session: { ...session, projects: [] }, ticks: [], releases: [] }], 1000);
  assert.equal(l.el.querySelector('.z-lanes__label span')?.textContent, 'h', 'without a project the agent names the lane');
});

test('SessionList: marks the selected session and reports a pick', () => {
  const picked = [];
  const l = ui.SessionList({ onSelect: (id) => picked.push(id) });
  const mk = (/** @type {string} */ id, /** @type {boolean} */ live, /** @type {boolean} */ tainted) => ({ id, hosts: ['h'], projects: ['~/x'], first: clock.now() - 60000, last: clock.now(), live, tainted, stats: { calls: 3, asks: 2, denies: 1 } });
  l.update([mk('s-1', true, false), mk('s-2', false, true)], 's-2');
  const items = l.el.querySelectorAll('.z-sessionlist__item');
  assert.equal(items[1].getAttribute('aria-pressed'), 'true');
  assert.ok(items[1].querySelector('.z-sessionlist__badge'));
  assert.equal(items[0].querySelector('.z-sessionlist__badge'), null);
  assert.match(items[0].querySelector('.z-sessionlist__stats')?.textContent ?? '', /3 calls · 2 asks · 1 denies · 1 min ago/);
  /** @type {HTMLElement} */ (items[0]).click();
  l.select('s-1');
  assert.deepEqual(picked, ['s-1']);
  assert.equal(items[0].getAttribute('aria-pressed'), 'true');
  assert.equal(items[1].getAttribute('aria-pressed'), 'false');
});

test('Explain: layers, facts and the next step depend on the verdict, taint and approvals', () => {
  const base = /** @type {any} */ ({ entry: { id: 'e-1', ts: clock.now(), session: 's-1', host: 'claude-code', tool: 'Bash', event: 'pre', cmd: 'git push --force x', rule: 'git.push-force', verdict: 'allow', deferred: false, monitored: false, tainted: false, project: '~/p', approval: 'a-1', confirmedBy: 'ui', reason: 'approval', toolUse: '', inputHash: '' }, session: null, ruleSummary: 'D', reasonText: 'Lowered by approval a-1.', ranAfterAsk: null, approval: null, related: [], evaluation: { verdict: 'ask', rule: 'git.push-force', reason: 'rule', span: { start: 0, end: 8 }, layers: [{ name: 'embedded', verdict: 'ask', rule: 'git.push-force', decided: true }, { name: 'user', verdict: 'allow', rule: 'user.x', decided: false }] } });
  const calls = [];
  const props = (/** @type {any} */ e) => ({ explanation: e, onRule: (/** @type {string} */ id) => calls.push(['rule', id]), onSession: (/** @type {string} */ id) => calls.push(['session', id]), onSuggest: (/** @type {any} */ x) => calls.push(['suggest', x.id]) });
  const el = ui.Explain(props(base));
  assert.equal(el.querySelector('mark')?.textContent, 'git push');
  assert.equal(el.querySelectorAll('.z-explain__layers li').length, 2);
  assert.ok(hasState(/** @type {HTMLElement} */ (el.querySelector('.z-explain__layers li')), 'win'));
  assert.match(el.textContent ?? '', /Why: Lowered by approval a-1\./);
  assert.match(el.textContent ?? '', /Approval.*a-1 \(confirmed_by ui\)/);
  assert.match(el.textContent ?? '', /typed approval/);
  for (const b of el.querySelectorAll('button')) if (/Suggest approval|Open in Rules/.test(b.textContent ?? '') || b.textContent?.includes('git.push-force') || b.textContent?.includes('s-1')) b.click();
  assert.deepEqual(calls.map((c) => c[0]).sort(), ['rule', 'rule', 'session', 'suggest']);
  const denied = ui.Explain(props({ ...base, entry: { ...base.entry, verdict: 'deny' } }));
  assert.match(denied.textContent ?? '', /never lowered/);
  assert.equal(denied.textContent?.includes('Suggest approval'), false);
  assert.match(ui.Explain(props({ ...base, entry: { ...base.entry, tainted: true } })).textContent ?? '', /session is tainted/);
  const none = ui.Explain(props({ ...base, entry: { ...base.entry, rule: '' }, evaluation: null, ruleSummary: '', reasonText: '' }));
  assert.match(none.textContent ?? '', /No rule matched/);
  const recorded = ui.Explain(props({ ...base, entry: { ...base.entry, verdict: 'deny', cmd: '', host: '' }, evaluation: null }));
  assert.equal(recorded.textContent?.includes('No rule matched'), false, 'a rule decided: never say none matched');
  assert.match(recorded.querySelector('.z-explain__layers')?.textContent ?? '', /git\.push-force.*recorded decision, wins.*Replay not possible/s);
  assert.equal(recorded.querySelector('.z-codeblock'), null, 'no empty command box');
  assert.match(recorded.textContent ?? '', /Command text is not stored/);
  assert.equal(recorded.textContent?.includes('Host'), false, 'no row for an empty host');
  assert.ok(none.querySelector('.z-explain__desc') === null);
  assert.match(ui.Explain(props({ ...base, entry: { ...base.entry, verdict: 'ask', approval: '' }, ranAfterAsk: false })).textContent ?? '', /asked, the call did not run/);
});

test('Searchgroup and Stack and Facts and Checkrow compose their parts', () => {
  const g = ui.Searchgroup({ title: 'r.id', verdict: 'deny', meta: ['embedded'], count: '2 entries', why: 'because', rows: [ui.Tag('row')], actions: [ui.Tag('act')] });
  assert.equal(g.querySelectorAll('.z-searchgroup__meta').length, 1);
  assert.ok(g.querySelector('.z-searchgroup__why') && g.querySelector('.z-searchgroup__actions'));
  assert.equal(ui.Searchgroup({ title: 't', count: '0', rows: [] }).querySelector('.z-searchgroup__actions'), null);
  const s = ui.Stack({ children: [ui.Tag('a')], gap: 'lg', dir: 'aside' });
  assert.deepEqual([s.dataset.gap, s.dataset.dir], ['lg', 'aside']);
  assert.equal(ui.Facts({ rows: [['k', 'v'], ['n', ui.Tag('x')]] }).querySelectorAll('dt').length, 2);
  assert.equal(ui.Checkrow({ status: 'fail', title: 't', detail: 'd' }).dataset.status, 'fail');
});

test('time helpers: day labels, relative ages, short session ids', () => {
  const now = new Date(2026, 11, 10, 12, 0, 0).getTime();
  assert.equal(formatDay(now - 3600000, now), 'Today');
  assert.equal(formatDay(now - 86400000, now), 'Yesterday');
  assert.match(formatDay(now - 5 * 86400000, now), /\w{3}/);
  assert.deepEqual([5000, 30000, 300000, 7200000, 3 * 86400000].map((ms) => formatAgo(now - ms, now)), ['just now', '30 s ago', '5 min ago', '2 h ago', '3 d ago']);
  assert.equal(shortSession('s-7f3a2c'), '7f3a2c');
});

test('one Stack serves every layout: columns, rows, page grids, spread and alignment', () => {
  for (const dir of ['column', 'row', 'split', 'aside', 'duo', 'tiles', 'cols']) {
    assert.equal(ui.Stack({ children: [ui.Tag('a')], dir: /** @type {any} */ (dir) }).dataset.dir, dir);
  }
  const bar = ui.Stack({ children: [ui.Tag('a'), ui.Tag('b')], dir: 'row', gap: 'sm', justify: 'between', align: 'start' });
  assert.deepEqual([bar.dataset.justify, bar.dataset.align, bar.dataset.gap], ['between', 'start', 'sm']);
  assert.deepEqual([ui.Stack({ children: [] }).dataset.justify, ui.Stack({ children: [] }).dataset.measure], ['start', 'full']);
});

test('Facts has a boxed variant and Card a box variant for the small framed blocks', () => {
  assert.equal(ui.Facts({ rows: [['k', 'v']] }).dataset.variant, 'plain');
  assert.equal(ui.Facts({ rows: [['k', 'v']], variant: 'boxed' }).dataset.variant, 'boxed');
  const box = ui.Card({ variant: 'box', title: 'Why', body: 'because' });
  assert.equal(box.dataset.variant, 'box');
  assert.equal(box.querySelector('h2')?.textContent, 'Why');
  assert.equal(ui.Card({ title: 'a', body: 'b' }).dataset.variant, 'page');
});

test('Checkrow: card and line variants, any number of actions', () => {
  const card = ui.Checkrow({ status: 'warn', title: 't', detail: 'd' });
  assert.equal(card.dataset.variant, 'card');
  assert.ok(card.querySelector('.z-checkrow__actions') === null);
  const line = ui.Checkrow({ status: 'pass', title: 't', detail: 'd', variant: 'line', actions: [ui.Tag('a'), ui.Tag('b')] });
  assert.equal(line.dataset.variant, 'line');
  assert.equal(line.querySelectorAll('.z-checkrow__actions .z-tag').length, 2);
});

test('Quickchip is also the removable filter chip; Input has a compact size', () => {
  const seen = [];
  const chip = ui.Quickchip({ label: 'Verdict: ask', removable: true, title: 'Remove filter', onClick: () => seen.push(1) });
  chip.click();
  assert.deepEqual([chip.textContent, chip.getAttribute('title'), seen.length], ['Verdict: ask ×', 'Remove filter', 1]);
  assert.equal(chip.getAttribute('aria-pressed'), null);
  assert.deepEqual(['sm', 'md', 'lg'].map((size) => ui.Input({ label: 'x', size: /** @type {any} */ (size) }).dataset.size), ['sm', 'md', 'lg']);
});

test('Facets: a group without values says so instead of opening empty', () => {
  const f = ui.Facets({ open: ['agent'], onToggle: () => {} });
  f.update([{ id: 'agent', label: 'Agent', options: [] }], {});
  assert.equal(f.el.querySelector('.z-facets__empty')?.textContent, 'None recorded');
});
