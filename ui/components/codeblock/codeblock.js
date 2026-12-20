import { h } from '../../lib/dom.js';

export const VARIANTS = Object.freeze({ detail: 1, card: 1, fields: 1, trace: 1, diff: 1 });
export const MARKS = Object.freeze({ '+': 'add', '-': 'del', ' ': undefined });
export const VALUE_TONES = Object.freeze({ str: 1, lit: 1, null: 1 });
export const TRACE_TONES = Object.freeze({ win: 1, hit: 1, dim: 1, step: 1 });

/**
 * @typedef {object} CodeblockProps
 * @property {string} [text] The exact command text. Always rendered as text, never as markup.
 * @property {keyof typeof VARIANTS} [variant] `detail` and `card` show a command; `fields` shows key and value rows; `trace` shows explain steps; `diff` shows what a change adds and removes.
 * @property {{ start: number, end: number }} [span] Matched span of a command, highlighted.
 * @property {readonly (readonly [string, string, keyof typeof VALUE_TONES])[]} [fields] Rows of `fields`: key, value, tone.
 * @property {readonly (readonly [string, keyof typeof TRACE_TONES])[]} [lines] Lines of `trace`: text, tone.
 * @property {readonly (readonly [keyof typeof MARKS, string])[]} [diff] Lines of `diff`: the mark (`+` added, `-` removed, a space unchanged) and the text. The mark is a character, so the change reads without colour.
 */

/** Width keys are padded to, so values line up in the monospace block. */
const KEY_WIDTH = 14;

/** @param {NonNullable<CodeblockProps['fields']>} fields */
function fieldsBlock(fields) {
  return h('pre', { class: 'z-codeblock__pre', data: { variant: 'fields' } }, fields.map(([k, v, tone]) => h('div', {}, [h('span', { class: 'z-codeblock__key', text: k.padEnd(KEY_WIDTH) }), h('span', { data: { state: tone }, text: v })])));
}

/** @param {NonNullable<CodeblockProps['lines']>} lines */
function traceBlock(lines) {
  return h('pre', { class: 'z-codeblock__pre', data: { variant: 'trace' } }, lines.map(([line, tone]) => h('div', { class: `z-codeblock__${tone}`, text: line })));
}

/** @param {NonNullable<CodeblockProps['diff']>} diff */
function diffBlock(diff) {
  return h('pre', { class: 'z-codeblock__pre', data: { variant: 'diff' } }, diff.map(([mark, line]) => h('div', { class: 'z-codeblock__line', data: { state: MARKS[mark] } }, [h('span', { class: 'z-codeblock__mark', text: mark }), h('span', { text: line })])));
}

/**
 * @param {string} text
 * @param {'detail' | 'card'} variant
 * @param {{ start: number, end: number } | undefined} span
 */
function commandBlock(text, variant, span) {
  const el = h(variant === 'card' ? 'pre' : 'code', { class: 'z-codeblock', data: { variant, mono: variant === 'card' } });
  const ok = span && span.start >= 0 && span.end <= text.length && span.start < span.end;
  if (ok) el.append(text.slice(0, span.start), h('mark', { class: 'z-codeblock__span', text: text.slice(span.start, span.end) }), text.slice(span.end));
  else el.textContent = text;
  return el;
}

/**
 * @param {CodeblockProps} props
 * @returns {HTMLElement}
 */
export function Codeblock({ text = '', variant = 'detail', span, fields = [], lines = [], diff = [] }) {
  if (variant === 'fields') return fieldsBlock(fields);
  if (variant === 'trace') return traceBlock(lines);
  if (variant === 'diff') return diffBlock(diff);
  return commandBlock(text, variant, span);
}
