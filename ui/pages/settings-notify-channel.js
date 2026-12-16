/** One channel of the notification settings: the fields its type takes, its credential references, its state and its actions. */
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { clock } from '../lib/clock.js';
import { formatAgo } from '../lib/format.js';
import { CRED_FIELDS, TEXT_FIELDS } from './settings-notify-model.js';

const CRED_KINDS = Object.freeze(['none', 'keychain', 'file']);

/** @param {any} state @returns {string} What the guard knows about the last send, in words. */
export function statusText(state) {
  if (state?.paused) return t('settings.notify.status.paused', { reason: t(`settings.notify.reason.${state.last.reason || 'transient'}`) });
  if (!state?.last.at) return t('settings.notify.status.never');
  const ago = formatAgo(Date.parse(state.last.at), clock().now());
  return state.last.ok ? t('settings.notify.status.ok', { ago }) : t('settings.notify.status.failed', { ago, reason: t(`settings.notify.reason.${state.last.reason || 'transient'}`) });
}

/**
 * @param {{ c: any, spec: { required: readonly string[], optional: readonly string[] }, service: string, touch: () => void }} p
 * @returns {HTMLElement[]} The rows for the fields of the channel's type.
 */
export function fieldRows({ c, spec, service, touch }) {
  const takes = (/** @type {string} */ f) => spec.required.includes(f) || spec.optional.includes(f);
  const row = (/** @type {string} */ f, /** @type {Node} */ control) => ui.FormRow({ label: t(`settings.notify.field.${f}.label`), hint: t(`settings.notify.field.${f}.hint`, { service }), control });
  const rows = [];
  for (const f of TEXT_FIELDS.filter(takes)) rows.push(row(f, ui.Input({ label: t(`settings.notify.field.${f}.label`), value: c[f], placeholder: t(`settings.notify.field.${f}.example`), onInput: (v) => { c[f] = v.trim(); touch(); } })));
  for (const f of CRED_FIELDS.filter(takes)) rows.push(row(f, credControl(c[f], touch)));
  if (takes('allow_http')) rows.push(row('allow_http', plainSwitch(t('settings.notify.field.allow_http.label'), c.allow_http, (on) => { c.allow_http = on; touch(); })));
  return rows;
}

/** @param {string} label @param {boolean} checked @param {(on: boolean) => void} onChange */
export const plainSwitch = (label, checked, onChange) => ui.Switch({ label, checked, onChange }).el;

/** @param {{ kind: string, ref: string }} cred @param {() => void} touch A reference only: the page never takes a secret value. */
function credControl(cred, touch) {
  const kinds = CRED_KINDS.map((k) => ({ value: k, label: t(`settings.notify.cred.${k}`) }));
  const ref = ui.Input({ label: t('settings.notify.cred.ref'), value: cred.ref, placeholder: t(`settings.notify.cred.example.${cred.kind}`), onInput: (v) => { cred.ref = v.trim(); touch(); } });
  const pick = ui.Input({ kind: 'select', label: t('settings.notify.cred.kind'), options: kinds, value: cred.kind, onInput: (v) => {
    cred.kind = v;
    if (v === 'none') cred.ref = '';
    ref.hidden = v === 'none';
    ref.setAttribute('placeholder', t(`settings.notify.cred.example.${v}`));
    touch();
  } });
  ref.hidden = cred.kind === 'none';
  return ui.Stack({ dir: 'row', gap: 'sm', children: [pick, ref] });
}
