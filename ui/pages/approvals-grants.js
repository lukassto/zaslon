/** The Grants tab of Asks: scoped grants of the owner, the sheet that adds one, extend, and revoke with undo. */
import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { t } from '../lib/i18n.js';
import { Loaded, messageOf } from './kit.js';
import { addGrant } from './grants-add.js';
import { extendGrant } from './grants-extend.js';
import { expiredGroup, listOf, sortGrants } from './grants-list.js';
import { commandOf, lifetimeText } from './grants-text.js';

const LEAVE_MS = 200;
const UNDO_MS = 10000;
const HIGHLIGHT_MS = 4000;
const EXAMPLES = Object.freeze(['AGENTS.md', '.husky/*']);

/**
 * Revokes that wait for their undo window: the row goes at once and the write follows later.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {(id: string) => Promise<void>} send Writes one revoke.
 * @param {() => void} reload
 */
function removals(ctx, send, reload) {
  /** @type {Map<string, { timer: unknown, run: () => Promise<void> }>} */
  const pending = new Map();
  return {
    pending,
    /** @param {any} g @param {{ leave: () => void }} row */
    later(g, row) {
      if (!ctx.guard.quick()) return;
      row.leave();
      // The row fades first, then the list closes the gap it left.
      clock().setTimeout(() => { if (pending.has(g.id)) reload(); }, LEAVE_MS);
      const run = () => {
        pending.delete(g.id);
        return send(g.id);
      };
      const timer = clock().setTimeout(run, UNDO_MS);
      pending.set(g.id, { timer, run });
      ctx.toast(t('grants.toast.revoked', { folder: g.scope, globs: g.globs.join(', ') }), { kind: 'info', life: UNDO_MS, undo: () => {
        clock().clearTimeout(timer);
        pending.delete(g.id);
        reload();
        ctx.toast(t('grants.toast.restored', { folder: g.scope }), { kind: 'ok' });
      } });
    },
    /** Sends what still waits, for a tab that is left. */
    flush() {
      for (const { timer, run } of pending.values()) {
        clock().clearTimeout(timer);
        void run();
      }
    },
  };
}

/**
 * @param {any[]} all The grants that are shown.
 * @param {{ removal: ReturnType<typeof removals>, extend: (g: any) => Promise<void>, copy: (text: string) => void, add: (start: Record<string, any>) => Promise<void> }} on
 * @returns {(id: string, action: string, row: { leave: () => void }) => void} The handler of the row menu.
 */
const picker = (all, on) => (id, action, row) => {
  const g = all.find((x) => x.id === id);
  if (!g) return;
  if (action === 'revoke') on.removal.later(g, row);
  else if (action === 'extend') void on.extend(g);
  else if (action === 'again') void on.add({ under: g.scope, globs: g.globs, fresh: true });
  else if (action === 'command') on.copy(commandOf(g));
  else if (action === 'copy_id') on.copy(g.id);
};

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {{ el: HTMLElement, add: () => Promise<void>, destroy: () => void }} `add` opens the add sheet, for the page header's primary action.
 */
export function grantsTab(ctx) {
  let fresh = '';
  /** @type {unknown} */
  let freshTimer = null;
  let expiredOpen = false;
  let reload = async () => {};
  /** @type {{ suggest_scopes: string[], limits: { max_seconds: number } }} */
  let meta = { suggest_scopes: [], limits: { max_seconds: 604800 } };

  const removal = removals(ctx, async (id) => {
    try {
      await ctx.admin.revokeGrant(id);
      ctx.onWrite?.();
    } catch (e) {
      ctx.toast(t('grants.toast.revoke_failed', { message: messageOf(e) }), { kind: 'warn' });
    }
    await reload();
  }, () => reload());

  /** @param {Record<string, unknown>} [start] */
  async function add(start = {}) {
    const made = await addGrant(ctx, { suggestions: meta.suggest_scopes, limits: meta.limits, ...start });
    if (!made) return;
    fresh = made.id;
    clock().clearTimeout(freshTimer);
    freshTimer = clock().setTimeout(() => { fresh = ''; void reload(); }, HIGHLIGHT_MS);
    await reload();
    ctx.toast(t('grants.toast.created', { folder: made.scope }), { kind: 'ok' });
  }

  /** @param {any} g */
  async function extend(g) {
    const done = await extendGrant(ctx, g, meta.limits.max_seconds);
    if (!done) return;
    await reload();
    ctx.toast(t('grants.toast.extended', { folder: g.scope, until: done.until }), { kind: 'ok' });
  }

  const empty = () => ui.Empty({ text: t('grants.empty'), action: ui.Stack({ dir: 'row', gap: 'xs', children: EXAMPLES.map((p) => ui.Quickchip({ label: p, onClick: () => void add({ globs: [p] }) })) }) });

  const live = Loaded(() => ctx.admin.grants(), (data) => {
    meta = { suggest_scopes: data.suggest_scopes ?? [], limits: data.limits };
    const keep = (/** @type {any} */ g) => !removal.pending.has(g.id);
    const items = sortGrants(data.items.filter(keep));
    const gone = (data.expired ?? []).filter(keep);
    const act = { fresh, copy: ctx.copy, pick: picker([...items, ...gone], { removal, extend, add, copy: ctx.copy }) };
    const group = expiredGroup(gone, act, { open: expiredOpen, toggle: (open) => { expiredOpen = open; } });
    return ui.Stack({ gap: 'sm', children: [
      ui.Heading({ text: t('grants.title'), variant: 'section', info: t('grants.guard'), hint: items.length ? t('grants.count', { n: items.length }) : undefined }),
      data.problem ? ui.Notice({ tone: 'warn', title: t('grants.problem_title'), body: t(`grants.problem.${data.problem}`) }) : null,
      items.length ? listOf(items, false, act) : empty(),
      items.length ? ui.Text({ text: t('grants.foot', { default: lifetimeText(data.limits.default_seconds), max: lifetimeText(data.limits.max_seconds) }), tone: 'dim', as: 'p' }) : null,
      group,
    ].filter((n) => n !== null) });
  });
  reload = live.reload;

  return {
    el: live.el,
    add: () => add(),
    destroy() {
      clock().clearTimeout(freshTimer);
      removal.flush();
    },
  };
}
