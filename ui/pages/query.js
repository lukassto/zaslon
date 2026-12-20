import { ui } from '../index.js';
import { FILE_HEAD, upsertRule } from '../lib/policyfile.js';
import { t } from '../lib/i18n.js';
import { candidates, tokenize } from '../lib/sql.js';
import { Loaded, messageOf, note } from './kit.js';
import { resultView } from './query-result.js';
import { DRAFT_KEY } from './rules.js';

export const SAVED_KEY = 'query.saved';
/** Written for the columns of the server's views and plain SQL, so each one runs against the real index and the fake. */
const EXAMPLES = Object.freeze([
  ['asks_per_rule', "SELECT rule, count(*) AS asks\nFROM calls\nWHERE verdict = 'ask'\nGROUP BY rule\nORDER BY asks DESC\nLIMIT 20"],
  ['project', "SELECT shape, rule, verdict\nFROM calls\nWHERE project LIKE '%payments-api%'\nORDER BY ts DESC\nLIMIT 50"],
  ['calls_per_day', 'SELECT day, count(*) AS calls\nFROM calls\nGROUP BY day\nORDER BY day'],
  ['reasons', 'SELECT reason, count(*) AS n\nFROM calls\nGROUP BY reason\nORDER BY n DESC'],
]);
const COMMON_WORDS = 2;
/** Views whose one-line description is translated here; the server sends English text only. */
const VIEW_NOTES = new Set(['calls', 'decisions', 'rules', 'approvals', 'releases', 'sessions', 'projects', 'learn', 'probation']);

/** @param {string} type The SQLite type of a column. @returns {string} Its plain word, or '' for one we do not name. */
function typeWord(type) {
  if (/int|real|num|float|double/i.test(type)) return t('query.type.number');
  return /text|char|clob/i.test(type) ? t('query.type.text') : '';
}


/**
 * A rule draft from the selected rows: the words every shape starts with, and the shapes as examples. Nothing is saved.
 * @param {readonly Record<string, any>[]} rows
 * @returns {string | null} Policy text, or null when the rows carry no shape.
 */
export function draftFromRows(rows) {
  const shapes = [...new Set(rows.map((r) => String(r.shape ?? r.title ?? '')).filter(Boolean))];
  if (!shapes.length) return null;
  const toks = shapes.map((s) => s.split(/\s+/));
  const common = [];
  for (let i = 0; i < COMMON_WORDS; i++) {
    if (toks[0][i] && toks.every((t) => t[i] === toks[0][i])) common.push(toks[0][i]);
    else break;
  }
  const [program, ...words] = common.length ? common : [toks[0][0]];
  const allAsk = rows.every((r) => (r.base_verdict ?? r.verdict) === 'ask');
  const id = `user.draft-${[program, ...words].join('-').toLowerCase().replace(/[^a-z0-9-]+/g, '-').replace(/^-|-$/g, '')}`;
  return upsertRule(FILE_HEAD, { id, verdict: allAsk ? 'allow' : 'ask', commands: program, words: words.join(', '), reason: t('query.draft_reason', { n: shapes.length }), alternative: '', match: shapes.slice(0, 2), notMatch: [`${program} --help`] });
}

/** @param {import('../app/context.js').AppContext} ctx @returns {{ name: string, sql: string }[]} */
function loadSaved(ctx) {
  try {
    return JSON.parse(ctx.storage.get(SAVED_KEY) ?? '[]');
  } catch {
    return [];
  }
}

