/**
 * What the Search page offers when it has nothing to show. The labels follow the language and live in the catalogue
 * (`search.suggestion.<key>`); the words do not, because the synonym table the server searches with is English, so a
 * chip in any language runs the English query.
 */
export const SEARCH_EXAMPLES = Object.freeze({
  /** Starting points, shown as chips before a search and after one that found nothing. */
  suggestions: Object.freeze([
    { key: 'kubernetes_secrets', words: ['kubernetes', 'secrets'] },
    { key: 'force_push', words: ['force', 'push'] },
    { key: 'install', words: ['install'] },
    { key: 'deploy_prod', words: ['deploy', 'prod'] },
    { key: 'dotenv', words: ['.env'] },
  ]),
  /** A rule id that the hint of an empty result names as a kind of query. */
  ruleId: 'git.push-force',
});
