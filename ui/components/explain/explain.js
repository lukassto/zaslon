import { formatAbs } from '../../lib/format.js';
import { h } from '../../lib/dom.js';
import { Button } from '../button/index.js';
import { Chip } from '../chip/index.js';
import { Cli } from '../cli/index.js';
import { Codeblock } from '../codeblock/index.js';
import { Facts } from '../facts/index.js';
import { Heading } from '../heading/index.js';
import { Link } from '../link/index.js';
import { Text } from '../text/index.js';

/** Plain labels of who decided; the server sends the key. */
export const BY_LABELS = Object.freeze({
  rule: 'rule', human_yes: 'human: yes', human_no: 'human: no', typed: 'typed approval', learned: 'learned', release: 'scoped release', monitor: 'monitor mode',
});

/**
 * @typedef {object} ExplainProps
 * @property {import('../../api/types.js').Explanation} explanation
 * @property {(ruleId: string) => void} onRule Opens the rule.
 * @property {(sessionId: string) => void} onSession Opens the session.
 * @property {(entry: import('../../api/types.js').Entry) => void} onSuggest Starts an approval for this shape (a write, asked for elsewhere).
 */

/** @param {import('../../api/types.js').Entry} e */
const byText = (e) => `${BY_LABELS[e.by] ?? e.by}${e.outcome ? `, command ${e.outcome}` : ''}`;

/** @param {ExplainProps} p @returns {[string, import('../../lib/dom.js').Child][]} */
function factRows({ explanation: { entry: e, session, evaluation, redactions }, onRule, onSession }) {
  /** @type {[string, import('../../lib/dom.js').Child][]} */
  const rows = [
    ['Decided by', byText(e)],
    ['Rule', Link({ label: `${evaluation.rule.id} (${evaluation.rule.layer})`, onClick: () => onRule(evaluation.rule.id) })],
    ['Session', Link({ label: `${e.session} / ${e.agent}`, onClick: () => onSession(e.session) })],
    ['Subagent', e.sub],
    ['Tool', e.tool],
    ['Project', e.project],
    ['Taint', e.tainted ? `session tainted: ${session?.taint ?? 'unknown source'}` : 'clean'],
  ];
  if (e.approvalId) rows.push(['Approval', `${e.approvalId} (confirmed_by ${e.confirmedBy})`]);
  if (e.releaseId) rows.push(['Release', `${e.releaseId} (confirmed_by ${e.confirmedBy})`]);
  rows.push(['Time', formatAbs(e.ts)], ['Redactions', redactions ? `${redactions} value-like string hidden in preview` : 'none applied']);
  return rows;
}

/** @param {ExplainProps} p */
function layerList({ explanation: { evaluation } }) {
  if (!evaluation.hits.length) return h('ol', { class: 'z-explain__layers' }, h('li', { text: 'No rule matched, default applied' }));
  return h('ol', { class: 'z-explain__layers' }, evaluation.hits.map((x, i) => h('li', { data: { state: i === 0 ? 'win' : undefined } }, [
    Text({ text: x.id, mono: true }),
    Chip({ verdict: x.verdict }),
    h('span', { class: 'z-explain__layer', text: x.layer + (i === 0 ? ', wins' : '') }),
  ])));
}

/** @param {ExplainProps} p What the person may do next, or why nothing can be done. */
function change({ explanation: { entry: e }, onSuggest }) {
  if (e.base === 'deny') return h('p', { class: 'z-explain__note', text: 'A deny is never lowered by approvals, releases or learn. Change it only by editing policy in the CLI.' });
  if (e.tainted) return h('p', { class: 'z-explain__note', text: 'This session is tainted. Releases and approvals do not apply until the taint ends.' });
  return h('div', { class: 'z-explain__actions' }, [
    Button({ label: 'Suggest approval', variant: 'primary', write: true, onClick: () => onSuggest(e) }),
    h('span', { class: 'z-explain__note', text: 'Creates a typed approval or a scoped release for this shape.' }),
  ]);
}

/**
 * The explanation of one decision: what ran, which rule won and why, who decided, and what can be done about it.
 * @param {ExplainProps} props
 * @returns {HTMLDivElement}
 */
export function Explain(props) {
  const { explanation: { entry: e, evaluation, blast }, onRule } = props;
  return h('div', { class: 'z-explain' }, [
    h('div', { class: 'z-explain__head' }, [
      Chip({ verdict: e.verdict, monitored: e.monitored }),
      Text({ text: e.id, mono: true, tone: 'dim' }),
      e.base !== e.verdict ? h('span', { class: 'z-explain__lowered', text: `lowered from ${e.base}` }) : null,
    ]),
    h('p', { class: 'z-explain__desc', text: evaluation.rule.desc }),
    Codeblock({ text: e.cmd, variant: 'detail', span: evaluation.span ?? undefined }),
    blast ? h('p', { class: 'z-explain__blast' }, [h('b', { text: 'Blast radius: ' }), blast]) : null,
    Heading({ text: 'Layers, most specific wins' }),
    layerList(props),
    Facts({ rows: factRows(props) }),
    change(props),
    h('div', { class: 'z-explain__actions' }, [Cli({ text: `zaslon explain ${e.id}` }), Button({ label: 'Open in Rules', size: 'sm', onClick: () => onRule(evaluation.rule.id) })]),
  ]);
}
