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
  if (ms <= 0) return 'expired';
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
  return n.toLocaleString('en-GB');
}

const MS_PER_DAY = 86400000;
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
 * Day label for list headings: Today, Yesterday, then a short date.
 * @param {number} ts
 * @param {number} now
 * @returns {string}
 */
export function formatDay(ts, now) {
  const a = new Date(ts).toDateString();
  if (a === new Date(now).toDateString()) return 'Today';
  if (a === new Date(now - MS_PER_DAY).toDateString()) return 'Yesterday';
  return new Date(ts).toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' });
}

/** @param {number} ts @returns {string} Date and time for a tooltip or a fact row. */
export function formatAbs(ts) {
  return new Date(ts).toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'short' });
}

/**
 * @param {number} ts
 * @param {number} now
 * @returns {string} `just now`, `12 s ago`, `5 min ago`, `3 h ago`, `2 d ago`.
 */
export function formatAgo(ts, now) {
  const s = Math.max(0, Math.round((now - ts) / SECONDS));
  if (s < JUST_NOW_S) return 'just now';
  if (s < SECONDS_PER_MINUTE) return `${s} s ago`;
  if (s < SECONDS_PER_HOUR) return `${Math.round(s / SECONDS_PER_MINUTE)} min ago`;
  if (s < MS_PER_DAY / SECONDS) return `${Math.round(s / SECONDS_PER_HOUR)} h ago`;
  return `${Math.round(s / (MS_PER_DAY / SECONDS))} d ago`;
}

/** @param {string} id @returns {string} The first characters of a session id, without a `s-` prefix, as the lists show it. */
export const shortSession = (id) => (id.startsWith('s-') ? id.slice(2, 8) : id.slice(0, 6));
