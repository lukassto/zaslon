// Shared by the catalogue tests: renders every component, variant and state from the manifest.
import { MANIFEST } from '../../manifest.js';

/**
 * @typedef {{ label: string, entry: (typeof MANIFEST)[number], props: Record<string, unknown> }} Case
 */

/** @returns {Case[]} One case for the sample, one per variant value and one per state of every component. */
export function cases() {
  /** @type {Case[]} */
  const out = [];
  for (const entry of MANIFEST) {
    out.push({ label: `${entry.name} sample`, entry, props: entry.sample });
    for (const [prop, values] of Object.entries(entry.variants)) {
      for (const value of values) out.push({ label: `${entry.name} ${prop}=${value}`, entry, props: { ...entry.sample, [prop]: value } });
    }
    for (const state of entry.states) out.push({ label: `${entry.name} state ${state.name}`, entry, props: { ...entry.sample, ...state.props } });
  }
  return out;
}

/**
 * @param {Node} root
 * @returns {Element[]}
 */
export function elementsOf(root) {
  if (root.nodeType !== 1) return [];
  const el = /** @type {Element} */ (root);
  return [el, ...el.querySelectorAll('*')];
}

/** Elements a user can operate; each must sit inside a catalogue block. */
export const INTERACTIVE = 'button, a[href], input, select, textarea, dialog, summary, [role="switch"], [role="tab"]';
