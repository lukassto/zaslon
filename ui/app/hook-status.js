/** The doctor checks that say whether the guard is active: the old single `hook` id and every `host.hook.<event>`. */
const HOOK_CHECK = /^(hook$|host\.hook\.)/;

/**
 * The footer of the sidebar and the Health page read the same doctor result. A hook check that warns is as much a
 * problem as one that fails: Claude Code runs that event unguarded.
 * @param {readonly { id: string, status: string }[]} checks
 * @returns {boolean} True when no hook check warns or fails.
 */
export function hookHealthy(checks) {
  return !checks.some((c) => HOOK_CHECK.test(c.id) && c.status !== 'ok');
}
