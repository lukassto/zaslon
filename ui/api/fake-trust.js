/**
 * The trusted hosts and the taint release of the fake admin API. It keeps the rules of the server
 * (internal/taint/trusted.go and internal/uiapp/trustedhosts.go): the same refusals, the canonical form, duplicates and
 * covering entries, a typed confirmation that must equal the canonical pattern, and a release that needs the word.
 */
import { ApiError } from './api.js';
import { DAY, HOUR } from './fake-data.js';

const MIN = 60000;

const NOTE_MAX = 80;
const MIN_BITS_V4 = 8;
const MIN_BITS_V6 = 16;
const MIN_WILDCARD_LABELS = 2;
const RELEASE_WORD = 'release';
const LABEL = /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/;
const V4 = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/;
const V6 = /^[0-9a-f:]+$/;

/** @param {number} n @returns {string} */
const dotted = (n) => [n >>> 24, (n >>> 16) & 255, (n >>> 8) & 255, n & 255].join('.');

/** @param {string} s @returns {boolean} A plausible DNS name: labels of letters, digits and hyphens. */
const hostName = (s) => s.length > 0 && s.length <= 253 && s.split('.').every((l) => LABEL.test(l));

/** @param {string} s @returns {number | null} The IPv4 address as a number. */
function v4Number(s) {
  const m = V4.exec(s);
  if (!m) return null;
  const parts = m.slice(1).map(Number);
  return parts.some((p) => p > 255) ? null : ((parts[0] * 256 + parts[1]) * 256 + parts[2]) * 256 + parts[3];
}

/** @param {string} s @returns {boolean} */
const v6Address = (s) => V6.test(s) && s.includes(':') && (s.includes('::') ? s.split('::').length === 2 : s.split(':').length === 8) && s.split(':').every((g) => g.length <= 4);

/** @param {string} code @param {number} [n] @returns {Error} */
const refused = (code, n) => Object.assign(new Error(code), { detail: n === undefined ? code : `${code}:${n}` });

/** The ways a text is plainly no pattern, in the order the server checks them: a code and the test that raises it. */
const PRE_REFUSALS = /** @type {readonly (readonly [string, (p: string) => boolean])[]} */ ([
  ['empty', (p) => !p],
  ['space', (p) => /\s/.test(p)],
  ['any', (p) => p === '*' || p === '*.*' || p === '*.'],
  ['url', (p) => p.includes('://') || p.includes('?') || p.includes('#')],
  ['url', (p) => (p.match(/:/g) ?? []).length === 1 && /:\d+$/.test(p)],
  ['url', (p) => p.includes('/') && !/^[0-9a-f:.]+\/\d+$/.test(p)],
]);

/** @param {string} raw @returns {string} A code when the text is plainly no pattern. */
const preRefusal = (raw) => PRE_REFUSALS.find(([, test]) => test(raw.trim()))?.[0] ?? '';

/** @typedef {{ canonical: string, type: string, addresses: number, first: string, last: string, domain: string }} Info */

/** @param {string} p A lower-case pattern with a slash. @param {Info} info @returns {Info} */
function describeNetwork(p, info) {
  const [addr, bitsText] = p.split('/');
  const bits = Number(bitsText);
  const n = v4Number(addr);
  if (n !== null) {
    if (bits > 32) throw refused('bad_network');
    if (bits < MIN_BITS_V4) throw refused('network_wide', MIN_BITS_V4);
    const size = 2 ** (32 - bits);
    const first = n - (n % size);
    return { ...info, canonical: `${dotted(first)}/${bits}`, type: 'cidr', addresses: size, first: dotted(first), last: dotted(first + size - 1) };
  }
  if (!v6Address(addr) || bits > 128) throw refused('bad_network');
  if (bits < MIN_BITS_V6) throw refused('network_wide', MIN_BITS_V6);
  return { ...info, type: 'cidr' };
}

/** @param {string} p A lower-case pattern without a slash. @param {Info} info @returns {Info} */
function describeName(p, info) {
  if (v4Number(p) !== null) return { ...info, type: 'ip', addresses: 1, first: p, last: p };
  if (v6Address(p)) return { ...info, type: 'ip' };
  if (p.startsWith('*.')) {
    const rest = p.slice(2);
    if (!hostName(rest) || rest.split('.').length < MIN_WILDCARD_LABELS) throw refused('wildcard_narrow', MIN_WILDCARD_LABELS);
    return { ...info, type: 'wildcard', domain: rest };
  }
  if (!hostName(p)) throw refused('bad_host');
  return info;
}

/** @param {string} raw @returns {Info} */
export function describe(raw) {
  const early = preRefusal(raw);
  if (early) throw refused(early);
  const p = raw.trim().toLowerCase();
  const info = { canonical: p, type: 'host', addresses: 0, first: '', last: '', domain: '' };
  return p.includes('/') ? describeNetwork(p, info) : describeName(p, info);
}

/** @param {string} pattern @returns {{ first: number, size: number } | null} */
const range4 = (pattern) => {
  const [addr, bits] = pattern.split('/');
  const n = v4Number(addr);
  if (n === null) return null;
  const size = 2 ** (32 - (bits === undefined ? 32 : Number(bits)));
  return { first: n - (n % size), size };
};

