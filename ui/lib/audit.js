/** How the pages read an audit entry: who decided it, in words. */

import { t } from './i18n.js';

/** @typedef {import('../api/types.js').Entry} Entry */

/**
 * The words for each decider the server names in `decided_by`, plus `asked` for an entry that has no answer yet.
 * Getters, so each word is looked up when a page shows it and follows the language.
 */
export const BY_LABELS = Object.freeze({
  get rule() {
    return t('audit.by.rule');
  },
  get human_yes() {
    return t('audit.by.human_yes');
  },
  get human_no() {
    return t('audit.by.human_no');
  },
  get asked() {
    return t('audit.by.asked');
  },
  get approval() {
    return t('audit.by.approval');
  },
  get learned() {
    return t('audit.by.learned');
  },
  get release() {
    return t('audit.by.release');
  },
  get tool_class() {
    return t('audit.by.tool_class');
  },
  get monitor() {
    return t('audit.by.monitor');
  },
  get ui() {
    return t('audit.by.ui');
  },
  get cli() {
    return t('audit.by.cli');
  },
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

/** @param {string | undefined} dir @returns {string} The last folder of a project directory (`payments-api` for `~/work/payments-api`), empty when there is none. */
export const projectName = (dir) => (dir ?? '').split('/').filter(Boolean).at(-1) ?? '';
