import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import postcss from 'postcss';
import { MANIFEST } from '../manifest.js';
import { ROOT, eachRule, stylesheets, subjectClasses } from './helpers/css.mjs';

const BLOCKS = new Map(MANIFEST.flatMap((e) => [[e.name, e], ...(e.blocks ?? []).map((b) => [b, e])]));
const sheets = stylesheets();
const tokens = JSON.parse(readFileSync(`${ROOT}tokens.manifest.json`, 'utf8'));
const LAYERS = new Set(['base', 'components', 'utilities', 'tokens']);

test('every stylesheet is wrapped in cascade layers and imports nothing', () => {
  for (const { file, text } of sheets) {
    assert.ok(!/@import|!important/.test(text), `${file}: no @import or !important`);
    if (file.endsWith('layers.css')) continue;
    const top = postcss.parse(text).nodes.filter((n) => n.type !== 'comment');
    for (const node of top) {
      assert.ok(node.type === 'atrule' && node.name === 'layer' && LAYERS.has(node.params), `${file}: top-level nodes are @layer blocks`);
    }
    if (file.startsWith('components/')) assert.deepEqual(top.map((n) => /** @type {postcss.AtRule} */ (n).params), ['components'], `${file}: one components layer`);
  }
});

test('a block is styled by its own component folder only', () => {
  const owner = [];
  for (const { file, text } of sheets.filter((s) => s.file.startsWith('components/'))) {
    const folder = file.split('/')[1];
    eachRule(text, (rule) => {
      for (const sel of rule.selectors) {
        const mine = new RegExp(`\\.z-(?:${[...BLOCKS].filter(([, e]) => e.name === folder).map(([b]) => b).join('|')})(?![a-z0-9])`);
        for (const cls of subjectClasses(sel)) {
          const block = cls.replace(/^z-/, '').split('__')[0];
          // a rule may adjust another component only from inside its own block (context override)
          if (BLOCKS.get(block)?.name !== folder && !mine.test(sel)) owner.push(`${file}: ${sel}`);
        }
      }
    });
  }
  assert.deepEqual(owner, [], 'duplicate or misplaced block definitions');
});

test('stylesheets only use declared blocks, parts and variant values', () => {
  const variants = new Map();
  for (const e of MANIFEST) for (const [prop, values] of Object.entries(e.variants)) variants.set(prop, new Set([...(variants.get(prop) ?? []), ...values]));
  const parts = new Map(MANIFEST.map((e) => [e.name, new Set(e.parts)]));
  const problems = [];
  for (const { file, text } of sheets) {
    for (const m of text.matchAll(/\.z-([a-z0-9]+)(?:__([a-z0-9]+))?/g)) {
      const home = BLOCKS.get(m[1]);
      if (!home) problems.push(`${file}: unknown block z-${m[1]}`);
      else if (m[2] && !parts.get(home.name)?.has(m[2])) problems.push(`${file}: undeclared part z-${m[1]}__${m[2]}`);
    }
    for (const m of text.matchAll(/\[data-(variant|size|kind|tone|verdict|outcome|type)="([^"]+)"\]/g)) {
      if (!variants.get(m[1])?.has(m[2])) problems.push(`${file}: data-${m[1]}="${m[2]}" is not in the manifest`);
    }
  }
  assert.deepEqual(problems, []);
});

test('custom properties set from script match the ones the CSS reads', () => {
  const css = new Set(sheets.flatMap(({ text }) => [...text.matchAll(/var\(--_([a-z0-9-]+)/g)].map((m) => m[1])));
  const files = readdirSync(`${ROOT}components`).flatMap((d) => readdirSync(`${ROOT}components/${d}`).filter((f) => f.endsWith('.js')).map((f) => readFileSync(`${ROOT}components/${d}/${f}`, 'utf8')));
  const js = new Set(files.flatMap((t) => [...t.matchAll(/setLocal\([^,]+,\s*'([a-z0-9-]+)'/g)].map((m) => m[1])));
  assert.deepEqual([...css].sort(), [...js].sort());
});

test('breakpoints come from the token manifest', () => {
  const allowed = new Set([...Object.values(tokens.breakpoints), ...Object.values(tokens.breakpoints).map((n) => Number(n) + 1)]);
  for (const { file, text } of sheets) {
    for (const m of text.matchAll(/@(?:media|container)[^{]*\((?:max|min)-width:\s*(\d+)px\)/g)) assert.ok(allowed.has(Number(m[1])), `${file}: ${m[1]}px is not a breakpoint`);
  }
});

test('stylesheets stay small', () => {
  for (const { file, text } of sheets) assert.ok(text.split('\n').filter((l) => l.trim()).length <= 300, `${file} has more than 300 code lines`);
});

test('no lint suppression anywhere', () => {
  const all = [...sheets.map((s) => s.text), ...readdirSync(`${ROOT}components`).flatMap((d) => readdirSync(`${ROOT}components/${d}`).filter((f) => f.endsWith('.js')).map((f) => readFileSync(`${ROOT}components/${d}/${f}`, 'utf8')))];
  for (const text of all) assert.ok(!/stylelint-disable|eslint-disable/.test(text));
});

test('the facts of the Today line sit in a fixed three-column grid, so a long sentence wraps in its own cell', () => {
  const css = readFileSync(`${ROOT}components/stats/stats.css`, 'utf8');
  assert.match(css, /\.z-stats\s*\{[^}]*display:\s*grid[^}]*grid-template-columns:\s*minmax\(0, 1\.5fr\) repeat\(2, minmax\(0, 1fr\)\)/s);
  assert.match(css, /\.z-stats__by\s*\{[^}]*grid-column:\s*1 \/ -1/s, 'the breakdown spans the row');
});

test('the trusted hosts grid drops the type and the scope on a narrow page and keeps the note', () => {
  const css = readFileSync(`${ROOT}components/hostrow/hostrow.css`, 'utf8');
  const narrow = css.slice(css.indexOf('@container view (max-width: 980px)'), css.indexOf('@media (max-width: 760px)'));
  assert.match(narrow, /\.z-hostrow__scope[\s\S]*\.z-tag[\s\S]*\.z-hostrow__headtype[\s\S]*display: none/, 'scope and type are hidden, the header cell with them');
  assert.doesNotMatch(narrow, /__note/, 'the note is never hidden');
  const columns = (/** @type {string} */ sel) => (new RegExp(`${sel}[^}]*grid-template-columns: ([^;]+);`).exec(css)?.[1] ?? '').split(' var(').length;
  assert.ok(columns('\\.z-hostrow \\{\\s*align-items') > columns('@container view \\(max-width: 980px\\) \\{\\s*\\.z-hostrow'), 'fewer columns when narrow');
});
