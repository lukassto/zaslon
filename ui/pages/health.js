import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { formatHm } from '../lib/format.js';
import { Loaded, messageOf, note } from './kit.js';

const LOG_LINES = 40;
const LOG_REFRESH_MS = 4200;
const BUDGET_MS = 10;
const LEVELS = Object.freeze(['info', 'warn', 'error']);
const STATUS = Object.freeze({ ok: 'pass', warn: 'warn', fail: 'fail' });

/** @param {any} c @param {(text: string) => void} copy */
const checkOf = (c, copy) => ui.Checkrow({ variant: 'line', status: STATUS[/** @type {'ok'} */ (c.status)], title: c.message, detail: c.id, actions: c.fix ? [ui.Cli({ text: c.fix, onCopy: copy })] : [] });

/** @param {any} h @returns {Node} */
function latencyOf(h) {
  const fmt = (/** @type {number | null} */ v) => (v === null ? 'n/a' : `${v} ms`);
  return ui.Stack({ gap: 'sm', children: [
    ui.Stack({ dir: 'tiles', children: [
      ui.Tile({ label: 'Hook p50', value: fmt(h.latency.p50_ms), sub: `${h.latency.samples} samples`, tone: 'neutral' }),
      ui.Tile({ label: 'Hook p95', value: fmt(h.latency.p95_ms), sub: `budget ${BUDGET_MS} ms`, tone: h.latency.p95_ms !== null && h.latency.p95_ms > BUDGET_MS ? 'ask' : 'allow' }),
      ui.Tile({ label: 'Audit chain', value: h.chain.ok ? 'verified' : 'check', sub: `${h.chain.entries} entries`, tone: h.chain.ok ? 'allow' : 'deny' }),
      ui.Tile({ label: 'Search index', value: h.index.state, sub: h.index.message, tone: h.index.state === 'ready' ? 'allow' : 'ask' }),
    ] }),
    note(`zaslon ${h.zaslon_version}, ui ${h.version}`),
  ] });
}

/**
 * Runs of identical lines fold into one that carries the count and the time of the newest, so a repeating failure
 * reads as one problem.
 * @param {readonly import('../components/logview/logview.js').LogLine[]} lines Oldest first.
 * @returns {import('../components/logview/logview.js').LogLine[]}
 */
export function groupRepeats(lines) {
  /** @type {{ line: import('../components/logview/logview.js').LogLine, count: number }[]} */
  const runs = [];
  for (const l of lines) {
    const last = runs.at(-1);
    if (last && last.line.level === l.level && last.line.source === l.source && last.line.text === l.text) {
      last.count += 1;
      last.line = l;
    } else runs.push({ line: l, count: 1 });
  }
  return runs.map(({ line, count }) => (count > 1 ? { ...line, text: `${line.text} (x${count})` } : line));
}

/** The log tail with its level toggles and text filter. */
function logPane(/** @type {import('../app/context.js').AppContext} */ ctx) {
  const levels = new Set(LEVELS);
  let query = '';
  /** @type {any[]} */
  let lines = [];
  const view = ui.Logview({ lines: [] });
  const paint = () => view.set(groupRepeats(lines.filter((l) => levels.has(l.level) && `${l.component} ${l.event} ${JSON.stringify(l.fields)}`.includes(query)).map((l) => ({ level: l.level, time: formatHm(Date.parse(l.time)), source: l.component, text: `${l.event} ${Object.entries(l.fields).map(([k, v]) => `${k}=${v}`).join(' ')}` }))));
  async function refresh() {
    try {
      lines = (await ctx.admin.logTail('info', LOG_LINES)).lines;
      paint();
    } catch (e) {
      ctx.toast(`Log: ${messageOf(e)}`, { kind: 'warn' });
    }
  }
  const timer = clock().setInterval(refresh, LOG_REFRESH_MS);
  refresh();
  const bar = ui.Stack({ dir: 'row', gap: 'sm', children: [...LEVELS.map((k) => ui.Quickchip({ label: k, pressed: true, onClick: () => { if (levels.has(k)) levels.delete(k); else levels.add(k); paint(); } })), ui.Input({ label: 'Filter log', placeholder: 'Filter log', onInput: (v) => { query = v.toLowerCase(); paint(); } })] });
  return { el: ui.Stack({ gap: 'sm', children: [note('zaslon.log, warn by default, no command text, local only.'), bar, view.el] }), refresh, stop: () => clock().clearInterval(timer) };
}

/**
 * Health: doctor checks, hook latency and the diagnostic log. Read-only: a fix is a command to copy.
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  const log = logPane(ctx);
  const doctor = Loaded(() => ctx.admin.health(), (h) => ui.Stack({ gap: 'lg', children: [
    ui.Stack({ gap: 'sm', children: h.checks.map((/** @type {any} */ c) => checkOf(c, ctx.copy)) }),
    ui.Card({ title: 'Hook latency and index', body: latencyOf(h) }),
  ] }));
  const rerun = ui.Button({ label: 'Re-run doctor', size: 'sm', onClick: async () => {
    await doctor.reload();
    ctx.toast('Doctor ran again', { kind: 'info' });
  } });
  const el = ui.Stack({ dir: 'split', children: [
    ui.Card({ title: 'Doctor', actions: rerun, body: doctor.el }),
    ui.Card({ title: 'Diagnostic log', body: log.el }),
  ] });
  return { el, destroy: log.stop };
}
