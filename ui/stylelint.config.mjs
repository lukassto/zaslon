// Plain modern CSS only. Raw values live in css/tokens.css (generated); everything else uses tokens.
const RAW_UNIT = String.raw`/\d(?:px|rem|em|ms|s|pt|vmin|vmax)\b/`;
const VAR_OK = [String.raw`/^(?:calc|min|max|clamp)\(.*var\(--/`];
const RELATIVE = [String.raw`/^-?\d*\.?\d+(?:%|vw|vh|fr)$/`];
const KEYWORDS = ['inherit', 'initial', 'unset', 'revert', 'none', 'auto', 'normal', '0', 'currentColor', 'transparent', 'fit-content', 'min-content', 'max-content', '1', 'hidden', 'visible',
  'solid', 'dashed', 'dotted', 'linear', 'ease', 'ease-in', 'ease-out', 'ease-in-out', 'forwards', 'backwards', 'infinite', 'inset', 'both', 'bold', 'center', 'all', 'opacity', 'transform', 'background', 'border-color', 'color', 'width', 'height', 'visibility', 'grid-template-rows', 'box-shadow', 'translate'];
const strict = (props) => [props, {
  ignoreVariables: true, ignoreFunctions: false, disableFix: true,
  ignoreValues: [...KEYWORDS, ...VAR_OK, ...RELATIVE],
  message: 'Use a token: var(--c-*, --cmp-*, --sp-*, --sz-*, --r-*, --fs-*, --sh-*, --z-*, --dur-*) from tokens.css, not "${value}" for ${property}.',
}];

export default {
  extends: ['stylelint-config-standard'],
  plugins: ['stylelint-declaration-strict-value', 'stylelint-order'],
  reportNeedlessDisables: true, reportInvalidScopeDisables: true,
  allowEmptyInput: false,
  rules: {
    'color-no-hex': true,
    'color-named': 'never',
    'function-disallowed-list': ['rgb', 'rgba', 'hsl', 'hsla', 'hwb', 'lab', 'lch', 'oklab', 'oklch', 'color', 'color-mix', 'light-dark'],
    // Components read semantic tokens, never a primitive, and never the accent or the human colour directly: those reach a
    // component only through a --cmp-* role that tokens/derived.tokens.json assigns (button fill, focus ring, tab indicator,
    // switch, check box, queue count). That keeps the accent to the places the design allows.
    'declaration-property-value-disallowed-list': [{ '/^(?!--)/': [RAW_UNIT, String.raw`/var\(--p-/`, String.raw`/var\(--c-(?:accent|signal)/`] }, { message: (property, value) => `${value} is not allowed for ${property}: use a semantic token (--c-*, --sp-*, --fs-*); primitives and the accent reach a component only through a --cmp-* role.` }],
    'scale-unlimited/declaration-strict-value': strict([
      '/color$/', 'fill', 'stroke', 'z-index', 'opacity', 'font-family', 'font-size', 'font-weight', 'line-height', 'letter-spacing',
      'border-radius', 'box-shadow', '/^border(-[a-z]+)*-width$/', 'transition-duration', 'animation-duration',
      '/^(margin|padding)/', 'gap', 'row-gap', 'column-gap', 'width', 'height', '/^(min|max)-(width|height)$/',
    ]),
    'declaration-no-important': true,
    'property-disallowed-list': [['/^(margin|padding)-(left|right)$/', 'left', 'right', '/^border-(left|right)(-.+)?$/'], { message: 'Use logical properties: margin-inline, padding-inline, inset-inline, border-inline-*.' }],
    'selector-max-id': 0,
    'selector-max-specificity': '0,5,0',
    'selector-max-compound-selectors': 4,
    'max-nesting-depth': [2, { ignore: ['blockless-at-rules'] }],
    'selector-class-pattern': ['^z-[a-z0-9]+(?:__[a-z0-9]+)?$', { message: 'Classes are z-<block> or z-<block>__<part>; variants and states are data attributes.' }],
    'selector-attribute-name-disallowed-list': ['style'],
    'custom-property-pattern': ['^(?:p|c|sp|r|fs|lh|ls|fw|ff|sh|z|dur|ease|bw|op|sz|cp|cmp)-[a-z0-9-]+$|^_[a-z0-9-]+$'],
    'layer-name-pattern': '^(tokens|base|components|utilities)$',
    'media-feature-name-value-allowed-list': { 'max-width': ['/^(?:560|760|980)px$/'], 'min-width': ['/^561px$/'] },
    'at-rule-disallowed-list': ['import'],
    'order/properties-alphabetical-order': true,
    // The design cascade (a later rule refines an earlier one) is kept as drawn; @layer already orders the files.
    'no-descending-specificity': null,
    'color-function-alias-notation': null,
    'color-hex-length': null,
    // style rules (stylelint-config-standard) that conflict with generated or deliberate forms
    'declaration-block-no-redundant-longhand-properties': null,
    'shorthand-property-no-redundant-values': null,
    'alpha-value-notation': null,
    'color-function-notation': null,
    'value-keyword-case': null,
    'number-max-precision': null,
    'selector-not-notation': null,
    'media-feature-range-notation': 'prefix',
    'selector-pseudo-element-colon-notation': 'double',
    'property-no-vendor-prefix': null,
    'value-no-vendor-prefix': null,
    'import-notation': null,
    'comment-empty-line-before': null,
    'rule-empty-line-before': null,
    'at-rule-empty-line-before': null,
    'declaration-empty-line-before': null,
  },
  overrides: [
    { files: ['css/tokens.css'], rules: {
      'color-no-hex': null, 'color-named': null, 'function-disallowed-list': null, 'declaration-property-value-disallowed-list': null,
      'scale-unlimited/declaration-strict-value': null, 'custom-property-pattern': null, 'selector-class-pattern': null,
      'order/properties-alphabetical-order': null, 'declaration-block-no-redundant-longhand-properties': null, 'selector-max-specificity': null } },
  ],
};
