import { h, toggleState } from '../../lib/dom.js';
import { t } from '../../lib/i18n.js';
import { Menu } from '../menu/index.js';
import { Shortid } from '../shortid/index.js';
import { Tag } from '../tag/index.js';

/**
 * @typedef {object} GrantrowProps
 * @property {string} scope The folder the grant holds below.
 * @property {string} id The whole id; the row shows its first characters.
 * @property {string} globs The globs, joined for one line.
 * @property {readonly string[]} lowers What it lowers, in plain words, one tag each.
 * @property {string} lowersTitle The rule ids, as a tooltip.
 * @property {string} ends The end, relative ("Ends in 1 h 20 min"), or the tag text of a forever grant.
 * @property {boolean} [forever] The end is a "Forever" tag.
 * @property {boolean} [soon] The end is near: it takes the warning tone.
 * @property {string} [endsAbs] The absolute end, a quiet second line.
 * @property {string} used "Last used 4 min ago" or "Never used".
 * @property {string} [usedTitle] The created time and use count, as a tooltip.
 * @property {boolean} [fresh] Highlights the row of a grant that was just made.
 * @property {boolean} [expired] An ended grant: dimmed.
 * @property {readonly { id: string, label: string }[]} items The row menu.
 * @property {(id: string) => void} onPick An action of the row menu.
 * @property {(id: string) => void} onCopyId A press on the short id copies the whole one.
 */

/** @param {Pick<GrantrowProps, 'ends' | 'forever' | 'soon' | 'endsAbs'>} p */
function endsCell({ ends, forever, soon, endsAbs }) {
  if (forever) return h('span', { class: 'z-grantrow__ends' }, Tag(ends));
  return h('span', { class: 'z-grantrow__ends' }, [soon ? Tag(ends, { tone: 'warn' }) : h('span', { class: 'z-grantrow__rel', text: ends }), endsAbs ? h('span', { class: 'z-grantrow__abs', text: endsAbs }) : null]);
}

/**
 * One grant: folder, short id, globs, what it lowers, when it ends, when it was last used and a row menu.
 * @param {GrantrowProps} props
 */
export function Grantrow(props) {
  const { scope, id, globs, lowers, lowersTitle, used, usedTitle, fresh = false, expired = false, items, onPick, onCopyId } = props;
  const menu = Menu({ label: t('grantrow.more', { id: id.slice(0, 7) }), variant: 'icon', items, onPick });
  const el = h('div', { class: 'z-grantrow', data: { state: [fresh ? 'new' : '', expired ? 'expired' : ''].filter(Boolean).join(' ') || undefined } }, [
    h('span', { class: 'z-grantrow__scope', attrs: { title: scope }, text: scope }),
    h('span', { class: 'z-grantrow__id' }, Shortid({ id, onCopy: onCopyId })),
    h('span', { class: 'z-grantrow__globs', attrs: { title: globs }, text: globs }),
    h('span', { class: 'z-grantrow__lowers', attrs: { title: lowersTitle } }, lowers.map((l) => Tag(l))),
    endsCell(props),
    h('span', { class: 'z-grantrow__used', attrs: { title: usedTitle } , text: used }),
    menu.el,
  ]);
  return { el, leave: () => toggleState(el, 'leaving', true) };
}

/**
 * The column names above the rows, on the same grid as a row.
 * @returns {HTMLElement}
 */
export function GrantrowHead() {
  const cell = (/** @type {string} */ part, /** @type {string} */ key) => h('span', { class: `z-grantrow__${part}`, text: t(key) });
  return h('div', { class: 'z-grantrow', data: { state: 'head' } }, [
    cell('scope', 'grantrow.head.folder'), cell('id', 'grantrow.head.id'), cell('globs', 'grantrow.head.globs'),
    cell('lowers', 'grantrow.head.lowers'), cell('ends', 'grantrow.head.ends'), cell('used', 'grantrow.head.used'), h('span'),
  ]);
}
