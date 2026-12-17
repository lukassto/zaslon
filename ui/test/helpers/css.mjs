// CSS helpers for the stylesheet and token tests.
import { readFileSync, readdirSync } from 'node:fs';
import postcss from 'postcss';

export const ROOT = new URL('../../', import.meta.url).pathname;

/** @returns {{ file: string, text: string }[]} Component stylesheets and the shared ones. */
export function stylesheets() {
  const out = readdirSync(`${ROOT}components`).flatMap((d) => readdirSync(`${ROOT}components/${d}`).filter((f) => f.endsWith('.css')).map((f) => `components/${d}/${f}`));
  for (const f of ['css/base.css', 'css/motion.css', 'css/layers.css']) out.push(f);
  return out.map((file) => ({ file, text: readFileSync(`${ROOT}${file}`, 'utf8') }));
}

/**
 * Visits every rule with its at-rule context.
 * @param {string} text
 * @param {(rule: postcss.Rule, context: string[]) => void} visit
 */
export function eachRule(text, visit) {
  const walk = (/** @type {postcss.Container} */ node, /** @type {string[]} */ ctx) => {
    node.each((child) => {
      if (child.type === 'rule') visit(child, ctx);
      else if (child.type === 'atrule' && child.nodes && child.name !== 'keyframes') walk(child, [...ctx, `@${child.name} ${child.params}`]);
    });
  };
  walk(postcss.parse(text), []);
}

/**
 * The block-and-part classes of the last compound of a selector: the element the rule styles.
 * @param {string} selector
 * @returns {string[]}
 */
export function subjectClasses(selector) {
  const compounds = selector.trim().split(/\s*[>+~]\s*|\s+(?![^[]*\])/);
  const last = compounds[compounds.length - 1] ?? '';
  return [...last.matchAll(/\.(z-[a-z0-9]+(?:__[a-z0-9]+)?)/g)].map((m) => m[1]);
}

/** @param {string} text @returns {Map<string, string>} Custom property definitions of one text, last wins. */
export function definitions(text) {
  const map = new Map();
  for (const m of text.matchAll(/(--[a-z0-9-]+):\s*([^;]+);/g)) map.set(m[1], m[2].trim());
  return map;
}
