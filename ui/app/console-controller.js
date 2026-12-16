/**
 * The console detail view: the raw event, how the command parses, why the verdict came out as it did, and the
 * session's last hours, for one subject at a time. Plus a small command line (help, try, explain, rule, release, close).
 * Nothing here writes.
 */
import { formatClock } from '../lib/format.js';
import { clock } from '../lib/clock.js';
import { t } from '../lib/i18n.js';
import { ui } from '../index.js';
import { parseCommand, treeLines } from './commandtree.js';

const LANE_RANGE_MS = 6 * 3600000;
const PERCENT = 100;

/** @typedef {import('../api/types.js').Entry} Entry */

/** @param {unknown} v @returns {[string, 'str' | 'lit' | 'null']} Text and tone of one field value. */
const rendered = (v) => (v === null || v === '' ? ['null', 'null'] : typeof v === 'string' ? [JSON.stringify(v), 'str'] : [String(v), 'lit']);

/**
 * The raw event, with the names the audit log and the API use.
 * @param {Entry} e
 * @returns {[string, string, 'str' | 'lit' | 'null'][]}
 */
export function fieldRows(e) {
  /** @type {[string, unknown][]} */
  const raw = [['id', e.id], ['time', new Date(e.ts).toISOString()], ['session', e.session], ['event', e.event], ['tool', e.tool], ['verdict', e.deferred ? 'defer' : e.verdict], ['rule', e.rule], ['monitored', e.monitored], ['reason', e.reason],
    ['host', e.host], ['project', e.project], ['tainted', e.tainted], ['approval', e.approval], ['confirmed_by', e.confirmedBy], ['tool_use', e.toolUse], ['input_sha256', e.inputHash], ['preview', e.cmd]];
  return raw.map(([k, v]) => [k, ...rendered(v)]);
}

/** @typedef {[string, 'win' | 'hit' | 'dim' | 'step']} TraceLine */

/** @param {Entry} e @returns {string} What lowered the verdict, if anything. */
function loweringText(e) {
  if (!e.approval) return t('console.trace.none');
  return t('console.trace.lowering', { approval: e.approval, by: e.confirmedBy || 'none' });
}

/** @param {boolean | null} ran @returns {string} */
function afterAsk(ran) {
  return t(ran === null ? 'console.trace.outcome_unknown' : ran ? 'console.trace.outcome_ran' : 'console.trace.outcome_not_run');
}

/** @param {import('../api/types.js').Evaluation | null} ev @returns {TraceLine[]} One line per layer that matched. */
function layerLines(ev) {
  const layers = ev?.layers ?? [];
  if (!layers.length) return [[`     ${t('console.trace.no_layers')}`, 'dim']];
  return layers.map((l) => [`     ${l.decided ? '=> ' : '   '}${(l.rule || '-').padEnd(28)}${`[${l.name}]`.padEnd(11)}${l.verdict}`, l.decided ? 'win' : 'hit']);
}

/** @param {import('../api/types.js').Explanation} x @returns {TraceLine[]} The parse, the rule and its layers. */
function ruleLines({ entry: e, evaluation, ruleSummary }) {
  return [
    [t('console.trace.parse', { n: parseCommand(e.cmd).length }), 'step'],
    [t('console.trace.rule', { rule: e.rule || t('console.trace.no_rule'), summary: ruleSummary || 'none' }), 'step'],
    ...layerLines(evaluation),
  ];
}

/**
 * Why the verdict came out as it did, from the explanation the server gave and a dry run.
 * @param {import('../api/types.js').Explanation} x
 * @returns {TraceLine[]}
 */
