/** The words of the trusted hosts tab: what a pattern covers and what the server said about it. The server sends codes and numbers, never sentences. */
import { t } from '../lib/i18n.js';

/** More addresses than this get a warning: a /16 is the widest range that reads as one's own network. */
const WIDE_ADDRESSES = 65536;

/** @typedef {{ type: string, addresses: number, first: string, last: string, domain: string }} PatternFacts */

/** @param {PatternFacts} p @returns {string} The kind of pattern, as a short label. */
export const typeLabel = (p) => t(`trusted.type.${p.type}`);

/** @param {PatternFacts} p @returns {string} What the pattern covers, in a few words. */
export function scopeOf(p) {
  switch (p.type) {
    case 'cidr': return p.addresses ? t('trusted.scope.cidr', { n: p.addresses }) : t('trusted.scope.cidr6');
    case 'wildcard': return t('trusted.scope.wildcard', { domain: p.domain });
    case 'ip': return t('trusted.scope.ip');
    default: return t('trusted.scope.host');
  }
}

/** @param {PatternFacts} p @returns {string} The sentence under the field: what the pattern matches. */
export function matchesOf(p) {
  switch (p.type) {
    case 'cidr': return p.addresses ? t('trusted.preview.cidr', { n: p.addresses, first: p.first, last: p.last }) : t('trusted.preview.cidr6');
    case 'wildcard': return t('trusted.preview.wildcard', { domain: p.domain });
    case 'ip': return t('trusted.preview.ip');
    default: return t('trusted.preview.host');
  }
}

/**
 * @typedef {PatternFacts & { state: string, issue: string, detail: string, canonical: string }} Check
 */

/**
 * The line under the field for one answer of the server.
 * @param {Check} c
 * @returns {{ tone: 'ok' | 'warn' | 'bad', text: string, type: string }}
 */
export function previewOf(c) {
  if (c.issue === 'refused') {
    const [code, n] = c.detail.split(':');
    return { tone: 'bad', text: t(`trusted.refused.${code}`, { n: Number(n ?? 0) }), type: '' };
  }
  const type = typeLabel(c);
  if (c.issue === 'duplicate') return { tone: 'warn', text: t('trusted.warn.duplicate'), type: '' };
  if (c.issue === 'covered') return { tone: 'warn', text: t('trusted.warn.covered', { by: c.detail }), type };
  if (c.type === 'cidr' && c.addresses > WIDE_ADDRESSES) return { tone: 'warn', text: t('trusted.warn.wide', { n: c.addresses }), type };
  return { tone: 'ok', text: matchesOf(c), type };
}
