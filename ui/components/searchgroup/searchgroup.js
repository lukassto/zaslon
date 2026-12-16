import { h } from '../../lib/dom.js';
import { Chip } from '../chip/index.js';
import { Spacer } from '../spacer/index.js';
import { Text } from '../text/index.js';

/**
 * @typedef {object} SearchgroupProps
 * @property {string} title Rule id or session id.
 * @property {import('../chip/chip.js').ChipProps['verdict']} [verdict] Shown as a chip before the title (rule groups).
 * @property {readonly string[]} [meta] Quiet words after the title: layer, agent, directory.
 * @property {string} count For example "12 entries".
 * @property {string} [why] What the rule is for, in a sentence.
 * @property {readonly Node[]} [matched] The words that matched, as chips.
 * @property {string} [matchedLabel] The words before the chips.
 * @property {string} [shown] How many of the entries the rows show, for example "Showing 3 of 122".
 * @property {readonly Node[]} rows
 * @property {readonly Node[]} [actions]
 */

/** @param {string} part @param {readonly (Node | null)[]} children */
const line = (part, children) => h('div', { class: `z-searchgroup__${part}` }, children);
/** @param {string | undefined} text @returns {HTMLSpanElement | null} */
const quiet = (text) => (text ? h('span', { class: 'z-searchgroup__meta', text }) : null);

/**
 * One group of search results: a rule or a session, why it matched, and a few example rows.
 * @param {SearchgroupProps} props
 * @returns {HTMLDivElement}
 */
export function Searchgroup({ title, verdict, meta = [], count, why, matched = [], matchedLabel = '', shown, rows, actions = [] }) {
  return h('div', { class: 'z-searchgroup' }, [
    h('div', { class: 'z-searchgroup__head' }, [
      verdict ? Chip({ verdict }) : null,
      Text({ text: title, mono: true }),
      meta.map((m) => h('span', { class: 'z-searchgroup__meta', text: m })),
      Spacer(),
      h('span', { class: 'z-searchgroup__count', data: { num: true }, text: count }),
    ]),
    why ? h('p', { class: 'z-searchgroup__why', text: why }) : null,
    matched.length ? line('matched', [quiet(matchedLabel), ...matched]) : null,
    h('div', { class: 'z-searchgroup__rows' }, rows),
    actions.length || shown ? line('actions', [...actions, quiet(shown)]) : null,
  ]);
}
