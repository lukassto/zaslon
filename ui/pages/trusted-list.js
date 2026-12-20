/** The rows of the Trusted hosts tab and the search and type filter above them. */
import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { formatAbs, formatAgo } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { scopeOf, typeLabel } from './trusted-text.js';

/** From this many entries on the tab offers a search and a type filter. */
export const FILTER_FROM = 8;
const TYPES = Object.freeze(['all', 'ip', 'cidr', 'host', 'wildcard']);

/** @param {string} iso @returns {boolean} The value is a real time. */
const known = (iso) => Boolean(iso) && !Number.isNaN(Date.parse(iso));

/**
 * @typedef {object} RowActions
 * @property {string} fresh The pattern of the entry that was just added.
 * @property {(pattern: string) => void} copy
 * @property {(pattern: string, row: { leave: () => void }) => void} remove
 * @property {(pattern: string, note: string) => void} note
 */

/** @param {any} h An entry of the list. @param {RowActions} act @returns {HTMLElement} */
export function rowOf(h, act) {
  const now = clock().now();
  const row = ui.Hostrow({
    pattern: h.pattern, type: typeLabel(h), scope: scopeOf(h), note: h.note,
    added: known(h.added_at) ? t('trusted.added', { ago: formatAgo(Date.parse(h.added_at), now) }) : '',
    addedTitle: known(h.added_at) ? formatAbs(Date.parse(h.added_at)) : undefined,
    used: known(h.last_used) ? t('trusted.used', { ago: formatAgo(Date.parse(h.last_used), now) }) : t('trusted.never_used'),
    fresh: h.pattern === act.fresh,
    onPick: (id) => (id === 'copy' ? act.copy(h.pattern) : act.remove(h.pattern, row)),
    onNote: (note) => act.note(h.pattern, note),
  });
  return row.el;
}

/**
 * The list of entries with a search and a type filter when there are enough of them to need one.
 * @param {any[]} items
 * @param {RowActions} act
 * @returns {{ list: HTMLElement, tools: HTMLElement | null }}
 */
export function listOf(items, act) {
  let query = '';
  let type = 'all';
  const list = ui.Stack({ gap: 'none', children: [] });
  const match = (/** @type {any} */ h) => (type === 'all' || h.type === type) && (!query || `${h.pattern} ${h.note}`.toLowerCase().includes(query.toLowerCase()));
  const paint = () => {
    const rows = items.filter(match);
    list.replaceChildren(...(rows.length ? [ui.HostrowHead(), ...rows.map((h) => rowOf(h, act))] : [ui.Empty({ text: t('trusted.nomatch') })]));
  };
  paint();
  if (items.length < FILTER_FROM) return { list, tools: null };
  const tools = ui.Stack({ dir: 'row', gap: 'sm', children: [
    ui.Input({ kind: 'search', size: 'sm', label: t('trusted.search'), placeholder: t('trusted.search'), onInput: (v) => { query = v; paint(); } }),
    ui.Segmented({ value: type, items: TYPES.map((id) => ({ value: id, label: id === 'all' ? t('trusted.filter.all') : t(`trusted.type.${id}`) })), onChange: (v) => { type = v; paint(); } }).el,
  ] });
  return { list, tools };
}
