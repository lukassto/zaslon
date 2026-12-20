import { ui } from '../index.js';
import { createAutosave } from '../lib/autosave.js';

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
 * A settings form: rows grouped in sections, saved by itself a moment after the last edit. A save that the person
 * declines (or that fails) puts the controls back to what is stored, so the page never shows a value that is not saved.
 * @param {{ sections: readonly Sectiondef[], values: Record<string, string>, save: (changes: Record<string, { from: string, to: string }>) => Promise<boolean>, onChange?: (values: Record<string, string>) => void }} props
 */
export function formTab({ sections, values, save, onChange }) {
  let base = { ...values };
  const now = { ...values };
  const changes = () => Object.fromEntries(Object.keys(now).filter((k) => now[k] !== base[k]).map((k) => [k, { from: base[k], to: now[k] }]));
  const auto = createAutosave(async () => {
    const pending = changes();
    if (!Object.keys(pending).length) return;
    if (await save(pending)) base = { ...now };
    else rebuild(base);
  });
  const host = ui.Stack({ children: [] });
  /** @param {string} key @param {string} v */
  const set = (key, v) => {
    now[key] = v;
    auto.schedule();
    onChange?.(now);
  };
  /** @param {Record<string, string>} to */
  function rebuild(to) {
    Object.assign(now, to);
    host.replaceChildren(ui.Form(sections.map((s) => ui.FormSection({ title: s.title, rows: [...(s.note ? [ui.Text({ text: s.note, tone: 'note', as: 'p' })] : []), ...s.rows.map((r) => ui.FormRow({ label: r.label, hint: r.hint, narrow: r.type === 'number', control: controlOf(r, now, set) }))] }))));
    onChange?.(now);
  }
  rebuild(values);
  // Leaving the tab with an edit that has not been saved yet saves it: nothing typed is lost.
  return { el: host, changes, flush: auto.flush, destroy: () => void auto.flush(), rebase: (/** @type {Record<string, string>} */ v) => { base = { ...v }; rebuild(v); } };
}
