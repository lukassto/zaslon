/**
 * The search of the fake server. It does what the real server does (`internal/uiapp/search.go`): the words of the
 * question are widened by the synonym table, a rule group is a rule whose text holds a word, a session group is a
 * session with a call that matches a word, and the groups come one page at a time over a cursor.
 */

/** The fake's copy of the synonym table of the server's configuration (`internal/uiapp/data/uiapp.yaml`). */
export const FAKE_SYNONYMS = Object.freeze({
  kubernetes: ['kubectl', 'k8s', 'kubeconfig'], k8s: ['kubectl', 'kubernetes'], secrets: ['secret', 'credentials', 'env', 'ssh'],
  credentials: ['secrets', 'aws', 'ssh'], force: ['force', 'push', 'reset'], delete: ['rm', 'delete', 'drop'],
  install: ['pnpm', 'npm', 'pkg'], deploy: ['deploy', 'prod'],
});

const MIN_TERM = 2;
const WHY_TERMS = 3;
const RULE_EXAMPLES = 3;
const SESSION_EXAMPLES = 4;
const TYPED_SCORE = 2;
const SYNONYM_SCORE = 1;
/** Page length when the request names none. */
export const DEFAULT_GROUPS = 50;

/** @typedef {import('./types.js').WireEvent} WireEvent */
/** @typedef {{ term: string, via: string }} Word */

/** @param {string} text @returns {string[]} */
const termsOf = (text) => text.toLowerCase().split(/[^a-z0-9._-]+/).filter((t) => t.length >= MIN_TERM);

/** @param {string[]} typed @returns {Word[]} The typed words, then each synonym once with the word it stands for. */
function expand(typed) {
  /** @type {Word[]} */
  const out = typed.map((term) => ({ term, via: '' }));
  for (const t of typed) {
    for (const x of /** @type {Record<string, string[]>} */ (FAKE_SYNONYMS)[t] ?? []) if (!out.some((w) => w.term === x)) out.push({ term: x, via: t });
  }
  return out;
}

/** @param {readonly any[]} rules @param {Word[]} words */
function rank(rules, words) {
  return rules.map((r) => {
    const hay = `${r.id} ${r.summary} ${r.pack}`.toLowerCase();
    const matched = words.filter((w) => hay.includes(w.term));
    return { r, matched, score: matched.reduce((n, w) => n + (w.via ? SYNONYM_SCORE : TYPED_SCORE), 0) };
  }).filter((x) => x.score > 0).sort((a, b) => b.score - a.score);
}

/** @param {{ events: readonly WireEvent[], rules: readonly any[], sessions: readonly any[] }} world @param {Word[]} words @param {(e: WireEvent) => boolean} inProject @returns {any[]} */
function sessionGroups(world, words, inProject) {
  const hits = world.events.filter((e) => e.event === 'pre' && e.session && inProject(e) && words.some((w) => `${e.preview} ${e.shape} ${e.rule}`.toLowerCase().includes(w.term)));
  /** @type {Map<string, WireEvent[]>} */
  const by = new Map();
  for (const e of hits) by.set(e.session, [...(by.get(e.session) ?? []), e]);
  return [...by].map(([key, items]) => ({ kind: 'session', key, count: items.length, items: items.slice(0, SESSION_EXAMPLES), rule: null, session: world.sessions.find((s) => s.id === key) ?? null, matched: [] }));
}

/**
 * @param {{ events: readonly WireEvent[], rules: readonly any[], sessions: readonly any[] }} world
 * @param {URLSearchParams} q
 */
export function fakeSearch(world, q) {
  const words = expand(termsOf(q.get('q') ?? ''));
  const empty = { query: q.get('q') ?? '', rules: 0, groups: [], next_cursor: '', total_groups: 0 };
  if (!words.length) return empty;
  const ranked = rank(world.rules, words);
  const projects = (q.get('project') ?? '').split(',').filter(Boolean);
  /** @param {WireEvent} e */
  const inProject = (e) => !projects.length || projects.includes(e.project);
  const groups = q.get('group') === 'session' ? sessionGroups(world, words, inProject) : ranked.map(({ r, matched }) => {
    const calls = world.events.filter((e) => e.event === 'pre' && e.rule === r.id && inProject(e));
    return { kind: 'rule', key: r.id, count: calls.length, items: calls.slice(0, RULE_EXAMPLES), rule: { id: r.id, verdict: r.verdict, source: r.source, summary: r.summary }, session: null, matched: matched.slice(0, WHY_TERMS) };
  });
  const limit = Number(q.get('limit') || DEFAULT_GROUPS);
  const at = Number(q.get('cursor') || 0);
  return { ...empty, rules: ranked.length, groups: groups.slice(at, at + limit), next_cursor: at + limit < groups.length ? String(at + limit) : '', total_groups: groups.length };
}
