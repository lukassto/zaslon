import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { formatAbs, formatAgo } from '../lib/format.js';
import { Loaded, lifetime, messageOf, note } from './kit.js';

const EVIDENCE_ROWS = 8;
const NEVER = 'deny verdicts, guard files, settings and hooks, private keys and cloud credentials, tainted sessions, subagents.';

/** @param {any} s @returns {import('../components/needcard/needcard.js').NeedItem} */
function needOf(s) {
  const days = lifetime(s.suggested_lifetime_seconds);
  return {
    id: s.id, type: 'learn', kicker: 'Learn suggestion', title: `You allowed "${s.shape}" ${s.runs} times`, sample: s.shape,
    evidence: [['Asked', `${s.runs} times on ${s.distinct_days} days`], ['Rule', s.rule], ['Project', s.project], ['Last seen', formatAgo(Date.parse(s.last_seen), clock().now())]],
    approve: `Approve for ${days}: ${s.shape} in ${s.project}`, dismiss: 'Dismiss and do not suggest this shape again', loosens: 'matching asks run without a prompt.',
  };
}

/** @param {any} ev The evidence document of one suggestion. @returns {Node} */
function caseOf(ev) {
  const s = ev.suggestion;
  const after = ev.approval_after;
  const grid = ui.Datagrid({
    columns: [{ key: 'time', label: 'Date', render: (v) => formatAbs(Date.parse(v)) }, { key: 'project', label: 'Project' }, { key: 'session', label: 'Session' }, { key: 'shape', label: 'Shape' }],
    rows: ev.events.slice(0, EVIDENCE_ROWS),
  });
  const more = ev.events.length > EVIDENCE_ROWS ? note(`${ev.events.length - EVIDENCE_ROWS} older runs not shown. Full list: zaslon audit --shape "${s.shape}"`) : null;
  return ui.Stack({ children: [
    ui.Facts({ rows: [['Allowed', `${s.runs} times on ${s.distinct_days} days`], ['Projects', s.project], ['Last seen', formatAgo(Date.parse(s.last_seen), clock().now())]] }),
    ui.Card({ variant: 'box', title: 'What would be created', body: ui.Facts({ rows: [['Kind', 'learned approval (time limited)'], ['Rule', s.rule], ['Shape', s.shape], ['Scope', `${after.scope.kind} ${after.scope.value}`], ['Expires', `in ${lifetime(s.suggested_lifetime_seconds)}, ${formatAbs(Date.parse(after.expires))}`], ['Recorded as', 'confirmed in the UI']] }) }),
    ui.Card({ variant: 'box', title: 'Probation will watch', body: ui.Bullets(ev.probation.message.split('. ').filter(Boolean).map((/** @type {string} */ x) => (x.endsWith('.') ? x : `${x}.`))) }),
    ui.Card({ variant: 'box', title: 'Why this was suggested', body: ui.Stack({ gap: 'sm', children: [note(`${s.why_suggested.text} Threshold: ${s.why_suggested.min_runs} asks on ${s.why_suggested.min_distinct_days} days within ${s.why_suggested.window_days} days.`), ui.Chart({ title: 'Asks per day', series: [{ name: 'asks', values: ev.per_day.map((/** @type {any} */ d) => d.count) }], labels: [ev.per_day[0].day, ev.per_day.at(-1).day] })] }) }),
    ui.Section({ title: 'Evidence', summary: `${s.runs} runs, newest first`, body: ui.Stack({ children: [grid.el, more] }) }).el,
  ] });
}

/** @param {readonly any[]} held @returns {Node} */
function heldBack(held) {
  return ui.Section({ title: 'Held back', summary: `${held.length} patterns not suggested yet`, body: ui.Stack({ children: [
    note('A shape is suggested after repeated asks on different days. The thresholds are in Settings, Approvals.'),
    ui.Table({ columns: ['Pattern', 'Project', 'Why not yet'], rows: held.map((x) => ({ cells: [ui.Text({ text: x.shape, mono: true }), x.project, x.reason] })) }),
  ] }) }).el;
}

/**
 * Learn: one suggestion at a time, with the same stack, rail and motion as Needs you, and the full case below the card.
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  /** @type {any[]} */
  let suggestions = [];
  const stack = ui.NeedStack({
    title: 'Suggestions',
    getItems: () => suggestions.map((s) => ({ ...needOf(s), apply: () => ctx.admin.applySuggestion(s.id).then(() => ctx.onWrite?.(), (e) => ctx.toast(`Apply failed: ${messageOf(e)}`, { kind: 'warn' })), drop: () => ctx.admin.dismissSuggestion(s.id, 0).catch((e) => ctx.toast(`Dismiss failed: ${messageOf(e)}`, { kind: 'warn' })) })),
    confirm: (item) => ctx.guard.ask({ title: `Approve: ${item.sample}`, lines: [item.approve, 'Starts on probation: a surprise comes back here as a card.'], never: NEVER, loosens: item.loosens ?? undefined, cta: 'Approve' }),
    notify: (message, options) => {
      ctx.toast(message, options);
    },
    empty: 'No repeated asks to learn from right now. Held-back patterns are listed below.',
    cli: ui.Cli({ text: 'zaslon learn', onCopy: ctx.copy }),
    caseOf: (item) => Loaded(() => ctx.admin.learnEvidence(item.id), caseOf).el,
  });
  const body = Loaded(() => ctx.admin.learn(), (state) => {
    suggestions = state.suggestions;
    stack.sync();
    return state.held_back.length ? heldBack(state.held_back) : [];
  });
  const onKey = (/** @type {KeyboardEvent} */ e) => {
    const typing = /^(INPUT|TEXTAREA|SELECT)$/.test((/** @type {HTMLElement} */ (e.target)).tagName);
    if (typing || e.metaKey || e.ctrlKey || e.altKey || document.querySelector('dialog[open]')) return;
    stack.handleKey(e.key);
  };
  document.addEventListener('keydown', onKey);
  const el = ui.Stack({ gap: 'lg', measure: 'reading', children: [note('One suggestion at a time. Nothing here is urgent, and approving needs Enable changes.'), stack.el, body.el] });
  return { el, destroy() { document.removeEventListener('keydown', onKey); stack.destroy(); } };
}
