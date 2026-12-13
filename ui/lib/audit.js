/** How the pages read an audit entry: who decided it, in words. */

/** @typedef {import('../api/types.js').Entry} Entry */

/** The words for each decider the server names in `decided_by`, plus `asked` for an entry that has no answer yet. */
export const BY_LABELS = Object.freeze({
  rule: 'automatic rule',
  human_yes: 'you said yes',
  human_no: 'you said no',
  asked: 'asked',
  approval: 'typed approval',
  learned: 'learned',
  release: 'scoped release',
  tool_class: 'tool class',
  monitor: 'monitor mode',
  ui: 'confirmed in the UI',
  cli: 'confirmed in the terminal',
});

/** @param {string} key @returns {key is keyof typeof BY_LABELS} */
const known = (key) => Object.hasOwn(BY_LABELS, key);

/**
 * Who answered, as far as one event says. The server derives `decided_by` from the log; an entry that carries none
 * (a live entry, a dry run) is read from its own fields. The log does not record a person's yes or no on the decision
 * itself, so an ask without an approval reads "asked" until the call is seen to run.
 * @param {Entry} e
 * @returns {keyof typeof BY_LABELS}
 */
export function decidedBy(e) {
  if (e.decidedBy && known(e.decidedBy)) return e.decidedBy;
  if (e.monitored) return 'monitor';
  if (e.approval) return /^l-/.test(e.approval) ? 'learned' : /^r-/.test(e.approval) ? 'release' : 'approval';
  return e.verdict === 'ask' ? 'asked' : 'rule';
}

/** Names for the host programs the log can name; any other host shows as it is written. */
const HOSTS = Object.freeze(/** @type {Record<string, string>} */ ({ 'claude-code': 'Claude Code', codex: 'Codex CLI', gemini: 'Gemini CLI', hermes: 'Hermes' }));

/** @param {string | undefined} host @returns {string} The name of the agent that a host is, empty when the log does not say. */
export const hostLabel = (host) => (host ? (HOSTS[host] ?? host) : '');
