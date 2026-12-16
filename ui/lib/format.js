import { i18n, t } from './i18n.js';

const SECONDS_PER_MINUTE = 60;
const SECONDS_PER_HOUR = 3600;
const MS = 1000;

/** @param {number} n */
const pad = (n) => (n < 10 ? `0${n}` : String(n));

/**
 * Remaining time as `mm:ss` or `Hh MMm`.
 * @param {number} ms
 * @returns {string}
 */
export function formatLeft(ms) {
  if (ms <= 0) return t('time.expired');
  const total = Math.floor(ms / MS);
  const hours = Math.floor(total / SECONDS_PER_HOUR);
  const minutes = Math.floor((total % SECONDS_PER_HOUR) / SECONDS_PER_MINUTE);
  const seconds = total % SECONDS_PER_MINUTE;
  return hours > 0 ? `${hours}h ${pad(minutes)}m` : `${pad(minutes)}:${pad(seconds)}`;
}

/**
 * Share as the design shows it: whole percent, `<1%` for a tiny non-zero share.
 * @param {number} part
 * @param {number} total
 * @returns {string}
 */
export function formatShare(part, total) {
  const p = (part / total) * 100;
  return `${p < 1 && part > 0 ? '<1' : String(Math.round(p))}%`;
}

/**
 * @param {number} n
 * @returns {string}
 */
export function formatCount(n) {
  return cached('n', {}).format(n);
}

const MS_PER_DAY = 86400000;

/** @type {Map<string, Intl.NumberFormat | Intl.DateTimeFormat>} Formatters are costly to build, so each locale builds one per kind. */
const formatters = new Map();

/**
 * @param {'n' | 'abs' | 'day' | 'dayyear'} kind
 * @param {Intl.DateTimeFormatOptions} options
 * @returns {Intl.NumberFormat & Intl.DateTimeFormat} The formatter of the active locale; it follows a language change because the locale is part of the key.
 */
function cached(kind, options) {
  const id = `${i18n.intl()}|${kind}`;
  let f = formatters.get(id);
  if (!f) {
    f = kind === 'n' ? new Intl.NumberFormat(i18n.intl()) : new Intl.DateTimeFormat(i18n.intl(), options);
    formatters.set(id, f);
  }
  return /** @type {Intl.NumberFormat & Intl.DateTimeFormat} */ (f);
}
const SECONDS = 1000;
const JUST_NOW_S = 10;

/** @param {number} ts @returns {string} `hh:mm:ss` in local time. */
export function formatClock(ts) {
  const d = new Date(ts);
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

/** @param {number} ts @returns {string} `hh:mm` in local time. */
export function formatHm(ts) {
  const d = new Date(ts);
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/**
 * Day label for list dividers: Today, Yesterday, then day and short month (`11 Dec`, `11. Dez.`, `11 дек.`). The year
 * is added only when the day is not in the current year, so the common case stays short.
 * @param {number} ts
 * @param {number} now
 * @returns {string}
 */
export function formatDay(ts, now) {
  const a = new Date(ts).toDateString();
  if (a === new Date(now).toDateString()) return t('time.today');
  if (a === new Date(now - MS_PER_DAY).toDateString()) return t('time.yesterday');
  const sameYear = new Date(ts).getFullYear() === new Date(now).getFullYear();
  return sameYear ? cached('day', { day: 'numeric', month: 'short' }).format(ts) : cached('dayyear', { day: 'numeric', month: 'short', year: 'numeric' }).format(ts);
}

/**
 * Time for a list that has no day dividers: `hh:mm` for today, else the day and `hh:mm` (the day above the time, `15 Dec` and `18:18` on two lines), so the order of
 * rows from several days reads at once.
 * @param {number} ts
 * @param {number} now
 * @returns {string}
 */
export function formatDateHm(ts, now) {
  if (new Date(ts).toDateString() === new Date(now).toDateString()) return formatHm(ts);
  const sameYear = new Date(ts).getFullYear() === new Date(now).getFullYear();
  const day = sameYear ? cached('day', { day: 'numeric', month: 'short' }) : cached('dayyear', { day: 'numeric', month: 'short', year: 'numeric' });
  return `${day.format(ts)}\n${formatHm(ts)}`;
}

/** @param {number} ts @returns {string} Date and time for a tooltip or a fact row. */
export function formatAbs(ts) {
  return cached('abs', { dateStyle: 'medium', timeStyle: 'short' }).format(ts);
}

/**
 * @param {number} ts
 * @param {number} now
 * @returns {string} In English `just now`, `12 s ago`, `5 min ago`, `3 h ago`, `2 d ago`. The words are messages, not
 * `Intl.RelativeTimeFormat`: its short forms read `12 sec. ago`, and the dashboard keeps its compact English forms.
 */
export function formatAgo(ts, now) {
  const s = Math.max(0, Math.round((now - ts) / SECONDS));
  if (s < JUST_NOW_S) return t('time.justNow');
  if (s < SECONDS_PER_MINUTE) return t('time.ago.seconds', { n: s });
  if (s < SECONDS_PER_HOUR) return t('time.ago.minutes', { n: Math.round(s / SECONDS_PER_MINUTE) });
  if (s < MS_PER_DAY / SECONDS) return t('time.ago.hours', { n: Math.round(s / SECONDS_PER_HOUR) });
  return t('time.ago.days', { n: Math.round(s / (MS_PER_DAY / SECONDS)) });
}

/** A home folder at the start of a path: the usual places on macOS, Linux and Windows. */
const HOME_FOLDER = /^(?:\/(?:Users|home)\/[^/]+|\/root|[A-Za-z]:\\Users\\[^\\]+)(?=[/\\]|$)/;

/**
 * The path as the dashboard names a project: a home folder is `~`, so the page never shows the name of the account.
 * A path that is not under a home folder, and one that already starts with `~`, stays as it is.
 * @param {string} path
 * @returns {string}
 */
export const homePath = (path) => path.replace(HOME_FOLDER, '~');

/** @param {string} id @returns {string} The first characters of a session id, without a `s-` prefix, as the lists show it. */
export const shortSession = (id) => (id.startsWith('s-') ? id.slice(2, 8) : id.slice(0, 6));
