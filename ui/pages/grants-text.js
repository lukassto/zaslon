/** The words of the Grants tab: lifetimes, ends, what a grant lowers, refusals, and the command that makes the same grant. */
import { i18n, t } from '../lib/i18n.js';
import { formatDay, formatHm } from '../lib/format.js';

const MIN_MS = 60000;
const HOUR_MS = 3600000;
const DAY_MS = 86400000;
const SHORT_FROM_DAYS = 2;
const SOON_MS = 30 * MIN_MS;

/** The lifetimes the sheet offers: id, seconds. `custom` and `forever` are chosen apart. */
export const PRESETS = /** @type {readonly (readonly [string, number])[]} */ (Object.freeze([['30m', 1800], ['2h', 7200], ['8h', 28800], ['1d', 86400], ['7d', 604800]]));
/** Seconds in a custom unit, by its id. */
export const UNITS = Object.freeze({ m: 60, h: 3600, d: 86400 });
export const GLOB_SUGGESTIONS = Object.freeze(['AGENTS.md', 'CLAUDE.md', '.husky/*', 'lefthook.yml', '.pre-commit-config.yaml']);

/** @param {number} seconds @returns {string} A lifetime as `30 min`, `2 h` or `7 d`. */
export function lifetimeText(seconds) {
  if (seconds % 86400 === 0) return t('grants.dur.days', { n: seconds / 86400 });
  if (seconds % 3600 === 0) return t('grants.dur.hours', { n: seconds / 3600 });
  return t('grants.dur.minutes', { n: Math.round(seconds / 60) });
}

/** @param {number} seconds @returns {string} A lifetime as the command line takes it: `30m`, `2h`, `7d`. */
export const lifetimeFlag = (seconds) => (seconds % 86400 === 0 ? `${seconds / 86400}d` : seconds % 3600 === 0 ? `${seconds / 3600}h` : `${Math.round(seconds / 60)}m`);

/** @param {number} ms @returns {string} Time left, in the two largest units that matter. */
export function leftText(ms) {
  if (ms < HOUR_MS) return t('grants.left.minutes', { n: Math.max(1, Math.round(ms / MIN_MS)) });
  if (ms < SHORT_FROM_DAYS * DAY_MS) {
    const h = Math.floor(ms / HOUR_MS);
    const m = Math.round((ms % HOUR_MS) / MIN_MS);
    return m ? t('grants.left.hours_minutes', { h, m }) : t('grants.left.hours', { h });
  }
  const d = Math.floor(ms / DAY_MS);
  const h = Math.round((ms % DAY_MS) / HOUR_MS);
  return h ? t('grants.left.days_hours', { d, h }) : t('grants.left.days', { d });
}

/** @param {number} ts @param {number} now @returns {string} `today 18:40`, else weekday, day and time. */
export function whenText(ts, now) {
  if (new Date(ts).toDateString() === new Date(now).toDateString()) return t('grants.when.today', { time: formatHm(ts) });
  const weekday = new Intl.DateTimeFormat(i18n.intl(), { weekday: 'short' }).format(ts);
  return t('grants.when.other', { weekday, day: formatDay(ts, now), time: formatHm(ts) });
}

/** @param {number} ts @param {number} now @returns {string} The time alone for today, else as `whenText`. */
export const whenShort = (ts, now) => (new Date(ts).toDateString() === new Date(now).toDateString() ? formatHm(ts) : whenText(ts, now));

/** @param {string[]} items @returns {string} `a`, `a and b`, `a, b and c`. */
export function listText(items) {
  if (items.length < 2) return items.join('');
  return t('grants.list.and', { head: items.slice(0, -1).join(', '), last: items[items.length - 1] });
}

/** @param {readonly string[]} lowers @returns {string[]} The plain words for what a grant lowers. */
export const lowersLabels = (lowers) => lowers.map((l) => t(`grants.lowers.${l}`));

/** @param {{ expires: string, forever: boolean, state: string }} g @param {number} now @returns {{ ends: string, soon: boolean, abs: string }} The two lines of the end cell. */
export function endsOf(g, now) {
  if (g.forever) return { ends: t('grants.forever'), soon: false, abs: '' };
  const end = Date.parse(g.expires);
  const abs = whenText(end, now);
  if (g.state === 'expired') return { ends: t('grants.expired_ago', { ago: leftText(now - end) }), soon: false, abs };
  const left = end - now;
  return { ends: t('grants.ends_in', { left: leftText(left) }), soon: left < SOON_MS, abs };
}

/** @param {{ globs: string[], scope: string, forever: boolean, total_seconds: number }} g @returns {string} The command that makes the same grant. */
export function commandOf(g) {
  const globs = g.globs.map((x) => `'${x}'`).join(' ');
  return `zaslon grant add ${globs} --under ${g.scope} ${g.forever ? '--forever' : `--for ${lifetimeFlag(g.total_seconds)}`}`;
}

/** @param {string} reason A code of the server. @returns {string} What is wrong with a folder, in plain words. */
export const scopeRefusal = (reason) => t(`grants.refused.scope.${reason}`);

/** @param {string} reason A code of the server. @param {string} [glob] @returns {string} What is wrong with a glob, in plain words. */
export const globRefusal = (reason, glob = '') => t(`grants.refused.glob.${reason}`, { glob });

/** @param {readonly string[]} broad @returns {string} The calm warning about globs that name no file. */
export const broadText = (broad) => t('grants.broad', { count: broad.length, globs: broad.join(', ') });

/**
 * The example lines of the review: what the grant lowers and what stays as it is, and for a broad glob a pair of paths that match and do not.
 * @param {{ dir: string, globs: string[], broad: readonly string[] }} p
 * @returns {[string, 'win' | 'dim'][]}
 */
export function previewLines({ dir, globs, broad }) {
  const sample = (/** @type {string} */ g) => g.replace(/\*\*/g, 'src').replace(/\/\*$/, '/pre-commit').replace(/[*?]/g, 'x');
  const word = (/** @type {string} */ key) => t(`grants.preview.${key}`).padEnd(10);
  /** @type {[string, 'win' | 'dim'][]} */
  const lines = globs.slice(0, 3).map((g) => [`${word('lowered')}${dir}/api/${sample(g)}`, 'win']);
  for (const p of [`${dir}/api/.git/hooks/pre-commit`, `${dir}/api/.env`, '~/other-project/AGENTS.md', '~/.zshrc']) lines.push([`${word('unchanged')}${p}`, 'dim']);
  for (const g of broad.slice(0, 2)) {
    const pure = /^[*/]+$/.test(g);
    lines.push([`${word('matches')}${dir}/api/sub/${pure ? 'notes.txt' : sample(g)}`, 'win']);
    lines.push([`${word('no_match')}${pure ? '~/other-project/notes.txt' : `${dir}/api/sub/${sample(g)}.bak`}`, 'dim']);
  }
  return lines;
}
