// ESLint rule `i18n/no-raw-text`: user-visible text in pages, the app shell and component defaults goes through `t()`
// and lives in i18n/en.json. The rule has two arms:
//   1. a string under a property or call that is shown to people (label, title, placeholder, toast, ...) is flagged
//      whatever it says, because even one word such as 'Overview' is text;
//   2. anywhere else, a string that reads as prose (several words, sentence shaped) is flagged, so a new message in
//      a helper cannot slip in.
// Code tokens, paths, commands, SQL and identifiers are not text. What the rule cannot tell apart is listed in
// ALLOWED_TEXT below, with the reason; the list stays short, because inline disable comments are switched off.

/** Property names whose value is shown to a person. */
export const VISIBLE_KEYS = new Set([
  'label', 'title', 'text', 'placeholder', 'ariaLabel', 'aria-label', 'sub', 'detail', 'hint', 'message', 'body', 'description',
  'empty', 'heading', 'caption', 'tooltip', 'navLabel', 'kicker', 'summary', 'legend', 'alt', 'subtitle', 'help', 'name', 'confirmLabel',
  'cancelLabel', 'actionLabel', 'emptyText', 'note', 'prompt', 'cta', 'tip', 'badge', 'unit',
]);
/** Calls whose first argument is shown to a person. */
export const VISIBLE_CALLS = new Set(['toast', 'note', 'announce', 'alert', 'confirm']);
/** Attributes that `setAttribute` or `dataset`-like helpers show to a person. */
const VISIBLE_ATTRS = new Set(['aria-label', 'title', 'placeholder', 'alt', 'aria-description']);
/** Calls whose arguments are for developers, selectors or the wire: never text. */
const QUIET_CALLS = new Set(['Error', 'TypeError', 'RangeError', 'SyntaxError', 'querySelector', 'querySelectorAll', 'matches', 'closest', 'addEventListener', 'removeEventListener', 'getAttribute', 'removeAttribute', 'hasAttribute', 'createElement', 'createElementNS', 'import', 'require', 'RegExp', 'fetch', 'get', 'set', 'has', 'add', 'delete', 'includes', 'startsWith', 'endsWith', 'split', 'join', 'replace', 'replaceAll', 'match', 'test', 'indexOf', 'dispatchEvent', 'CustomEvent', 'Event', 'KeyboardEvent', 'loadJson', 'getItem', 'setItem', 'padStart', 'padEnd', 'repeat', 'localeCompare', 'toLocaleString', 'toLocaleDateString', 'toLocaleTimeString', 'DateTimeFormat', 'NumberFormat', 'RelativeTimeFormat', 'PluralRules', 'getElementById', 'Symbol', 'warn', 'log', 'error', 'info', 'debug', 'assert', 'URL', 'URLSearchParams', 'setProperty', 'toggleAttribute', 'on', 'emit', 'off']);

/**
 * Strings the rule cannot tell from text and that are not text. Each entry says why.
 * @type {readonly { test: RegExp, why: string }[]}
 */
