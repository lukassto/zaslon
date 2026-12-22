import { h } from '../../lib/dom.js';
import { Icon } from '../icon/index.js';

/**
 * @typedef {object} GlobchipsProps
 * @property {readonly string[]} globs The path globs, in monospace.
 * @property {(glob: string) => void} [onRemove] Gives each chip a cross that removes it. Without it the chips are read only.
 * @property {(glob: string) => string} [removeLabel] Accessible name of the cross of one chip.
 */

/**
 * A row of path globs as small pills. In the add sheet each one can be taken out again, in the review they only show.
 * @param {GlobchipsProps} props
 * @returns {HTMLElement}
 */
export function Globchips({ globs, onRemove, removeLabel = (g) => g }) {
  const chip = (/** @type {string} */ glob) => h('span', { class: 'z-globchips__chip', data: { state: onRemove ? 'removable' : undefined } }, [
    h('span', { text: glob }),
    onRemove ? h('button', { class: 'z-globchips__remove', attrs: { type: 'button', 'aria-label': removeLabel(glob) }, on: { click: () => onRemove(glob) } }, Icon({ name: 'close' })) : null,
  ]);
  return h('div', { class: 'z-globchips' }, globs.map(chip));
}
