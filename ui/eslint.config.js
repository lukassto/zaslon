import { defineConfig } from 'eslint/config';
import i18n from './scripts/eslint-no-raw-text.mjs';

const HEX = { selector: 'Literal[value=/^#(?:[0-9a-fA-F]{3,4}){1,2}$/]', message: 'No hex colour; use a token via the catalogue.' };
const COLOUR_FN = { selector: String.raw`Literal[value=/(?:rgba?|hsla?|hwb|oklch|oklab|color-mix)\s*\(/i]`, message: 'No colour function; use a token.' };
const RAW_UNIT = { selector: String.raw`Literal[value=/^-?\d*\.?\d+(?:px|rem|em|ms|s)$/]`, message: 'No raw length or time; use a token or a component variant.' };
const STYLE_ATTR = { selector: String.raw`TemplateElement[value.raw=/\bstyle\s*=/]`, message: 'No style attribute in markup strings.' };
const STYLE_ASSIGN = { selector: "AssignmentExpression[left.object.property.name='style']", message: 'No element.style.x = ...; set a custom property in a catalogue component or change a data attribute.' };
const CSS_TEXT = { selector: "MemberExpression[property.name='cssText']", message: 'No cssText.' };
const SET_STYLE_ATTR = { selector: "CallExpression[callee.property.name='setAttribute'][arguments.0.value='style']", message: 'No style attribute.' };
const SET_PROPERTY = { selector: "CallExpression[callee.property.name='setProperty'][arguments.0.value!=/^--_/]", message: 'Only component-local custom properties (--_name) may be set from JS.' };
const RAW_ELEMENT = { selector: "CallExpression[callee.property.name='createElement'][arguments.0.value=/^(button|a|input|select|textarea|dialog|details|summary)$/]", message: 'Interactive elements come from the catalogue: use ui.Button, ui.Input, ui.Dialog from ui/index.js.' };
const RAW_MARKUP = { selector: String.raw`TemplateElement[value.raw=/<(?:button|input|select|textarea|dialog|details)\b/]`, message: 'No hand-written interactive markup; use a catalogue component.' };
const CLASS_HACK = { selector: "AssignmentExpression[left.property.name=/^(className|innerHTML|outerHTML)$/]", message: 'Pages do not set classes or HTML; compose catalogue components.' };
const CLASS_NAME = { selector: String.raw`Property[key.name='class'] > Literal[value=/(?:^|\s)(?!z-)\S/]`, message: 'Catalogue classes are z-<block> or z-<block>__<part>.' };

const INSERT_HTML = { selector: "CallExpression[callee.property.name=/^(insertAdjacentHTML|createContextualFragment|parseFromString|write|writeln)$/]", message: 'Markup strings are never parsed: build nodes with the catalogue (text goes in as text).' };

const common = [INSERT_HTML, HEX, COLOUR_FN, RAW_UNIT, STYLE_ATTR, STYLE_ASSIGN, CSS_TEXT, SET_STYLE_ATTR];

/** The shared rule set. Apps compose from this function so a downstream config cannot drop a ban. */
export function rules() {
  return {
    'no-restricted-syntax': ['error', ...common, RAW_ELEMENT, RAW_MARKUP, CLASS_HACK],
    'no-restricted-properties': ['error', { object: 'document', property: 'write', message: 'No document.write.' }],
    'max-lines': ['error', { max: 300, skipBlankLines: true, skipComments: true }],
    'max-lines-per-function': ['error', { max: 60, skipBlankLines: true, skipComments: true }],
    complexity: ['error', 10],
    'max-depth': ['error', 3],
    'max-params': ['error', 4],
    'no-restricted-imports': ['error', { patterns: [{ group: ['**/components/*/*', '!**/components/*/index.js'], message: 'Import a component only through its folder index (components/<name>/index.js) or ui/index.js.' }] }],
  };
}

export default defineConfig([
  { ignores: ['node_modules/**', 'tokens/**', 'test/fixtures/**'] },
  {
    files: ['**/*.{js,mjs}'],
    linterOptions: { noInlineConfig: true, reportUnusedDisableDirectives: 'error' },
    languageOptions: { ecmaVersion: 'latest', sourceType: 'module', globals: { document: 'readonly', window: 'readonly', globalThis: 'readonly', console: 'readonly', process: 'readonly', matchMedia: 'readonly', setTimeout: 'readonly', clearTimeout: 'readonly', URL: 'readonly' } },
    rules: rules(),
  },
  // the catalogue and its helpers are the one place that builds interactive DOM and sets custom properties
  {
    files: ['components/**/*.js', 'lib/**/*.js'],
    rules: { 'no-restricted-syntax': ['error', ...common, SET_PROPERTY, CLASS_NAME], 'no-restricted-imports': 'off' },
  },
  // the helper that implements custom-property hand-over is the one place that may call setProperty with a computed name
  { files: ['lib/dom.js'], rules: { 'no-restricted-syntax': ['error', ...common, CLASS_NAME] } },
  // tests and scripts are tooling: they may import component internals and use raw fixtures
  {
    files: ['test/**/*.{js,mjs}', 'scripts/**/*.mjs', 'gallery/**/*.js', '*.config.{js,mjs}'],
    rules: { 'no-restricted-syntax': 'off', 'no-restricted-imports': 'off', 'max-lines-per-function': 'off', 'max-params': 'off', complexity: 'off', 'max-depth': 'off', 'max-lines': ['error', { max: 400, skipBlankLines: true, skipComments: true }] },
  },
  // text people read lives in i18n/en.json; the fake server's fixtures imitate data and are not translated
  {
    files: ['pages/**/*.js', 'app/**/*.js', 'components/**/*.js', 'api/need-text.js'],
    plugins: { i18n },
    rules: { 'i18n/no-raw-text': 'error' },
  },
  { files: ['manifest.js'], rules: { 'max-lines': 'off', 'no-restricted-syntax': 'off', 'max-lines-per-function': 'off' } },
]);
