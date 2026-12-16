import { t } from '../../lib/i18n.js';
import { h } from '../../lib/dom.js';

export const LEVELS = Object.freeze({ info: 1, warn: 1, error: 1 });

/**
 * @typedef {object} LogLine
 * @property {keyof typeof LEVELS} level
 * @property {string} time
 * @property {string} source
 * @property {string} text Never a command line: the diagnostic log carries ids and counts only.
 */

/**
 * Log tail. `set` redraws and keeps the end in view unless the reader scrolled up.
 * @param {{ lines: readonly LogLine[] }} props
 */
export function Logview({ lines }) {
  const el = h('div', { class: 'z-logview', attrs: { role: 'log', tabindex: 0, 'aria-label': t('logview.label') } });
  /** @param {readonly LogLine[]} next */
  const set = (next) => {
    const atEnd = el.scrollTop + el.clientHeight >= el.scrollHeight - 30;
    el.replaceChildren(...next.map((l) => h('div', { class: 'z-logview__line', data: { state: l.level } }, [h('span', { data: { num: true }, text: l.time }), h('span', { class: 'z-logview__level', text: l.level }), h('span', { class: 'z-logview__source', text: l.source }), h('span', { text: l.text })])));
    if (atEnd) el.scrollTop = el.scrollHeight;
  };
  set(lines);
  return { el, set };
}
