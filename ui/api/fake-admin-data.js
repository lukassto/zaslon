/** Static sample data of the fake admin API: suggestions, held-back patterns, health checks, log lines and the user policy. */

const DAY = 86400000;
export const PROJECTS = Object.freeze(['~/work/payments-api', '~/work/website', '~/work/zaslon-demo']);

/** @param {number} now */
export function makeSuggestions(now) {
  /** @param {[string, string, string, number, number, number]} r */
  const s = ([id, rule, shape, runs, days, ago]) => ({
    id, rule, pack: rule.split('.')[0], shape, tool: 'Bash', project: PROJECTS[0], runs, distinct_days: days,
    first_seen: new Date(now - 14 * DAY).toISOString(), last_seen: new Date(now - ago).toISOString(), suggested_lifetime_seconds: 14 * 86400,
    reason: `${runs} asks on ${days} days, always answered yes.`,
    why_suggested: { text: 'Suggested after repeated asks on different days.', min_runs: 5, min_distinct_days: 3, window_days: 14 }, classify: '',
  });
  return [
    s(['ln-1', 'pkg.install-frozen', 'pnpm install --frozen-lockfile', 23, 9, 2 * 3600000]),
    s(['ln-2', 'git.push-force', 'git push --force-with-lease origin feat/*', 8, 4, 26 * 3600000]),
    s(['ln-3', 'net.curl-post', 'curl -X POST https://hooks.example.com/notify', 6, 3, 3 * DAY]),
  ];
}

export const HELD_BACK = Object.freeze([
  { shape: 'docker compose up -d', project: '~/work/payments-api', reason: 'Below the ask threshold: 3 asks on 2 days. Two more asks on a third day.' },
  { shape: 'git clean -fd', project: '~/work/website', reason: 'All on one day. A burst is not a habit.' },
  { shape: 'cat ~/.config/gh/hosts.yml', project: '~/work/zaslon-demo', reason: 'Credential reads are never suggested.' },
  { shape: 'make deploy-staging', project: '~/work/payments-api', reason: 'One ask short of the threshold.' },
]);

export const CHECKS = Object.freeze([
  { id: 'hook', status: 'ok', message: 'Hook installed and reachable', fix: '' },
  { id: 'policy', status: 'ok', message: 'User policy loads, 12 examples pass', fix: '' },
  { id: 'chain', status: 'ok', message: 'Audit chain verifies', fix: '' },
  { id: 'index', status: 'warn', message: 'Search index is behind the audit log by 14 entries', fix: 'zaslon ui index --rebuild' },
  { id: 'update', status: 'warn', message: 'A newer release is available, update stays manual', fix: 'zaslon update' },
]);

/** @param {number} now @returns {{ time: string, level: string, component: string, event: string, fields: Record<string, string> }[]} */
export function makeLog(now) {
  const rows = [['info', 'hook', 'decision', 'hook_ms=3.2'], ['info', 'hook', 'decision', 'hook_ms=2.9'], ['warn', 'ui', 'index_stale', 'behind=14'], ['error', 'ui', 'auth_failed', 'reason=no-header status=403'], ['info', 'learn', 'scan', 'suggestions=3']];
  return rows.map(([level, component, event, f], i) => ({ time: new Date(now - (rows.length - i) * 37000).toISOString(), level, component, event, fields: Object.fromEntries([f.split('=')]) }));
}

export const USER_POLICY = `version: 1
rules:
  - id: user.terraform-apply
    commands: [terraform]
    words: [apply]
    verdict: ask
    reason: "terraform apply changes real infrastructure."
    examples:
      match:
        - "terraform apply"
      not_match:
        - "terraform plan"
`;

export const DRAFT_EXAMPLES = Object.freeze(['Never force push to main or master', 'Ask me before kubectl delete in prod', 'Allow `docker compose up` without asking', 'Deny curl piped into a shell']);
