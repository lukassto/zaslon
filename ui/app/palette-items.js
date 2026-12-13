/** What the command palette offers for a query: pages, actions, rules, sessions, recent commands and audit hits. */

const GROUP_LIMIT = 4;
const GROUP_LIMIT_QUERY = 5;
const KEYWORD_PENALTY = 5;
const AUDIT_RULES = 3;
const AUDIT_SESSIONS = 2;
const MIN_AUDIT_QUERY = 2;
const RECENT_LIMIT = 10;
const WORD_START = /[\s._-]/;

/**
 * Higher is better, -1 means no match. An exact substring beats a spread-out one, word starts count extra.
 * @param {string} query
 * @param {string} text
 * @returns {number}
 */
export function score(query, text) {
  const q = query.toLowerCase();
  const t = text.toLowerCase();
  if (!q) return 1;
  const at = t.indexOf(q);
  if (at > -1) return 100 - at;
  let i = 0;
  let s = 0;
  let last = -2;
  for (let j = 0; j < t.length && i < q.length; j++) {
    if (t[j] !== q[i]) continue;
    s += (j === last + 1 ? 3 : 1) + (j === 0 || WORD_START.test(t[j - 1]) ? 2 : 0);
    last = j;
    i++;
  }
  return i === q.length ? s : -1;
}

/**
 * @typedef {object} PaletteActions
 * @property {(page: string, params?: Record<string, string>) => void} go
 * @property {(entryId: string) => void} openEntry
 * @property {() => void} enableChanges
 * @property {() => boolean} armed
 */

/**
 * @typedef {object} PaletteInput
 * @property {string} query
 * @property {readonly import('./context.js').PageDef[]} pages
 * @property {import('../api/types.js').PaletteData} data
 * @property {PaletteActions} actions
 */

/** @typedef {{ group: string, label: string, hint?: string, run: () => void, sc: number }} Ranked */

/**
 * @param {string} query
 * @param {{ group: string, label: string, hint?: string, run: () => void, keywords?: string }} item
 * @returns {Ranked | null}
 */
function rank(query, { group, label, hint, run, keywords }) {
  const sc = Math.max(score(query, label), keywords ? score(query, keywords) - KEYWORD_PENALTY : -1);
  return sc > 0 ? { group, label, hint, run, sc } : null;
}

/** @param {PaletteInput} input @returns {Parameters<typeof rank>[1][]} Every candidate before ranking. */
function candidates({ pages, data, actions }) {
  const first = data.sessions[0]?.id;
  const act = (/** @type {string} */ label, /** @type {string} */ hint, /** @type {() => void} */ run, /** @type {string} */ keywords) => ({ group: 'Actions', label, hint, run, keywords });
  return [
    ...pages.map((p) => ({ group: 'Pages', label: `Go to ${p.title}`, hint: p.key ? `g ${p.key}` : '', run: () => actions.go(p.id), keywords: p.title })),
    act('Release this directory for 1 h', 'write', () => actions.go('approvals', { release: 'dir' }), 'scoped release directory'),
    ...(first ? [act('Release this session for 2 h', 'write', () => actions.go('approvals', { release: 'session', session: first }), 'scoped release session')] : []),
    act('Create typed approval', 'write', () => actions.go('approvals', { mode: 'typed' }), 'allow approve'),
    act('Try a command', 't', () => actions.go('rules', { try: '1' }), 'dry run explain'),
    ...(actions.armed() ? [] : [act('Enable changes', '', () => actions.enableChanges(), 'arm write')]),
    ...data.rules.map((r) => ({ group: 'Rules', label: r.id, hint: `${r.verdict} · ${r.source}`, run: () => actions.go('rules', { rule: r.id }), keywords: `${r.summary} ${r.tags.join(' ')}` })),
    ...data.sessions.map((s) => ({ group: 'Sessions', label: `${s.id} ${s.cwd}`, hint: s.host, run: () => actions.go('sessions', { session: s.id }) })),
    ...data.recent.slice(0, RECENT_LIMIT).map((e) => ({ group: 'Recent commands', label: e.cmd, hint: e.verdict, run: () => actions.openEntry(e.id) })),
  ];
}

/**
 * @param {PaletteInput} input
 * @returns {import('../components/palette/palette.js').PaletteItem[]}
 */
export function paletteItems(input) {
  const { query, data, actions } = input;
  const ranked = candidates(input).map((c) => rank(query, c)).filter((x) => x !== null).sort((a, b) => b.sc - a.sc);
  /** @type {Map<string, Ranked[]>} */
  const groups = new Map();
  for (const it of ranked) {
    const list = groups.get(it.group) ?? [];
    if (list.length < (query ? GROUP_LIMIT_QUERY : GROUP_LIMIT)) list.push(it);
    groups.set(it.group, list);
  }
  return [...auditHits(query, data, actions), ...[...groups.values()].flat()];
}

/**
 * Audit entries that match the words (or their synonyms), grouped by rule and by session, then a way into Search.
 * @param {string} query
 * @param {import('../api/types.js').PaletteData} data
 * @param {PaletteActions} actions
 * @returns {import('../components/palette/palette.js').PaletteItem[]}
 */
function auditHits(query, data, actions) {
  if (query.length < MIN_AUDIT_QUERY) return [];
  const q = query.toLowerCase();
  const terms = [q, ...(data.synonyms[q] ?? [])];
  const hits = data.entries.filter((e) => terms.some((t) => e.cmd.toLowerCase().includes(t) || e.rule.includes(t)));
  /** @type {import('../components/palette/palette.js').PaletteItem[]} */
  const out = [];
  const top = (/** @type {'rule' | 'session'} */ key) => {
    /** @type {Map<string, number>} */
    const counts = new Map();
    for (const e of hits) counts.set(e[key], (counts.get(e[key]) ?? 0) + 1);
    return [...counts].sort((a, b) => b[1] - a[1]);
  };
  for (const [rule, n] of top('rule').slice(0, AUDIT_RULES)) out.push({ group: 'Audit, grouped by rule', label: rule, hint: `${n} entries`, run: () => actions.go('activity', { rule }) });
  for (const [id, n] of top('session').slice(0, AUDIT_SESSIONS)) out.push({ group: 'Audit, grouped by session', label: `${id} ${data.sessions.find((s) => s.id === id)?.cwd ?? ''}`, hint: `${n} entries`, run: () => actions.go('sessions', { session: id }) });
  out.push({ group: 'Search', label: `Search everything for "${query}"`, hint: 'Enter', run: () => actions.go('search', { q: query }) });
  return out;
}
