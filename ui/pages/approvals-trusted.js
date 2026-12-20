/** The Trusted hosts tab of Asks: the entries of `taint.trusted_hosts`, with notes, and the sheet that adds one. */
import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { t } from '../lib/i18n.js';
import { Loaded, messageOf, note } from './kit.js';
import { listOf } from './trusted-list.js';
import { addTrustedHost } from './trusted-sheet.js';

const UNDO_MS = 10000;
const EXAMPLES = Object.freeze(['192.168.1.10', '10.66.66.0/24', '*.internal.example.org']);
const HIGHLIGHT_MS = 4000;

/**
 * Removals that wait for their undo window. The row goes away at once and the write follows later, as with a revoked approval.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {(pattern: string) => Promise<void>} send Writes one removal.
 * @param {() => void} reload
 */
function removals(ctx, send, reload) {
  /** @type {Map<string, { timer: unknown, run: () => Promise<void> }>} */
  const pending = new Map();
  /** @param {string} pattern */
  const now = (pattern) => {
    pending.delete(pattern);
    return send(pattern);
  };
  return {
    pending,
    now,
    /** @param {string} pattern @param {{ leave: () => void }} row */
    later(pattern, row) {
      if (!ctx.guard.quick()) return;
      row.leave();
      const run = () => now(pattern);
      const timer = clock().setTimeout(run, UNDO_MS);
      pending.set(pattern, { timer, run });
      ctx.toast(t('trusted.toast.removed', { pattern }), { kind: 'info', life: UNDO_MS, undo: () => {
        clock().clearTimeout(timer);
        pending.delete(pattern);
        reload();
        ctx.toast(t('trusted.toast.restored'), { kind: 'ok' });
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
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {{ el: HTMLElement, destroy: () => void }}
 */
export function trustedTab(ctx) {
  let fresh = '';
  /** @type {unknown} */
  let freshTimer = null;
  let reload = async () => {};

  /** @param {string} failed The key of the message when the write fails. @param {() => Promise<unknown>} send */
  async function write(failed, send) {
    try {
      await send();
      ctx.onWrite?.();
    } catch (e) {
      ctx.toast(t(failed, { message: messageOf(e) }), { kind: 'warn' });
    }
    await reload();
  }
  const removal = removals(ctx, (pattern) => write('trusted.toast.remove_failed', () => ctx.admin.removeTrustedHost(pattern)), () => reload());
  async function saveNote(/** @type {string} */ pattern, /** @type {string} */ note) {
    if (!ctx.guard.quick()) return void (await reload());
    await write('trusted.toast.note_failed', async () => {
      await ctx.admin.saveTrustedHostNote(pattern, note);
      ctx.toast(t('common.saved'), { kind: 'ok' });
    });
  }
  async function add(/** @type {string} */ pattern = '') {
    const done = await addTrustedHost(ctx, { pattern });
    if (!done) return;
    fresh = done.pattern;
    clock().clearTimeout(freshTimer);
    freshTimer = clock().setTimeout(() => { fresh = ''; void reload(); }, HIGHLIGHT_MS);
    await reload();
    ctx.toast(t('trusted.toast.added', { pattern: done.pattern }), { kind: 'ok', life: UNDO_MS, undo: () => void removal.now(done.pattern) });
  }
  const addButton = () => ui.Button({ label: t('trusted.add'), variant: 'primary', size: 'sm', write: true, onClick: () => void add() });
  const empty = () => ui.Empty({ text: t('trusted.empty'), action: ui.Stack({ gap: 'sm', children: [
    ui.Stack({ dir: 'row', gap: 'xs', children: EXAMPLES.map((p) => ui.Quickchip({ label: p, onClick: () => void add(p) })) }),
    addButton(),
  ] }) });

  const live = Loaded(() => ctx.admin.trustedHosts(), ({ items: all, problem }) => {
    const items = all.filter((/** @type {any} */ h) => !removal.pending.has(h.pattern));
    const { list, tools } = listOf(items, { fresh, copy: ctx.copy, remove: removal.later, note: (p, n) => void saveNote(p, n) });
    return ui.Stack({ gap: 'sm', children: [
      ui.Heading({ text: t('trusted.title'), variant: 'section', info: t('trusted.guard'), hint: items.length ? t('trusted.count', { n: items.length }) : undefined, action: items.length ? addButton() : undefined }),
      note(t('trusted.hint')),
      problem ? ui.Notice({ tone: 'warn', title: t('trusted.problem_title'), body: t(`trusted.problem.${problem}`) }) : null,
      tools,
      items.length ? list : empty(),
    ].filter((n) => n !== null) });
  });
  reload = live.reload;

  return {
    el: live.el,
    destroy() {
      clock().clearTimeout(freshTimer);
      removal.flush();
    },
  };
}
