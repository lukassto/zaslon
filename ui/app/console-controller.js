/**
 * The console detail view: the raw event, how the command parses, why the verdict came out as it did, and the
 * session's last hours, for one subject at a time. Plus a small command line (help, try, explain, release, close).
 * Nothing here writes.
 */
import { formatClock } from '../lib/format.js';
import { clock } from '../lib/clock.js';
import { ui } from '../index.js';
import { parseCommand, treeLines } from './commandtree.js';

const LANE_RANGE_MS = 6 * 3600000;
const PERCENT = 100;
const HELP = 'try <command> | explain <e-id|here> | release dir <path> [hours] | close';

/** @typedef {import('../api/types.js').Entry} Entry */

/** @param {unknown} v @returns {[string, 'str' | 'lit' | 'null']} Text and tone of one field value. */
const rendered = (v) => (v === null ? ['null', 'null'] : typeof v === 'string' ? [JSON.stringify(v), 'str'] : [String(v), 'lit']);

/**
 * @param {Entry} e
 * @returns {[string, string, 'str' | 'lit' | 'null'][]}
 */
export function fieldRows(e) {
  /** @type {[string, unknown][]} */
  const raw = [['id', e.id], ['ts', new Date(e.ts).toISOString()], ['session', e.session], ['agent', e.agent], ['subagent', e.sub], ['tool', e.tool], ['project', e.project], ['verdict', e.verdict], ['base_verdict', e.base], ['rule', e.rule], ['layer', e.layer],
    ['decided_by', e.by], ['outcome', e.outcome], ['tainted', e.tainted], ['approval', e.approvalId], ['release', e.releaseId], ['confirmed_by', e.confirmedBy], ['monitored', e.monitored], ['shape', e.cmd]];
  return raw.map(([k, v]) => [k, ...rendered(v)]);
}

/** @typedef {[string, 'win' | 'hit' | 'dim' | 'step']} TraceLine */

/**
 * @param {Entry} e
 * @param {import('../api/types.js').Evaluation} ev
 * @returns {TraceLine[]}
 */
function ruleLines(e, ev) {
  /** @type {TraceLine[]} */
  const out = [
    ['1  normalize   collapse spaces, strip env prefix, redact values', 'step'],
    [`2  parse       ${parseCommand(e.cmd).length} segment(s), see tree above`, 'step'],
    [`3  rules       ${ev.rulesEvaluated} evaluated, ${ev.hits.length} matched`, 'step'],
  ];
  for (const x of ev.hits) out.push([`     ${x.id === ev.rule.id ? '=> ' : '   '}${x.id.padEnd(28)}${`[${x.layer}]`.padEnd(11)}${x.verdict}`, x.id === ev.rule.id ? 'win' : 'hit']);
  if (!ev.hits.length) out.push(['     (no rule matched, default allow for read-only shapes)', 'dim']);
  return out;
}

/** @param {Entry} e @returns {string} What lowered the verdict, if anything. */
function loweringText(e) {
  if (e.approvalId) return `approval ${e.approvalId} (confirmed_by ${e.confirmedBy})`;
  return e.releaseId ? `release ${e.releaseId} (confirmed_by ${e.confirmedBy})` : 'none active';
}

/**
 * @param {Entry} e
 * @param {import('../api/types.js').Evaluation} ev
 * @param {string | null} taint
 * @returns {TraceLine[]}
 */
export function traceLines(e, ev, taint) {
  const tainted = e.tainted ? `session tainted${taint ? ` (${taint})` : ''}: approvals and releases do not apply` : 'clean';
  const base = e.base !== e.verdict ? ` (base ${e.base})` : '';
  return [
    ...ruleLines(e, ev),
    [`4  layers      most specific layer wins, a deny is never lowered: ${ev.rule.layer} / ${ev.rule.verdict}`, 'step'],
    [`5  taint       ${tainted}`, 'step'],
    [`6  lowering    ${loweringText(e)}`, e.approvalId || e.releaseId ? 'hit' : 'dim'],
    [`=> verdict ${e.verdict}${base}${e.outcome ? `, then ${e.outcome} by human` : ''}`, 'win'],
  ];
}

/**
 * @typedef {object} ConsoleOptions
 * @property {import('../api/api.js').Api} api
 * @property {{ get: () => { open: boolean, dock: 'split' | 'drawer' } | null, set: (state: { open: boolean, dock: 'split' | 'drawer' }) => void }} store Remembers open and dock.
 * @property {(state: { open: boolean, dock: 'split' | 'drawer' }) => void} onState Shell geometry and the toggle button follow this.
 * @property {(page: string, params?: Record<string, string>) => void} go
 */

export class ConsoleController {
  #o;
  /** @type {Entry | null} */ #subject = null;
  pane;