/**
 * Query: read-only SQL over the search index, with a schema sidebar, highlighting, suggestions and Cmd+Enter.
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  const outHost = ui.Stack({ children: [] });
  const savedHost = ui.Stack({ gap: 'sm', children: [] });
  let saved = loadSaved(ctx);
  /** @type {any} */
  let schema = { views: [], max_rows: 0, timeout_ms: 0 };
  const sqlViews = () => schema.views.map((/** @type {any} */ v) => ({ name: v.name, columns: v.columns }));
  const editor = ui.Editor({ kind: 'sql', label: t('query.sql'), rows: 7, value: EXAMPLES[0][1], tokenize: (t) => tokenize(t, sqlViews()), complete: (b) => candidates(b, sqlViews()), onRun: () => run() });
  async function run() {
    outHost.replaceChildren(ui.Skeleton({ rows: 3 }));
    try {
      const r = await ctx.admin.query(editor.value());
      outHost.replaceChildren(resultView(r, { maxRows: schema.max_rows, download: ctx.download, toast: (m) => ctx.toast(m, { kind: 'info' }), onDraft: (rows) => {
        const text = draftFromRows(rows);
        if (!text) return ctx.toast(t('query.draft.no_shape'), { kind: 'warn' });
        ctx.storage.set(DRAFT_KEY, text);
        ctx.toast(t('query.draft.prepared', { n: rows.length }), { kind: 'ok' });
        ctx.go('rules', { draft: '1' });
      } }));
    } catch (e) {
      outHost.replaceChildren(ui.Notice({ tone: 'bad', body: messageOf(e) }));
    }
  }
  const paintSaved = () => savedHost.replaceChildren(...(saved.length ? saved.map((s, i) => ui.Stack({ dir: 'row', gap: 'sm', justify: 'between', children: [ui.Link({ label: s.name, variant: 'quiet', onClick: () => { editor.set(s.sql); run(); } }), ui.Link({ label: t('query.saved.delete'), variant: 'quiet', onClick: () => { saved = saved.filter((_, j) => j !== i); ctx.storage.set(SAVED_KEY, JSON.stringify(saved)); paintSaved(); } })] })) : [note(t('query.saved.none'))]));
  const save = () => {
    saved = [...saved, { name: t('query.saved.name', { n: saved.length + 1 }), sql: editor.value() }];
    ctx.storage.set(SAVED_KEY, JSON.stringify(saved));
    paintSaved();
    ctx.toast(t('query.saved.toast', { name: t('query.saved.name', { n: saved.length }) }), { kind: 'ok' });
  };
  paintSaved();
  const examples = ui.Menu({ label: t('query.examples'), variant: 'ghost', items: EXAMPLES.map((x) => ({ id: x[0], label: t(`query.example.${x[0]}`) })), onPick: (id) => { const at = EXAMPLES.findIndex((x) => x[0] === id); if (at >= 0) { editor.set(EXAMPLES[at][1]); run(); } } });
  // Run is the one primary; Examples and Save query stay quiet beside it.
  ctx.setHeader({ title: t('page.query.title'), sub: t('page.query.hint'), secondary: [examples.el, ui.Button({ label: t('query.saved.save'), variant: 'ghost', onClick: save })], primary: ui.Button({ label: t('query.run'), variant: 'primary', kbd: t('query.run_shortcut'), onClick: () => run() }) });
  const page = Loaded(() => ctx.admin.queryViews(), (doc) => {
    schema = doc;
    const bar = ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Pill({ variant: 'readonly', text: t('query.readonly') }), ui.Text({ text: t('query.limits', { rows: doc.max_rows, seconds: doc.timeout_ms / 1000 }), tone: 'dim', num: true })] });
    queueMicrotask(run);
    return ui.Stack({ dir: 'aside', children: [
      ui.Stack({ gap: 'sm', children: [ui.Text({ text: t('query.views'), tone: 'dim' }), ui.Schematree({ views: doc.views.map((/** @type {any} */ v) => ({ name: v.name, note: VIEW_NOTES.has(v.name) ? t(`query.view.${v.name}`) : v.description, columns: v.columns.map((/** @type {any} */ c) => ({ name: c.name, hint: typeWord(String(c.type)) })) })), onInsert: (text) => editor.insert(text) }), ui.Text({ text: t('query.saved.title'), tone: 'dim' }), savedHost] }),
      ui.Stack({ children: [bar, note(t('query.intro')), editor.el, outHost] }),
    ] });
  });
  return { el: page.el };
}
