/**
 * The editor side of the Query page: colours, suggestions, CSV and the choice of a chart.
 * The server parses and runs the SQL; nothing here decides what a query may do.
 */

export const KEYWORDS = Object.freeze(['SELECT', 'FROM', 'WHERE', 'GROUP BY', 'ORDER BY', 'LIMIT', 'AND', 'OR', 'NOT', 'LIKE', 'IN', 'AS', 'DESC', 'ASC', 'DISTINCT', 'IS', 'NULL']);
export const FUNCTIONS = Object.freeze(['count(*)', 'sum(', 'min(', 'max(', 'avg(', 'now()', 'lower(']);
const KEYWORD_WORDS = new Set(KEYWORDS.flatMap((k) => k.toLowerCase().split(' ')));
const FUNCTION_WORDS = new Set(['count', 'sum', 'min', 'max', 'avg', 'now', 'lower']);
const SUGGEST_MAX = 8;
const CHART_MIN_ROWS = 2;

/**
 * @typedef {{ name: string, columns: readonly { name: string }[] }} View
 * @typedef {{ text: string, tone?: 'kw' | 'str' | 'num' | 'table' | 'col' | 'fn' }} Token
 */

/**
 * Splits SQL into coloured and plain pieces. It never throws and always returns the same text back, joined.
 * @param {string} sql
 * @param {readonly View[]} views
 * @returns {Token[]}
 */
export function tokenize(sql, views) {
  const tables = new Set(views.map((v) => v.name));
  const columns = new Set(views.flatMap((v) => v.columns.map((c) => c.name)));
  /** @type {Token[]} */
  const out = [];
  for (const m of sql.matchAll(/('(?:[^']|'')*'?)|(\b\d+(?:\.\d+)?\b)|([A-Za-z_][A-Za-z0-9_]*)|([\s\S])/g)) {
    const [text, str, num, word] = m;
    if (str) out.push({ text, tone: 'str' });
    else if (num) out.push({ text, tone: 'num' });
    else if (word) out.push(wordToken(word, tables, columns));
    else out.push({ text });
  }
  return out;
}

/** @param {string} word @param {Set<string>} tables @param {Set<string>} columns @returns {Token} */
function wordToken(word, tables, columns) {
  const lower = word.toLowerCase();
  if (KEYWORD_WORDS.has(lower)) return { text: word, tone: 'kw' };
  if (tables.has(lower)) return { text: word, tone: 'table' };
  if (columns.has(word)) return { text: word, tone: 'col' };
  if (FUNCTION_WORDS.has(lower)) return { text: word, tone: 'fn' };
  return { text: word };
}

/**
 * Suggestions for the word at the end of `before`: views, the columns of the view after FROM (or all columns), keywords.
 * @param {string} before Text up to the caret.
 * @param {readonly View[]} views
 * @returns {{ label: string, hint: string }[]}
 */
export function candidates(before, views) {
  const word = /[A-Za-z_][A-Za-z0-9_]*$/.exec(before)?.[0];
  if (!word) return [];
  const from = /\bfrom\s+([A-Za-z_]+)/i.exec(before)?.[1]?.toLowerCase();
  const scoped = views.find((v) => v.name === from);
  const cols = [...new Set((scoped ? [scoped] : views).flatMap((v) => v.columns.map((c) => c.name)))];
  const pool = [...views.map((v) => ({ label: v.name, hint: 'view' })), ...cols.map((c) => ({ label: c, hint: 'column' })), ...[...KEYWORDS, ...FUNCTIONS].map((k) => ({ label: k, hint: 'keyword' }))];
  const p = word.toLowerCase();
  return pool.filter((x) => x.label.toLowerCase().startsWith(p) && x.label.toLowerCase() !== p).slice(0, SUGGEST_MAX);
}

/**
 * @param {readonly string[]} columns
 * @param {readonly (readonly unknown[])[]} rows
 * @returns {string} CSV with a header line, quoting only where needed.
 */
export function toCsv(columns, rows) {
  /** @param {unknown} v */
  const cell = (v) => {
    const s = v === null || v === undefined ? '' : String(v);
    return /[",\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
  };
  return `${[columns.map(cell).join(','), ...rows.map((r) => r.map(cell).join(','))].join('\n')}\n`;
}

/**
 * Picks a chart for a result: a line for a date column with a number, bars for a text column with a number, otherwise none.
 * @param {readonly string[]} columns
 * @param {readonly (readonly unknown[])[]} rows
 * @returns {{ kind: 'line' | 'bars', label: string, value: string, labels: string[], values: number[] } | null}
 */
export function pickChart(columns, rows) {
  if (rows.length < CHART_MIN_ROWS) return null;
  const col = (/** @type {(v: unknown) => boolean} */ test) => columns.findIndex((_, i) => rows.every((r) => test(r[i])));
  const num = columns.map((_, i) => i).filter((i) => rows.every((r) => typeof r[i] === 'number') && !/^(ts|created|expires|started|last_seen)$/.test(columns[i])).at(-1);
  const cat = col((v) => typeof v === 'string');
  if (num === undefined || cat < 0) return null;
  const isDay = rows.every((r) => /^\d{4}-\d\d-\d\d$/.test(String(r[cat])));
  const ordered = isDay ? [...rows].sort((a, b) => String(a[cat]).localeCompare(String(b[cat]))) : rows;
  return { kind: isDay ? 'line' : 'bars', label: columns[cat], value: columns[num], labels: ordered.map((r) => String(r[cat])), values: ordered.map((r) => Number(r[num])) };
}

/**
 * Rows of a result as records, so a grid can show columns by name.
 * @param {readonly string[]} columns
 * @param {readonly (readonly unknown[])[]} rows
 * @returns {Record<string, unknown>[]}
 */
export function toRecords(columns, rows) {
  return rows.map((r) => Object.fromEntries(columns.map((c, i) => [c, r[i]])));
}
