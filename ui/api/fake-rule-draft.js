/**
 * The fake of `POST /api/v1/rules/from-event`: the same choices, refusals and block as the server, worked out from the
 * command of a sample entry. The server reads the shape that the audit keeps; the fake derives one from the command.
 */
import { splitRules } from '../lib/policyfile.js';
import { textIn } from './fake-text.js';

const WIDTHS = ['shape', 'verb', 'program'];
const VERDICTS = ['allow', 'ask', 'deny'];
const SCOPES = ['project', 'user'];
const DEFAULT_VERDICT = Object.freeze({ allow: 'ask', ask: 'allow', deny: 'deny' });
const LITERAL_POSITIONALS = 2;
const ID_MAX = 48;
const EXTRA_ARGUMENT = 'zaslon-extra-argument';
const OTHER_WORD = 'zaslon-other';
const OTHER_PROGRAMS = ['true', 'false'];
const OUTSIDE = '-outside';
const TOOL_EXAMPLES = Object.freeze({ Write: '/tmp/zaslon-example.txt', Edit: '/tmp/zaslon-example.txt', MultiEdit: '/tmp/zaslon-example.txt', Read: '/tmp/zaslon-example.txt', WebFetch: 'https://example.test/' });
const NEVER_PREFIXES = ['selfprotect.', 'selfdisable.', 'canary.', 'failclosed.', 'policy.', 'engine.', 'zaslon.'];
const GUARD_COMMANDS = ['zaslon'];
const PLAIN = /^[a-z][a-z0-9_-]*$/;
const PLAIN_FLAG = /^--?[A-Za-z0-9][A-Za-z0-9-]*$/;
const GLOB_META = /[*?[\]{}]/;
/** A command the fake reads as one plain command: no pipe, list, quote, substitution or redirect. */
const COMPOUND = /[|;&<>$`"'()\\]/;

/**
 * The generalised shape of a command: words that look like sub-commands stay, everything else becomes a placeholder.
 * @param {string} cmd
 * @returns {string} Empty when the command has no one-command shape.
 */
function shapeOf(cmd) {
  if (COMPOUND.test(cmd)) return '';
  const [program, ...args] = cmd.trim().split(/\s+/);
  if (!program) return '';
  let positional = 0;
  const words = args.map((a) => {
    if (a.startsWith('-') && a.length > 1) {
      const [name, value] = a.split('=');
      return !PLAIN_FLAG.test(name) ? '<flag>' : value === undefined ? name : `${name}=<value>`;
    }
    const i = positional++;
    if (/[/\\]/.test(a) || a.startsWith('~') || a.startsWith('.')) return '<path>';
    return i < LITERAL_POSITIONALS && PLAIN.test(a) ? a : '<arg>';
  });
  return ['Bash', PLAIN.test(program) ? program : '<script>', ...words].join(' ');
}

/** @param {string} shape @returns {{ program: string, words: string[], flags: string[], exact: string[] | null } | null} */
function parseShape(shape) {
  const fields = shape.replace(/^Bash /, '').split(/\s+/).filter(Boolean);
  if (!fields.length || fields[0].startsWith('<')) return null;
  const out = { program: fields[0], words: /** @type {string[]} */ ([]), flags: /** @type {string[]} */ ([]), exact: /** @type {string[] | null} */ (fields.some((f) => /[<>]/.test(f)) ? null : fields) };
  let leading = true;
  for (const f of fields.slice(1)) {
    if (f.startsWith('<')) leading = false;
    else if (f.startsWith('-')) {
      leading = false;
      const name = f.split('=')[0];
      if (!out.flags.includes(name)) out.flags.push(name);
    } else if (leading) out.words.push(f);
  }
  return out;
}

/** @param {{ program: string, words: string[], flags: string[] }} c @returns {{ width: string, program: string, words: string[], flags: string[] }[]} */
function matchesOf(c) {
  const all = { shape: { program: c.program, words: c.words, flags: c.flags }, verb: { program: c.program, words: c.words.slice(0, 1), flags: [] }, program: { program: c.program, words: [], flags: [] } };
  /** @type {{ width: string, program: string, words: string[], flags: string[] }[]} */
  const out = [];
  for (const width of WIDTHS) {
    const m = { width, .../** @type {any} */ (all)[width] };
    const last = out.at(-1);
    if (last && last.words.join() === m.words.join() && last.flags.join() === m.flags.join()) continue;
    out.push(m);
  }
  return out;
}

/** @param {{ program: string, words: string[], flags: string[] }} m */
const commandOf = (m) => [m.program, ...m.words, ...m.flags].join(' ');
/** @param {string[]} items */
const list = (items) => `[${items.map((x) => JSON.stringify(x)).join(', ')}]`;

/** @param {{ program: string, words: string[], flags: string[] }} m @returns {string} A command the match must leave alone. */
function notMatchOf(m) {
  if (m.flags.length) return commandOf({ ...m, flags: m.flags.slice(0, -1) });
  if (m.words.length) return commandOf({ ...m, words: [...m.words.slice(0, -1), OTHER_WORD] });
  return OTHER_PROGRAMS.find((p) => p !== m.program) ?? OTHER_PROGRAMS[0];
}

/** @param {string} verdict @param {string[]} parts @param {string} existing @returns {string} */
function idOf(verdict, parts, existing) {
  const slug = parts.join(' ').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '');
  const base = `user.${verdict}-${slug}`.slice(0, ID_MAX).replace(/-+$/, '');
  const used = new Set(splitRules(existing).blocks.map((b) => b.id));
  let id = base;
  for (let n = 2; used.has(id); n++) id = `${base.slice(0, ID_MAX - String(n).length - 1).replace(/-+$/, '')}-${n}`;
  return id;
}

/** @param {Record<string, any>} d @returns {string} */
function render(d) {
  const q = JSON.stringify;
  const lines = [`  - id: ${d.id}`];
  if (d.tool) lines.push(`    tools: ${list([d.tool])}`);
  else if (d.exact) lines.push(`    exact: ${list(d.exact)}`);
  else {
    lines.push(`    commands: ${list([d.match.program])}`);
    if (d.match.words.length) lines.push(`    words: ${list(d.match.words)}`);
    if (d.match.flags.length) lines.push(`    flags_all: ${list(d.match.flags)}`);
  }
  lines.push(`    verdict: ${d.verdict}`, `    intent: ${q(d.intent)}`, `    reason: ${q(d.reason)}`);
  if (d.project) lines.push(`    applies_in: ${list([d.project])}`);
  lines.push('    examples:', '      match:', `        - ${q(d.matchExample)}`, '      not_match:', `        - ${q(d.notMatchExample)}`);
  if (d.project) lines.push('      in_cwd:', `        - cwd: ${q(d.project)}`, '          match:', `            - ${q(d.matchExample)}`, `        - cwd: ${q(d.project + OUTSIDE)}`, '          not_match:', `            - ${q(d.matchExample)}`);
  return `${lines.join('\n')}\n`;
}

/**
 * What the call allows: the shape, the parts it names, whether it reaches the guard and the choices that are open.
 * @param {{ tool: string, cmd: string, rule: string, verdict: string, project: string }} e
 */
function facts(e) {
  const shell = e.tool === 'Bash';
  const shape = shell ? shapeOf(e.cmd) : e.tool;
  const call = shell ? parseShape(shape) : null;
  const guarded = (e.rule !== '' && NEVER_PREFIXES.some((p) => e.rule.startsWith(p))) || (call !== null && GUARD_COMMANDS.includes(call.program));
  return { shell, shape, call, guarded, verdicts: VERDICTS.filter((v) => (e.verdict === 'deny' ? v === 'deny' : v !== 'allow' || !guarded)), scopes: SCOPES.filter((s) => s !== 'project' || e.project) };
}

/** @param {ReturnType<typeof facts>} f @param {string} tool @param {ReturnType<typeof textIn>} t @returns {{ matches: ReturnType<typeof matchesOf>, refusal: string }} */
function matchesFor(f, tool, t) {
  if (f.call) return { matches: matchesOf(f.call), refusal: '' };
  if (f.shell) return { matches: [], refusal: t(f.shape ? 'draft.refuse.program' : 'draft.refuse.no_shape') };
  if (tool in TOOL_EXAMPLES) return { matches: [{ width: 'program', program: tool, words: [], flags: [] }], refusal: '' };
  return { matches: [], refusal: t('draft.refuse.tool', { tool }) };
}

/**
 * @param {{ id: string, tool: string, cmd: string, rule: string, verdict: string, project: string }} e A sample entry.
 * @param {{ event: string, verdict?: string, scope?: string, width?: string }} body
 * @param {string} policyText The saved policy file, so that an id is never taken twice.
 * @param {import('./fake-text.js').Lang} lang
 */
export function fakeRuleFromEvent(e, body, policyText, lang) {
  const t = textIn(lang);
  const f = facts(e);
  const verdict = body.verdict || DEFAULT_VERDICT[/** @type {'allow'} */ (e.verdict)] || 'ask';
  const out = { event: e.id, tool: e.tool, shape: f.shape, project: e.project, verdict, scope: body.scope || f.scopes[0], width: '', verdicts: f.verdicts, scopes: f.scopes, widths: /** @type {string[]} */ ([]), match: '', rule_id: '', intent: '', reason: '', block: '', refusal: '' };
  const { matches, refusal: why } = matchesFor(f, e.tool, t);
  out.widths = matches.map((m) => m.width);
  out.refusal = why || refusal({ e, out, call: f.call, guarded: f.guarded, shell: f.shell, t });
  if (out.refusal || !matches.length) return out;
  const m = matches[Math.max(0, out.widths.indexOf(body.width ?? ''))];
  return fill(out, m, { e, call: f.call, shell: f.shell, policyText, t });
}

/** @param {{ e: any, out: any, call: any, guarded: boolean, shell: boolean, t: ReturnType<typeof textIn> }} o @returns {string} */
function refusal({ e, out, call, guarded, shell, t }) {
  if (out.scope === 'project' && (!e.project || GLOB_META.test(e.project))) return t('draft.refuse.project');
  if (out.verdict !== 'allow') return e.verdict === 'deny' && out.verdict !== 'deny' ? t('draft.refuse.deny') : '';
  return allowRefusal({ e, call, guarded, shell, t });
}

/** @param {{ e: any, call: any, guarded: boolean, shell: boolean, t: ReturnType<typeof textIn> }} o @returns {string} Why an allow cannot be drafted. */
function allowRefusal({ e, call, guarded, shell, t }) {
  if (guarded) return t('draft.refuse.guard');
  if (e.verdict === 'deny') return t('draft.refuse.deny');
  if (!shell) return t('draft.refuse.allow_tool', { tool: e.tool });
  return call.exact ? '' : t('draft.refuse.allow_open');
}

/** @param {Record<string, any>} out @param {any} m @param {{ e: any, call: any, shell: boolean, policyText: string, t: ReturnType<typeof textIn> }} o */
function fill(out, m, { e, call, shell, policyText, t }) {
  out.width = m.width;
  const d = /** @type {Record<string, any>} */ ({ verdict: out.verdict });
  let what;
  let parts;
  if (!shell) {
    what = t('draft.what_tool', { tool: e.tool });
    parts = [e.tool];
    Object.assign(d, { tool: e.tool, matchExample: `${e.tool}:${TOOL_EXAMPLES[/** @type {'Write'} */ (e.tool)]}`, notMatchExample: 'Read:/tmp/zaslon-example.txt' });
    if (e.tool === 'Read') d.notMatchExample = 'Write:/tmp/zaslon-example.txt';
  } else if (out.verdict === 'allow') {
    what = call.exact.join(' ');
    parts = call.exact;
    Object.assign(d, { exact: call.exact, matchExample: what, notMatchExample: `${what} ${EXTRA_ARGUMENT}` });
  } else {
    what = commandOf(m);
    parts = [m.program, ...m.words, ...m.flags];
    Object.assign(d, { match: m, matchExample: what, notMatchExample: notMatchOf(m) });
  }
  if (out.scope === 'project') d.project = e.project;
  d.intent = t(`draft.intent.${out.verdict}`, { what });
  d.reason = out.verdict === 'allow' ? t('draft.reason.allow') : t(`draft.reason.${out.verdict}`, { what });
  d.id = idOf(out.verdict, parts, policyText);
  return { ...out, match: what, rule_id: d.id, intent: d.intent, reason: d.reason, block: render(d) };
}
