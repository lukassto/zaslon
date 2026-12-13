import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { newRelease } from './approvals-release.js';
import { formatAbs, formatHm } from '../lib/format.js';
import { approvalTitle } from '../api/contract.js';
import { Loaded, messageOf, note } from './kit.js';

const UNDO_MS = 10000;
const EMPTY_CLI = Object.freeze({ release: 'zaslon allow --dir ~/work/app --for 4h', typed: 'zaslon allow --rule git.push-force --for 24h' });

/** @param {any} a @returns {string} */
const subOf = (a) => [a.id, a.release ? a.release.scope : `${a.scope.kind} ${a.scope.value}`.trim(), a.kind].join(' · ');

/**
 * Approvals: running releases and typed or learned approvals with countdown rings, revoke with undo, and release creation.
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  /** @type {{ destroy: () => void }[]} */
  const rows = [];
  /** @type {Map<string, { timer: unknown, run: () => Promise<void> }>} */
  const pending = new Map();
  let reloadAll = async () => {};

  async function sendRevoke(/** @type {string} */ id) {
    pending.delete(id);
    try {
      await ctx.admin.revoke(id);
      ctx.onWrite?.();
    } catch (e) {
      ctx.toast(`Revoke failed: ${messageOf(e)}`, { kind: 'warn' });
    }
    await reloadAll();
  }
  function revoke(/** @type {any} */ a, /** @type {{ leave: () => void }} */ row) {
    if (!ctx.guard.quick()) return;
    row.leave();
    const run = () => sendRevoke(a.id);
    const timer = clock().setTimeout(run, UNDO_MS);
    pending.set(a.id, { timer, run });
    ctx.toast(`Revoked ${a.id}`, { kind: 'info', life: UNDO_MS, undo: () => {
      clock().clearTimeout(timer);
      pending.delete(a.id);
      reloadAll();
      ctx.toast('Restored with the same expiry', { kind: 'ok' });
    } });
  }
  const rowOf = (/** @type {any} */ a) => {
    const row = ui.Approvalrow({ id: a.id, title: approvalTitle(a), sub: subOf(a), createdAt: Date.parse(a.created), expiresAt: Date.parse(a.expires), until: formatHm(Date.parse(a.expires)), onRevoke: () => revoke(a, row), onExpired: () => reloadAll() });
    rows.push(row);
    return row.el;
  };
  const section = (/** @type {string} */ title, /** @type {any[]} */ items, /** @type {string} */ cli) => ui.Card({ title, body: items.length ? ui.Stack({ gap: 'sm', children: items.map(rowOf) }) : ui.Empty({ text: 'None active.', action: ui.Cli({ text: cli, onCopy: ctx.copy }) }) });

  const live = Loaded(() => ctx.admin.approvals(true), ({ items }) => {
    for (const r of rows.splice(0)) r.destroy();
    const now = clock().now();
    const active = items.filter((/** @type {any} */ a) => a.in_force && !pending.has(a.id)).sort((/** @type {any} */ a, /** @type {any} */ b) => Date.parse(a.expires) - Date.parse(b.expires));
    const history = items.filter((/** @type {any} */ a) => !a.in_force).sort((/** @type {any} */ a, /** @type {any} */ b) => Date.parse(b.expires) - Date.parse(a.expires));
    return ui.Stack({ gap: 'lg', children: [
      section('Scoped releases', active.filter((/** @type {any} */ a) => a.kind === 'release'), EMPTY_CLI.release),
      section('Typed and learned approvals', active.filter((/** @type {any} */ a) => a.kind !== 'release'), EMPTY_CLI.typed),
      ui.Card({ title: 'Expired and revoked', body: history.length ? ui.Stack({ gap: 'sm', children: history.map((/** @type {any} */ a) => ui.Historyrow({ state: Date.parse(a.expires) > now ? 'revoked' : 'expired', title: approvalTitle(a), sub: `${a.id} · ${formatAbs(Date.parse(a.expires))}` })) }) : ui.Empty({ text: 'Nothing expired or revoked yet.' }) }),
    ] });
  });
  reloadAll = live.reload;

  const head = ui.Stack({ dir: 'row', gap: 'sm', justify: 'between', children: [note('Releases and approvals lower asks for a limited time. Revoking can be undone for a few seconds. Writes need Enable changes.'), ui.Button({ label: 'New release', variant: 'primary', size: 'sm', write: true, onClick: () => newRelease(ctx, live.reload) })] });
  const el = ui.Stack({ gap: 'lg', children: [head, live.el] });
  return {
    el,
    destroy() {
      for (const r of rows) r.destroy();
      for (const { timer, run } of pending.values()) {
        clock().clearTimeout(timer);
        run();
      }
    },
  };
}
