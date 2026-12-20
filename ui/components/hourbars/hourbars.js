import { t } from '../../lib/i18n.js';
import { clear, h, setLocal } from '../../lib/dom.js';

/** `bars` is the small histogram of Activity. `stack` is the tall 24 h chart of the Overview: allow at the bottom in a neutral grey, one readout line for the hovered hour and a legend. */
export const VARIANTS = Object.freeze({ bars: 1, stack: 1 });
const ORDER = Object.freeze({ bars: ['deny', 'ask', 'allow'], stack: ['allow', 'ask', 'deny'] });

/** @typedef {{ allow: number, ask: number, deny: number }} Hour */

/**
 * Bars of the last hours, one stack per bucket: deny at the bottom, then ask, then allow on top, so the rare verdicts
 * keep a fixed baseline under the busy allow bar. All bars share one scale, the busiest bucket.
 * The `stack` variant draws the bars from the bottom up in the order allow, ask, deny, without gaps, so the rare
 * verdicts sit on top of the neutral allow part and read as the exceptions they are, and shows a readout of the hovered hour.
 * @param {{ labels: readonly [string, string, string], title?: string, hint?: string, variant?: keyof typeof VARIANTS }} props Left, middle and right axis text. A `title` adds the header row: the title, a quiet `hint` and the legend of the three verdict colours. Without a title the page places the returned `legend` itself.
 */
export function Hourbars({ labels, title, hint, variant = 'bars' }) {
  const bars = h('div', { class: 'z-hourbars__bars' });
  const axis = h('div', { class: 'z-hourbars__axis' }, labels.map((label) => h('span', { text: label })));
  const readout = variant === 'stack' ? h('div', { class: 'z-hourbars__readout', data: { num: true }, text: ' ' }) : null;
  const legend = h('span', { class: 'z-hourbars__legend' }, ORDER.stack.map((verdict) => h('span', { class: 'z-hourbars__key' }, [h('i', { data: { verdict } }), t(`chip.verdict.${verdict}`)])));
  const head = title ? h('div', { class: 'z-hourbars__head' }, [h('h3', { class: 'z-hourbars__title', text: title }), hint ? h('span', { class: 'z-hourbars__hint', text: hint }) : null, legend]) : null;
  const hintEl = head?.querySelector('.z-hourbars__hint') ?? null;
  const el = h('div', { class: 'z-hourbars', data: { variant } }, [head, readout, bars, axis]);
  return {
    el,
    /** The verdict key, for a page that places it in its own section header (no `title`). */
    legend,
    /** @param {string} next New text of the quiet hint in the header, for a range that changes. */
    hint(next) {
      if (hintEl) hintEl.textContent = next;
    },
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
        const text = t('hourbars.tooltip', { when: when(hours.length - 1 - i, step), allow: x.allow, ask: x.ask, deny: x.deny });
        const bin = h('div', { class: 'z-hourbars__bin', attrs: { title: readout ? undefined : text, 'aria-label': text } });
        if (readout) {
          bin.addEventListener('mouseenter', () => { readout.textContent = text; });
          bin.addEventListener('mouseleave', () => { readout.textContent = ' '; });
        }
        for (const verdict of /** @type {readonly ('allow' | 'ask' | 'deny')[]} */ (ORDER[variant])) {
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
