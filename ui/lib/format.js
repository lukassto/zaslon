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
