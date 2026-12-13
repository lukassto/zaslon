/** The words of a Needs-you card per kind of item. The server sends a title and a detail; what Approve and Dismiss do is said here. */

/**
 * @type {Readonly<Record<import('./types.js').WireNeed['kind'], { type: import('./types.js').Need['type'], approve: string, dismiss: string, loosens: string | null }>>}
 */
export const NEED_TEXT = Object.freeze({
  learn_suggestion: { type: 'learn', approve: 'allow this shape, matching asks run without a prompt', dismiss: 'Dismiss and do not suggest this shape again', loosens: 'matching asks run without a prompt.' },
  tool_classification: { type: 'toolclass', approve: 'Judge it like Bash: its command field goes through the same rules', dismiss: 'Keep treating it as an unknown tool and do not ask again', loosens: 'its calls are classified by the Bash rules instead of always asking.' },
  probation_result: { type: 'probation', approve: 'Reinstate: create a new release for the remaining time, same scope', dismiss: 'Keep it suspended and drop it', loosens: 'asks in this scope run without a prompt again.' },
  release_expiring: { type: 'expiring', approve: 'Create a new one with the same scope and duration (releases cannot be extended)', dismiss: 'Let it end, do not remind me', loosens: 'asks in this scope keep running without a prompt.' },
  taint: { type: 'taint', approve: 'Clear the taint', dismiss: 'Keep the taint, do not remind me', loosens: 'this session may use approvals and releases again.' },
  health: { type: 'health', approve: 'Acknowledge and hide this notice', dismiss: 'Dismiss this notice, do not show it again', loosens: null },
});

/** Where the Open button of a card goes. */
export const NEED_PAGE = Object.freeze({
  learn_suggestion: 'learn', tool_classification: 'learn', probation_result: 'approvals', release_expiring: 'approvals', taint: 'sessions', health: 'health',
});

/** @param {import('./types.js').WireNeed} n */
export function kickerOf(n) {
  if (n.kind === 'health') return n.severity === 'critical' ? 'Health problem' : 'Health notice';
  /** @type {Record<string, string>} */
  const kickers = { learn_suggestion: 'Learn suggestion', tool_classification: 'Unknown tool', probation_result: 'Release suspended', release_expiring: 'Ending soon', taint: 'Tainted session' };
  return kickers[n.kind];
}
