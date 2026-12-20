/** The sections of the Notifications tab. Each takes the state of the tab: the data of the server, the draft and what the tab does after a change. */
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { note } from './kit.js';
import { digestRows, fieldRows, plainSwitch, statusText } from './settings-notify-channel.js';
import { channelOf, newChannel, removeChannel, restoreChannel } from './settings-notify-model.js';

const WAITS = Object.freeze([0, 30, 60, 120, 300, 600, 1800, 3600]);
const LEADS = Object.freeze([60, 300, 600, 1800, 3600, 86400]);
const WINDOWS = Object.freeze([0, 60, 300, 600, 1800, 3600]);
const PERS = Object.freeze([600, 3600, 86400]);
const DEFAULT_QUIET = Object.freeze({ from: '22:00', to: '07:00' });

/**
 * The state the sections work on.
 * @typedef {object} NotifyState
 * @property {import('../app/context.js').AppContext} ctx
 * @property {any} data What the server answered last.
 * @property {any} base The draft as it was saved.
 * @property {any} draft What the page edits.
 * @property {(() => void)[]} refreshers Run after every edit, to keep derived texts and buttons current.
 * @property {HTMLElement} pending The line that says why the draft is not saved yet.
 * @property {() => void} touch Tells the page an edit happened, so it saves after a pause.
 * @property {() => void} build Builds the sections again after a change of structure.
 * @property {Set<string>} open Names of the channels that are off and that the person opened, so a rebuild keeps them open.
 * @property {(name: string, digest?: boolean) => Promise<void>} sendTest A test message, or the digest of this moment when `digest` is set.
 */

/** @param {number} seconds @returns {string} */
function span(seconds) {
  if (seconds === 0) return t('settings.notify.span.none');
  if (seconds % 86400 === 0) return t('settings.notify.span.days', { n: seconds / 86400 });
  if (seconds % 3600 === 0) return t('settings.notify.span.hours', { n: seconds / 3600 });
  if (seconds % 60 === 0) return t('settings.notify.span.minutes', { n: seconds / 60 });
  return t('settings.notify.span.seconds', { n: seconds });
}

/** @param {readonly number[]} steps @param {number} current @returns {{ value: string, label: string }[]} The steps, plus the value of the file when it is none of them. */
const spans = (steps, current) => [...new Set([...steps, current])].sort((a, b) => a - b).map((n) => ({ value: String(n), label: span(n) }));

/** @param {number} seconds @returns {string} The delay as the end of a sentence, "Send after 1 minute". It has its own texts because Russian needs another case after "after" than the plain span. */
function waitText(seconds) {
  if (seconds === 0) return t('settings.notify.min_wait.now');
  if (seconds % 86400 === 0) return t('settings.notify.min_wait.after_days', { n: seconds / 86400 });
  if (seconds % 3600 === 0) return t('settings.notify.min_wait.after_hours', { n: seconds / 3600 });
  if (seconds % 60 === 0) return t('settings.notify.min_wait.after_minutes', { n: seconds / 60 });
  return t('settings.notify.min_wait.after_seconds', { n: seconds });
}

/** @param {string} label @param {string} hint @param {Node} control */
const row = (label, hint, control) => ui.FormRow({ label, hint: hint || undefined, control });

/** Undo stays on the toast as long as the other toasts that can be undone. */
const UNDO_MS = 10000;

/**
 * Takes a channel out of the draft after the Enable-changes check, with an Undo. The file changes only when the person saves, and that asks again.
 * @param {NotifyState} st @param {string} name
 */
function remove(st, name) {
  const { ctx, draft, build, touch } = st;
  if (!ctx.guard.quick()) return;
  const removed = removeChannel(draft, name);
  if (!removed) return;
  build();
  touch();
  ctx.toast(t('settings.notify.removed', { name }), { kind: 'info', life: UNDO_MS, undo: () => { restoreChannel(draft, removed); build(); touch(); } });
}

/**
 * The channels that are on get a full section. The ones that are off and not opened share one section of compact rows, so the page stays short.
 * @param {NotifyState} st
 * @returns {HTMLElement[]}
 */
export function channelSections(st) {
  // A channel with unsaved edits stays open, so a rebuild never hides what the person is changing.
  const folded = st.draft.channels.filter((/** @type {any} */ c) => !c.enabled && !st.open.has(c.name) && JSON.stringify(channelOf(st.base, c.name)) === JSON.stringify(c));
  const full = st.draft.channels.filter((/** @type {any} */ c) => !folded.includes(c));
  return [...full.map((/** @type {any} */ c) => channelSection(st, c)), ...(folded.length ? [foldedSection(st, folded)] : [])];
}

