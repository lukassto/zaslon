/** The add sheet, step 1: the folder, the globs and the lifetime, checked by the server while the person types. */
import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { t } from '../lib/i18n.js';
import { messageOf } from './kit.js';
import { FOREVER, globField, lifeField, scopeField, secondsOf } from './grants-fields.js';

const CHECK_DELAY_MS = 180;
const DRAFT_KEY = 'grants.draft';
const DEFAULT_LIFE = '2h';

/** @typedef {import('./grants-fields.js').SheetState} SheetState */

/** @returns {SheetState} */
const blank = () => ({ under: '', globs: [], life: DEFAULT_LIFE, count: '', unit: 'h' });

/** @param {import('../app/context.js').AppContext} ctx @returns {SheetState | null} The draft of an earlier sheet, kept in the browser. */
function readDraft(ctx) {
  try {
    const d = JSON.parse(ctx.storage.get(DRAFT_KEY) || 'null');
    return d && (d.under || d.globs?.length) ? { ...blank(), ...d } : null;
  } catch {
    return null;
  }
}

/** @param {import('../app/context.js').AppContext} ctx @param {SheetState} st Nothing typed means no draft. */
function writeDraft(ctx, st) {
  ctx.storage.set(DRAFT_KEY, st.under || st.globs.length ? JSON.stringify(st) : '');
}

/**
 * What step 1 hands on.
 * @typedef {object} Pick
 * @property {string} under The folder as the server spells it (with ~).
 * @property {string} dir The folder as an absolute path.
 * @property {string[]} globs
 * @property {number} forSeconds 0 for forever.
 * @property {boolean} forever
 * @property {any} check The last answer of the server.
 * @property {SheetState} state What the fields held, so Back can fill them again.
 */

/** @typedef {{ under?: string, globs?: string[], life?: string, state?: SheetState, fresh?: boolean, suggestions: readonly string[], limits: { max_seconds: number } }} Start */

/** @param {import('../app/context.js').AppContext} ctx @param {Start} start @returns {{ st: SheetState, draft: SheetState | null }} What the fields hold at first: a draft, or what the caller asks for. */
function initial(ctx, start) {
  const draft = start.fresh || start.under || start.globs || start.state ? null : readDraft(ctx);
  const asked = { ...(start.under ? { under: start.under } : {}), ...(start.globs ? { globs: [...start.globs] } : {}), ...(start.life ? { life: start.life } : {}) };
  return { st: { ...blank(), ...(draft ?? {}), ...asked, ...(start.state ?? {}) }, draft };
}

/** @param {SheetState} st @param {any} current The answer of the server. @returns {Pick} */
function pickOf(st, current) {
  const s = secondsOf(st);
  return { under: current.scope.display, dir: current.scope.dir, globs: current.globs.map((/** @type {any} */ g) => g.glob), forSeconds: s ?? 0, forever: s === null, check: current, state: { ...st, globs: [...st.globs] } };
}

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @param {Start} start
 * @returns {Promise<Pick | null>} Null when the person cancelled.
 */
export async function pickGrant(ctx, start) {
  const { st, draft } = initial(ctx, start);
  /** @type {any} */
  let current = null;
  let serial = 0;
  /** @type {unknown} */
  let timer = null;
  const dialogRef = /** @type {{ d: ReturnType<typeof ui.Dialog> | null }} */ ({ d: null });
  const scope = scopeField({ st, suggestions: start.suggestions, changed: () => changed() });
  const globs = globField({ st, changed: () => changed() });
  const life = lifeField({ st, limits: start.limits, changed: () => changed() });
  const paint = () => { scope.paint(current); globs.paint(current); life.paint(current); dialogRef.d?.refresh(); };
  const request = () => ({ under: st.under, globs: globs.all(), for_seconds: Math.max(0, secondsOf(st) ?? 0) || 0, forever: st.life === FOREVER });
  const ready = () => Boolean(current?.ok) && globs.all().length > 0 && !Number.isNaN(secondsOf(st));

  /** Asks the server about what is typed now; an older answer never replaces a newer one. */
  async function check() {
    const mine = ++serial;
    try {
      const answer = await ctx.admin.checkGrant(request());
      if (mine === serial) current = answer;
    } catch (e) {
      if (mine === serial) { current = null; ctx.toast(t('grants.toast.check_failed', { message: messageOf(e) }), { kind: 'warn' }); }
    }
    if (mine === serial) paint();
  }
  function changed() {
    current = null;
    writeDraft(ctx, st);
    paint();
    clock().clearTimeout(timer);
    timer = clock().setTimeout(() => void check(), CHECK_DELAY_MS);
  }

  const note = draft ? ui.Stack({ dir: 'row', gap: 'xs', children: [ui.Text({ text: t('grants.sheet.draft'), tone: 'dim' }), ui.Link({ label: t('grants.sheet.discard'), variant: 'quiet', onClick: () => { Object.assign(st, blank()); scope.input.value = ''; changed(); } })] }) : null;
  const extra = ui.Stack({ gap: 'sm', children: [note, scope.el, globs.el, life.el].filter((n) => n !== null) });
  const dialog = ui.Dialog({
    title: t('grants.sheet.title'), lines: [t('grants.sheet.lead')], extra, cta: t('grants.sheet.review'), ready,
    // The answer must be the one for what is in the fields now, so a fast Return cannot pass an old check.
    validate: async () => { await check(); return ready() ? null : t('grants.sheet.fix'); },
  });
  dialogRef.d = dialog;
  paint();
  void check();
  const ok = await dialog.show();
  clock().clearTimeout(timer);
  if (!ok || !current?.ok) {
    if (!ok && (st.under || st.globs.length)) ctx.toast(t('grants.toast.draft_kept'), { kind: 'info' });
    return null;
  }
  writeDraft(ctx, blank());
  return pickOf(st, current);
}
