import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { newRelease } from './approvals-release.js';
import { formatAgo, formatHm } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { approvalTitle } from '../api/contract.js';
import { Loaded, messageOf } from './kit.js';
import { syncParams } from '../lib/urlstate.js';
import { needsTab, waiting } from './approvals-needs.js';
import { trustedTab } from './approvals-trusted.js';

/** Tab ids in order; the label is `approvals.tab.<id>`. */
export const TABS = Object.freeze(['needs', 'releases', 'typed', 'trusted', 'history']);

const UNDO_MS = 10000;
const EMPTY_CLI = Object.freeze({ release: 'zaslon allow --dir ~/work/app --for 4h', typed: 'zaslon allow --rule git.push-force --for 24h' });
const HOUR_MS = 3600000;

/** @param {any} a @returns {string} How long it runs, in hours or minutes. */
function span(a) {
  const ms = Date.parse(a.expires) - Date.parse(a.created);
  return ms >= HOUR_MS ? t('approvals.span.hours', { n: Math.round(ms / HOUR_MS) }) : t('approvals.span.minutes', { n: Math.round(ms / 60000) });
}

/** @param {any} a @returns {string} What the approval covers, in a few words. */
function coverOf(a) {
  if (a.release) return [a.release.scope === 'dir' ? t('approvals.scope.directory') : a.release.scope, span(a), t('approvals.subagents', { on: a.release.subagents ? 'on' : 'off' })].join(', ');
  if (a.kind === 'learned') return t('approvals.learned_from', { n: a.evidence?.runs ?? 0, project: a.project || t('approvals.all_projects') });
  return [`${a.scope.kind} ${a.scope.value}`.trim(), a.project ? t('approvals.project', { project: a.project }) : ''].filter(Boolean).join(', ');
}

/** @param {any} a @returns {string} The line under an approval: id, what it covers, who made it and what it did. */
const subOf = (a) => [a.id, coverOf(a), a.by ? t('approvals.by', { by: a.by }) : '', t('approvals.lowered', { n: a.lowered ?? 0 })].filter(Boolean).join(' · ');

/**
 * @typedef {object} SectionOptions
 * @property {string} title
 * @property {string} hint
 * @property {any[]} items
 * @property {string} cli What to type when the section is empty.
 * @property {Node} [action]
 * @property {(a: any) => Node} rowOf
 * @property {(text: string) => void} copy
 */

/** @param {SectionOptions} o */
function sectionOf({ title, hint, items, cli, action, rowOf, copy }) {
  return ui.Stack({ gap: 'sm', children: [
    ui.Heading({ text: title, variant: 'section', hint, action }),
    items.length ? ui.Stack({ gap: 'xs', children: items.map(rowOf) }) : ui.Empty({ text: t('approvals.none_active'), action: ui.Cli({ text: cli, onCopy: copy }) }),
  ] });
}

/** @param {any[]} gone Approvals that ended, newest first. */
function historyOf(gone) {
  const row = (/** @type {any} */ h) => ui.Historyrow({ state: h.state, title: h.title, sub: t(h.by ? 'approvals.history_sub_by' : 'approvals.history_sub', { id: h.id, lowered: h.lowered, by: h.by, ago: formatAgo(Date.parse(h.ended), clock().now()) }) });
  return ui.Stack({ gap: 'sm', children: [
    ui.Heading({ text: t('approvals.history.title'), variant: 'section', hint: t('approvals.history.hint') }),
    gone.length ? ui.Stack({ gap: 'xs', children: gone.map(row) }) : ui.Empty({ text: t('approvals.history.empty') }),
  ] });
}

/**
 * The rows of running approvals and their revoke with undo.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {() => Promise<void>} reload
 */
