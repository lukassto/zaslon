import { t } from '../lib/i18n.js';

/** The deciders the server names in `decided_by`, plus `asked`: the codes this page maps to words. */
const DECIDERS = Object.freeze(['rule', 'human_yes', 'human_no', 'asked', 'approval', 'learned', 'release', 'tool_class', 'monitor', 'ui', 'cli']);

/**
 * @param {string} key A `decided_by` code.
 * @returns {string | undefined} The words for the decider, undefined for a code this build does not know.
 */
export function decidedByLabel(key) {
  return DECIDERS.includes(key) ? t(`activity.decided_by.${key}`) : undefined;
}
