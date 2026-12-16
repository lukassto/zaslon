/** Policy checks of the fake admin server: validation, the verdict of a draft for one command, and the sample agent draft. */
import { FILE_HEAD, readRule, splitRules, upsertRule } from '../lib/policyfile.js';

const ID = /^(user|project)\.[a-z0-9]+(-[a-z0-9]+)*$/;
const VERDICTS = new Set(['allow', 'ask', 'deny']);
const RANK = Object.freeze({ allow: 1, ask: 2, deny: 3 });

/** @param {string} text @param {number} at @returns {number} 1 based line of the block start. */
const lineOf = (text, at) => text.slice(0, at).split('\n').length;

/**
 * @param {string} text
 * @returns {{ ok: boolean, errors: { line: number, message: string }[], rules: number }}
 */
export function validatePolicy(text) {
  /** @type {{ line: number, message: string }[]} */
  const errors = [];
  if (!/^version:\s*1\s*$/m.test(text)) errors.push({ line: 1, message: 'version: 1 is required' });
  const { blocks } = splitRules(text);
  for (const b of blocks) {
    const line = lineOf(text, text.indexOf(b.text));
    for (const message of ruleProblems(readRule(b.text))) errors.push({ line, message });
  }
  return { ok: errors.length === 0, errors, rules: blocks.length };
}

/** @param {import('../lib/policyfile.js').RuleFields} r @returns {string[]} */
function ruleProblems(r) {
  const out = [];
  if (!ID.test(r.id)) out.push(`id ${r.id} must be user.name or project.name (lowercase, dashes)`);
  if (!VERDICTS.has(r.verdict)) out.push('verdict must be allow, ask or deny');
  if (!r.reason) out.push('reason is required');
  if (!hasMatcher(r)) out.push('a rule needs commands or words');
  if (!r.match.length || !r.notMatch.length) out.push('a rule needs one match and one not_match example');
  for (const ex of r.match.filter((x) => !rulesMatch(r, x))) out.push(`match example does not match: ${ex}`);
  for (const ex of r.notMatch.filter((x) => rulesMatch(r, x))) out.push(`not_match example matches: ${ex}`);
  return out;
}

/** @param {import('../lib/policyfile.js').RuleFields} r @returns {boolean} The rule names what it matches: commands, words, tools or an exact command. */
const hasMatcher = (r) => Boolean(r.commands || r.words || ['tools', 'exact'].some((k) => listOf(r, k).length));

/** @param {import('../lib/policyfile.js').RuleFields} r @param {string} key @returns {string[]} The items of a flow list that the form keeps as written. */
function listOf(r, key) {
  const line = (r.rest?.top ?? []).find((l) => l.trim().startsWith(`${key}:`));
  return line ? line.slice(line.indexOf('[') + 1, line.lastIndexOf(']')).split(',').map((x) => x.trim().replace(/^"|"$/g, '')).filter(Boolean) : [];
}

/** @param {import('../lib/policyfile.js').RuleFields} r @param {string} command */
function rulesMatch(r, command) {
  const tools = listOf(r, 'tools');
  if (tools.length) return tools.some((t) => command.startsWith(`${t}:`));
  const words = command.trim().split(/\s+/);
  const exact = listOf(r, 'exact');
  if (exact.length) return words.join(' ') === exact.join(' ');
  if (!listOf(r, 'flags_all').every((f) => words.includes(f))) return false;
  const commands = r.commands.split(',').map((x) => x.trim()).filter(Boolean);
  const need = r.words.split(',').map((x) => x.trim()).filter(Boolean);
  return (!commands.length || commands.includes(words[0])) && need.every((w) => words.includes(w));
}

/**
 * The verdict of the draft policy for one command: the strictest of the built-in winner and the matching draft rules.
 * @param {string} text
 * @param {string} command
 * @param {{ id: string, verdict: string }} current
 * @param {string} [taint]
 * @returns {{ verdict: string, rule: string, reason: string }}
 */
export function judge(text, command, current, taint) {
  const hits = splitRules(text).blocks.map((b) => readRule(b.text)).filter((r) => r.id && rulesMatch(r, command));
  let best = { verdict: current.verdict, rule: current.id, reason: '' };
  for (const r of hits) {
    const lowers = RANK[/** @type {'allow'} */ (r.verdict)] < RANK[/** @type {'allow'} */ (best.verdict)] && best.verdict !== 'deny';
    if (RANK[/** @type {'allow'} */ (r.verdict)] > RANK[/** @type {'allow'} */ (best.verdict)] || lowers) best = { verdict: r.verdict, rule: r.id, reason: r.reason };
  }
  if (taint && taint !== 'none' && best.verdict === 'ask') return { ...best, reason: 'Tainted session: approvals do not lower this ask.' };
  return best;
}

/**
 * The sample "agent": reads a description and returns YAML text and notes. It only returns text.
 * @param {string} description
 * @param {readonly string[]} examples
 * @returns {{ text: string, notes: string[] }}
 */
export function draftFromText(description, examples) {
  const t = description.toLowerCase();
  const verdict = verdictOf(t);
  const cmd = commandOf(description, t);
  if (!cmd) throw new Error(`I could not find a command in that description. Put it in backticks, for example \`docker compose up\`. Examples: ${examples.join('; ')}`);
  const [program, ...rest] = cmd.trim().split(/\s+/);
  const words = rest.filter((x) => x !== '|');
  const id = `user.${verdict}-${[program, ...words].join('-').toLowerCase().replace(/[^a-z0-9-]+/g, '')}`.slice(0, 48);
  const text = upsertRule(FILE_HEAD, { id, verdict, commands: program, words: words.join(', '), reason: `${description.trim().replace(/\.$/, '')}.`, alternative: '', match: [cmd.trim()], notMatch: [`${program} --help`] });
  const notes = [`I read this as a ${verdict} rule for "${cmd}".`, verdict === 'allow' ? 'This loosens policy. Saving needs presence confirmation, and the rule starts on probation.' : 'This tightens or keeps policy. It still starts on probation.', 'I have not tried it on real calls. Use Try and Replay before you save.'];
  return { text, notes };
}

/** @param {string} t lowercase description */
function verdictOf(t) {
  if (/\b(never|block|deny|forbid|stop|prevent)\b/.test(t)) return 'deny';
  return /\b(allow|fine|ok|without asking|trust)\b/.test(t) ? 'allow' : 'ask';
}

/** @param {string} description @param {string} t lowercase description @returns {string} */
function commandOf(description, t) {
  const quoted = /`([^`]+)`|"([^"]+)"|'([^']+)'/.exec(description);
  if (quoted) return quoted[1] ?? quoted[2] ?? quoted[3];
  if (/force.?push/.test(t)) return 'git push --force';
  return /kubectl delete/.test(t) ? 'kubectl delete' : '';
}
