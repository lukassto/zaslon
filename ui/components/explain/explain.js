import { BY_LABELS, decidedBy } from '../../lib/audit.js';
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

/**
 * @typedef {object} ExplainProps
 * @property {import('../../api/types.js').Explanation} explanation
 * @property {(ruleId: string) => void} onRule Opens the rule.
 * @property {(sessionId: string) => void} onSession Opens the session.
 * @property {(entry: import('../../api/types.js').Entry) => void} onSuggest Starts an approval for this shape (a write, asked for elsewhere).
 */

/** @param {import('../../api/types.js').Explanation} x */
function byText({ entry: e, ranAfterAsk }) {
  const ran = e.verdict === 'ask' && ranAfterAsk !== null ? (ranAfterAsk ? ', the call ran' : ', the call did not run') : '';
  return `${BY_LABELS[decidedBy(e)]}${ran}`;
}

/** @param {ExplainProps} p @returns {[string, import('../../lib/dom.js').Child][]} */
function factRows({ explanation: x, onRule, onSession }) {
  const e = x.entry;
  /** @type {[string, import('../../lib/dom.js').Child][]} */
  const rows = [['Decided by', byText(x)]];
  if (e.rule) rows.push(['Rule', Link({ label: e.rule, onClick: () => onRule(e.rule) })]);
  if (e.session) rows.push(['Session', Link({ label: e.session, onClick: () => onSession(e.session) })]);
  if (e.host) rows.push(['Host', e.host]);
  rows.push(['Tool', e.tool], ['Project', e.project || 'none'], ['Taint', e.tainted ? 'session tainted' : 'clean']);
  if (e.approval) rows.push(['Approval', `${e.approval}${e.confirmedBy ? ` (confirmed_by ${e.confirmedBy})` : ''}`]);
  rows.push(['Reason code', e.reason || 'none'], ['Time', formatAbs(e.ts)]);
  return rows;
}

/** @param {import('../../api/types.js').Explanation} x */
function layerList({ evaluation, entry: e }) {
  const layers = evaluation?.layers ?? [];
  // The audit stores no command text, so the replay often has nothing to run. The recorded rule still decided: name it.
  if (!layers.length && e.rule) {
    return h('ol', { class: 'z-explain__layers' }, [
      h('li', { data: { state: 'win' } }, [Text({ text: e.rule, mono: true }), Chip({ verdict: e.verdict }), h('span', { class: 'z-explain__layer', text: 'recorded decision, wins' })]),
      h('li', { class: 'z-explain__replay', text: 'Replay not possible: the audit entry stores no command text, so the other layers cannot be listed.' }),
    ]);
  }
  if (!layers.length) return h('ol', { class: 'z-explain__layers' }, h('li', { text: 'No rule matched, default applied' }));
  return h('ol', { class: 'z-explain__layers' }, layers.map((l) => h('li', { data: { state: l.decided ? 'win' : undefined } }, [
    Text({ text: l.rule || '-', mono: true }),
    l.verdict ? Chip({ verdict: l.verdict }) : null,
    h('span', { class: 'z-explain__layer', text: l.name + (l.decided ? ', wins' : '') }),
  ])));
}

/** @param {ExplainProps} p What the person may do next, or why nothing can be done. */
function change({ explanation: { entry: e }, onSuggest }) {
  if (e.verdict === 'deny') return h('p', { class: 'z-explain__note', text: 'A deny is never lowered by approvals, releases or learn. Change it only by editing policy in the CLI.' });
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
  const { explanation: x, onRule } = props;
  const e = x.entry;
  return h('div', { class: 'z-explain' }, [
    h('div', { class: 'z-explain__head' }, [
      Chip({ verdict: e.verdict, monitored: e.monitored }),
      Text({ text: e.id, mono: true, tone: 'dim' }),
      e.deferred ? h('span', { class: 'z-explain__lowered', text: 'deferred to the host' }) : null,
    ]),
    x.ruleSummary ? h('p', { class: 'z-explain__desc', text: x.ruleSummary }) : null,
    e.cmd ? Codeblock({ text: e.cmd, variant: 'detail', span: x.evaluation?.span ?? undefined }) : h('p', { class: 'z-explain__note', text: 'Command text is not stored in the audit.' }),
    x.reasonText ? h('p', { class: 'z-explain__why' }, [h('b', { text: 'Why: ' }), x.reasonText]) : null,
    Heading({ text: 'Layers, most specific wins' }),
    layerList(x),
    Facts({ rows: factRows(props) }),
    change(props),
    h('div', { class: 'z-explain__actions' }, [Cli({ text: `zaslon explain ${e.id}` }), e.rule ? Button({ label: 'Open in Rules', size: 'sm', onClick: () => onRule(e.rule) }) : null]),
  ]);
}
