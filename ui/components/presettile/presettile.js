import { t } from '../../lib/i18n.js';
import { h, setLocal, toggleState } from '../../lib/dom.js';
import { Pill } from '../pill/index.js';

/** Palette keys the miniature paints with. */
export const MINI_COLORS = Object.freeze({ bg: 1, surface: 1, text: 1, text3: 1, accent: 1, allow: 1, ask: 1, deny: 1, border: 1 });

/**
 * @typedef {object} PresettileProps
 * @property {string} id
 * @property {string} name
 * @property {string} note
 * @property {Readonly<Record<keyof typeof MINI_COLORS, string>>} palette Colours of the preset in the shown mode.
 * @property {boolean} [current]
 * @property {(id: string) => void} onPick
 */

/** @param {string} part @param {string} [tag] */
const bit = (part, tag = 'i') => h(/** @type {'i'} */ (tag), { class: `z-presettile__${part}` });

/**
 * A theme preset as a tile with a miniature of the dashboard in its own colours.
 * @param {PresettileProps} props
 * @returns {HTMLButtonElement}
 */
export function Presettile({ id, name, note, palette, current = false, onPick }) {
  const row = (/** @type {string} */ tone) => h('span', { class: 'z-presettile__row' }, [h('em', { class: 'z-presettile__chip', data: { state: tone } }), bit('line'), bit('dim', 'u')]);
  const mini = h('span', { class: 'z-presettile__mini' }, [
    h('span', { class: 'z-presettile__side' }, [bit('logo'), bit('line'), bit('line'), bit('line')]),
    h('span', { class: 'z-presettile__main' }, [row('allow'), row('ask'), row('deny'), bit('button', 'span')]),
  ]);
  const el = h('button', { class: 'z-presettile', attrs: { type: 'button', role: 'radio', 'aria-checked': String(current) }, on: { click: () => onPick(id) } }, [
    mini,
    h('span', { class: 'z-presettile__name' }, [h('b', { text: name }), current ? Pill({ variant: 'current', text: t('common.current') }) : null]),
    h('span', { class: 'z-presettile__note', text: note }),
  ]);
  setLocal(el, 'pb', palette.bg);
  setLocal(el, 'ps', palette.surface);
  setLocal(el, 'pt', palette.text);
  setLocal(el, 'pt3', palette.text3);
  setLocal(el, 'pa', palette.accent);
  setLocal(el, 'pl', palette.allow);
  setLocal(el, 'pk', palette.ask);
  setLocal(el, 'pd', palette.deny);
  setLocal(el, 'pbd', palette.border);
  toggleState(el, 'current', current);
  return el;
}
