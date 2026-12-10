/**
 * The site shows no logo: the header carries a text wordmark. Only the favicon is built from the
 * approved new mark (10-stack-small.svg), in one colour: black on light, white on dark. These files
 * come from the owner's local logo set and are NOT in the public repository yet. The social preview
 * PNG (the og:image of shared links) still shows the new logo.
 */
export const BRAND = {
  dir: '/brand',
  // Versioned names: a browser that cached an earlier icon under the old name cannot serve it.
  // Raise the number in the file names when the icon changes again.
  favicon: 'favicon.v2.svg',
  favicon16: 'favicon-16.v2.png',
  favicon32: 'favicon-32.v2.png',
} as const;

/** Facts about the social preview PNG; tests read the real file and compare. */
export const SOCIAL_CARD = { file: 'brand/social-preview.png', width: 1280, height: 640 } as const;

/** Void, the dark surface of docs/brand.md, and Paper, the light one. */
export const THEME_COLOUR = { dark: '#0D1117', light: '#F4F3F8' } as const;