/** @param {NotifyState} st @param {any[]} channels */
function foldedSection(st, channels) {
  const rows = channels.map((c) => ui.FormRow({
    label: `${c.name} \u00b7 ${t(`settings.notify.type.${c.type}`)}`,
    hint: statusText(st.data.state.find((/** @type {any} */ x) => x.name === c.name)),
    control: ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Tag(t('settings.notify.state.off')), ui.Button({ label: t('settings.notify.show_settings'), size: 'sm', onClick: () => { st.open.add(c.name); st.build(); } })] }),
  }));
  return ui.FormSection({ sub: true, title: t('settings.notify.off.title'), rows });
}

/** @param {NotifyState} st @param {any} c */
export function channelSection(st, c) {
  const { data, base, touch, refreshers, sendTest } = st;
  const spec = data.types.find((/** @type {any} */ x) => x.type === c.type);
  const saved = channelOf(base, c.name);
  const state = data.state.find((/** @type {any} */ s) => s.name === c.name);
  const status = ui.FormStatic('');
  const test = ui.Button({ label: t('settings.notify.test.button'), size: 'sm', write: true, onClick: () => void sendTest(c.name) });
  const digest = ui.Button({ label: t('settings.notify.digest.send'), size: 'sm', write: true, onClick: () => void sendTest(c.name, true) });
  const hint = note('');
  // A test goes through the saved file, so it needs the channel saved, unchanged and on.
  const sync = () => {
    const ready = Boolean(saved) && saved.enabled && JSON.stringify(saved) === JSON.stringify(c);
    test.disabled = !ready;
    digest.disabled = !ready;
    hint.textContent = ready ? '' : t(saved ? 'settings.notify.test.save_first' : 'settings.notify.test.new');
    status.textContent = saved ? statusText(state) : t('settings.notify.status.unsaved');
  };
  refreshers.push(sync);
  sync();
  const on = plainSwitch(t('settings.notify.enabled.label', { name: c.name }), c.enabled, (v) => { c.enabled = v; touch(); });
  return ui.FormSection({ sub: true, title: `${c.name} · ${t(`settings.notify.type.${c.type}`)}`, rows: [
    row(t('settings.notify.enabled.row'), t('settings.notify.enabled.hint'), on),
    ...fieldRows({ c, spec, service: data.keychain_service, touch }),
    ...digestRows({ c, weekdays: data.weekdays, touch }),
    row(t('settings.notify.status.row'), '', status),
    ui.Stack({ dir: 'row', gap: 'sm', children: [test, digest, ui.Button({ label: t('settings.notify.remove'), size: 'sm', write: true, onClick: () => remove(st, c.name) }), hint] }),
  ] });
}

/** @param {NotifyState} st */
export function addSection(st) {
  const { data, draft, ctx, touch, build } = st;
  let name = '';
  let type = data.types[0].type;
  const nameIn = ui.Input({ label: t('settings.notify.add.name'), placeholder: t('settings.notify.add.example'), maxLength: 64, onInput: (v) => { name = v.trim(); } });
  const typeIn = ui.Input({ kind: 'select', label: t('settings.notify.add.type'), options: data.types.map((/** @type {any} */ x) => ({ value: x.type, label: t(`settings.notify.type.${x.type}`) })), value: type, onInput: (v) => { type = v; } });
  const add = () => {
    if (!ctx.guard.quick()) return;
    if (!/^[A-Za-z0-9._-]{1,64}$/.test(name) || channelOf(draft, name)) return ctx.toast(t('settings.notify.add.bad_name'), { kind: 'warn' });
    draft.channels.push(newChannel(name, type));
    st.open.add(name);
    build();
    touch();
  };
  return ui.FormSection({ sub: true, title: t('settings.notify.add.title'), rows: [row(t('settings.notify.add.name'), t('settings.notify.add.hint'), nameIn), row(t('settings.notify.add.type'), '', typeIn), ui.Button({ label: t('settings.notify.add.button'), size: 'sm', write: true, onClick: add })] });
}

