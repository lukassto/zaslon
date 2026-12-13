/**
 * A light reading of a command line for the console: segments around `|`, `&&`, `||` and `;`, the program, flags,
 * arguments, paths and addresses, plus a one-line footprint of what the command can touch. It explains, it never
 * judges: the verdict always comes from the rules.
 */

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
  if (/\b(curl|wget|ssh|scp)\b|git\s+push|git\s+fetch|mcp__|https?:/.test(cmd)) out.push('network: talks to a remote host');
  if (/\b(rm|mv|chmod)\b|>|^write |^edit |git\s+push|install|delete|DROP|TRUNCATE/i.test(cmd)) out.push('writes: changes files, refs or remote state');
  if (/\.env|credentials|id_(rsa|ed25519)|secret/i.test(cmd)) out.push('secrets: touches credential-like material');
  if (/\bkubectl\b/.test(cmd)) out.push('cluster: acts on a live Kubernetes cluster');
  if (segments.some((s) => s.sudo)) out.push('elevation: sudo');
  if (/\|\s*(ba|z)?sh\b/.test(cmd)) out.push('execution: pipes into a shell');
  return out.length ? out : ['read-only: no network, no writes found'];
}

/**
 * The syntax tree as text lines.
 * @param {string} cmd
 * @returns {string[]}
 */
export function treeLines(cmd) {
  const segments = parseCommand(cmd);
  const lines = [`command  ${JSON.stringify(cmd)}`];
  segments.forEach((s, i) => {
    const last = i === segments.length - 1;
    lines.push(`${last ? '`-- ' : '|-- '}segment ${i + 1}${s.op ? `  (after ${s.op})` : ''}`);
    /** @type {[string, string][]} */
    const kids = [['program', s.prog + (s.sudo ? '  (via sudo)' : '')]];
    if (s.sub) kids.push(['subcommand', s.sub]);
    for (const [name, list] of /** @type {const} */ ([['flags', s.flags], ['args', s.args], ['paths', s.paths], ['urls', s.urls]])) if (list.length) kids.push([name, list.join(' ')]);
    kids.forEach(([k, v], j) => lines.push(`${last ? '    ' : '|   '}${j === kids.length - 1 ? '`-- ' : '|-- '}${k.padEnd(11)}${v}`));
  });
  lines.push('footprint');
  const fp = footprint(cmd, segments);
  fp.forEach((f, i) => lines.push(`${i === fp.length - 1 ? '`-- ' : '|-- '}${f}`));
  return lines;
}
