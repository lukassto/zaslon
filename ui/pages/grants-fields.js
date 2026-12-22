/** The three fields of the add sheet: folder, globs and lifetime. Each one paints what the server said about it. */
import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { t } from '../lib/i18n.js';
import { GLOB_SUGGESTIONS, PRESETS, UNITS, globRefusal, scopeRefusal, broadText, whenText } from './grants-text.js';

export const MAX_SECONDS_DEFAULT = 604800;
export const FOREVER = 'forever';
export const CUSTOM = 'custom';

/**
 * @typedef {object} SheetState
 * @property {string} under
 * @property {string[]} globs
 * @property {string} life A preset id, `custom` or `forever`.
 * @property {string} count The number of a custom lifetime.
 * @property {'m' | 'h' | 'd'} unit
 */

/** @param {SheetState} st @returns {number | null} The lifetime in seconds, null for forever and NaN for a custom lifetime that is no number. */
export function secondsOf(st) {
  if (st.life === FOREVER) return null;
  if (st.life === CUSTOM) return /^\d+$/.test(st.count) && Number(st.count) > 0 ? Number(st.count) * UNITS[st.unit] : Number.NaN;
  return PRESETS.find(([id]) => id === st.life)?.[1] ?? 0;
}

/** @param {string} text @param {'note' | 'warn' | 'bad'} tone @returns {HTMLElement} */
export const hint = (text, tone) => ui.Text({ text, tone: tone === 'note' ? 'dim' : tone, as: 'p' });

/**
 * The folder: an input, the answer of the server under it and the folders of earlier grants as chips.
 * @param {{ st: SheetState, suggestions: readonly string[], changed: () => void }} o
 */
export function scopeField({ st, suggestions, changed }) {
  const input = ui.Input({ label: t('grants.sheet.folder'), value: st.under, placeholder: t('grants.sheet.folder_placeholder'), onInput: (v) => { st.under = v; changed(); } });
  const msg = ui.Stack({ gap: 'none', children: [] });
  const chips = ui.Stack({ dir: 'row', gap: 'xs', children: suggestions.map((s) => ui.Quickchip({ label: s, onClick: () => { input.value = s; st.under = s; changed(); } })) });
  return {
    el: ui.Stack({ gap: 'xs', children: [ui.Field({ label: t('grants.sheet.folder'), control: input }), msg, chips] }),
    input,
    /** @param {any} check */
    paint(check) {
      const s = check?.scope;
      const text = !s ? t('grants.sheet.folder_hint') : s.reason ? scopeRefusal(s.reason) : s.wide ? t('grants.sheet.folder_wide', { n: s.projects }) : t('grants.sheet.folder_ok');
      input.toggleAttribute('data-bad', Boolean(s?.reason));
      msg.replaceChildren(hint(text, s?.reason ? 'bad' : s?.wide ? 'warn' : 'note'));
    },
  };
}

/** @param {string[]} globs @param {string} raw @returns {string[]} The globs with one more, trimmed, when it is new. */
const withGlob = (globs, raw) => (raw && !globs.includes(raw) ? [...globs, raw] : globs);

/** @param {any} check @param {boolean} typed Whether any glob is added or being typed. @returns {Node[]} The lines about the list as a whole and the broad warning. */
function issueLines(check, typed) {
  /** @type {Node[]} */
  const lines = [];
  if (check?.globs_issue) lines.push(hint(t(`grants.refused.globs.${check.globs_issue}`), check.globs.length ? 'bad' : 'note'));
  else if (!typed) lines.push(hint(t('grants.sheet.globs_hint'), 'note'));
  if (check?.broad?.length) lines.push(hint(broadText(check.broad), 'warn'));
  return lines;
}

/**
 * The globs: chips of what was added, an input that adds on Return or comma, a refusal for each bad glob and a calm warning for broad ones.
 * @param {{ st: SheetState, changed: () => void }} o
 */
