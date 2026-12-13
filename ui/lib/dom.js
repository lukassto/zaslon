/**
 * The only DOM construction helpers. Components use them; pages never touch the DOM directly.
 * No markup strings are parsed, so command text and paths can never become markup.
 */
const SVG_NS = 'http://www.w3.org/2000/svg';

/** @typedef {string | number | Node | null | undefined | false | readonly Child[]} Child */

/**
 * @typedef {object} Props
 * @property {string} [class] CSS classes, always `z-*`.
 * @property {Record<string, string | number | boolean | undefined>} [data] Data attributes by camelCase name.
 * @property {Record<string, string | number | boolean | undefined>} [attrs] Other attributes (`aria-*`, `type`, ...).
 * @property {Record<string, EventListener>} [on] Event listeners by event name.
 * @property {string} [text] Text content.
 */

/**
 * @param {Record<string, string | number | boolean | undefined> | undefined} map
 * @returns {[string, string][]} Set entries as strings; `false` and `undefined` drop out, `true` becomes an empty value.
 */
function entries(map) {
  return Object.entries(map ?? {})
    .filter(([, v]) => v !== undefined && v !== false)
    .map(([k, v]) => [k, v === true ? '' : String(v)]);
}

/**
 * @param {Element} el
 * @param {Props} props
 */
function apply(el, props) {
  if (props.class) el.setAttribute('class', props.class);
  if (props.text !== undefined) el.textContent = props.text;
  for (const [key, value] of entries(props.data)) el.setAttribute(`data-${key.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)}`, value);
  for (const [key, value] of entries(props.attrs)) el.setAttribute(key, value);
  for (const [type, listener] of Object.entries(props.on ?? {})) el.addEventListener(type, listener);
}

/**
 * @param {Node} parent
 * @param {Child} child
 */
export function append(parent, child) {
  if (child === null || child === undefined || child === false) return;
  if (Array.isArray(child)) {
    for (const c of child) append(parent, c);
  } else if (typeof child === 'object' && 'nodeType' in child) {
    parent.appendChild(child);
  } else {
    parent.appendChild(document.createTextNode(String(child)));
  }
}

/**
 * @template {keyof HTMLElementTagNameMap} K
 * @param {K} tag
 * @param {Props} [props]
 * @param {Child} [children]
 * @returns {HTMLElementTagNameMap[K]}
 */
export function h(tag, props = {}, children = []) {
  const el = document.createElement(tag);
  apply(el, props);
  append(el, children);
  return el;
}

/**
 * @param {string} tag
 * @param {Props} [props]
 * @param {Child} [children]
 * @returns {SVGElement}
 */
export function s(tag, props = {}, children = []) {
  const el = document.createElementNS(SVG_NS, tag);
  apply(el, props);
  append(el, children);
  return /** @type {SVGElement} */ (el);
}

/**
 * Several nodes as one, for a slot that takes a single node.
 * @param {Child} children
 * @returns {DocumentFragment}
 */
export function frag(children) {
  const f = document.createDocumentFragment();
  append(f, children);
  return f;
}

/**
 * @param {Element} el
 * @returns {Element}
 */
export function clear(el) {
  el.replaceChildren();
  return el;
}

/**
 * Space separated state list in `data-state`, matched by `[data-state~="x"]` in CSS.
 * @param {Element} el
 * @param {string} name
 * @param {boolean} [on]
 * @returns {boolean} Whether the state is now set.
 */
export function toggleState(el, name, on) {
  const set = new Set((el.getAttribute('data-state') ?? '').split(' ').filter(Boolean));
  const want = on ?? !set.has(name);
  if (want) set.add(name);
  else set.delete(name);
  if (set.size) el.setAttribute('data-state', [...set].join(' '));
  else el.removeAttribute('data-state');
  return want;
}

/**
 * @param {Element} el
 * @param {string} name
 * @returns {boolean}
 */
export function hasState(el, name) {
  return (el.getAttribute('data-state') ?? '').split(' ').includes(name);
}

/**
 * The single allowed way to hand a dynamic value to CSS: a component-local custom property.
 * @param {HTMLElement | SVGElement} el
 * @param {string} name Without the leading `--_`.
 * @param {string | number} value
 */
export function setLocal(el, name, value) {
  el.style.setProperty(`--_${name}`, String(value));
}

/**
 * Restart a CSS animation that is triggered by a data-state value.
 * @param {HTMLElement} el
 * @param {string} state
 */
export function retrigger(el, state) {
  toggleState(el, state, false);
  void el.offsetWidth;
  toggleState(el, state, true);
}

/** Semantic colour tokens only: the theme preview overrides these and nothing else on the root element. */
const THEME_VAR = /^--c-[a-z0-9-]+$/;

/**
 * Live theme preview: sets one semantic colour token on an element, usually the root.
 * The colours are a preview in this browser; the saved theme reaches every visitor through the server's theme stylesheet.
 * @param {HTMLElement} el
 * @param {string} name A `--c-*` token.
 * @param {string | null} value Null removes the override.
 */
export function setThemeVar(el, name, value) {
  if (!THEME_VAR.test(name)) throw new Error(`not a colour token: ${name}`);
  if (value === null) el.style.removeProperty(name);
  else el.style.setProperty(name, value);
}