  /** @param {ConsoleOptions} options */
  constructor(options) {
    this.#o = options;
    this.pane = ui.Console({ onCommand: (line) => void this.#run(line), onState: (s) => { options.store.set(s); options.onState(s); }, placeholder: 'try git push --force | explain e-4821 | release dir ~/work/app 1' });
    const saved = options.store.get();
    if (saved?.dock === 'drawer') this.pane.setDock('drawer');
    if (saved?.open) this.pane.open();
    this.pane.print('Console. Nothing here writes. Type help.', 'info');
    void this.#render();
  }

  subject() {
    return this.#subject;
  }

  isOpen() {
    return this.pane.isOpen();
  }

  toggle() {
    if (this.pane.isOpen()) this.pane.close();
    else this.pane.open();
  }

  /** @param {Entry} e Shows the subject and opens the console. */
  show(e) {
    this.set(e);
    if (!this.pane.isOpen()) this.pane.open();
  }

  /** @param {Entry} e Shows the subject without opening. */
  set(e) {
    this.#subject = e;
    void this.#render();
  }

  async #render() {
    const e = this.#subject;
    this.pane.body.replaceChildren();
    if (!e) return this.pane.empty('No subject yet. Open a card, a feed row or an audit row, then press c. Or type explain <id> below.');
    this.pane.setTitle(`${e.id}  ${e.verdict}`);
    const explained = await this.#o.api.explain(e.id);
    const ev = explained?.evaluation ?? (await this.#o.api.evaluate(e.cmd));
    if (this.#subject !== e) return undefined;
    this.pane.section('event', ui.Codeblock({ variant: 'fields', fields: fieldRows(e) }));
    this.pane.section('syntax and footprint', ui.Codeblock({ variant: 'trace', lines: treeLines(e.cmd).map((l) => [l, 'step']) }));
    this.pane.section('explain trace', ui.Codeblock({ variant: 'trace', lines: traceLines(e, ev, explained?.session?.taint ?? null) }));
    this.pane.section('session lane, 6 h', await this.#lane(e));
    return undefined;
  }

  /** @param {Entry} e */
  async #lane(e) {
    const { rows } = await this.#o.api.audit({ rangeMs: LANE_RANGE_MS, filters: { session: [e.session] }, limit: 500 });
    const from = clock().now() - LANE_RANGE_MS;
    const ticks = rows.filter((x) => x.ts >= from).map((x) => ({ at: ((x.ts - from) / LANE_RANGE_MS) * PERCENT, verdict: x.verdict, me: x.id === e.id }));
    return this.pane.lane({ label: `${e.session}  ${e.agent}`, ticks, axis: ['-6 h', 'now'] });
  }

  /** @param {string} line */
  async #run(line) {
    const m = /^\s*(\S+)\s*(.*)$/.exec(line);
    if (!m) return;
    const [, name, rest] = m;
    const arg = rest.trim();
    this.pane.print(`console> ${line.trim()}`, 'dim');
    const command = name.toLowerCase();
    if (command === 'help') this.pane.print(HELP, 'info');
    else if (command === 'try') await this.#try(arg);
    else if (command === 'explain') await this.#explain(arg);
    else if (command === 'release') this.#release(arg);
    else if (command === 'close') this.pane.close();
    else this.pane.print(`unknown command "${command}", try help`, 'err');
  }

  /** @param {string} cmd */
  async #try(cmd) {
    if (!cmd) return this.pane.print('usage: try <command>', 'err');
    const ev = await this.#o.api.evaluate(cmd);
    const tone = ev.rule.verdict === 'deny' ? 'err' : ev.rule.verdict === 'ask' ? 'warn' : 'ok';
    this.pane.print(`${ev.rule.verdict}  ${ev.rule.id} [${ev.rule.layer}]  dry run, no audit entry`, tone);
    for (const x of ev.hits.slice(1, 4)) this.pane.print(`   also matched ${x.id} ${x.verdict}`, 'dim');
    return undefined;
  }

  /** @param {string} arg */
  async #explain(arg) {
    const target = arg === 'here' || !arg ? this.#subject?.id : arg;
    const found = target ? await this.#o.api.explain(target) : null;
    if (!found) return this.pane.print(`no entry ${arg || '(no subject)'}`, 'err');
    this.show(found.entry);
    this.pane.print(`explained ${found.entry.id} at ${formatClock(found.entry.ts)}`, 'ok');
    return undefined;
  }

  /** @param {string} arg */
  #release(arg) {
    const m = /^dir\s+(\S+)(?:\s+(\d+))?/.exec(arg);
    if (!m) return this.pane.print('usage: release dir <path> [hours]', 'err');
    this.#o.go('approvals', { release: 'dir', dir: m[1], ...(m[2] ? { hours: m[2] } : {}) });
    return this.pane.print(`release form opened for ${m[1]}${m[2] ? ` (${m[2]} h)` : ''}`, 'info');
  }
}
