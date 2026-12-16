import { t } from '../../lib/i18n.js';
import { clear, h, toggleState } from '../../lib/dom.js';
import { formatCount } from '../../lib/format.js';
import { Chip } from '../chip/index.js';

/** Options shown before the rest folds into "Other" when no limit is given. */
export const DEFAULT_SHOWN = 9;
/** `data-value` of the "Other" row, so keyboard focus can return to it after a repaint. */
const OTHER_KEY = '*other';
/** Key of the narrow-screen filter panel in the set of open parts. */
const PANEL = '*panel';

/**
 * @typedef {object} FacetOption
 * @property {string} value
 * @property {string} label
 * @property {number} count
 * @property {import('../chip/chip.js').ChipProps['verdict']} [verdict] Draws the label as a verdict chip.
 */

/**
 * @typedef {object} FacetGroup
 * @property {string} id
 * @property {string} label
 * @property {readonly FacetOption[]} options
 */

/**
 * @typedef {object} FacetsProps
 * @property {string} [title]
 * @property {number} [topN] Options shown per group; the rest folds into an "Other" row that opens inline.
 * @property {readonly string[]} [open] Groups that start open.
 * @property {(group: string, value: string) => void} onToggle
 */

/**
 * Facet filters with counts. A group opens when it has a selection; "Other" opens when it holds a selection.
 * @param {FacetsProps} props
 */
export function Facets({ title = t('facets.title'), topN, open = [], onToggle }) {
  const el = h('div', { class: 'z-facets' });
  /** @type {Set<string>} */ const opened = new Set(open);
  /** @type {Set<string>} */ const otherOpen = new Set();
  /** @type {readonly FacetGroup[]} */ let groups = [];
  /** @type {Record<string, readonly string[]>} */ let selected = {};

  /** @param {FacetGroup} g @param {FacetOption} o */
  const option = (g, o) => {
    const on = (selected[g.id] ?? []).includes(o.value);
    return h('button', { class: 'z-facets__option', data: { id: g.id, value: o.value, state: on ? 'on' : undefined }, attrs: { type: 'button', 'aria-pressed': String(on) }, on: { click: () => onToggle(g.id, o.value) } }, [
      h('span', { class: 'z-facets__box' }),
      h('span', { class: 'z-facets__text' }, o.verdict ? Chip({ verdict: o.verdict }) : o.label),
      h('span', { class: 'z-facets__num', data: { num: true }, text: formatCount(o.count) }),
    ]);
  };

  /** @param {FacetGroup} g */
  function body(g) {
    const limit = topN && g.options.length > topN + 1 ? topN : DEFAULT_SHOWN;
    const [head, rest] = [g.options.slice(0, limit), g.options.slice(limit)];
    if (!g.options.length) return h('div', { class: 'z-facets__body' }, h('span', { class: 'z-facets__empty', text: t('facets.none_recorded') }));
    const box = h('div', { class: 'z-facets__body' }, head.map((o) => option(g, o)));
    if (!rest.length) return box;
    const key = g.id;
    const expanded = otherOpen.has(key) || rest.some((o) => (selected[key] ?? []).includes(o.value));
    box.appendChild(h('button', { class: 'z-facets__other', data: { id: g.id, value: OTHER_KEY }, attrs: { type: 'button', 'aria-expanded': String(expanded) }, on: { click: () => { toggleSet(otherOpen, key); paint(); } } }, [
      h('span', { class: 'z-facets__chevron' }),
      h('span', { class: 'z-facets__text', text: t('facets.other_count', { count: rest.length }) }),
      h('span', { class: 'z-facets__num', data: { num: true }, text: formatCount(rest.reduce((n, o) => n + o.count, 0)) }),
    ]));
    if (expanded) box.appendChild(h('div', { class: 'z-facets__rest' }, rest.map((o) => option(g, o))));
    return box;
  }

  /** @param {FacetGroup} g */
  function group(g) {
    const picks = selected[g.id]?.length ?? 0;
    const isOpen = opened.has(g.id) || picks > 0;
    const wrap = h('div', { class: 'z-facets__group' }, h('button', { class: 'z-facets__toggle', data: { id: g.id, value: '' }, attrs: { type: 'button', 'aria-expanded': String(isOpen) }, on: { click: () => { toggleSet(opened, g.id); paint(); } } }, [
      h('span', { text: g.label }),
      h('span', { class: 'z-facets__picks', data: { num: true }, text: picks ? String(picks) : '' }),
    ]));
    toggleState(wrap, 'open', isOpen);
    if (isOpen) wrap.appendChild(body(g));
    return wrap;
  }

  function paint() {
    const active = document.activeElement;
    const back = active instanceof HTMLElement && el.contains(active) ? { ...active.dataset } : null;
    clear(el);
    el.appendChild(h('div', { class: 'z-facets__title', text: title }));
    el.appendChild(filtersButton(Object.values(selected).reduce((n, v) => n + v.length, 0), opened.has(PANEL), () => { toggleSet(opened, PANEL); toggleState(el, 'open', opened.has(PANEL)); paint(); }));
    for (const g of groups) el.appendChild(group(g));
    const again = back ? [...el.querySelectorAll('button')].find((b) => b.dataset.id === back.id && b.dataset.value === back.value) : null;
    again?.focus({ preventScroll: true });
  }

  return {
    el,
    /**
     * @param {readonly FacetGroup[]} nextGroups
     * @param {Record<string, readonly string[]>} nextSelected
     */
    update(nextGroups, nextSelected) {
      groups = nextGroups;
      selected = nextSelected;
      paint();
    },
  };
}

/**
 * The narrow-screen entry: the groups fold behind one button that shows how many filters are on.
 * @param {number} picks
 * @param {boolean} expanded
 * @param {() => void} onClick
 */
function filtersButton(picks, expanded, onClick) {
  return h('button', { class: 'z-facets__filters', data: { id: '*filters', value: '' }, attrs: { type: 'button', 'aria-expanded': String(expanded) }, on: { click: onClick } }, [
    h('span', { text: t('facets.filters') }),
    h('span', { class: 'z-facets__picks', data: { num: true }, text: picks ? String(picks) : '' }),
    h('span', { class: 'z-facets__chevron' }),
  ]);
}

/** @param {Set<string>} set @param {string} key */
function toggleSet(set, key) {
  if (!set.delete(key)) set.add(key);
}