export function globField({ st, changed }) {
  const input = ui.Input({ label: t('grants.sheet.add_glob'), placeholder: t('grants.sheet.glob_placeholder') });
  const chips = ui.Stack({ gap: 'none', children: [] });
  const msg = ui.Stack({ gap: 'none', children: [] });
  const suggest = ui.Stack({ dir: 'row', gap: 'xs', children: [] });
  const take = () => {
    const raw = input.value.replace(/,\s*$/, '').trim();
    if (raw) st.globs = withGlob(st.globs, raw.replace(/^\.\//, ''));
    input.value = '';
    paintChips();
    changed();
  };
  function paintChips() {
    chips.replaceChildren(ui.Globchips({ globs: st.globs, onRemove: (g) => { st.globs = st.globs.filter((x) => x !== g); paintChips(); changed(); }, removeLabel: (g) => t('grants.sheet.remove_glob', { glob: g }) }));
    suggest.replaceChildren(...GLOB_SUGGESTIONS.filter((g) => !st.globs.includes(g)).map((g) => ui.Quickchip({ label: `+ ${g}`, onClick: () => { st.globs = withGlob(st.globs, g); paintChips(); changed(); } })));
  }
  input.addEventListener('input', () => (/,\s*$/.test(input.value) ? take() : changed()));
  input.addEventListener('keydown', (ev) => {
    const e = /** @type {KeyboardEvent} */ (ev);
    if (e.key === 'Enter' && input.value.trim()) { e.preventDefault(); e.stopPropagation(); take(); }
    if (e.key === 'Backspace' && !input.value && st.globs.length) { st.globs = st.globs.slice(0, -1); paintChips(); changed(); }
  });
  paintChips();
  return {
    el: ui.Stack({ gap: 'xs', children: [ui.Text({ text: t('grants.sheet.globs'), tone: 'dim' }), chips, ui.Stack({ dir: 'row', gap: 'none', children: [input] }), msg, suggest, ui.Text({ text: t('grants.sheet.globs_note'), tone: 'dim', as: 'p' })] }),
    input,
    /** The globs as the check sees them: the added ones and the one being typed. @returns {string[]} */
    all: () => withGlob(st.globs, input.value.replace(/,\s*$/, '').trim()),
    /** @param {any} check */
    paint(check) {
      const bad = (check?.globs ?? []).filter((/** @type {any} */ g) => g.reason);
      const lines = bad.map((/** @type {any} */ g) => hint(globRefusal(g.reason, g.glob), 'bad'));
      lines.push(...issueLines(check, st.globs.length > 0 || input.value.trim() !== ''));
      input.toggleAttribute('data-bad', bad.length > 0);
      msg.replaceChildren(...lines);
    },
  };
}

/**
 * The lifetime: presets, a custom number with a unit, and Forever, with one line saying when it ends.
 * @param {{ st: SheetState, limits: { max_seconds: number }, changed: () => void }} o
 */
export function lifeField({ st, limits, changed }) {
  const count = ui.Input({ label: t('grants.sheet.custom'), value: st.count, placeholder: '3', maxLength: 3, onInput: (v) => { st.count = v.trim(); changed(); } });
  const unit = ui.Segmented({ value: st.unit, items: Object.keys(UNITS).map((u) => ({ value: u, label: t(`grants.unit.${u}`) })), onChange: (v) => { st.unit = /** @type {any} */ (v); changed(); } });
  const custom = ui.Stack({ dir: 'row', gap: 'xs', children: [count, unit.el] });
  const choice = ui.Segmented({ value: st.life, items: [...PRESETS.map(([id, s]) => ({ value: id, label: t(`grants.preset.${id}`, { s })})), { value: CUSTOM, label: t('grants.sheet.custom') }, { value: FOREVER, label: t('grants.forever') }], onChange: (v) => { st.life = v; changed(); } });
  const msg = ui.Stack({ gap: 'none', children: [] });
  return {
    el: ui.Stack({ gap: 'xs', children: [ui.Text({ text: t('grants.sheet.lifetime'), tone: 'dim' }), choice.el, custom, msg] }),
    /** @param {any} check */
    paint(check) {
      custom.hidden = st.life !== CUSTOM;
      msg.replaceChildren(lifeHint(st, check, limits.max_seconds));
    },
  };
}

/** @param {SheetState} st @param {any} check @param {number} max @returns {Node} The one line under the lifetime. */
function lifeHint(st, check, max) {
  if (st.life === FOREVER) return hint(t('grants.sheet.forever_hint'), 'warn');
  const s = /** @type {number} */ (secondsOf(st));
  if (Number.isNaN(s)) return hint(t('grants.sheet.custom_number'), 'bad');
  if (s > max || check?.lifetime_reason === 'too_long') return hint(t('grants.sheet.too_long'), 'bad');
  if (check?.lifetime_reason === 'too_short') return hint(t('grants.sheet.too_short'), 'bad');
  return hint(t('grants.sheet.ends', { default: st.life === '2h' ? 'yes' : 'no', when: whenText(clock().now() + s * 1000, clock().now()) }), 'note');
}
