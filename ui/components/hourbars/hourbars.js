import { t } from '../../lib/i18n.js';
import { clear, h, setLocal } from '../../lib/dom.js';

/** @typedef {{ allow: number, ask: number, deny: number }} Hour */

/**
 * Bars of the last hours, one stack per bucket: deny at the bottom, then ask, then allow on top, so the rare verdicts
 * keep a fixed baseline under the busy allow bar. All bars share one scale, the busiest bucket.
 * @param {{ labels: readonly [string, string, string] }} props Left, middle and right axis text.
 */
export function Hourbars({ labels }) {
  const bars = h('div', { class: 'z-hourbars__bars' });
  const axis = h('div', { class: 'z-hourbars__axis' }, labels.map((label) => h('span', { text: label })));
  const el = h('div', { class: 'z-hourbars' }, [bars, axis]);
  return {
    el,
    /** @param {readonly [string, string, string]} next New axis text, for a chart whose span follows its data. */
    labels(next) {
      [...axis.children].forEach((span, i) => { span.textContent = next[i]; });
    },
    /**
     * @param {readonly Hour[]} hours Oldest first.
     * @param {number} [step] Hours one bar covers, for the tooltip.
     */
    update(hours, step = 1) {
      clear(bars);
      const max = Math.max(1, ...hours.map((x) => x.allow + x.ask + x.deny));
      hours.forEach((x, i) => {
        const bin = h('div', { class: 'z-hourbars__bin', attrs: { title: t('hourbars.tooltip', { when: when(hours.length - 1 - i, step), allow: x.allow, ask: x.ask, deny: x.deny }) } });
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

/**
 * @param {number} back Bars between this one and the newest.
 * @param {number} step Hours per bar.
 * @returns {string} Where a bar sits in time, for its tooltip.
 */
function when(back, step) {
  return step === 1 ? t('hourbars.ago', { back }) : t('hourbars.ago_range', { from: back * step, to: (back + 1) * step });
}