export function traceLines(x) {
  const e = x.entry;
  return [
    ...ruleLines(x),
    [t('console.trace.reason', { reason: x.reasonText || e.reason || t('console.trace.no_reason') }), 'step'],
    [t(e.tainted ? 'console.trace.taint_tainted' : 'console.trace.taint_clean'), 'step'],
    [t('console.trace.lowering_line', { text: loweringText(e) }), e.approval ? 'hit' : 'dim'],
    [t('console.trace.outcome', { text: afterAsk(x.ranAfterAsk) }), 'step'],
    [t('console.trace.verdict', { verdict: e.verdict, deferred: e.deferred ? 'yes' : 'no', monitored: e.monitored ? 'yes' : 'no' }), 'win'],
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
    this.pane = ui.Console({ onCommand: (line) => void this.#run(line), onState: (s) => { options.store.set(s); options.onState(s); }, placeholder: t('console.placeholder') });
    const saved = options.store.get();
    if (saved?.dock === 'drawer') this.pane.setDock('drawer');
    if (saved?.open) this.pane.open();
    this.pane.print(t('console.welcome'), 'info');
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
    if (!e) return this.pane.empty(t('console.empty.no_subject'));
    this.pane.setTitle(`${e.id}  ${e.verdict}`);
    const explained = await this.#o.api.explain(e);
    if (this.#subject !== e) return undefined;
    this.pane.section(t('console.section.event'), ui.Codeblock({ variant: 'fields', fields: fieldRows(e) }));
    this.pane.section(t('console.section.syntax'), ui.Codeblock({ variant: 'trace', lines: treeLines(e.cmd).map((l) => [l, 'step']) }));
    if (explained) this.pane.section(t('console.section.trace'), ui.Codeblock({ variant: 'trace', lines: traceLines(explained) }));
    this.pane.section(t('console.section.lane'), await this.#lane(e));
    return undefined;
  }

  /** @param {Entry} e */
  async #lane(e) {
    const { rows } = e.session ? await this.#o.api.audit({ rangeMs: LANE_RANGE_MS, filters: { session: [e.session] }, limit: 500 }) : { rows: [] };
    const from = clock().now() - LANE_RANGE_MS;
    const ticks = rows.filter((x) => x.ts >= from).map((x) => ({ at: ((x.ts - from) / LANE_RANGE_MS) * PERCENT, verdict: x.verdict, me: x.id === e.id }));
    return this.pane.lane({ label: `${e.session || t('console.lane.no_session')}  ${e.host}`, ticks, axis: [t('console.lane.start'), t('console.lane.now')] });
  }

  /** @param {string} line */
  async #run(line) {
    const m = /^\s*(\S+)\s*(.*)$/.exec(line);
    if (!m) return;
    const [, name, rest] = m;
    const arg = rest.trim();
    this.pane.print(`console> ${line.trim()}`, 'dim');
    const command = name.toLowerCase();
    if (command === 'help') this.pane.print(t('console.help'), 'info');
    else if (command === 'try') await this.#try(arg);
    else if (command === 'explain') await this.#explain(arg);
    else if (command === 'rule') await this.#rule(arg);
    else if (command === 'release') this.#release(arg);
    else if (command === 'close') this.pane.close();
    else this.pane.print(t('console.unknown', { command }), 'err');
  }

  /** @param {string} cmd */
  async #try(cmd) {
    if (!cmd) return this.pane.print(t('console.usage.try'), 'err');
    const ev = await this.#o.api.evaluate(cmd);
    const tone = ev.verdict === 'deny' ? 'err' : ev.verdict === 'ask' ? 'warn' : 'ok';
    const decided = ev.layers.find((l) => l.decided);
    this.pane.print(t('console.try.result', { verdict: ev.verdict, rule: ev.rule || t('console.try.no_rule'), layer: decided?.name ?? t('console.try.default_layer') }), tone);
    for (const x of ev.layers.filter((l) => !l.decided).slice(0, 3)) this.pane.print(`   ${t('console.try.also', { rule: x.rule, verdict: x.verdict })}`, 'dim');
    return undefined;
  }

  /** @param {string} arg */
  async #explain(arg) {
    const target = arg === 'here' || !arg ? this.#subject : arg;
    const found = target ? await this.#o.api.explain(target) : null;
    if (!found) return this.pane.print(t('console.explain.none', { target: arg || t('console.explain.no_subject') }), 'err');
    this.show(found.entry);
    this.pane.print(t('console.explain.done', { id: found.entry.id, time: formatClock(found.entry.ts) }), 'ok');
    return undefined;
  }

  /** @param {string} arg */
  async #rule(arg) {
    const target = arg === 'here' || !arg ? this.#subject : arg;
    if (!target) return this.pane.print(t('console.usage.rule'), 'err');
    const found = await this.#o.api.explain(target);
    if (!found) return this.pane.print(t('console.explain.none', { target: arg || t('console.explain.no_subject') }), 'err');
    this.#o.go('rules', { from: found.entry.id });
    return this.pane.print(t('console.rule.opened', { id: found.entry.id }), 'info');
  }

  /** @param {string} arg */
  #release(arg) {
    const m = /^dir\s+(\S+)(?:\s+(\d+))?/.exec(arg);
    if (!m) return this.pane.print(t('console.usage.release'), 'err');
    this.#o.go('approvals', { release: 'dir', dir: m[1], ...(m[2] ? { hours: m[2] } : {}) });
    return this.pane.print(t('console.release.opened', { dir: m[1], hours: m[2] ?? 'none' }), 'info');
  }
}
