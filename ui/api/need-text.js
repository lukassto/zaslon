import { t } from '../lib/i18n.js';

/** What a Needs-you card is: its style and where its Open button goes. The server sends the title, the facts and what Approve and Dismiss do. */

/**
 * @type {Readonly<Record<import('./types.js').WireNeed['kind'], { type: import('./types.js').Need['type'] }>>}
 */
export const NEED_TEXT = Object.freeze({
  learn_suggestion: { type: 'learn' },
  tool_classification: { type: 'toolclass' },
  probation_result: { type: 'probation' },
  release_expiring: { type: 'expiring' },
  taint: { type: 'taint' },
  health: { type: 'health' },
});

/** Where the Open button of a card goes. */
export const NEED_PAGE = Object.freeze({
  learn_suggestion: 'learn', tool_classification: 'learn', probation_result: 'approvals', release_expiring: 'approvals', taint: 'sessions', health: 'health',
});

/** @param {import('./types.js').WireNeed} n */
export function kickerOf(n) {
  if (n.kind === 'health') return t(n.severity === 'critical' ? 'need.kicker.health_critical' : 'need.kicker.health_notice');
  return t(`need.kicker.${n.kind}`);
}
