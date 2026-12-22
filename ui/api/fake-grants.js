/**
 * The grants of the fake admin API. It keeps the rules of the server (internal/grant and internal/uiapp/grants.go): the
 * refusal codes for a folder, a glob and a lifetime, the warning for a glob that names no file, the two answers of a
 * forever grant, the cap of an extension and the retention of ended grants.
 */
import { ApiError } from './api.js';
import { DAY, HOUR } from './fake-data.js';

const MIN = 60000;
const SECOND = 1000;
const HOME = '/home/dev';
const DEFAULT_SECONDS = 2 * 3600;
const MIN_SECONDS = 60;
const MAX_SECONDS = 7 * 86400;
const MAX_GLOBS = 16;
const MAX_ACTIVE = 20;
const MIN_PREFIX = 7;
const ID_LENGTH = 16;
const GLOB_BYTES = 200;
const RULE_CONFIG = 'persistence.config-file-write';
const RULE_GUARD = 'selfprotect.guard-file-write';
const INSTRUCTION_FILES = Object.freeze(['CLAUDE.md', 'CLAUDE.local.md', 'AGENTS.md', '.claude/CLAUDE.md']);
/** The folders this fake machine has, and how many git projects each holds below it. */
const FOLDERS = Object.freeze({ '~/work/worktrees': 3, '~/workspace/payments-api': 0, '~/workspace/snippets': 0, '~/workspace/infra-k8s': 0, '~/workspace/website': 0, '~/workspace/notes-sync': 0, '~/workspace': 6, '~/work': 4 });
const PROTECTED = Object.freeze(['~/.claude', '~/.config/zaslon', '~/.local/state/zaslon', '/usr/local/bin']);
const WIDE_FROM = 2;
/** Spreads the counter over the first characters of a new fake id, so two new ids never share a prefix. */
const SPREAD = 2654435761;

/** @param {string} p @returns {string} */
const tilde = (p) => (p === HOME || p.startsWith(`${HOME}/`) ? `~${p.slice(HOME.length)}` : p);

/** @param {string} raw @returns {string} The folder with the ~ form and without a trailing slash. */
const tidy = (raw) => {
  const v = raw.trim().replace(HOME, '~').replace(/\/+$/, '');
  return v || (raw.trim() ? '/' : '');
};

/** The refusals of a folder, in the order the server checks them: a code and what makes it fire. */
const SCOPE_REFUSALS = /** @type {readonly (readonly [string, (v: string) => boolean])[]} */ ([
  ['empty', (v) => !v],
  ['escape', (v) => v.split('/').includes('..')],
  ['root', (v) => v === '/'],
  ['home', (v) => v === '~' || v === '/home'],
  ['relative', (v) => !v.startsWith('/') && !v.startsWith('~/')],
  ['protected', (v) => PROTECTED.some((p) => v === p || v.startsWith(`${p}/`))],
]);

/** @param {string} raw @returns {{ dir: string, display: string, reason: string, projects: number, wide: boolean }} */
export function checkScope(raw) {
  const v = tidy(raw);
  const bad = (/** @type {string} */ reason) => ({ dir: '', display: '', reason, projects: 0, wide: false });
  const refused = SCOPE_REFUSALS.find(([, fires]) => fires(v));
  if (refused) return bad(refused[0]);
  const known = Object.keys(FOLDERS).find((k) => v === k || v.startsWith(`${k}/`));
  if (!known) return bad('missing');
  const projects = v === known ? FOLDERS[/** @type {keyof typeof FOLDERS} */ (known)] : 0;
  return { dir: v.replace('~', HOME), display: v, reason: '', projects, wide: projects >= WIDE_FROM };
}

