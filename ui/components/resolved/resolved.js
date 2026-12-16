import { clock } from '../../lib/clock.js';
import { h, s, setLocal, toggleState } from '../../lib/dom.js';
import { motionOn } from '../../lib/motion.js';
import { t } from '../../lib/i18n.js';
import { Link } from '../link/index.js';
import { Spacer } from '../spacer/index.js';

export const KINDS = Object.freeze({ approve: 1, dismiss: 1, later: 1 });

/** Icon paths on the 16 unit grid. */
const ICON_PATHS = Object.freeze({ approve: 'm3.5 8.5 3 3 6-7', dismiss: 'm4 4 8 8M12 4l-8 8', later: 'M3.5 8h9' });
const ICON_BOX = 16;
const ICON_STROKE = 1.8;
export const UNDO_MS = 5000;
/** Collapse time before the line node is removed. */
const COLLAPSE_MS = 320;
const TITLE_MAX = 70;

/**
 * @typedef {object} ResolvedProps
 * @property {keyof typeof KINDS} kind
 * @property {string} title
 * @property {() => void} onUndo
 * @property {number} [ms] Length of the undo window, also the length of the bar.
 */

/**
 * The one-line confirmation that takes a card's place while it collapses and the undo window runs.
 * @returns {{ el: HTMLDivElement, add: (props: ResolvedProps) => { drop: () => void } }}
 */
export function Resolved() {
  const el = h('div', { class: 'z-resolved' });
  return {
    el,
    add({ kind, title, onUndo, ms = UNDO_MS }) {
      const icon = s('svg', { class: 'z-resolved__icon', attrs: { viewBox: `0 0 ${ICON_BOX} ${ICON_BOX}`, 'aria-hidden': 'true' } }, s('path', { attrs: { d: ICON_PATHS[kind], fill: 'none', stroke: 'currentColor', 'stroke-width': ICON_STROKE, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' } }));
      const bar = h('span', { class: 'z-resolved__bar' });
      setLocal(bar, 'life', `${ms}ms`);
      const line = h('div', { class: 'z-resolved__line', data: { state: kind } }, h('div', { class: 'z-resolved__inner' }, [
        h('div', { class: 'z-resolved__row' }, [
          icon,
          h('span', { class: 'z-resolved__text' }, [h('b', { text: t(`resolved.label.${kind}`) }), t('resolved.after_label', { title: title.slice(0, TITLE_MAX) })]),
          Spacer(),
          kind === 'later' ? null : h('span', { class: 'z-resolved__sub', text: t('resolved.sent_in', { s: ms / 1000 }) }),
          Link({ label: t('common.undo'), variant: 'quiet', onClick: onUndo }),
        ]),
        bar,
      ]));
      el.appendChild(line);
      void line.offsetWidth;
      toggleState(line, 'open', true);
      return {
        drop() {
          toggleState(line, 'open', false);
          clock().setTimeout(() => line.remove(), motionOn() ? COLLAPSE_MS : 0);
        },
      };
    },
  };
}
