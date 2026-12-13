/** How the pages read an audit entry: who decided it, in words. */

/** @typedef {import('../api/types.js').Entry} Entry */

export const BY_LABELS = Object.freeze({ rule: 'rule', asked: 'asked', typed: 'typed approval', learned: 'learned', release: 'scoped release', monitor: 'monitor mode' });

/**
 * Who answered, as far as one event says. The log does not record a person's yes or no on the decision itself, so an
 * ask without an approval reads "asked"; the explain view adds whether the call ran afterwards.
 * @param {Entry} e
 * @returns {keyof typeof BY_LABELS}
 */
export function decidedBy(e) {
  if (e.monitored) return 'monitor';
  if (e.approval) return /^l-/.test(e.approval) ? 'learned' : /^r-/.test(e.approval) ? 'release' : 'typed';
  return e.verdict === 'ask' ? 'asked' : 'rule';
}
