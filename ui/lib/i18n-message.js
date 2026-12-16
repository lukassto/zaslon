/**
 * A strict subset of ICU MessageFormat: `{name}`, `{n, number}`, `{n, plural, one {# file} other {# files}}` and
 * `{kind, select, a {..} other {..}}`. Messages are parsed once into a small tree and rendered per call. A syntax
 * error throws `MessageSyntaxError`; the runtime catches it so one bad string never breaks a page, and the i18n
 * check fails the build instead.
 */

export class MessageSyntaxError extends Error {}

/**
 * @typedef {{ type: 'text', value: string }
 *   | { type: 'arg', name: string, format: 'plain' | 'number' }
 *   | { type: 'pound' }
 *   | { type: 'plural', name: string, cases: Record<string, Node[]> }
 *   | { type: 'select', name: string, cases: Record<string, Node[]> }} Node
 * @typedef {{ src: string, i: number }} Cursor
 * @typedef {{ plural: (n: number) => string, number: (n: number) => string, text: (s: string) => string }} Env How a locale counts, writes numbers and (for the pseudo-locale) rewrites text.
 */

const PLURAL_SELECTOR = /^(?:zero|one|two|few|many|other|=\d+)$/;
const NAME = /[A-Za-z0-9_]+/y;

/** @param {Cursor} c @param {string} why @returns {never} */
function fail(c, why) {
  throw new MessageSyntaxError(`${why} at ${c.i} in "${c.src}"`);
}

/** @param {Cursor} c */
function space(c) {
  while (c.i < c.src.length && /\s/.test(c.src[c.i])) c.i++;
}

/** @param {Cursor} c @param {string} ch */
function expect(c, ch) {
  space(c);
  if (c.src[c.i] !== ch) fail(c, `expected "${ch}"`);
  c.i++;
}

/** @param {Cursor} c @param {RegExp} re @param {string} what @returns {string} */
function word(c, re, what) {
  space(c);
  re.lastIndex = c.i;
  const m = re.exec(c.src);
  if (!m) fail(c, `expected ${what}`);
  c.i += m[0].length;
  return m[0];
}

/**
 * Apostrophes follow ICU's lenient rule: a quote only starts before `{` or `}`, `''` is one apostrophe, and any
 * other apostrophe is text, so English contractions need no escaping.
 * @param {Cursor} c @returns {string} The literal text the quote stands for.
 */
function quoted(c) {
  const next = c.src[c.i + 1];
  if (next === "'") {
    c.i += 2;
    return "'";
  }
  if (next !== '{' && next !== '}') {
    c.i++;
    return "'";
  }
  const end = c.src.indexOf("'", c.i + 1);
  const body = c.src.slice(c.i + 1, end < 0 ? c.src.length : end);
  c.i = end < 0 ? c.src.length : end + 1;
  return body;
}

/** @param {Cursor} c @param {boolean} nested @param {boolean} inPlural @returns {Node[]} */
function nodes(c, nested, inPlural) {
  /** @type {Node[]} */
  const out = [];
  let text = '';
  const flush = () => {
    if (text) out.push({ type: 'text', value: text });
    text = '';
  };
  while (c.i < c.src.length) {
    const ch = c.src[c.i];
    if (ch === '}') {
      if (!nested) fail(c, 'unmatched "}"');
      break;
    }
    if (ch === "'") text += quoted(c);
    else if (ch === '{') {
      flush();
      out.push(argument(c, inPlural));
    } else if (ch === '#' && inPlural) {
      flush();
      out.push({ type: 'pound' });
      c.i++;
    } else {
      text += ch;
      c.i++;
    }
  }
  flush();
  return out;
}

/** @param {Cursor} c @param {boolean} plural @param {boolean} inPlural @returns {Record<string, Node[]>} */
function cases(c, plural, inPlural) {
  /** @type {Record<string, Node[]>} */
  const out = {};
  for (;;) {
    space(c);
    if (c.src[c.i] === '}') break;
    const selector = word(c, /=\d+|[A-Za-z]+/y, 'a case');
    if (plural && !PLURAL_SELECTOR.test(selector)) fail(c, `unknown plural case "${selector}"`);
    if (selector in out) fail(c, `duplicate case "${selector}"`);
    expect(c, '{');
    out[selector] = nodes(c, true, plural || inPlural);
    expect(c, '}');
  }
  if (!out.other) fail(c, 'missing "other" case');
  return out;
}

/** @param {Cursor} c @param {boolean} inPlural @returns {Node} */
function argument(c, inPlural) {
  c.i++;
  const name = word(c, NAME, 'an argument name');
  space(c);
  if (c.src[c.i] === '}') {
    c.i++;
    return { type: 'arg', name, format: 'plain' };
  }
  expect(c, ',');
  const kind = word(c, /[a-z]+/y, 'a format');
  if (kind === 'number') {
    expect(c, '}');
    return { type: 'arg', name, format: 'number' };
  }
  if (kind !== 'plural' && kind !== 'select') fail(c, `unknown format "${kind}"`);
  expect(c, ',');
  const body = cases(c, kind === 'plural', inPlural);
  expect(c, '}');
  return { type: kind, name, cases: body };
}

/** @param {string} src @returns {Node[]} */
export function parseMessage(src) {
  const c = { src, i: 0 };
  const out = nodes(c, false, false);
  if (c.i < src.length) fail(c, 'unexpected "}"');
  return out;
}

/**
 * @typedef {object} Context
 * @property {Record<string, unknown>} params
 * @property {Env} env
 * @property {(name: string) => void} missing Told about each parameter the caller left out.
 */

/** @param {Node} n @param {Context} cx @param {number} pound @returns {string} */
function renderOne(n, cx, pound) {
  if (n.type === 'text') return cx.env.text(n.value);
  if (n.type === 'pound') return cx.env.number(pound);
  const value = cx.params[n.name];
  if (value === undefined || value === null) {
    cx.missing(n.name);
    return '';
  }
  if (n.type === 'arg') return n.format === 'number' ? cx.env.number(Number(value)) : String(value);
  return renderBranch(n, value, cx, pound);
}

/** @param {Extract<Node, { cases: unknown }>} n @param {unknown} value @param {Context} cx @param {number} pound @returns {string} */
function renderBranch(n, value, cx, pound) {
  if (n.type === 'select') return renderNodes(n.cases[String(value)] ?? n.cases.other, cx, pound);
  const v = Number(value);
  return renderNodes(n.cases[`=${v}`] ?? n.cases[cx.env.plural(v)] ?? n.cases.other, cx, v);
}

/**
 * @param {Node[]} tree
 * @param {Context} cx
 * @param {number} [pound] The number a `#` stands for inside a plural case.
 * @returns {string}
 */
export function renderNodes(tree, cx, pound = 0) {
  return tree.map((n) => renderOne(n, cx, pound)).join('');
}

/**
 * What a translator must keep: the argument names with their kind, and the case names of selects and plurals.
 * @param {Node[]} tree
 * @param {{ args: Map<string, string>, selects: Map<string, Set<string>>, plurals: Map<string, Set<string>> }} [into]
 */
export function describeNodes(tree, into = { args: new Map(), selects: new Map(), plurals: new Map() }) {
  for (const n of tree) {
    if (n.type === 'arg') into.args.set(n.name, n.format);
    else if (n.type === 'plural' || n.type === 'select') {
      into.args.set(n.name, n.type);
      (n.type === 'plural' ? into.plurals : into.selects).set(n.name, new Set(Object.keys(n.cases)));
      for (const body of Object.values(n.cases)) describeNodes(body, into);
    }
  }
  return into;
}
