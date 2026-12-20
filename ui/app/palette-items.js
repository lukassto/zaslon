/** What the command palette offers for a query: pages, actions, rules, sessions, recent commands and audit hits. */
import { t } from '../lib/i18n.js';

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
  const hay = text.toLowerCase();
  if (!q) return 1;
  const at = hay.indexOf(q);
  if (at > -1) return 100 - at;
  let i = 0;
  let s = 0;
  let last = -2;
  for (let j = 0; j < hay.length && i < q.length; j++) {
    if (hay[j] !== q[i]) continue;
    s += (j === last + 1 ? 3 : 1) + (j === 0 || WORD_START.test(hay[j - 1]) ? 2 : 0);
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
 * @property {() => void} toggleConsole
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
  const act = (/** @type {string} */ label, /** @type {string} */ hint, /** @type {() => void} */ run, /** @type {string} */ keywords) => ({ group: t('palette.group.actions'), label, hint, run, keywords });
  const write = t('palette.hint.write');
  return [
    ...pages.map((p) => ({ group: t('palette.group.pages'), label: t('palette.go_to', { title: p.title }), hint: p.key ? `g ${p.key}` : '', run: () => actions.go(p.id), keywords: p.title })),
    act(t('palette.action.release_dir'), write, () => actions.go('approvals', { release: 'dir' }), t('palette.keywords.release_dir')),
    ...(first ? [act(t('palette.action.release_session'), write, () => actions.go('approvals', { release: 'session', session: first }), t('palette.keywords.release_session'))] : []),
    act(t('palette.action.typed_approval'), write, () => actions.go('approvals', { mode: 'typed' }), t('palette.keywords.typed_approval')),
    act(t('palette.action.try'), 't', () => actions.go('rules', { try: '1' }), t('palette.keywords.try')),
    act(t('palette.action.console'), 'c', () => actions.toggleConsole(), t('palette.keywords.console')),
    ...(actions.armed() ? [] : [act(t('palette.action.enable'), '', () => actions.enableChanges(), t('palette.keywords.enable'))]),
    ...data.rules.map((r) => ({ group: t('palette.group.rules'), label: r.id, hint: `${r.verdict} · ${r.source}`, run: () => actions.go('rules', { rule: r.id }), keywords: `${r.summary} ${r.tags.join(' ')}` })),
    ...data.sessions.map((s) => ({ group: t('palette.group.sessions'), label: `${s.id} ${s.cwd}`, hint: s.host, run: () => actions.go('sessions', { session: s.id }) })),
    ...data.recent.slice(0, RECENT_LIMIT).map((e) => ({ group: t('palette.group.recent'), label: e.cmd, hint: e.verdict, run: () => actions.openEntry(e.id) })),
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

const DECISION_LIMIT = 6;

/**
 * The decisions that the server found for the words, newest group first, as palette items that open the explanation.
 * @param {import('../api/types.js').SearchResult} result
 * @param {PaletteActions} actions
 * @returns {import('../components/palette/palette.js').PaletteItem[]}
 */
export function decisionItems(result, actions) {
  return result.groups.flatMap((g) => g.entries).slice(0, DECISION_LIMIT).map((e) => ({ group: t('palette.group.decisions'), label: e.cmd, hint: `${e.verdict} · ${e.rule}`, run: () => actions.openEntry(e.id) }));
}

/**
 * Audit entries that match the words (or their synonyms), grouped by rule and by session.
 * @param {string} query
 * @param {import('../api/types.js').PaletteData} data
 * @param {PaletteActions} actions
 * @returns {import('../components/palette/palette.js').PaletteItem[]}
 */
function auditHits(query, data, actions) {
  if (query.length < MIN_AUDIT_QUERY) return [];
  const q = query.toLowerCase();
  const terms = [q, ...(data.synonyms[q] ?? [])];
  const hits = data.entries.filter((e) => terms.some((term) => e.cmd.toLowerCase().includes(term) || e.rule.includes(term)));
  /** @type {import('../components/palette/palette.js').PaletteItem[]} */
  const out = [];
  const top = (/** @type {'rule' | 'session'} */ key) => {
    /** @type {Map<string, number>} */
    const counts = new Map();
    for (const e of hits) counts.set(e[key], (counts.get(e[key]) ?? 0) + 1);
    return [...counts].sort((a, b) => b[1] - a[1]);
  };
  for (const [rule, n] of top('rule').slice(0, AUDIT_RULES)) out.push({ group: t('palette.group.audit_rule'), label: rule, hint: t('palette.entries', { n }), run: () => actions.go('activity', { rule }) });
  for (const [id, n] of top('session').slice(0, AUDIT_SESSIONS)) out.push({ group: t('palette.group.audit_session'), label: `${id} ${data.sessions.find((s) => s.id === id)?.cwd ?? ''}`, hint: t('palette.entries', { n }), run: () => actions.go('sessions', { session: id }) });
  return out;
}
