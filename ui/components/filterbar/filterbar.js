import { t } from '../../lib/i18n.js';
import { clear, h } from '../../lib/dom.js';
import { Button } from '../button/index.js';
import { groupOf } from './group.js';

/**
 * @typedef {object} FilterOption
 * @property {string} value
 * @property {string} label
 * @property {number} count
 * @property {import('../chip/chip.js').ChipProps['verdict']} [verdict] Draws the label as a verdict pip.
 */

/**
 * @typedef {object} FilterGroup
 * @property {string} id
 * @property {string} label
 * @property {readonly FilterOption[]} options
 */

/**
 * @typedef {object} FilterbarProps
 * @property {readonly Node[]} [lead] What starts the row: the search box and the period.
 * @property {readonly string[]} primary The groups that always show as chips; the others fold behind "More filters".
 * @property {(group: string, value: string) => void} onPick Called with the group and the value of the option that was pressed; pressing the chosen value again clears it.
 * @property {() => void} onClear Clears every filter.
 */

/**
 * The filter row of a list: lead controls, one chip per filter group that opens a short list of values with counts, and
 * "Clear filters" once something is chosen. One value per group, like the server filters. It replaces a column of
 * facets, so the list gets the full width of the page.
 * @param {FilterbarProps} props
 */
export function Filterbar({ lead = [], primary, onPick, onClear }) {
  const row = h('div', { class: 'z-filterbar__row' });
  const extra = h('div', { class: 'z-filterbar__row' });
  const el = h('div', { class: 'z-filterbar' }, [row, extra]);
  /** @type {readonly FilterGroup[]} */ let groups = [];
  /** @type {Record<string, readonly string[]>} */ let selected = {};
  let moreOpen = false;
  /** @type {string | null} */ let openId = null;

  const picks = () => groups.filter((g) => selected[g.id]?.length);

  /** @param {FilterGroup} g */
  const chip = (g) => groupOf(g, { value: selected[g.id]?.[0], open: openId === g.id, onToggle: () => { openId = openId === g.id ? null : g.id; paint(); }, onPick: (value) => { openId = null; paint(); onPick(g.id, value); } });

  /** @returns {boolean} Whether the folded filters show: they were opened, or one of them holds a choice. */
  const restShown = () => moreOpen || groups.some((g) => !primary.includes(g.id) && selected[g.id]?.length);

  function paint() {
    const active = document.activeElement;
    const back = active instanceof HTMLElement && el.contains(active) ? { id: active.dataset.id, value: active.dataset.value, className: active.className } : null;
    clear(row);
    clear(extra);
    row.append(...lead, ...groups.filter((g) => primary.includes(g.id)).map(chip));
    const rest = groups.filter((g) => !primary.includes(g.id));
    const showRest = restShown();
    if (rest.length) row.appendChild(h('button', { class: 'z-filterbar__more', attrs: { type: 'button', 'aria-expanded': String(showRest) }, text: t('filterbar.more'), on: { click: () => { moreOpen = !showRest; paint(); } } }));
    if (rest.length && showRest) extra.append(...rest.map(chip));
    extra.hidden = !(rest.length && showRest);
    if (picks().length) row.appendChild(Button({ label: t('filterbar.clear'), variant: 'ghost', size: 'sm', onClick: () => { openId = null; onClear(); } }));
    const again = back ? [...el.querySelectorAll('button')].find((b) => b.dataset.id === back.id && b.dataset.value === back.value && b.className === back.className) : null;
    again?.focus({ preventScroll: true });
  }

  /** @param {Event} e */
  const outside = (e) => {
    if (openId !== null && !(e.target instanceof Node && el.contains(e.target))) { openId = null; paint(); }
  };
  /** @param {KeyboardEvent} e */
  const escape = (e) => {
    if (e.key !== 'Escape' || openId === null) return;
    const id = openId;
    openId = null;
    paint();
    const trigger = [...el.querySelectorAll('button.z-filterbar__chip')].find((b) => b instanceof HTMLElement && b.dataset.id === id);
    if (trigger instanceof HTMLElement) trigger.focus();
  };
  document.addEventListener('click', outside, true);
  document.addEventListener('keydown', escape);
  paint();

  return {
    el,
    /**
     * @param {readonly FilterGroup[]} nextGroups
     * @param {Record<string, readonly string[]>} nextSelected
     */
    update(nextGroups, nextSelected) {
      groups = nextGroups;
      selected = nextSelected;
      paint();
    },
    /** Clears every filter, as the "Clear filters" button does. */
    clear() {
      openId = null;
      onClear();
    },
    /** Stops listening to the document, for a page that goes away. */
    destroy() {
      document.removeEventListener('click', outside, true);
      document.removeEventListener('keydown', escape);
    },
  };
}
