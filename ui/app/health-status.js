/** The doctor result as the sidebar and the Health dot show it: a failing check is red, a warning amber, otherwise green. */

/**
 * @param {Pick<import('../api/types.js').Health, 'summary'>} health
 * @returns {'ok' | 'warn' | 'fail'}
 */
export function statusOf(health) {
  if (health.summary.fail > 0) return 'fail';
  return health.summary.warn > 0 ? 'warn' : 'ok';
}
