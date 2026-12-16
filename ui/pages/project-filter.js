/** The project choice of the Sessions and Search pages: one select with every project the audit knows, "All projects" first. */
import { ui } from '../index.js';
import { h } from '../lib/dom.js';
import { homePath } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { RANGES } from './activity-model.js';

/** How far back the choices reach: the longest range of the Activity page, so the list matches what that page counts. */
const REACH_MS = Math.max(...RANGES.map((r) => r.value));

/** @param {string} value @returns {{ value: string, label: string }} */
const optionOf = (value) => ({ value, label: value ? homePath(value) : t('project.all') });

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ value: string, onChange: (project: string) => void }} props `value` is the project the address names, '' for all.
 * @returns {{ el: HTMLSelectElement }} The select. Its choices arrive after the first paint; a project from the address is there from the start.
 */
export function createProjectFilter(ctx, { value, onChange }) {
  const initial = value ? [optionOf(''), optionOf(value)] : [optionOf('')];
  const el = /** @type {HTMLSelectElement} */ (ui.Input({ kind: 'select', size: 'sm', label: t('project.label'), options: initial, value, onInput: (v) => onChange(v) }));
  void ctx.api.audit({ rangeMs: REACH_MS, limit: 1 }).then((r) => {
    const known = Object.keys(r.facets.project ?? {}).filter(Boolean);
    const all = value && !known.includes(value) ? [value, ...known] : known;
    const current = el.value;
    el.replaceChildren(...[optionOf(''), ...all.map(optionOf)].map((o) => h('option', { text: o.label, attrs: { value: o.value, selected: o.value === current } })));
    el.value = current;
  }, () => {});
  return { el };
}
