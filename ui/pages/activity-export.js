/**
 * The Export menu of the Activity page. The file comes from the server's export route, so it holds every row that the
 * search, the filters and the range select and not only the rows that are on the page. The server cuts one export at
 * a cap; when that happens, the toast says how many rows the file holds and how to get the rest.
 */
import { t } from '../lib/i18n.js';
import { ui } from '../index.js';

/** The formats the server writes, with the type the browser saves them as. */
export const EXPORT_FORMATS = Object.freeze([
  { format: /** @type {const} */ ('csv'), mime: 'text/csv', label: 'activity.export.csv', hint: 'activity.export.csv.hint' },
  { format: /** @type {const} */ ('jsonl'), mime: 'application/x-ndjson', label: 'activity.export.jsonl', hint: 'activity.export.jsonl.hint' },
  { format: /** @type {const} */ ('bundle'), mime: 'application/json', label: 'activity.export.bundle', hint: 'activity.export.bundle.hint' },
]);

/** Reasons the server gives for refusing a verified bundle, each with its own text. */
const BUNDLE_REFUSALS = Object.freeze(['anchor_mismatch', 'anchors_unreadable', 'index_behind', 'log_broken', 'no_anchor', 'no_entries', 'no_store', 'not_anchored_yet', 'too_large']);

/**
 * @param {unknown} e
 * @returns {string} What to tell the person: the text of the reason that the server named, else its message.
 */
function failureText(e) {
  const reason = e instanceof Error && 'reason' in e ? String(e.reason) : '';
  if (BUNDLE_REFUSALS.includes(reason)) return t(`activity.export.refused.${reason}`);
  return e instanceof Error && e.message ? e.message : t('activity.export.failed');
}

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @param {() => import('../api/types.js').AuditQuery} query The question the list asks right now.
 * @param {() => string} filterWords The active range, filters and search in words, for the toast.
 * @returns {{ el: HTMLElement }}
 */
export function createExportMenu(ctx, query, filterWords) {
  let busy = false;
  const menu = ui.Menu({ label: t('activity.export.menu'), items: EXPORT_FORMATS.map((f) => ({ id: f.format, label: t(f.label), hint: t(f.hint) })), variant: 'icon', onPick: (id) => void run(EXPORT_FORMATS.find((f) => f.format === id)) });

  /** @param {(typeof EXPORT_FORMATS)[number] | undefined} f */
  async function run(f) {
    if (busy || !f) return;
    busy = true;
    menu.setDisabled(true);
    try {
      const file = await ctx.api.exportAudit(query(), f.format);
      ctx.download(file.filename, file.text, f.mime);
      // The words name the file and the filter, never the rows: the file may hold a command that the toast would then repeat.
      const words = { file: file.filename, filter: filterWords() };
      const done = f.format === 'bundle' ? t('activity.export.bundle.done', { n: file.rows, ...words }) : t('activity.exported', { n: file.rows, ...words });
      ctx.toast(file.truncated ? t('activity.export.capped', { rows: file.rows, total: file.total, ...words }) : done, { kind: file.truncated ? 'warn' : 'info' });
    } catch (e) {
      ctx.toast(failureText(e), { kind: 'warn' });
    } finally {
      busy = false;
      menu.setDisabled(false);
    }
  }
  return { el: menu.el };
}
