import { ui } from '../index.js';
import { FILE_HEAD, upsertRule } from '../lib/policyfile.js';
import { candidates, tokenize } from '../lib/sql.js';
import { Loaded, messageOf, note } from './kit.js';
import { resultView } from './query-result.js';
import { DRAFT_KEY } from './rules.js';

export const SAVED_KEY = 'query.saved';
/** Written for the columns of the server's views and plain SQL, so each one runs against the real index and the fake. */
const EXAMPLES = Object.freeze([
  ['Asks per rule', "SELECT rule, count(*) AS asks\nFROM calls\nWHERE verdict = 'ask'\nGROUP BY rule\nORDER BY asks DESC\nLIMIT 20"],
  ['What ran in a project', "SELECT shape, rule, verdict\nFROM calls\nWHERE project LIKE '%payments-api%'\nORDER BY ts DESC\nLIMIT 50"],
  ['Calls per day', 'SELECT day, count(*) AS calls\nFROM calls\nGROUP BY day\nORDER BY day'],
  ['Why calls were decided', 'SELECT reason, count(*) AS n\nFROM calls\nGROUP BY reason\nORDER BY n DESC'],
]);
const COMMON_WORDS = 2;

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
  return upsertRule(FILE_HEAD, { id, verdict: allAsk ? 'allow' : 'ask', commands: program, words: words.join(', '), reason: `Drafted from ${shapes.length} shape${shapes.length > 1 ? 's' : ''} in Query.`, alternative: '', match: shapes.slice(0, 2), notMatch: [`${program} --help`] });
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
  const editor = ui.Editor({ kind: 'sql', label: 'SQL', rows: 7, value: EXAMPLES[0][1], tokenize: (t) => tokenize(t, sqlViews()), complete: (b) => candidates(b, sqlViews()), onRun: () => run() });
  async function run() {
    outHost.replaceChildren(ui.Skeleton({ rows: 3 }));
    try {
      const r = await ctx.admin.query(editor.value());
      outHost.replaceChildren(resultView(r, { maxRows: schema.max_rows, download: ctx.download, toast: (m) => ctx.toast(m, { kind: 'info' }), onDraft: (rows) => {
        const text = draftFromRows(rows);
        if (!text) return ctx.toast('Select rows that have a shape column first.', { kind: 'warn' });
        ctx.storage.set(DRAFT_KEY, text);
        ctx.toast(`Draft prepared from ${rows.length} rows. Nothing is saved.`, { kind: 'ok' });
        ctx.go('rules', { draft: '1' });
      } }));
    } catch (e) {
      outHost.replaceChildren(ui.Notice({ tone: 'bad', body: messageOf(e) }));
    }
  }
  const paintSaved = () => savedHost.replaceChildren(...(saved.length ? saved.map((s, i) => ui.Stack({ dir: 'row', gap: 'sm', justify: 'between', children: [ui.Link({ label: s.name, variant: 'quiet', onClick: () => { editor.set(s.sql); run(); } }), ui.Link({ label: 'delete', variant: 'quiet', onClick: () => { saved = saved.filter((_, j) => j !== i); ctx.storage.set(SAVED_KEY, JSON.stringify(saved)); paintSaved(); } })] })) : [note('None yet. Save a query to keep it in this browser.')]));
  const save = () => {
    saved = [...saved, { name: `Query ${saved.length + 1}`, sql: editor.value() }];
    ctx.storage.set(SAVED_KEY, JSON.stringify(saved));
    paintSaved();
    ctx.toast(`Saved as "Query ${saved.length}" in this browser`, { kind: 'ok' });
  };
  paintSaved();
  const page = Loaded(() => ctx.admin.queryViews(), (doc) => {
    schema = doc;
    const bar = ui.Stack({ dir: 'row', gap: 'sm', children: [
      ui.Pill({ variant: 'readonly', text: 'read-only, index rebuilt from the audit log' }),
      ui.Text({ text: `max ${doc.max_rows} rows, ${doc.timeout_ms / 1000} s limit`, tone: 'dim', num: true }), ui.Spacer(),
      ui.Input({ kind: 'select', size: 'sm', label: 'Examples', options: ['Examples', ...EXAMPLES.map((x) => x[0])], onInput: (v) => { const at = EXAMPLES.findIndex((x) => x[0] === v); if (at >= 0) { editor.set(EXAMPLES[at][1]); run(); } } }),
      ui.Button({ label: 'Save query', size: 'sm', onClick: save }), ui.Button({ label: 'Run', variant: 'primary', size: 'sm', kbd: 'Cmd Enter', onClick: () => run() }),
    ] });
    queueMicrotask(run);
    return ui.Stack({ dir: 'aside', children: [
      ui.Stack({ gap: 'sm', children: [ui.Text({ text: 'Views', tone: 'dim' }), ui.Schematree({ views: doc.views.map((/** @type {any} */ v) => ({ name: v.name, note: v.description, columns: v.columns.map((/** @type {any} */ c) => c.name) })), onInsert: (t) => editor.insert(t) }), ui.Text({ text: 'Saved', tone: 'dim' }), savedHost] }),
      ui.Stack({ children: [bar, editor.el, outHost] }),
    ] });
  });
  return { el: page.el };
}
