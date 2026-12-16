/**
 * The part of the policy file format the form editor touches: rule blocks under `rules:`.
 * The server validates the whole file; this only reads and writes the fields of one block and leaves other text alone.
 */

export const FILE_HEAD = 'version: 1\nrules:\n';
const BLOCK_START = /^ {2}- id:\s*(\S+)/;

/**
 * @typedef {object} RuleFields
 * @property {string} id
 * @property {string} verdict
 * @property {string} commands Comma separated.
 * @property {string} words Comma separated.
 * @property {string} reason
 * @property {string} alternative
 * @property {string[]} match
 * @property {string[]} notMatch
 * @property {{ top: string[], examples: string[] }} [rest] Lines of fields that the form does not edit, kept as written.
 */

/** @param {string} v */
const unquote = (v) => {
  const s = v.trim();
  if (/^".*"$/.test(s)) return s.slice(1, -1).replace(/\\(["\\])/g, '$1');
  return s.replace(/^'(.*)'$/, '$1');
};
/** @param {string} v */
const quote = (v) => `"${v.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}"`;
/** @param {string} v @returns {string[]} */
const flow = (v) => v.replace(/^\[|\]$/g, '').split(',').map(unquote).filter(Boolean);

/**
 * Splits the file into its text before the first rule and one text block per rule.
 * @param {string} text
 * @returns {{ head: string, blocks: { id: string, text: string }[] }}
 */
export function splitRules(text) {
  const lines = text.split('\n');
  const first = lines.findIndex((l) => BLOCK_START.test(l));
  if (first < 0) return { head: text, blocks: [] };
  /** @type {{ id: string, text: string }[]} */
  const blocks = [];
  for (const line of lines.slice(first)) {
    const m = BLOCK_START.exec(line);
    if (m) blocks.push({ id: m[1], text: line });
    else blocks[blocks.length - 1].text += `\n${line}`;
  }
  return { head: `${lines.slice(0, first).join('\n')}\n`, blocks: blocks.map((b) => ({ ...b, text: b.text.replace(/\s+$/, '') })) };
}

/** @typedef {{ r: RuleFields, rest: { top: string[], examples: string[] } }} Reading */

/** @param {string} block @returns {RuleFields} */
export function readRule(block) {
  /** @type {Reading} */
  const acc = { r: { id: '', verdict: 'ask', commands: '', words: '', reason: '', alternative: '', match: [], notMatch: [] }, rest: { top: [], examples: [] } };
  let mode = '';
  for (const raw of block.split('\n')) {
    if (raw.trim()) mode = readLine(acc, mode, raw);
  }
  // Text this editor has no field for (a scope, flags, an exact command, in_cwd examples) stays as written,
  // so editing the form can never drop a limit of the rule.
  if (acc.rest.top.length || acc.rest.examples.length) acc.r.rest = acc.rest;
  return acc.r;
}

/** @param {Reading} acc @param {string} mode What the lines before this one were part of. @param {string} raw @returns {string} The mode for the next line. */
function readLine(acc, mode, raw) {
  const head = /^ {2}- id:\s*(.*)$/.exec(raw);
  if (head) {
    acc.r.id = unquote(head[1]);
    return mode;
  }
  const key = /^ {4}([a-z_]+):\s*(.*)$/.exec(raw);
  return key ? readField(acc, raw, key) : readNested(acc, mode, raw);
}

/** @param {Reading} acc @param {string} mode @param {string} raw @returns {string} */
function readNested({ r, rest }, mode, raw) {
  if (mode === 'top') rest.top.push(raw);
  else if (mode.startsWith('examples')) return readExample({ r, rest }, mode, raw);
  return mode;
}

/** @param {Reading} acc @param {string} mode One of the `examples` modes. @param {string} raw @returns {string} */
function readExample({ r, rest }, mode, raw) {
  const sub = /^ {6}([a-z_]+):/.exec(raw);
  if (sub) {
    if (sub[1] === 'match' || sub[1] === 'not_match') return `examples:${sub[1]}`;
    rest.examples.push(raw);
    return 'examples:rest';
  }
  const item = /^ {8}-\s+(.*)$/.exec(raw);
  const list = mode === 'examples:match' ? r.match : mode === 'examples:not_match' ? r.notMatch : null;
  if (list && item) list.push(unquote(item[1]));
  else if (mode === 'examples:rest') rest.examples.push(raw);
  return mode;
}

/** @param {Reading} acc @param {string} raw The whole line. @param {RegExpExecArray} key The key and the rest of the line. @returns {string} The mode for the lines that follow. */
function readField({ r, rest }, raw, [, name, value]) {
  if (name === 'verdict' || name === 'reason' || name === 'alternative') r[name] = unquote(value);
  else if ((name === 'commands' || name === 'words') && value.trim().startsWith('[')) r[name] = flow(value).join(', ');
  else if (name === 'examples') return 'examples';
  else {
    rest.top.push(raw);
    return 'top';
  }
  return '';
}

/** @param {RuleFields} r @returns {string} */
export function writeRule(r) {
  const csv = (/** @type {string} */ v) => `[${v.split(',').map((x) => x.trim()).filter(Boolean).join(', ')}]`;
  const items = (/** @type {string[]} */ xs) => xs.map((x) => `        - ${quote(x)}`);
  return [
    `  - id: ${r.id}`,
    r.commands.trim() ? `    commands: ${csv(r.commands)}` : null,
    r.words.trim() ? `    words: ${csv(r.words)}` : null,
    `    verdict: ${r.verdict}`,
    `    reason: ${quote(r.reason)}`,
    r.alternative.trim() ? `    alternative: ${quote(r.alternative)}` : null,
    ...(r.rest?.top ?? []),
    '    examples:',
    '      match:',
    ...items(r.match),
    '      not_match:',
    ...items(r.notMatch),
    ...(r.rest?.examples ?? []),
  ].filter((l) => l !== null).join('\n');
}

/**
 * Replaces the block with the same id, or appends a new one; text outside the blocks is kept.
 * @param {string} text
 * @param {RuleFields} rule
 * @returns {string}
 */
export function upsertRule(text, rule) {
  const { head, blocks } = splitRules(text.trim() ? text : FILE_HEAD);
  const next = { id: rule.id, text: writeRule(rule) };
  const at = blocks.findIndex((b) => b.id === rule.id);
  if (at < 0) blocks.push(next);
  else blocks[at] = next;
  return `${head}${blocks.map((b) => b.text).join('\n')}\n`;
}

/**
 * Puts a rule block written elsewhere (the server drafts one) into the file in place of the block with `replaces`,
 * or at the end. Text outside the blocks is kept.
 * @param {string} text
 * @param {string} block One rule as the item of the rules list.
 * @param {string} [replaces] Id of the block that the new one takes the place of, for a draft that is made again.
 * @returns {string}
 */
export function putBlock(text, block, replaces = '') {
  const { head, blocks } = splitRules(text.trim() ? text : FILE_HEAD);
  const next = { id: BLOCK_START.exec(block.split('\n')[0])?.[1] ?? '', text: block.replace(/\s+$/, '') };
  const at = blocks.findIndex((b) => b.id === replaces && replaces !== '');
  if (at < 0) blocks.push(next);
  else blocks[at] = next;
  return `${head}${blocks.map((b) => b.text).join('\n')}\n`;
}

/**
 * @param {string} text
 * @param {string} id
 * @returns {string} The file without the rule block of that id.
 */
export function dropRule(text, id) {
  const { head, blocks } = splitRules(text);
  const kept = blocks.filter((b) => b.id !== id);
  return kept.length ? `${head}${kept.map((b) => b.text).join('\n')}\n` : head;
}