/** @param {ReturnType<typeof describe>} e @param {ReturnType<typeof describe>} p @returns {boolean} Whether e already trusts everything p trusts. */
function covers(e, p) {
  if (e.type === 'wildcard') return p.type === 'host' ? p.canonical.endsWith(`.${e.domain}`) : p.type === 'wildcard' && p.domain.endsWith(`.${e.domain}`);
  if (!['ip', 'cidr'].includes(e.type) || !['ip', 'cidr'].includes(p.type)) return false;
  const [a, b] = [range4(e.canonical), range4(p.canonical)];
  return Boolean(a && b && a.size >= b.size && b.first >= a.first && b.first < a.first + a.size);
}

/** @param {string} pattern @param {string[]} list */
function judge(pattern, list) {
  const blank = { canonical: '', type: '', addresses: 0, first: '', last: '', domain: '' };
  let info;
  try {
    info = describe(pattern);
  } catch (e) {
    return { ...blank, state: 'bad', issue: 'refused', detail: /** @type {any} */ (e).detail ?? 'bad_host' };
  }
  const ok = { ...info, state: 'ok', issue: '', detail: '' };
  if (list.some((e) => e.toLowerCase() === info.canonical)) return { ...ok, state: 'warn', issue: 'duplicate' };
  const cover = list.find((e) => {
    try {
      return covers(describe(e), info);
    } catch {
      return false;
    }
  });
  return cover ? { ...ok, state: 'warn', issue: 'covered', detail: cover } : ok;
}

/** @param {number} now */
export function createTrustWorld(now) {
  const iso = (/** @type {number} */ ms) => new Date(ms).toISOString();
  const seed = [
    ['10.66.0.0/16', 'WireGuard to my servers', 18 * DAY, 2 * HOUR],
    ['git.example.org', 'Self-hosted GitLab', 16 * DAY, 26 * HOUR],
    ['192.168.1.20', 'Home NAS', 9 * DAY, null],
  ];
  return {
    hosts: seed.map(([pattern, note, added, used]) => ({ pattern: /** @type {string} */ (pattern), note: /** @type {string} */ (note), added_at: iso(now - /** @type {number} */ (added)), last_used: used === null ? '' : iso(now - /** @type {number} */ (used)) })),
    /** Tainted sessions that wait for a release: the live ones of the sample data. */
    tainted: [{ id: 's-c2e8f1', project: '~/work/infra-k8s', calls: 14, last: iso(now - 4 * MIN), taint_at: iso(now - 70 * MIN), sources: [{ kind: 'web', ref: 'docs.example.org' }] }],
  };
}

/** @param {ReturnType<typeof createTrustWorld>} w */
const view = (w) => w.hosts.map((h) => {
  const info = describe(h.pattern);
  return { pattern: h.pattern, type: info.type, addresses: info.addresses, first: info.first, last: info.last, domain: info.domain, note: h.note, added_at: h.added_at, last_used: h.last_used };
});

/**
 * @param {ReturnType<typeof createTrustWorld>} w
 * @param {{ now: () => number }} o
 */
export const trustMethods = (w, o) => ({
  trustedHosts: async () => ({ items: view(w).sort((a, b) => b.added_at.localeCompare(a.added_at)), problem: '' }),
  checkTrustedHost: async (/** @type {string} */ pattern) => judge(pattern, w.hosts.map((h) => h.pattern)),
  async addTrustedHost(/** @type {{ pattern: string, note: string, confirm: string }} */ body) {
    const res = judge(body.pattern, w.hosts.map((h) => h.pattern));
    if (res.issue === 'refused') throw new ApiError(400, 'bad_request', 'This pattern would trust too much or is no host.');
    if (res.issue === 'duplicate') throw new ApiError(409, 'conflict', 'This host is already on the list.');
    if (body.confirm !== res.canonical) throw new ApiError(400, 'bad_request', 'The typed confirmation does not match the pattern.');
    if (body.note.length > NOTE_MAX) throw new ApiError(400, 'bad_request', 'The note is too long.');
    w.hosts.unshift({ pattern: res.canonical, note: body.note.trim(), added_at: new Date(o.now()).toISOString(), last_used: '' });
    return { host: view(w).find((h) => h.pattern === res.canonical), grace_expires: null };
  },
  async removeTrustedHost(/** @type {string} */ pattern) {
    const key = pattern.trim().toLowerCase();
    if (!w.hosts.some((h) => h.pattern === key)) throw new ApiError(404, 'not_found', 'This host is not on the list.');
    w.hosts = w.hosts.filter((h) => h.pattern !== key);
    return { removed: key, grace_expires: null };
  },
  async saveTrustedHostNote(/** @type {string} */ pattern, /** @type {string} */ note) {
    const h = w.hosts.find((x) => x.pattern === pattern.trim().toLowerCase());
    if (!h) throw new ApiError(404, 'not_found', 'This host is not on the list.');
    if (note.length > NOTE_MAX) throw new ApiError(400, 'bad_request', 'The note is too long.');
    h.note = note.trim();
    return { host: view(w).find((x) => x.pattern === h.pattern), grace_expires: null };
  },
  taintedSessions: async () => ({ items: w.tainted.map((s) => ({ ...s })) }),
  async releaseSession(/** @type {string} */ id, /** @type {string} */ confirm) {
    if (confirm !== RELEASE_WORD) throw new ApiError(400, 'bad_request', 'The confirmation word does not match.');
    if (!w.tainted.some((s) => s.id === id)) throw new ApiError(404, 'not_found', 'This session has no taint state.');
    w.tainted = w.tainted.filter((s) => s.id !== id);
    return { released: id, grace_expires: null };
  },
});
