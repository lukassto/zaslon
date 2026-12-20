import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import stylelint from 'stylelint';
import { ESLint } from 'eslint';

const ROOT = new URL('..', import.meta.url).pathname;
const read = (/** @type {string} */ p) => readFileSync(`${ROOT}test/fixtures/${p}`, 'utf8');
const names = (/** @type {string} */ dir) => readdirSync(`${ROOT}test/fixtures/${dir}`);

/** The rule that must fire for each bad stylesheet; the message must tell the author what to use instead. */
const CSS_EXPECT = {
  'raw-hex': 'color-no-hex',
  'raw-rgba': 'function-disallowed-list',
  'raw-length': 'declaration-property-value-disallowed-list',
  'raw-time': 'declaration-property-value-disallowed-list',
  'color-mix': 'function-disallowed-list',
  important: 'declaration-no-important',
  physical: 'property-disallowed-list',
  'id-selector': 'selector-max-id',
  'class-name': 'selector-class-pattern',
  'utility-class': 'selector-class-pattern',
  'style-selector': 'selector-attribute-name-disallowed-list',
  'layer-name': 'layer-name-pattern',
  import: 'at-rule-disallowed-list',
  'raw-zindex': 'scale-unlimited/declaration-strict-value',
  'raw-font-size': 'declaration-property-value-disallowed-list',
  breakpoint: 'media-feature-name-value-allowed-list',
  'bad-property-name': 'custom-property-pattern',
  'primitive-token': 'declaration-property-value-disallowed-list',
  'accent-token': 'declaration-property-value-disallowed-list',
};

/** @param {string} code @param {string} file */
async function lintCss(code, file = 'components/demo/demo.css') {
  const { results } = await stylelint.lint({ code, codeFilename: `${ROOT}${file}`, configFile: `${ROOT}stylelint.config.mjs` });
  return results[0].warnings;
}

test('stylelint accepts stylesheets that use tokens only', async () => {
  for (const f of names('css/good')) assert.deepEqual((await lintCss(read(`css/good/${f}`))).map((w) => w.text), [], f);
});

test('stylelint rejects every bad stylesheet with the expected rule', async () => {
  assert.deepEqual(names('css/bad').map((f) => f.replace('.css', '')).sort(), Object.keys(CSS_EXPECT).sort(), 'every fixture has an expectation');
  for (const [name, rule] of Object.entries(CSS_EXPECT)) {
    const warnings = await lintCss(read(`css/bad/${name}.css`));
    assert.ok(warnings.some((w) => w.rule === rule), `${name}: expected ${rule}, got ${warnings.map((w) => w.rule).join(', ') || 'nothing'}`);
  }
});

test('stylelint keeps components off primitives and off the accent: only the component roles reach them', async () => {
  for (const name of ['primitive-token', 'accent-token']) {
    const [w] = (await lintCss(read(`css/bad/${name}.css`))).filter((x) => x.rule === 'declaration-property-value-disallowed-list');
    assert.match(w.text, /--cmp-/, `${name}: the message points to the component roles`);
  }
});

test('stylelint messages name the token to use', async () => {
  const [w] = (await lintCss(read('css/bad/raw-zindex.css'))).filter((x) => x.rule.includes('strict-value'));
  assert.match(w.text, /Use a token/);
});

const JS_EXPECT = {
  hex: 'no-restricted-syntax',
  'colour-fn': 'no-restricted-syntax',
  'raw-unit': 'no-restricted-syntax',
  'raw-time': 'no-restricted-syntax',
  'style-assign': 'no-restricted-syntax',
  'css-text': 'no-restricted-syntax',
  'set-style': 'no-restricted-syntax',
  'create-button': 'no-restricted-syntax',
  'raw-markup': 'no-restricted-syntax',
  'style-markup': 'no-restricted-syntax',
  'inner-html': 'no-restricted-syntax',
  'insert-html': 'no-restricted-syntax',
  'class-name': 'no-restricted-syntax',
  'document-write': 'no-restricted-properties',
  'component-import': 'no-restricted-imports',
  'too-long': 'max-lines-per-function',
  'raw-text': 'i18n/no-raw-text',
};

const eslint = new ESLint({ cwd: ROOT });
/** @param {string} code @param {string} file */
async function lintJs(code, file) {
  const [r] = await eslint.lintText(code, { filePath: `${ROOT}${file}` });
  return r.messages;
}

test('eslint accepts pages that compose the catalogue and components that build DOM', async () => {
  assert.deepEqual(await lintJs(read('js/good/page.js'), 'pages/page.js'), []);
  assert.deepEqual(await lintJs(read('js/good/component.js'), 'components/demo/demo.js'), []);
});

test('eslint rejects every bad page with the expected rule', async () => {
  assert.deepEqual(names('js/bad').map((f) => f.replace('.js', '')).sort(), Object.keys(JS_EXPECT).sort(), 'every fixture has an expectation');
  for (const [name, rule] of Object.entries(JS_EXPECT)) {
    const messages = await lintJs(read(`js/bad/${name}.js`), 'pages/page.js');
    assert.ok(messages.some((m) => m.ruleId === rule), `${name}: expected ${rule}, got ${messages.map((m) => m.ruleId).join(', ') || 'nothing'}`);
  }
});

test('eslint messages name the replacement', async () => {
  const [m] = await lintJs(read('js/bad/create-button.js'), 'pages/page.js');
  assert.match(m.message, /catalogue|ui\.Button/);
});

test('eslint ignores inline disable comments, so a file cannot switch a rule off', async () => {
  const messages = await lintJs("// eslint-disable-next-line no-restricted-syntax\nexport const c = '#ff8800';", 'pages/page.js');
  assert.ok(messages.some((m) => m.ruleId === 'no-restricted-syntax'));
});
