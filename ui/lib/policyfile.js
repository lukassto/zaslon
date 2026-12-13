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

/** @param {string} block @returns {RuleFields} */
export function readRule(block) {
  /** @type {RuleFields} */
  const r = { id: '', verdict: 'ask', commands: '', words: '', reason: '', alternative: '', match: [], notMatch: [] };
  /** @type {string[] | null} */
  let list = null;
  for (const raw of block.split('\n')) {
    const item = /^\s+-\s+(.*)$/.exec(raw);
    const m = /^\s*(?:- )?([a-z_]+):\s*(.*)$/.exec(raw);
    if (item && list) list.push(unquote(item[1]));
    else if (m) list = readField(r, m[1], m[2]);
  }
  return r;
}

/** @param {RuleFields} r @param {string} key @param {string} value @returns {string[] | null} The list the next items belong to. */
function readField(r, key, value) {
  if (key === 'id' || key === 'verdict' || key === 'reason' || key === 'alternative') r[key] = unquote(value);
  else if (key === 'commands' || key === 'words') r[key] = flow(value).join(', ');
  return key === 'match' ? r.match : key === 'not_match' ? r.notMatch : null;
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
    '    examples:',
    '      match:',
    ...items(r.match),
    '      not_match:',
    ...items(r.notMatch),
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