/** @param {string} seg @returns {boolean} The segment names something: no wildcard, or a literal left after an extension. */
const literalName = (seg) => {
  if (!seg || seg === '**') return false;
  if (!/[*?[]/.test(seg)) return true;
  return seg.replace(/\.[A-Za-z0-9]+$/, '').replace(/^[*?[\].]+|[*?[\].]+$/g, '') !== '';
};

/** @param {string} glob @returns {boolean} The glob names no file: `*`, `**`, `*.md`. */
export const isBroad = (glob) => !glob.replace(/^\.\//, '').split('/').some(literalName);

/** @param {string} g @returns {string} The reason a glob is refused, empty when it is fine. */
function globReason(g) {
  if (!g.trim()) return 'empty';
  if (g.length > GLOB_BYTES) return 'too_long';
  if (/^[/~]|[\\\0:]/.test(g)) return 'relative';
  const segs = g.replace(/^\.\//, '').split('/');
  if (segs.includes('..')) return 'escape';
  if (segs.some((s) => s === '' || s === '.')) return 'syntax';
  return '';
}

/** @param {string[]} globs @returns {string[]} What a grant lowers, in kinds. */
function lowersOf(globs) {
  const instr = INSTRUCTION_FILES.some((f) => globs.some((g) => globMatches(g, f)));
  return instr ? ['config', 'instructions'] : ['config'];
}

/** @param {string} glob @param {string} path @returns {boolean} The glob, matched against the end of the path. */
function globMatches(glob, path) {
  const re = glob.replace(/\./g, '\\.').replace(/\*\*\//g, '(?:.*/)?').replace(/\*\*/g, '.*').replace(/\*/g, '[^/]*').replace(/\?/g, '[^/]');
  return new RegExp(`(^|/)${re}$`).test(path);
}

/** @param {number} now */
export function createGrantWorld(now) {
  const iso = (/** @type {number} */ ms) => new Date(ms).toISOString();
  /** @param {string} id @param {string} scope @param {string[]} globs @param {{ end: number | null, created: number, used: number | null, uses: number }} when */
  const make = (id, scope, globs, when) => ({ id, scope: scope.replace('~', HOME), globs, created: iso(when.created), expires: when.end === null ? '' : iso(when.end), forever: when.end === null, last_used: when.used === null ? '' : iso(when.used), uses: when.uses });
  return {
    seq: 0,
    grants: [
      make('4c8e0a17d93b52f6', '~/work/worktrees', ['AGENTS.md', '.husky/*'], { end: now + 24 * MIN, created: now - 96 * MIN, used: now - 4 * MIN, uses: 14 }),
      make('b19d70e3a5c24f80', '~/workspace/payments-api', ['CLAUDE.md', '.pre-commit-config.yaml'], { end: now + 6 * DAY + 20 * HOUR, created: now - 4 * HOUR, used: now - 70 * MIN, uses: 5 }),
      make('7e3a95c1d0b84a26', '~/workspace/snippets', ['.husky/*', 'lefthook.yml'], { end: null, created: now - 12 * DAY, used: now - 2 * DAY, uses: 31 }),
      make('e52f08b6c7a1d349', '~/workspace/infra-k8s', ['.github/workflows/*'], { end: now + 7 * HOUR + 40 * MIN, created: now - 20 * MIN, used: null, uses: 0 }),
      make('0a6d41f9e8c35b72', '~/workspace/website', ['.husky/*'], { end: now - 3 * HOUR, created: now - 5 * HOUR, used: now - 4 * HOUR, uses: 9 }),
      make('d83b2c5a91f07e64', '~/work/worktrees', ['CLAUDE.md'], { end: now - 2 * DAY, created: now - 3 * DAY, used: now - 2 * DAY - 3 * HOUR, uses: 3 }),
    ],
  };
}

/** @typedef {ReturnType<typeof createGrantWorld>} GrantWorld */

/** @param {GrantWorld['grants'][number]} g @param {number} now */
const itemOf = (g, now) => {
  const end = g.forever ? null : Date.parse(g.expires);
  return {
    id: g.id, scope: tilde(g.scope), scope_dir: g.scope, globs: g.globs, lowers: lowersOf(g.globs), rules: lowersOf(g.globs).length > 1 ? [RULE_CONFIG, RULE_GUARD] : [RULE_CONFIG],
    created: g.created, expires: g.expires, forever: g.forever, state: end === null || end > now ? 'active' : 'expired',
    last_used: g.last_used, uses: g.uses, total_seconds: end === null ? 0 : Math.round((end - Date.parse(g.created)) / SECOND),
  };
};

/** @param {GrantWorld} w @param {string} id @returns {GrantWorld['grants'][number]} */
function resolve(w, id) {
  const exact = w.grants.find((g) => g.id === id);
  if (exact) return exact;
  const hits = id.length >= MIN_PREFIX ? w.grants.filter((g) => g.id.startsWith(id)) : [];
  if (hits.length > 1) throw new ApiError(400, 'bad_request', 'This id starts more than one grant.');
  if (!hits.length) throw new ApiError(404, 'not_found', 'No grant has this id.');
  return hits[0];
}

/** @param {GrantWorld} w @param {number} now */
const active = (w, now) => w.grants.filter((g) => g.forever || Date.parse(g.expires) > now);

/** @param {string} reason @param {string} message @param {number} status @param {string} [code] @returns {ApiError} */
const refusal = (reason, message, status, code = 'bad_request') => new ApiError(status, code, message, reason);

/** @typedef {{ under: string, globs: string[], for_seconds: number, forever: boolean }} CheckBody */

/** @param {string[]} globs @returns {{ glob: string, reason: string }[]} Each glob with the reason it is refused. */
function globChecks(globs) {
  const seen = new Set();
  return globs.map((g) => {
    const clean = g.trim().replace(/^\.\//, '');
    const reason = globReason(g) || (seen.has(clean) ? 'duplicate' : '');
    seen.add(clean);
    return { glob: clean, reason };
  });
}

/** @param {CheckBody} body @returns {string} Why the lifetime is out of bounds, empty when it is fine. */
function lifetimeReason(body) {
  const seconds = body.for_seconds || DEFAULT_SECONDS;
  if (body.forever) return '';
  if (seconds < MIN_SECONDS) return 'too_short';
  return seconds > MAX_SECONDS ? 'too_long' : '';
}

/** @param {CheckBody} body @returns {string} What is wrong with the list of globs as a whole. */
function listIssue(body) {
  if (!body.globs.length) return 'none';
  return body.globs.length > MAX_GLOBS ? 'count' : '';
}

/** @param {CheckBody} body @param {number} now */
function checkBody(body, now) {
  const scope = checkScope(body.under);
  const globs = globChecks(body.globs);
  const clean = globs.filter((g) => !g.reason).map((g) => g.glob);
  const lifetime = lifetimeReason(body);
  const issue = listIssue(body);
  const lowers = lowersOf(clean);
  return {
    ok: !scope.reason && !issue && !lifetime && globs.every((g) => !g.reason),
    scope, globs, globs_issue: issue, broad: clean.filter(isBroad), lifetime_reason: lifetime,
    expires: body.forever || lifetime ? '' : new Date(now + (body.for_seconds || DEFAULT_SECONDS) * SECOND).toISOString(), forever: body.forever,
    lowers, rules: lowers.length > 1 ? [RULE_CONFIG, RULE_GUARD] : [RULE_CONFIG],
  };
}

/** @param {{ confirm_forever: boolean, confirm: string }} body @param {string} folder @returns {boolean} The double confirmation: yes, and the typed folder. */
const foreverConfirmed = (body, folder) => body.confirm_forever && tidy(body.confirm) === folder;

/** @param {ReturnType<typeof checkBody>} res @param {CheckBody & { confirm_forever: boolean, confirm: string }} body @param {number} stored @throws {ApiError} When the server would refuse the grant. */
function refuseAdd(res, body, stored) {
  if (res.scope.reason) throw refusal(res.scope.reason, 'This folder cannot be the scope of a grant.', 403, 'refused');
  const bad = res.globs.find((g) => g.reason);
  if (bad || res.globs_issue) throw refusal(bad?.reason ?? res.globs_issue, 'A glob is refused.', 400);
  if (res.lifetime_reason) throw refusal('lifetime', 'The lifetime is out of bounds.', 400);
  if (body.forever && !foreverConfirmed(body, res.scope.display)) throw new ApiError(400, 'bad_request', 'The forever grant was not confirmed.');
  if (stored >= MAX_ACTIVE) throw new ApiError(409, 'conflict', 'Too many grants are stored.');
}

/**
 * @param {GrantWorld} w
 * @param {{ now: () => number }} o
 */
export const grantMethods = (w, o) => {
  const check = (/** @type {CheckBody} */ body) => checkBody(body, o.now());
  return {
    async grants() {
      const now = o.now();
      const live = active(w, now).map((g) => itemOf(g, now)).sort((a, b) => Number(a.forever) - Number(b.forever) || a.expires.localeCompare(b.expires));
      const gone = w.grants.filter((g) => !active(w, now).includes(g)).map((g) => itemOf(g, now)).sort((a, b) => b.expires.localeCompare(a.expires));
      const scopes = [...new Set([...live, ...gone].sort((a, b) => b.created.localeCompare(a.created)).map((g) => g.scope))].slice(0, 5);
      return { items: live, expired: gone, problem: '', limits: { default_seconds: DEFAULT_SECONDS, min_seconds: MIN_SECONDS, max_seconds: MAX_SECONDS }, suggest_scopes: scopes };
    },
    checkGrant: async (/** @type {CheckBody} */ body) => check(body),
    async addGrant(/** @type {CheckBody & { confirm_forever: boolean, confirm: string }} body */ body) {
      const res = check(body);
      refuseAdd(res, body, active(w, o.now()).length);
      const now = o.now();
      w.seq += 1;
      const id = `${((w.seq * SPREAD) >>> 0).toString(16).padStart(8, '0')}5b2d91c0`.slice(0, ID_LENGTH);
      const seconds = body.for_seconds || DEFAULT_SECONDS;
      const g = { id, scope: res.scope.dir, globs: res.globs.map((x) => x.glob), created: new Date(now).toISOString(), expires: body.forever ? '' : new Date(now + seconds * SECOND).toISOString(), forever: body.forever, last_used: '', uses: 0 };
      w.grants.unshift(g);
      return { grant: itemOf(g, now), grace_expires: null };
    },
    async extendGrant(/** @type {string} */ id, /** @type {number} */ addSeconds) {
      const g = resolve(w, id);
      const now = o.now();
      if (g.forever) throw refusal('forever', 'This grant cannot be extended.', 409, 'conflict');
      if (Date.parse(g.expires) <= now) throw refusal('expired', 'This grant cannot be extended.', 409, 'conflict');
      if (addSeconds <= 0 || addSeconds > MAX_SECONDS) throw refusal('lifetime', 'The lifetime is out of bounds.', 400);
      const end = Date.parse(g.expires);
      const next = Math.min(end + addSeconds * SECOND, now + MAX_SECONDS * SECOND);
      if (next <= end) throw refusal('at_limit', 'This grant cannot be extended.', 409, 'conflict');
      g.expires = new Date(next).toISOString();
      return { grant: itemOf(g, now), grace_expires: null };
    },
    async revokeGrant(/** @type {string} */ id) {
      const g = resolve(w, id);
      w.grants = w.grants.filter((x) => x !== g);
      return { revoked: g.id, grace_expires: null };
    },
  };
};
