import { clear, h, setLocal } from '../../lib/dom.js';

/** @typedef {{ allow: number, ask: number, deny: number }} Hour */

/**
 * Bars of the last hours, one stack per hour: allow at the bottom, then ask, then deny.
 * @param {{ labels: readonly [string, string, string], unit?: 'h' | 'd' }} props Left, middle and right axis text; `unit` is what one bar is, hours or days.
 */
export function Hourbars({ labels, unit = 'h' }) {
  const bars = h('div', { class: 'z-hourbars__bars' });
  const axis = h('div', { class: 'z-hourbars__axis' }, labels.map((t) => h('span', { text: t })));
  const el = h('div', { class: 'z-hourbars' }, [bars, axis]);
  return {
    el,
    /** @param {readonly [string, string, string]} next New axis text, for a chart whose span follows its data. */
    labels(next) {
      [...axis.children].forEach((span, i) => { span.textContent = next[i]; });
    },
    /** @param {readonly Hour[]} hours Oldest first. */
    update(hours) {
      clear(bars);
      const max = Math.max(1, ...hours.map((x) => x.allow + x.ask + x.deny));
      hours.forEach((x, i) => {
        const bin = h('div', { class: 'z-hourbars__bin', attrs: { title: `${hours.length - 1 - i} ${unit} ago: ${x.allow} allow, ${x.ask} ask, ${x.deny} deny` } });
        for (const verdict of /** @type {const} */ (['deny', 'ask', 'allow'])) {
          const part = h('i', { data: { verdict } });
          setLocal(part, 'h', `${(x[verdict] / max) * 100}%`);
          bin.appendChild(part);
        }
        bars.appendChild(bin);
      });
    },
  };
}