/** @param {NotifyState} st */
export function routingSection(st) {
  const { data, draft, touch } = st;
  const rows = draft.routes.map((/** @type {any} */ r) => {
    const picks = draft.channels.length ? draft.channels.map((/** @type {any} */ c) => ui.Check({ label: c.name, checked: r.to.includes(c.name), onChange: (on) => { r.to = on ? [...r.to, c.name] : r.to.filter((/** @type {string} */ n) => n !== c.name); touch(); } })) : [note(t('settings.notify.routes.no_channel'))];
    /** @type {Node[]} */ const controls = [ui.Stack({ dir: 'row', gap: 'md', children: picks })];
    if (r.kind === 'ask_waiting') controls.push(ui.Input({ kind: 'select', label: t('settings.notify.min_wait.label'), options: spans(WAITS, r.min_wait_seconds).map((o) => ({ value: o.value, label: waitText(Number(o.value)) })), value: String(r.min_wait_seconds), onInput: (v) => { r.min_wait_seconds = Number(v); touch(); } }));
    if (r.kind === 'release_expiring') controls.push(ui.Input({ kind: 'select', label: t('settings.notify.lead.label'), options: spans(LEADS, r.lead_seconds || data.bounds.lead_seconds.min), value: String(r.lead_seconds || 600), onInput: (v) => { r.lead_seconds = Number(v); touch(); } }));
    return row(t(`settings.notify.kind.${r.kind}.label`), t(`settings.notify.kind.${r.kind}.hint`) + (r.kind === 'ask_waiting' ? ` ${t('settings.notify.min_wait.hint')}` : ''), ui.Stack({ gap: 'sm', children: controls }));
  });
  return ui.FormSection({ sub: true, title: t('settings.notify.routes.title'), rows: [note(t('settings.notify.routes.note')), ...rows] });
}

/** @param {NotifyState} st */
export function quietSection(st) {
  const { data, draft, touch } = st;
  const q = draft.quiet;
  const time = (/** @type {'from' | 'to'} */ k) => ui.Input({ label: t(`settings.notify.quiet.${k}`), value: q[k], placeholder: DEFAULT_QUIET[k], maxLength: 5, onInput: (v) => { q[k] = v.trim(); touch(); } });
  const detail = ui.Stack({ gap: 'sm', children: [
    ui.Stack({ dir: 'row', gap: 'sm', children: [time('from'), time('to')] }),
    ui.Stack({ dir: 'row', gap: 'md', children: data.kinds.map((/** @type {string} */ k) => ui.Check({ label: t(`settings.notify.kind.${k}.label`), checked: q.allow.includes(k), onChange: (on) => { q.allow = on ? [...q.allow, k] : q.allow.filter((/** @type {string} */ x) => x !== k); touch(); } })) }),
    note(t('settings.notify.quiet.allow_hint')),
  ] });
  detail.hidden = !q.enabled;
  const sw = plainSwitch(t('settings.notify.quiet.switch'), q.enabled, (on) => {
    q.enabled = on;
    if (on && !q.from) Object.assign(q, DEFAULT_QUIET);
    detail.hidden = !on;
    touch();
  });
  return ui.FormSection({ sub: true, title: t('settings.notify.quiet.title'), rows: [row(t('settings.notify.quiet.row'), t('settings.notify.quiet.hint'), sw), detail] });
}

/** @param {NotifyState} st */
export function limitsSection(st) {
  const { draft, touch } = st;
  const r = draft.rate_limit;
  const max = ui.Input({ label: t('settings.notify.limit.max'), value: String(r.max), onInput: (v) => { r.max = Number(v) || 0; touch(); } });
  const per = ui.Input({ kind: 'select', label: t('settings.notify.limit.per'), options: spans(PERS, r.per_seconds).map((o) => ({ value: o.value, label: t('settings.notify.limit.per_label', { span: o.label }) })), value: String(r.per_seconds), onInput: (v) => { r.per_seconds = Number(v); touch(); } });
  const win = ui.Input({ kind: 'select', label: t('settings.notify.dedupe.label'), options: spans(WINDOWS, draft.dedupe_seconds), value: String(draft.dedupe_seconds), onInput: (v) => { draft.dedupe_seconds = Number(v); touch(); } });
  return ui.FormSection({ sub: true, title: t('settings.notify.limit.title'), rows: [
    row(t('settings.notify.limit.row'), t('settings.notify.limit.hint'), ui.Stack({ dir: 'row', gap: 'sm', children: [max, per] })),
    row(t('settings.notify.dedupe.row'), t('settings.notify.dedupe.hint'), win),
  ] });
}

