import { fontProviders } from 'astro/config';

/**
 * Geist Sans and Geist Mono (SIL OFL 1.1), self-hosted from the Fontsource packages. Each subset
 * is its own file with the unicode range Fontsource publishes, so a browser downloads Latin only
 * unless the page shows other scripts (the locale demo has German and Russian).
 */
const RANGES = {
  latin: 'U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD',
  'latin-ext':
    'U+0100-02BA,U+02BD-02C5,U+02C7-02CC,U+02CE-02D7,U+02DD-02FF,U+0304,U+0308,U+0329,U+1D00-1DBF,U+1E00-1E9F,U+1EF2-1EFF,U+2020,U+20A0-20AB,U+20AD-20C0,U+2113,U+2C60-2C7F,U+A720-A7FF',
  cyrillic: 'U+0301,U+0400-045F,U+0490-0491,U+04B0-04B1,U+2116',
} as const;

type Subset = keyof typeof RANGES;
const SUBSETS = Object.keys(RANGES) as Subset[];

function variant(pkg: string, file: string, subset: Subset) {
  return {
    src: [`${pkg}/files/${file}-${subset}-wght-normal.woff2`] as [string],
    weight: '100 900',
    style: 'normal' as const,
    display: 'swap' as const,
    unicodeRange: RANGES[subset].split(',') as [string, ...string[]],
  };
}

function family(name: string, cssVariable: string, pkg: string, file: string, fallbacks: string[]) {
  const [first, ...rest] = SUBSETS.map((subset) => variant(pkg, file, subset));
  if (!first) throw new Error('no font subsets configured');
  return {
    provider: fontProviders.local(),
    name,
    cssVariable,
    fallbacks,
    options: { variants: [first, ...rest] as [typeof first, ...(typeof first)[]] },
  };
}

export const fonts = [
  family('Geist', '--font-geist', '@fontsource-variable/geist', 'geist', ['system-ui', 'sans-serif']),
  family('Geist Mono', '--font-geist-mono', '@fontsource-variable/geist-mono', 'geist-mono', ['ui-monospace', 'monospace']),
];
