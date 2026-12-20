import { BY_LABELS, decidedBy } from '../../lib/audit.js';
import { formatAbs } from '../../lib/format.js';
import { h } from '../../lib/dom.js';
import { Button } from '../button/index.js';
import { Chip } from '../chip/index.js';
import { Cli } from '../cli/index.js';
import { Codeblock } from '../codeblock/index.js';
import { Facts } from '../facts/index.js';
import { Heading } from '../heading/index.js';
import { t } from '../../lib/i18n.js';
import { Link } from '../link/index.js';
import { Text } from '../text/index.js';

/**
 * @typedef {object} ExplainProps
 * @property {import('../../api/types.js').Explanation} explanation
 * @property {(ruleId: string) => void} onRule Opens the rule.
 * @property {(sessionId: string) => void} onSession Opens the session.
 * @property {(entry: import('../../api/types.js').Entry) => void} onSuggest Starts an approval for this shape (a write, asked for elsewhere).
 * @property {(entry: import('../../api/types.js').Entry) => void} onMakeRule Opens the Rules page with a draft rule for this call (text only, saved elsewhere).
 */

/** @param {import('../../api/types.js').Explanation} x */
function byText({ entry: e, ranAfterAsk }) {
  const ran = e.verdict === 'ask' && ranAfterAsk !== null ? (ranAfterAsk ? 'explain.by_ran' : 'explain.by_not_ran') : '';
  const by = BY_LABELS[decidedBy(e)];
  return ran ? t(ran, { by }) : by;
}

/** @param {ExplainProps} p @returns {[string, import('../../lib/dom.js').Child][]} */
function factRows({ explanation: x, onRule, onSession }) {
  const e = x.entry;
  /** @type {[string, import('../../lib/dom.js').Child][]} */
  const rows = [[t('explain.fact.decided_by'), byText(x)]];
  if (e.rule) rows.push([t('explain.fact.rule'), Link({ label: e.rule, onClick: () => onRule(e.rule) })]);
  if (e.session) rows.push([t('explain.fact.session'), Link({ label: e.session, onClick: () => onSession(e.session) })]);
  if (e.host) rows.push([t('explain.fact.host'), e.host]);
  rows.push([t('explain.fact.tool'), e.tool], [t('explain.fact.project'), e.project || t('explain.none')], [t('explain.fact.taint'), e.tainted ? t('explain.tainted') : t('explain.clean')]);
  if (e.approval) rows.push([t('explain.fact.approval'), `${e.approval}${e.confirmedBy ? ` ${t('explain.confirmed_by', { by: e.confirmedBy })}` : ''}`]);
  rows.push([t('explain.fact.reason_code'), e.reason || t('explain.none')], [t('explain.fact.time'), formatAbs(e.ts)]);
  return rows;
}

/** @param {import('../../api/types.js').Explanation} x */
function layerList({ evaluation, entry: e }) {
  const layers = evaluation?.layers ?? [];
  // The audit stores no command text, so the replay often has nothing to run. The recorded rule still decided: name it.
  if (!layers.length && e.rule) {
    return h('ol', { class: 'z-explain__layers' }, [
      h('li', { data: { state: 'win' } }, [Text({ text: e.rule, mono: true }), Chip({ verdict: e.verdict }), h('span', { class: 'z-explain__layer', text: t('explain.recorded_wins') })]),
      h('li', { class: 'z-explain__replay', text: t('explain.no_replay') }),
    ]);
  }
  if (!layers.length) return h('ol', { class: 'z-explain__layers' }, h('li', { text: t('explain.no_rule') }));
  return h('ol', { class: 'z-explain__layers' }, layers.map((l) => h('li', { data: { state: l.decided ? 'win' : undefined } }, [
    Text({ text: l.rule || '-', mono: true }),
    l.verdict ? Chip({ verdict: l.verdict }) : null,
    h('span', { class: 'z-explain__layer', text: l.decided ? t('explain.wins_suffix', { name: l.name }) : l.name }),
  ])));
}

/** @param {ExplainProps} p What the person may do next, or why nothing can be done. */
function change({ explanation: { entry: e }, onSuggest }) {
  if (e.verdict === 'deny') return h('p', { class: 'z-explain__note', text: t('explain.deny_note') });
  if (e.tainted) return h('p', { class: 'z-explain__note', text: t('explain.tainted_note') });
  return h('div', { class: 'z-explain__actions' }, [
    Button({ label: t('explain.suggest'), variant: 'secondary', size: 'sm', write: true, onClick: () => onSuggest(e) }),
    h('span', { class: 'z-explain__note', text: t('explain.suggest_note') }),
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
      e.deferred ? h('span', { class: 'z-explain__lowered', text: t('explain.deferred') }) : null,
    ]),
    x.ruleSummary ? h('p', { class: 'z-explain__desc', text: x.ruleSummary }) : null,
    e.cmd ? Codeblock({ text: e.cmd, variant: 'detail', span: x.evaluation?.span ?? undefined }) : h('p', { class: 'z-explain__note', text: t('explain.no_cmd') }),
    x.reasonText ? h('p', { class: 'z-explain__why' }, [h('b', { text: t('explain.why') }), x.reasonText]) : null,
    Heading({ text: t('explain.layers_heading') }),
    layerList(x),
    Facts({ rows: factRows(props) }),
    change(props),
    h('div', { class: 'z-explain__actions' }, Cli({ text: `zaslon explain ${e.id}` })),
    // The one primary of the drawer sits in a bar that stays at the bottom edge while the facts scroll.
    h('div', { class: 'z-explain__foot' }, [e.rule ? Button({ label: t('explain.open_rules'), variant: 'ghost', size: 'sm', onClick: () => onRule(e.rule) }) : null, Button({ label: t('explain.make_rule'), variant: 'primary', size: 'sm', onClick: () => props.onMakeRule(e) })]),
  ]);
}
