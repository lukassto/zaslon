import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { ROOT, definitions, stylesheets } from './helpers/css.mjs';

const tokensCss = readFileSync(`${ROOT}css/tokens.css`, 'utf8');
const manifest = JSON.parse(readFileSync(`${ROOT}tokens.manifest.json`, 'utf8'));
const defined = definitions(tokensCss);
const sheets = stylesheets();
const used = new Set(sheets.flatMap(({ text }) => [...text.matchAll(/var\((--[a-z0-9-]+)/g)].map((m) => m[1])));

/** @param {string} selector @returns {string} The block of tokens.css that starts with the selector. */
function block(selector) {
  const start = tokensCss.indexOf(selector);
  assert.ok(start >= 0, `tokens.css has ${selector}`);
  return tokensCss.slice(start, tokensCss.indexOf('\n  }', start));
}

test('every token a stylesheet reads is defined, and never a primitive', () => {
  for (const name of used) {
    if (name.startsWith('--_')) continue;
    assert.ok(defined.has(name), `${name} is not defined in tokens.css`);
    assert.ok(!name.startsWith('--p-'), `${name}: components use semantic tokens only`);
  }
});

test('every themed token exists in every theme', () => {
  for (const theme of manifest.themes) {
    const text = block(theme === 'dark' ? '[data-theme="dark"]' : `[data-theme="${theme}"]`);
    const names = new Set(definitions(text).keys());
    for (const t of manifest.themed) assert.ok(names.has(t), `${t} missing in ${theme}`);
  }
});

test('semantic tokens are used, or are theme or density inputs', () => {
  const referenced = new Set([...tokensCss.matchAll(/var\((--[a-z0-9-]+)/g)].map((m) => m[1]));
  const unused = manifest.semantic.filter((n) => !used.has(n) && !referenced.has(n));
  assert.deepEqual(unused, [], 'remove unused tokens from tokens/*.tokens.json');
});

test('no raw colour or length leaves tokens.css', () => {
  for (const { file, text } of sheets) {
    const body = text.split('\n').filter((l) => !/@(?:media|container)/.test(l)).join('\n');
    assert.ok(!/#[0-9a-fA-F]{3,8}\b/.test(body), `${file}: hex colour`);
    assert.ok(!/\b\d*\.?\d+(?:px|rem)\b/.test(body), `${file}: raw length`);
  }
});

test('the breakpoints are the three page-level widths', () => {
  assert.deepEqual(Object.values(manifest.breakpoints).sort((a, b) => a - b), [560, 760, 980]);
});

/** The accent reaches the interface only through these roles, and only these components may read them. */
const ACCENT_OWNERS = {
  '--cmp-button-primary-bg': ['button'],
  '--cmp-button-primary-bg-hover': ['button'],
  '--cmp-button-primary-fg': ['button', 'switch'],
  '--cmp-focus-ring': ['editor', 'input', 'base'],
  '--cmp-selection-bg': ['base'],
  '--cmp-switch-on': ['switch'],
  '--cmp-tab-indicator': ['tabs'],
  '--cmp-check-accent': ['check', 'facets'],
  '--cmp-queue-count-bg': ['badge'],
  '--cmp-queue-count-fg': ['badge'],
};

test('the accent roles are read by their owner components only', () => {
  for (const { file, text } of sheets) {
    const owner = file.replace(/^.*\/([^/]+)\.css$/, '$1');
    for (const [role, owners] of Object.entries(ACCENT_OWNERS)) {
      if (text.includes(`var(${role})`)) assert.ok(owners.includes(owner), `${file} reads ${role}, which belongs to ${owners.join(', ')}`);
    }
  }
});

test('no component reads the accent, the signal colour or a primitive directly', () => {
  for (const { file, text } of sheets) {
    assert.doesNotMatch(text, /var\(--(?:c-accent|c-signal|p-)/, `${file} reaches past the --cmp-* roles`);
  }
});
