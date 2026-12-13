/**
 * Site-wide constants. One place for the name, the URLs and the base path.
 * GitHub Pages serves the project site below `base`.
 */
export const SITE = {
  name: 'Zaslon',
  title: 'Zaslon',
  tagline: 'Ask before your agent does anything irreversible.',
  description:
    'Zaslon is a guard for AI coding agents, written in Go. It runs as a hook on every tool call and asks you first when it matters. It is deterministic and local, with no model calls. Claude Code is the first target.',
  origin: 'https://lukassto.github.io',
  base: '/zaslon',
  repoUrl: 'https://github.com/lukassto/zaslon',
  repoBlobUrl: 'https://github.com/lukassto/zaslon/blob/main',
  releasesUrl: 'https://github.com/lukassto/zaslon/releases',
  license: 'MIT',
  /** The licensing page, below the base path. */
  licensePath: '/docs/concepts/licensing/',
  llmsPath: '/llms.txt',
} as const;

/** Absolute path inside the site, with the base path. `path` starts with a slash. */
export const href = (path: string): string => `${SITE.base}${path}`;

export interface NavLink {
  label: string;
  path: string;
  /** Path prefixes that mark the link as current. */
  match: readonly string[];
  /** Prefixes that belong to another link although they start like this one. */
  except?: readonly string[];
}

const HOW_PATH = '/docs/concepts/how-it-works/';
const EVIDENCE_PATH = '/docs/concepts/evidence/';

/** Primary navigation. Everything else lives in the docs sidebar. */
export const NAV: readonly NavLink[] = [
  { label: 'Docs', path: '/docs/', match: ['/docs/'], except: [HOW_PATH, EVIDENCE_PATH] },
  { label: 'How it works', path: HOW_PATH, match: [HOW_PATH] },
  { label: 'Evidence', path: EVIDENCE_PATH, match: [EVIDENCE_PATH] },
  { label: 'Changelog', path: '/changelog/', match: ['/changelog/'] },
];

/** Whether `pathname` (with the base path) belongs to the link. */
export function isCurrent(link: NavLink, pathname: string): boolean {
  const within = (prefixes: readonly string[]): boolean =>
    prefixes.some((prefix) => pathname.startsWith(href(prefix)));
  return within(link.match) && !within(link.except ?? []);
}
