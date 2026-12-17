import { h, setLocal } from '../../lib/dom.js';

/**
 * @typedef {object} SharebarProps
 * @property {readonly { by: string, label: string, count: number }[]} segments `by` is the decider (rule, human_yes, ...).
 */

/**
 * @param {SharebarProps} props
 * @returns {HTMLDivElement}
 */
export function Sharebar({ segments }) {
  const bar = h('div', { class: 'z-sharebar', attrs: { role: 'img' } }, segments.map((x) => {
    const seg = h('span', { class: 'z-sharebar__segment', data: { by: x.by }, attrs: { title: `${x.label}: ${x.count}` } });
    setLocal(seg, 'grow', x.count);
    return seg;
  }));
  const legend = h('div', { class: 'z-sharebar__legend' }, segments.map((x) => h('span', { class: 'z-sharebar__legenditem' }, [h('i', { class: 'z-sharebar__dot', data: { by: x.by } }), `${x.label} ${x.count}`])));
  return h('div', {}, [bar, legend]);
}
