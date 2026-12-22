/** The rows of the Grants tab, the order they come in, and the folded group of ended grants. */
import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { formatAgo, formatAbs } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { endsOf, lowersLabels } from './grants-text.js';

/** @param {{ forever: boolean, expires: string, created: string }} a @param {{ forever: boolean, expires: string, created: string }} b @returns {number} The soonest end first, forever grants last and the newest of those first. */
export function byEnd(a, b) {
  if (a.forever !== b.forever) return a.forever ? 1 : -1;
  if (a.forever) return Date.parse(b.created) - Date.parse(a.created);
  return Date.parse(a.expires) - Date.parse(b.expires);
}

/** @param {any[]} items @returns {any[]} A copy in the order of the tab. */
export const sortGrants = (items) => [...items].sort(byEnd);

/**
 * @typedef {object} RowActions
 * @property {string} fresh The id of the grant that was just made.
 * @property {(id: string) => void} copy Copies text, for the id.
 * @property {(id: string, action: string, row: { leave: () => void }) => void} pick An action of the row menu.
 */

/** @param {any} g @param {boolean} expired @returns {{ id: string, label: string }[]} The row menu: ended grants offer a new start, the others an extension and a revoke. */
function menuOf(g, expired) {
  const own = (/** @type {string} */ id) => ({ id, label: t(`grantrow.menu.${id}`) });
  if (expired) return [own('again'), own('command'), own('copy_id')];
  return [...(g.forever ? [] : [own('extend')]), own('command'), own('copy_id'), own('revoke')];
}

/** @param {any} g @param {boolean} expired @param {RowActions} act @returns {HTMLElement} */
export function rowOf(g, expired, act) {
  const now = clock().now();
  const { ends, soon, abs } = endsOf(g, now);
  const created = Date.parse(g.created);
  const row = ui.Grantrow({
    scope: g.scope, id: g.id, globs: g.globs.join(', '), lowers: lowersLabels(g.lowers), lowersTitle: g.rules.join(', '),
    ends, forever: g.forever, soon, endsAbs: abs,
    used: g.last_used ? t('grants.used', { ago: formatAgo(Date.parse(g.last_used), now) }) : t('grants.never_used'),
    usedTitle: t('grants.used_title', { created: formatAbs(created), n: g.uses }),
    fresh: g.id === act.fresh, expired, items: menuOf(g, expired),
    onPick: (id) => act.pick(g.id, id, row), onCopyId: (id) => act.copy(id),
  });
  return row.el;
}

/** @param {any[]} items @param {boolean} expired @param {RowActions} act @returns {HTMLElement} */
export function listOf(items, expired, act) {
  return ui.Stack({ gap: 'none', children: [...(expired ? [] : [ui.GrantrowHead()]), ...items.map((g) => rowOf(g, expired, act))] });
}

/** @param {any[]} gone @param {RowActions} act @param {{ open: boolean, toggle: (open: boolean) => void }} state @returns {HTMLElement | null} The folded group of ended grants. */
export function expiredGroup(gone, act, { open, toggle }) {
  if (!gone.length) return null;
  return ui.Section({ title: t('grants.expired.title'), summary: t('grants.expired.count', { n: gone.length }), body: listOf(gone, true, act), open, onToggle: toggle }).el;
}
