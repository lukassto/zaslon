import { ui } from '../index.js';
import { h as el } from '../lib/dom.js';
import { clock } from '../lib/clock.js';
import { formatHm } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { Loaded, messageOf, note } from './kit.js';

const LOG_LINES = 40;
const LOG_REFRESH_MS = 4200;
const BUDGET_MS = 10;
/** The index states of the contract; each has a label key, anything else shows as the server wrote it. */
const INDEX_STATES = Object.freeze(['ready', 'building', 'stale', 'error']);
const LEVELS = Object.freeze(['info', 'warn', 'error']);
const STATUS = Object.freeze({ ok: 'pass', warn: 'warn', fail: 'fail' });

/** Order of the doctor rows: what needs a person first. */
const SEVERITY = Object.freeze({ fail: 0, warn: 1, ok: 2 });

/** @param {any} c @param {(text: string) => void} copy */
const checkOf = (c, copy) => ui.Checkrow({ status: STATUS[/** @type {'ok'} */ (c.status)], title: c.message, detail: c.id, actions: [...(c.fix_note ? [el('div', { class: 'z-checkrow__detail', text: c.fix_note })] : []), ...(c.fix ? [ui.Cli({ text: c.fix, onCopy: copy })] : [])] });

/** @param {any} h The doctor result. @returns {import('../components/statrow/statrow.js').StatProps[]} The four numbers under the header. */
function statsOf(h) {
  const { p50_ms: p50, p95_ms: p95 } = h.latency;
  /** @param {number | null} v @param {string} label @param {string} cap */
  const ms = (v, label, cap) => (v === null ? { value: t('health.na'), label, cap } : { value: String(v), unit: t('health.ms_unit'), label, cap });
  return [
    ms(p50, t('health.p50'), t('health.samples', { n: h.latency.samples })),
    ms(p95, t('health.p95'), t('health.budget', { n: BUDGET_MS })),
    { value: h.chain.ok ? t('health.chain_verified') : t('health.chain_check'), label: t('health.chain'), cap: t('health.chain_entries', { n: h.chain.entries }) },
    { value: INDEX_STATES.includes(h.index.state) ? t(`health.index_state.${h.index.state}`) : h.index.state, label: t('health.index'), cap: h.index.message },
  ];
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
  return runs.map(({ line, count }) => (count > 1 ? { ...line, text: t('health.repeat', { text: line.text, n: count }) } : line));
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
      ctx.toast(t('health.log_failed', { message: messageOf(e) }), { kind: 'warn' });
    }
  }
  const timer = clock().setInterval(refresh, LOG_REFRESH_MS);
  refresh();
  const bar = ui.Stack({ dir: 'row', gap: 'sm', children: [...LEVELS.map((k) => ui.Quickchip({ label: t(`health.level.${k}`), pressed: true, onClick: () => { if (levels.has(k)) levels.delete(k); else levels.add(k); paint(); } })), ui.Input({ label: t('health.filter'), placeholder: t('health.filter'), onInput: (v) => { query = v.toLowerCase(); paint(); } })] });
  return { el: ui.Stack({ gap: 'sm', children: [bar, view.el] }), refresh, stop: () => clock().clearInterval(timer) };
}

/**
 * Health: four numbers, the doctor rows and the diagnostic log. Read-only: a fix is a command to copy. "Re-run doctor"
 * is the one primary action, in the page header.
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  const log = logPane(ctx);
  /** @param {any} h */
  const header = (h) => {
    const n = h ? h.summary.fail + h.summary.warn : 0;
    ctx.setHeader({ title: t('page.health.title'), sub: h ? t(n ? 'health.sub_attention' : 'health.sub_ok', { n }) : t('page.health.hint'), primary: rerun });
  };
  /** @type {any} */
  let last = null;
  const doctor = Loaded(async () => {
    last = await ctx.admin.health();
    header(last);
    return last;
  }, (h) => ui.Stack({ gap: 'xl', children: [
    ui.StatRow({ items: statsOf(h) }),
    ui.Stack({ gap: 'sm', children: [
      ui.Heading({ text: t('health.doctor'), variant: 'section', hint: t('health.checks', { n: h.checks.length }) }),
      ui.Stack({ gap: 'none', children: [...h.checks].sort((/** @type {any} */ a, /** @type {any} */ b) => SEVERITY[/** @type {'ok'} */ (a.status)] - SEVERITY[/** @type {'ok'} */ (b.status)]).map((/** @type {any} */ c) => checkOf(c, ctx.copy)) }),
      note(t('health.versions', { zaslon: h.zaslon_version, ui: h.version })),
    ] }),
  ] }));
  const rerun = ui.Button({ label: t('health.rerun'), variant: 'primary', onClick: async () => {
    await doctor.reload();
    ctx.toast(t('health.reran'), { kind: 'info' });
  } });
  header(last);
  const el = ui.Stack({ gap: 'xl', children: [
    doctor.el,
    ui.Stack({ gap: 'sm', children: [ui.Heading({ text: t('health.log_title'), variant: 'section', hint: t('health.log_note') }), log.el] }),
  ] });
  return { el, destroy: log.stop };
}
