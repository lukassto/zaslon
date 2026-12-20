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

/** @param {Element} root @param {string} id @returns {HTMLElement} The chip of a filter group. */
const chipOf = (root, id) => /** @type {HTMLElement} */ (root.querySelector(`.z-filterbar__chip[data-id="${id}"]`));

test('Filterbar: a chip opens its values with counts, a pick reports and closes, the chosen value shows in the chip', () => {
  const calls = [];
  const f = ui.Filterbar({ lead: [], primary: ['verdict'], onPick: (g, v) => calls.push([g, v]), onClear: () => calls.push(['clear']) });
  document.body.appendChild(f.el);
  f.update(groups, {});
  assert.equal(f.el.querySelectorAll('.z-filterbar__option').length, 0, 'closed chips show no values');
  assert.equal(f.el.querySelector('.z-button'), null, 'nothing to clear yet');
  chipOf(f.el, 'verdict').click();
  assert.equal(chipOf(f.el, 'verdict').getAttribute('aria-expanded'), 'true');
  assert.equal(f.el.querySelectorAll('.z-filterbar__option').length, 2);
  assert.equal(f.el.querySelector('.z-filterbar__option .z-chip')?.getAttribute('data-state'), 'pip', 'verdicts are pips');
  /** @type {HTMLElement} */ (f.el.querySelector('[data-id="verdict"][data-value="ask"]')).click();
  assert.deepEqual(calls, [['verdict', 'ask']]);
  assert.equal(f.el.querySelectorAll('.z-filterbar__option').length, 0, 'a pick closes the list');
  f.update(groups, { verdict: ['ask'] });
  assert.equal(chipOf(f.el, 'verdict').textContent, 'Verdict: ask');
  const clear = /** @type {HTMLElement} */ (f.el.querySelector('.z-button'));
  assert.equal(clear.textContent, 'Clear filters');
  clear.click();
  assert.deepEqual(calls.at(-1), ['clear']);
  f.destroy();
});

test('Filterbar: the other groups fold behind More filters and open by themselves when they hold a choice', () => {
  const f = ui.Filterbar({ lead: [], primary: ['verdict'], onPick: () => {}, onClear: () => {} });
  document.body.appendChild(f.el);
  f.update(groups, {});
  assert.equal(f.el.querySelectorAll('.z-filterbar__chip').length, 1);
  /** @type {HTMLElement} */ (f.el.querySelector('.z-filterbar__more')).click();
  assert.equal(f.el.querySelectorAll('.z-filterbar__chip').length, 2);
  f.update(groups, { rule: ['b'] });
  assert.equal(chipOf(f.el, 'rule').textContent, 'Rule: b');
  f.destroy();
});

test('Filterbar: Escape and a click outside close the list, and a long list is scrollable, not cut', () => {
  const f = ui.Filterbar({ lead: [], primary: ['rule'], onPick: () => {}, onClear: () => {} });
  document.body.appendChild(f.el);
  f.update(groups, {});
  chipOf(f.el, 'rule').click();
  assert.equal(f.el.querySelectorAll('.z-filterbar__option').length, 5);
  document.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape' }));
  assert.equal(f.el.querySelectorAll('.z-filterbar__option').length, 0);
  chipOf(f.el, 'rule').click();
  document.body.dispatchEvent(new window.MouseEvent('click', { bubbles: true }));
  assert.equal(f.el.querySelectorAll('.z-filterbar__option').length, 0);
  f.destroy();
});

test('Filterbar: a group without values says so instead of opening empty', () => {
  const f = ui.Filterbar({ lead: [], primary: ['agent'], onPick: () => {}, onClear: () => {} });
  document.body.appendChild(f.el);
  f.update([{ id: 'agent', label: 'Agent', options: [] }], {});
  chipOf(f.el, 'agent').click();
  assert.equal(f.el.querySelector('.z-filterbar__empty')?.textContent, 'None recorded');
  f.destroy();
});

test('Chip: the pip form is a dot and the word, Tag takes a warn tone, and a crumb can be a link', () => {
  const chip = ui.Chip({ verdict: 'ask', pip: true });
  assert.equal(chip.getAttribute('data-state'), 'pip');
  assert.equal(chip.textContent, 'ask');
  assert.equal(ui.Chip({ verdict: 'ask' }).getAttribute('data-state'), null);
  assert.equal(ui.Chip({ verdict: 'ask', monitored: true, pip: true }).getAttribute('data-state'), 'monitored pip');
  assert.equal(ui.Tag('tainted', { tone: 'warn' }).getAttribute('data-tone'), 'warn');
  const link = ui.Link({ label: 'Sessions', href: '#/sessions' });
  const header = ui.PageHeader({ title: 'x', crumb: link });
  assert.equal(header.querySelector('.z-pageheader__crumb a'), link);
  assert.equal(ui.PageHeader({ title: 'x', crumb: 'Parent' }).querySelector('.z-pageheader__crumb')?.textContent, 'Parent');
});

