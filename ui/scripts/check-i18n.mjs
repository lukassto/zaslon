// Checks the catalogues in i18n/: every locale has the keys of en.json and no others, every message parses, the
// placeholders match English, plural messages carry every category the locale uses, and no text has a dash that reads
// as machine-written. Run by `pnpm run check`; exits 1 with one line per problem.
import { readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describeNodes, parseMessage } from '../lib/i18n-message.js';

const DIR = fileURLToPath(new URL('../i18n/', import.meta.url));
const SOURCE = 'en';
const DASH = /—|\s–\s/;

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

/** @returns {string[]} */
export function checkAll() {
  const locales = readdirSync(DIR).filter((f) => f.endsWith('.json')).map((f) => f.slice(0, -5));
  const english = load(SOURCE);
  const problems = [];
  for (const locale of locales) {
    const cat = load(locale);
    for (const key of Object.keys(english)) if (!(key in cat)) problems.push(`${locale}/${key}: missing`);
    for (const key of Object.keys(cat)) if (!(key in english)) problems.push(`${locale}/${key}: not in ${SOURCE}.json`);
    for (const [key, src] of Object.entries(cat)) if (key in english) problems.push(...checkMessage(locale, key, src, english[key]));
  }
  return problems;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const problems = checkAll();
  for (const p of problems) console.error(p);
  if (problems.length) process.exit(1);
  console.log('i18n: catalogues agree');
}