function approvalRows(ctx, reload) {
  /** @type {{ destroy: () => void }[]} */
  const rows = [];
  /** @type {Map<string, { timer: unknown, run: () => Promise<void> }>} */
  const pending = new Map();
  async function sendRevoke(/** @type {string} */ id) {
    pending.delete(id);
    try {
      await ctx.admin.revoke(id);
      ctx.onWrite?.();
    } catch (e) {
      ctx.toast(t('approvals.revoke_failed', { message: messageOf(e) }), { kind: 'warn' });
    }
    await reload();
  }
  function revoke(/** @type {any} */ a, /** @type {{ leave: () => void }} */ row) {
    if (!ctx.guard.quick()) return;
    row.leave();
    const run = () => sendRevoke(a.id);
    const timer = clock().setTimeout(run, UNDO_MS);
    pending.set(a.id, { timer, run });
    ctx.toast(t('approvals.revoked', { id: a.id }), { kind: 'info', life: UNDO_MS, undo: () => {
      clock().clearTimeout(timer);
      pending.delete(a.id);
      reload();
      ctx.toast(t('approvals.restored'), { kind: 'ok' });
    } });
  }
  const rowOf = (/** @type {any} */ a) => {
    const row = ui.Approvalrow({ id: a.id, title: approvalTitle(a), sub: subOf(a), createdAt: Date.parse(a.created), expiresAt: Date.parse(a.expires), until: formatHm(Date.parse(a.expires)), onRevoke: () => revoke(a, row), onExpired: () => reload() });
    rows.push(row);
    return row.el;
  };
  return {
    rowOf,
    isPending: (/** @type {string} */ id) => pending.has(id),
    /** Stops the rings of the rows that are shown. */
    reset: () => { for (const r of rows.splice(0)) r.destroy(); },
    /** Stops the rings and sends the revokes that were waiting for their undo window. */
    destroy() {
      for (const r of rows) r.destroy();
      for (const { timer, run } of pending.values()) {
        clock().clearTimeout(timer);
        run();
      }
    },
  };
}

/** @param {Record<string, string>} params @param {number} waitingCount @returns {string} The tab to open: the one in the address, else the one a link names, else Needs you when something waits. */
function firstTab(params, waitingCount) {
  if (TABS.includes(params.tab)) return params.tab;
  if (params.mode === 'typed') return 'typed';
  if (params.release || params.suggest) return 'releases';
  return waitingCount ? 'needs' : 'releases';
}

/**
 * Asks and approvals as tabs: Needs you, Releases, Typed approvals, Trusted hosts and History. The tab is in the
 * route (`?tab=`). Releases and typed approvals show countdown rings and revoke with undo.
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  /** @type {{ el: HTMLElement, destroy: () => void } | null} */
  let trusted = null;
  /** @type {string | null} */
  let tab = null;
  let reload = async () => {};
  const approvals = approvalRows(ctx, () => reload());
  const section = (/** @type {Omit<SectionOptions, 'rowOf' | 'copy'>} */ o) => sectionOf({ ...o, rowOf: approvals.rowOf, copy: ctx.copy });

  const live = Loaded(async () => ({ data: await ctx.admin.approvals(true), taint: await ctx.admin.taintedSessions() }), ({ data: { items, history }, taint }) => {
    approvals.reset();
    trusted?.destroy();
    trusted = null;
    const active = items.filter((/** @type {any} */ a) => a.in_force && !approvals.isPending(a.id)).sort((/** @type {any} */ a, /** @type {any} */ b) => Date.parse(a.expires) - Date.parse(b.expires));
    const asking = waiting(taint);
    const newReleaseButton = ui.Button({ label: t('approvals.new_release'), variant: 'primary', size: 'sm', write: true, onClick: () => newRelease(ctx, live.reload) });
    /** @type {Record<string, () => Node>} */
    const panes = {
      needs: () => needsTab(ctx, asking, live.reload),
      releases: () => section({ title: t('approvals.releases.title'), hint: t('approvals.releases.hint'), items: active.filter((/** @type {any} */ a) => a.kind === 'release'), cli: EMPTY_CLI.release, action: newReleaseButton }),
      typed: () => section({ title: t('approvals.typed.title'), hint: t('approvals.typed.hint'), items: active.filter((/** @type {any} */ a) => a.kind !== 'release'), cli: EMPTY_CLI.typed }),
      trusted: () => (trusted = trustedTab(ctx)).el,
      history: () => historyOf(history.filter((/** @type {any} */ h) => !approvals.isPending(h.id))),
    };
    tab ??= firstTab(ctx.params, asking.length);
    const host = ui.Stack({ children: [] });
    const open = (/** @type {string} */ id) => {
      if (id !== 'trusted') trusted?.destroy();
      tab = id;
      syncParams('approvals', { tab: id });
      host.replaceChildren(panes[id]());
    };
    const tabs = ui.Tabs({ items: TABS.map((id) => ({ id, label: t(`approvals.tab.${id}`), badge: id === 'needs' ? asking.length : undefined })), value: tab, onChange: open });
    host.replaceChildren(panes[tab]());
    return ui.Stack({ gap: 'lg', children: [ui.Stack({ dir: 'row', gap: 'sm', children: [tabs.el] }), host] });
  });
  reload = live.reload;

  return {
    el: live.el,
    destroy() {
      approvals.destroy();
      trusted?.destroy();
    },
  };
}