test('Feedrow: the pip form shows a taint as a tag after the session and the verdict as a pip; the letter form stays for other lists', () => {
  const row = { id: 'e-1', time: '10:00', chip: { verdict: /** @type {'deny'} */ ('deny') }, rule: 'x.y', cmd: 'ls', by: 'rule', session: 'c2e8f1', tainted: true };
  const pip = ui.Feedrow({ ...row, pip: true });
  assert.equal(pip.querySelector('.z-feedrow__session .z-tag')?.textContent, 'tainted');
  assert.equal(pip.querySelector('.z-chip')?.getAttribute('data-state'), 'pip');
  assert.equal(pip.getAttribute('data-state'), null, 'the letter that CSS draws is off');
  assert.ok(ui.Feedrow({ ...row, pip: true, tainted: false }).querySelector('.z-tag') === null, 'no tag on a clean session');
  const plain = ui.Feedrow(row);
  assert.equal(plain.getAttribute('data-state'), 'tainted');
  assert.equal(plain.querySelector('.z-tag'), null);
});

test('Feed: a new row goes under the heading at the top, a new day heading goes first, and the pill can name its rows', () => {
  const feed = ui.Feed({ variant: 'audit' });
  const old = feed.dayhead('Yesterday');
  feed.append(document.createElement('i'));
  const today = feed.dayhead('Today', { top: true });
  feed.prepend(document.createElement('b'), { after: today, fresh: true });
  assert.deepEqual([...feed.list.children].map((li) => li.className.replace('z-feed__', '')), ['dayhead', 'item', 'dayhead', 'item']);
  assert.equal(feed.list.children[1].getAttribute('data-state'), 'new');
  assert.equal(old, feed.list.children[2]);
  feed.setPending(2, '2 new decisions');
  assert.equal(feed.el.querySelector('.z-feed__new')?.textContent, '2 new decisions');
  feed.setPending(0);
  assert.equal(/** @type {HTMLElement} */ (feed.el.querySelector('.z-feed__new')).hidden, true);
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

test('Hourbars: a title adds the header with a hint and the legend of the three verdicts, and the hint follows the range', () => {
  const b = ui.Hourbars({ labels: ['a', 'b', 'c'], title: 'Decisions', hint: 'last 7 days' });
  assert.equal(b.el.querySelector('.z-hourbars__title')?.textContent, 'Decisions');
  assert.deepEqual([...b.el.querySelectorAll('.z-hourbars__key')].map((k) => k.textContent), ['allow', 'ask', 'deny']);
  b.hint('last 24 h');
  assert.equal(b.el.querySelector('.z-hourbars__hint')?.textContent, 'last 24 h');
  assert.equal(ui.Hourbars({ labels: ['a', 'b', 'c'] }).el.querySelector('.z-hourbars__head'), null, 'without a title there is no header');
});

test('Lanes: ticks, release bars and taint lines sit at their time; labels and ticks report', () => {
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
  assert.equal(l.el.querySelector('.z-lanes__label .z-tag')?.getAttribute('data-tone'), 'warn', 'a tainted lane carries the tag in its label');
  assert.equal(l.el.querySelector('.z-lanes__label > span')?.textContent, 'x', 'the label names the project folder, so two lanes of one agent differ');
  assert.match(l.el.querySelector('.z-lanes__label')?.getAttribute('title') ?? '', /h · ~\/x/, 'the tooltip keeps the agent and the full directory');
  l.update([{ session: { ...session, projects: [] }, ticks: [], releases: [] }], 1000);
  assert.equal(l.el.querySelector('.z-lanes__label > span')?.textContent, 'h', 'without a project the agent names the lane');
});

test('SessionList: a row per session with the tag after the name, the state on the right, and a pick reports', () => {
  const picked = [];
  const l = ui.SessionList({ onSelect: (id) => picked.push(id) });
  const mk = (/** @type {string} */ id, /** @type {boolean} */ live, /** @type {boolean} */ tainted) => ({ id, hosts: ['h'], projects: ['~/x'], first: clock.now() - 3600000, last: clock.now() - 120000, live, tainted, stats: { calls: 3, asks: 2, denies: 1 } });
  l.update([mk('s-1', true, false), mk('s-2', false, true)]);
  const items = l.el.querySelectorAll('.z-sessionlist__item');
  assert.equal(items.length, 2);
  assert.equal(items[1].querySelector('.z-sessionlist__title .z-tag')?.textContent, 'tainted');
  assert.equal(items[0].querySelector('.z-tag'), null);
  assert.equal(items[0].querySelector('.z-sessionlist__stats')?.textContent, '3 calls, 2 asks, 1 deny');
  assert.match(items[0].querySelector('.z-sessionlist__state')?.textContent ?? '', /live/);
  assert.match(items[1].querySelector('.z-sessionlist__state')?.textContent ?? '', /2 min ago/, 'an ended session says when it was last active');
  assert.equal(items[0].getAttribute('aria-pressed'), null, 'a row opens a page, it does not pick');
  /** @type {HTMLElement} */ (items[0]).click();
  assert.deepEqual(picked, ['s-1']);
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

test('Stack and Facts and Checkrow compose their parts', () => {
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

test('Hourbars stack: allow sits at the bottom, one readout line names the hovered hour and the legend is separate', () => {
  const b = ui.Hourbars({ labels: ['a', 'b', 'c'], variant: 'stack' });
  b.update([{ allow: 4, ask: 1, deny: 1 }, { allow: 2, ask: 0, deny: 0 }]);
  const bin = /** @type {HTMLElement} */ (b.el.querySelector('.z-hourbars__bin'));
  assert.deepEqual([...bin.children].map((i) => i.getAttribute('data-verdict')), ['allow', 'ask', 'deny'], 'column-reverse draws the first part at the bottom');
  assert.equal(bin.getAttribute('title'), null, 'the readout replaces the tooltip');
  assert.match(bin.getAttribute('aria-label') ?? '', /4 allow, 1 ask, 1 deny/);
  bin.dispatchEvent(new window.Event('mouseenter'));
  assert.match(b.el.querySelector('.z-hourbars__readout')?.textContent ?? '', /4 allow, 1 ask, 1 deny/);
  bin.dispatchEvent(new window.Event('mouseleave'));
  assert.equal(b.el.querySelector('.z-hourbars__readout')?.textContent, ' ');
  assert.deepEqual([...b.legend.querySelectorAll('span')].map((n) => n.textContent), ['allow', 'ask', 'deny']);
  assert.equal(b.el.contains(b.legend), false, 'the page puts the legend in its section header');
  const small = ui.Hourbars({ labels: ['a', 'b', 'c'] });
  small.update([{ allow: 1, ask: 1, deny: 1 }]);
  assert.deepEqual([...small.el.querySelector('.z-hourbars__bin')?.children ?? []].map((i) => i.getAttribute('data-verdict')), ['deny', 'ask', 'allow'], 'the small histogram keeps its order');
  assert.equal(small.el.querySelector('.z-hourbars__readout'), null);
});

test('StatRow: at most four numbers with a unit, a label and a quiet caption, no cards', () => {
  const row = ui.StatRow({ items: [
    { value: '198', label: 'Decisions', cap: '155 allowed' },
    { value: '3.4', unit: 'ms', label: 'Hook p50' },
    { value: '1', label: 'C', title: 'What C means' },
    { value: '2', label: 'D' },
    { value: '3', label: 'E' },
  ] });
  const stats = [...row.querySelectorAll('.z-statrow__stat')];
  assert.equal(stats.length, 4, 'a fifth number is dropped, not squeezed in');
  assert.equal(stats[0].querySelector('.z-statrow__value')?.textContent, '198');
  assert.equal(stats[0].querySelector('.z-statrow__cap')?.textContent, '155 allowed');
  assert.equal(stats[1].querySelector('.z-statrow__unit')?.textContent, 'ms');
  assert.equal(stats[1].querySelector('.z-statrow__cap'), null, 'no caption element when there is none');
  assert.equal(stats[2].getAttribute('title'), 'What C means');
});

test('Needrow: kind, facts and actions sit in one hairline row', () => {
  const opened = [];
  const row = ui.Needrow({ kicker: 'Untrusted session', meta: '4 min ago', title: 'Fetched web content', sub: 's-1 · ~/work · 14 calls', actions: [ui.Button({ label: 'Open session', variant: 'ghost', size: 'sm', onClick: () => opened.push('open') }), ui.Button({ label: 'Release session', size: 'sm' })] });
  assert.equal(row.querySelector('.z-needrow__kick')?.textContent, 'Untrusted session');
  assert.equal(row.querySelector('.z-needrow__meta')?.textContent, '4 min ago');
  assert.equal(row.querySelector('.z-needrow__title')?.getAttribute('title'), 'Fetched web content', 'a long title is cut and the tooltip has it');
  const buttons = [...row.querySelectorAll('.z-needrow__actions .z-button')];
  assert.deepEqual(buttons.map((b) => b.getAttribute('data-variant')), ['ghost', 'secondary'], 'looking is quiet, acting is secondary, the primary is the page header');
  /** @type {HTMLElement} */ (buttons[0]).click();
  assert.deepEqual(opened, ['open']);
  assert.equal(ui.Needrow({ kicker: 'k', title: 't', sub: 's', actions: [] }).querySelector('.z-needrow__meta'), null);
});

test('HostrowHead: the column names use the grid and the cells of a row', () => {
  const head = ui.HostrowHead();
  const row = ui.Hostrow({ pattern: 'a.example.org', type: 'Host', scope: 'this host only', note: '', added: 'Added 1 d ago', used: 'Never used', onPick: () => {}, onNote: () => {} }).el;
  assert.equal(head.getAttribute('data-state'), 'head');
  assert.equal(head.children.length, row.children.length, 'one cell per column of a row, so the columns line up');
  assert.deepEqual([...head.children].map((c) => c.textContent), ['Pattern', 'Type', 'Scope', 'Note', 'Added', 'Last used', '']);
});
