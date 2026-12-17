/**
 * A light reading of a command line for the console: segments around `|`, `&&`, `||` and `;`, the program, flags,
 * arguments, paths and addresses, plus a one-line footprint of what the command can touch. It explains, it never
 * judges: the verdict always comes from the rules.
 */

import { t } from '../lib/i18n.js';

/** Programs whose first plain word is a subcommand. */
const WITH_SUBCOMMAND = new Set(['git', 'kubectl', 'docker', 'pnpm', 'npm', 'go', 'make']);
const SEPARATORS = /\s*(\|\||&&|\||;)\s*/;
const PATH_LIKE = /^(~|\.{1,2}\/|\/)|\.\w{1,6}$/;

/**
 * @typedef {object} Segment
 * @property {string} raw
 * @property {string | null} op The operator in front of this segment.
 * @property {string} prog
 * @property {boolean} sudo
 * @property {string | null} sub
 * @property {string[]} flags
 * @property {string[]} args
 * @property {string[]} paths
 * @property {string[]} urls
 */

/**
 * @param {string} cmd
 * @returns {Segment[]}
 */
export function parseCommand(cmd) {
  const parts = cmd.split(SEPARATORS);
  /** @type {string[]} */ const texts = [];
  /** @type {string[]} */ const ops = [];
  parts.forEach((p, i) => {
    if (i % 2) ops.push(p);
    else if (p.trim()) texts.push(p.trim());
  });
  return texts.map((raw, i) => {
    const words = raw.split(/\s+/);
    const sudo = words[0] === 'sudo';
    const at = sudo ? 1 : 0;
    const prog = words[at] ?? '';
    const sub = WITH_SUBCOMMAND.has(prog) && words[at + 1] && !words[at + 1].startsWith('-') ? words[at + 1] : null;
    const rest = words.slice(at + (sub ? 2 : 1));
    const args = rest.filter((w) => !w.startsWith('-'));
    return { raw, op: ops[i - 1] ?? null, prog, sudo, sub, flags: rest.filter((w) => w.startsWith('-')), args, paths: args.filter((w) => PATH_LIKE.test(w)), urls: args.filter((w) => /^https?:/.test(w)) };
  });
}

/**
 * @param {string} cmd
 * @param {readonly Segment[]} segments
 * @returns {string[]}
 */
export function footprint(cmd, segments) {
  /** @type {string[]} */ const out = [];
  if (/\b(curl|wget|ssh|scp)\b|git\s+push|git\s+fetch|mcp__|https?:/.test(cmd)) out.push(t('console.footprint.network'));
  if (/\b(rm|mv|chmod)\b|>|^write |^edit |git\s+push|install|delete|DROP|TRUNCATE/i.test(cmd)) out.push(t('console.footprint.writes'));
  if (/\.env|credentials|id_(rsa|ed25519)|secret/i.test(cmd)) out.push(t('console.footprint.secrets'));
  if (/\bkubectl\b/.test(cmd)) out.push(t('console.footprint.cluster'));
  if (segments.some((s) => s.sudo)) out.push(t('console.footprint.elevation'));
  if (/\|\s*(ba|z)?sh\b/.test(cmd)) out.push(t('console.footprint.execution'));
  return out.length ? out : [t('console.footprint.read_only')];
}

/**
 * The syntax tree as text lines.
 * @param {string} cmd
 * @returns {string[]}
 */
export function treeLines(cmd) {
  const segments = parseCommand(cmd);
  const lines = [t('console.tree.command', { cmd: JSON.stringify(cmd) })];
  segments.forEach((s, i) => {
    const last = i === segments.length - 1;
    lines.push(`${last ? '`-- ' : '|-- '}${t('console.tree.segment', { n: i + 1 })}${s.op ? `  ${t('console.tree.after', { op: s.op })}` : ''}`);
    /** @type {[string, string][]} */
    const kids = [[t('console.tree.program'), s.prog + (s.sudo ? `  ${t('console.tree.via_sudo')}` : '')]];
    if (s.sub) kids.push([t('console.tree.subcommand'), s.sub]);
    for (const [name, list] of /** @type {const} */ ([['flags', s.flags], ['args', s.args], ['paths', s.paths], ['urls', s.urls]])) if (list.length) kids.push([t(`console.tree.${name}`), list.join(' ')]);
    kids.forEach(([k, v], j) => lines.push(`${last ? '    ' : '|   '}${j === kids.length - 1 ? '`-- ' : '|-- '}${k.padEnd(11)}${v}`));
  });
  lines.push(t('console.tree.footprint'));
  const fp = footprint(cmd, segments);
  fp.forEach((f, i) => lines.push(`${i === fp.length - 1 ? '`-- ' : '|-- '}${f}`));
  return lines;
}
