import { ui } from '../index.js';

/**
 * @typedef {object} Row
 * @property {string} key
 * @property {string} label
 * @property {string} [hint]
 * @property {'select' | 'number' | 'segmented' | 'static'} type
 * @property {readonly (string | { value: string, label: string })[]} [options] A string is its own label.
 * @property {string} [text] Shown by a `static` row.
 *
 * @typedef {{ title: string, note?: string, rows: readonly Row[] }} Sectiondef
 */

/** @param {Row} row @param {Record<string, string>} values @param {(key: string, v: string) => void} set */
function controlOf(row, values, set) {
  const onInput = (/** @type {string} */ v) => set(row.key, v);
  if (row.type === 'static') return ui.FormStatic(row.text ?? '');
  if (row.type === 'segmented') return ui.Segmented({ value: values[row.key], items: (row.options ?? []).map((o) => (typeof o === 'string' ? { value: o, label: o } : o)), onChange: onInput }).el;
  if (row.type === 'select') return ui.Input({ kind: 'select', label: row.label, options: row.options, value: values[row.key], onInput });
  return ui.Input({ label: row.label, value: values[row.key], onInput });
}

/**
 * A settings tab: rows grouped in sections, the changed ones counted by a save bar that slides in only then.
 * @param {{ sections: readonly Sectiondef[], values: Record<string, string>, save: (changes: Record<string, { from: string, to: string }>) => Promise<boolean>, onChange?: (values: Record<string, string>) => void }} props
 */
export function formTab({ sections, values, save, onChange }) {
  let base = { ...values };
  const now = { ...values };
  const changes = () => Object.fromEntries(Object.keys(now).filter((k) => now[k] !== base[k]).map((k) => [k, { from: base[k], to: now[k] }]));
  const bar = ui.Savebar({
    onDiscard: () => rebuild(base),
    onSave: async () => {
      if (await save(changes())) {
        base = { ...now };
        bar.setCount(0);
      }
    },
  });
  const host = ui.Stack({ children: [] });
  /** @param {string} key @param {string} v */
  const set = (key, v) => {
    now[key] = v;
    bar.setCount(Object.keys(changes()).length);
    onChange?.(now);
  };
  /** @param {Record<string, string>} to */
  function rebuild(to) {
    Object.assign(now, to);
    host.replaceChildren(ui.Form(sections.map((s) => ui.FormSection({ title: s.title, rows: [...(s.note ? [ui.Text({ text: s.note, tone: 'note', as: 'p' })] : []), ...s.rows.map((r) => ui.FormRow({ label: r.label, hint: r.hint, narrow: r.type === 'number', control: controlOf(r, now, set) }))] }))));
    bar.setCount(Object.keys(changes()).length);
    onChange?.(now);
  }
  rebuild(values);
  return { el: ui.Stack({ gap: 'lg', children: [host, bar.el] }), changes, rebase: (/** @type {Record<string, string>} */ v) => { base = { ...v }; rebuild(v); } };
}
