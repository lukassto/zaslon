// Checks the catalogues in i18n/: every locale has the keys of en.json and no others, every message parses, the
// placeholders match English, plural messages carry every category the locale uses, and no text has a dash that reads
// as machine-written. Run by `pnpm run check`; exits 1 with one line per problem.
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describeNodes, parseMessage } from '../lib/i18n-message.js';

const DIR = fileURLToPath(new URL('../i18n/', import.meta.url));
const SOURCE = 'en';
const DASH = /—|\s–\s/;
/** Where code may call `t()`; the fake server's fixtures and the catalogues themselves are not code that asks for text. */
const CODE_DIRS = ['pages', 'app', 'components', 'lib', 'api'];
const CODE_FILES = ['index.js', 'main.js', 'manifest.js'];
const ROOT = fileURLToPath(new URL('../', import.meta.url));
const KEY_SHAPE = /['"`]([a-z][A-Za-z0-9_-]*(?:\.[A-Za-z0-9_-]+)+)['"`]/g;
const CALL_LITERAL = /\bt\(\s*['"`]([^'"`$]+)['"`]/g;
const CALL_PREFIX = /\bt\(\s*`([^`$]*)\$\{/g;

/** @param {string} locale @returns {Record<string, string>} */
const load = (locale) => JSON.parse(readFileSync(`${DIR}${locale}.json`, 'utf8'));

/** @param {Set<string>} a @param {Set<string>} b */
const same = (a, b) => a.size === b.size && [...a].every((x) => b.has(x));

/**
 * @param {string} locale
 * @param {string} key
 * @param {string} src
 * @param {string} english
 * @returns {string[]} Problems of one message.
 */
export function checkMessage(locale, key, src, english) {
  const at = `${locale}/${key}`;
  /** @type {ReturnType<typeof describeNodes>} */ let mine;
  /** @type {ReturnType<typeof describeNodes>} */ let theirs;
  try {
    mine = describeNodes(parseMessage(src));
    theirs = describeNodes(parseMessage(english));
  } catch (e) {
    return [`${at}: ${/** @type {Error} */ (e).message}`];
  }
  const out = [];
  if (DASH.test(src)) out.push(`${at}: dash that reads as machine-written, use a colon or a comma`);
  // A plain value, a number and a plural all take one value, so a language may use a plural where English has none.
  const sig = (/** @type {Map<string, string>} */ m) => [...m].map(([n, k]) => `${n}:${k === 'select' ? 'select' : 'value'}`).sort().join(',');
  if (sig(mine.args) !== sig(theirs.args)) out.push(`${at}: placeholders differ from ${SOURCE} (${sig(mine.args)} against ${sig(theirs.args)})`);
  for (const [name, cases] of mine.selects) if (!same(cases, theirs.selects.get(name) ?? new Set())) out.push(`${at}: select "${name}" has other cases than ${SOURCE}`);
  const need = new Set(new Intl.PluralRules(locale).resolvedOptions().pluralCategories);
  for (const [name, cases] of mine.plurals) {
    const missing = [...need].filter((c) => !cases.has(c));
    if (missing.length) out.push(`${at}: plural "${name}" lacks ${missing.join(', ')}`);
  }
  return out;
}

/** @param {string} dir @returns {string[]} Every source file under a folder. */
function sources(dir) {
  return readdirSync(dir).flatMap((name) => {
    const path = `${dir}/${name}`;
    if (statSync(path).isDirectory()) return sources(path);
    return /\.js$/.test(name) && !name.startsWith('fake-') ? [path] : [];
  });
}

/**
 * Keys the code asks for. A `t('a.b')` call names its key; `t(`a.${x}`)` names a prefix, which a table of codes uses
 * (verdicts, kinds, severities); a string that is exactly a key counts as a typed constant, for keys kept in data.
 * @returns {{ called: Set<string>, mentioned: Set<string>, prefixes: Set<string> }}
 */
export function usedKeys() {
  const files = [...CODE_DIRS.flatMap((d) => sources(`${ROOT}${d}`)), ...CODE_FILES.map((f) => `${ROOT}${f}`)];
  const called = new Set();
  const mentioned = new Set();
  const prefixes = new Set();
  for (const file of files) {
    const code = readFileSync(file, 'utf8');
    for (const m of code.matchAll(CALL_LITERAL)) called.add(m[1]);
    for (const m of code.matchAll(CALL_PREFIX)) prefixes.add(m[1]);
    for (const m of code.matchAll(KEY_SHAPE)) mentioned.add(m[1]);
  }
  return { called, mentioned, prefixes };
}

/** @param {Record<string, string>} english @returns {string[]} Keys the code asks for that do not exist, and keys nothing asks for. */
export function checkUsage(english) {
  const { called, mentioned, prefixes } = usedKeys();
  const keys = Object.keys(english);
  const out = [];
  for (const k of called) if (!(k in english)) out.push(`${SOURCE}/${k}: used by t() but not defined`);
  for (const p of prefixes) if (!keys.some((k) => k.startsWith(p))) out.push(`${SOURCE}/${p}*: dynamic key prefix matches no key`);
  for (const k of keys) {
    const used = called.has(k) || mentioned.has(k) || [...prefixes].some((p) => k.startsWith(p));
    if (!used) out.push(`${SOURCE}/${k}: unused, delete it`);
  }
  return out;
}

/**
 * @param {{ strict?: boolean }} [options] Strict: a key missing in German or Russian is an error. Without it the key
 * falls back to English at run time, which is the designed behaviour while the translations are written.
 * @returns {string[]}
 */
export function checkAll({ strict = false } = {}) {
  const locales = readdirSync(DIR).filter((f) => f.endsWith('.json')).map((f) => f.slice(0, -5));
  const english = load(SOURCE);
  const problems = checkUsage(english);
  for (const locale of locales) {
    const cat = load(locale);
    if (strict || locale === SOURCE) for (const key of Object.keys(english)) if (!(key in cat)) problems.push(`${locale}/${key}: missing`);
    for (const key of Object.keys(cat)) if (!(key in english)) problems.push(`${locale}/${key}: not in ${SOURCE}.json`);
    for (const [key, src] of Object.entries(cat)) if (key in english) problems.push(...checkMessage(locale, key, src, english[key]));
  }
  return problems;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const problems = checkAll({ strict: process.argv.includes('--strict') });
  for (const p of problems) console.error(p);
  if (problems.length) process.exit(1);
  console.log('i18n: catalogues agree');
}
