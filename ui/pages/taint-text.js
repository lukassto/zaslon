/** The words about why a session is untrusted. The server sends the kind and a reference, never a sentence. */
import { t } from '../lib/i18n.js';

const KINDS = Object.freeze(new Set(['web', 'mcp', 'file', 'bash-network']));

/**
 * @param {readonly { kind: string, ref: string }[]} sources
 * @returns {string} The reason in one line, from the first source and a count of the others.
 */
export function reasonOf(sources) {
  const first = sources[0];
  if (!first) return t('taint.reason.unknown');
  const kind = KINDS.has(first.kind) ? first.kind : 'other';
  const line = t(`taint.reason.${kind}`, { ref: first.ref });
  return sources.length > 1 ? t('taint.reason.more', { reason: line, n: sources.length - 1 }) : line;
}

/** @param {string} id A session id, as the audit shows it. @returns {string} The command that does the same as the release. */
export const clearCommand = (id) => `zaslon taint clear --session ${id}`;