export const ALLOWED_TEXT = Object.freeze([
  { test: /^zaslon(?:-ui)?(?: |$)/, why: 'a command line the person copies' },
  { test: /^(?:git|pnpm|npm|make|go|cat|ls|rg|curl|sudo|psql|ssh|docker)\b/, why: 'an example command, shown verbatim' },
  { test: /^(?:SELECT|WITH|PRAGMA)\b/, why: 'SQL, shown verbatim' },
  { test: /^[^\p{L}]*$/u, why: 'no letters: a symbol, number or punctuation' },
  { test: /^(?:[A-Za-z0-9_.:/@#~*+-]+)(?:,[A-Za-z0-9_.:/@#~*+-]+)*$/, why: 'one token without spaces that is an id, path, code or glob (lower-case or dotted); capitalised words are text' },
]);

/** @param {string} s @returns {boolean} Whether the string is on the allowlist. */
const allowed = (s) => ALLOWED_TEXT.some((a) => a.test.test(s.trim()));
/** A capitalised word or a space-separated run of words is text; a bare lower-case token is a code. */
const looksLikeCode = (/** @type {string} */ s) => allowed(s) && !/^\p{Lu}\p{Ll}+$/u.test(s.trim());
/** @param {string} s @returns {boolean} Sentence-shaped text. */
const prose = (s) => /^\p{L}[^\n]*\s\p{L}{2,}/u.test(s.trim()) && !/[=<>{}\\]|:\/\/|\s--?\w|^[./#$[]/.test(s.trim());

/** @param {any} node @returns {string | null} The name of the called function, or null. */
function calleeName(node) {
  const c = node.callee;
  if (!c) return null;
  if (c.type === 'Identifier') return c.name;
  if (c.type === 'MemberExpression' && !c.computed && c.property.type === 'Identifier') return c.property.name;
  return null;
}

/** @param {any} node @returns {boolean} Whether the literal sits where a person reads it. */
function visibleContext(node) {
  let child = node;
  let parent = node.parent;
  while (parent && ['ConditionalExpression', 'LogicalExpression', 'TemplateLiteral', 'TSAsExpression', 'ChainExpression'].includes(parent.type)) {
    if (parent.type === 'ConditionalExpression' && parent.test === child) return false;
    child = parent;
    parent = parent.parent;
  }
  if (!parent) return false;
  if (parent.type === 'Property' && parent.value === child && !parent.computed) {
    const key = parent.key.type === 'Identifier' ? parent.key.name : String(parent.key.value);
    return VISIBLE_KEYS.has(key);
  }
  if (parent.type === 'CallExpression' || parent.type === 'NewExpression') {
    const name = calleeName(parent);
    if (!name) return false;
    if (VISIBLE_CALLS.has(name)) return parent.arguments[0] === child;
    if (name === 'setAttribute') return parent.arguments[1] === child && VISIBLE_ATTRS.has(String(parent.arguments[0]?.value));
  }
  return false;
}

/** @param {any} node @returns {boolean} Whether the literal is plainly not text. */
function quiet(node) {
  const p = node.parent;
  if (!p) return true;
  if (['ImportDeclaration', 'ExportAllDeclaration', 'ExportNamedDeclaration', 'ImportAttribute', 'TSLiteralType'].includes(p.type)) return true;
  if (p.type === 'Property' && p.key === node && !p.computed) return true;
  if (p.type === 'MemberExpression' && p.property === node) return true;
  if (p.type === 'SwitchCase' || (p.type === 'BinaryExpression' && ['===', '!==', '==', '!=', 'in'].includes(p.operator))) return true;
  if (p.type === 'ExpressionStatement') return true;
  if (p.type === 'TaggedTemplateExpression') return true;
  if ((p.type === 'CallExpression' || p.type === 'NewExpression') && QUIET_CALLS.has(calleeName(p) ?? '') && !(p.callee.name === 't')) return true;
  return false;
}

const MESSAGE = 'User-visible text goes through t() with a key in i18n/en.json.';

/** @type {import('eslint').Rule.RuleModule} */
export const noRawText = {
  meta: { type: 'problem', schema: [], messages: { raw: MESSAGE } },
  create(context) {
    /** @param {any} node @param {string} value */
    function check(node, value) {
      if (quiet(node) || !/\p{L}/u.test(value)) return;
      const visible = visibleContext(node);
      if (visible ? looksLikeCode(value) : !prose(value) || allowed(value)) return;
      context.report({ node, messageId: 'raw' });
    }
    return {
      Literal(node) {
        if (typeof node.value === 'string') check(node, node.value);
      },
      TemplateLiteral(node) {
        if (node.parent.type === 'TaggedTemplateExpression') return;
        const words = node.quasis.map((q) => q.value.cooked ?? '').join('\u0000');
        // A template that carries values reads as text when its fixed parts hold words of its own.
        const fixed = words.replace(/\u0000/g, ' ').trim();
        if (quiet(node) || !/\p{L}{3,}/u.test(fixed)) return;
        const whole = node.quasis.map((q) => q.value.cooked ?? '').join('X');
        if (allowed(whole) || /[=<>\\]|:\/\/|^[./#$[]/.test(fixed)) return;
        if (visibleContext(node) || prose(fixed)) context.report({ node, messageId: 'raw' });
      },
    };
  },
};

export default { rules: { 'no-raw-text': noRawText } };
