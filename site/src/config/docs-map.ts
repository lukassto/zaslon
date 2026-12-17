import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';

/**
 * Which files of the repository are published on the site, and where. docs/ stays the single source
 * of truth: scripts/sync-docs.ts copies these files into the generated content collection and
 * rewrites their links. A source that is missing is skipped with a warning, so the site still builds.
 */
export interface DocPage {
  /** Path relative to the repository root. */
  source: string;
  /** Site slug below the base path, without slashes at the ends. */
  slug: string;
  group: DocGroup;
  /** Page title when it differs from the level 1 heading of the source. */
  title?: string;
  /** Headings whose whole section is left out of the site. */
  omitSections?: readonly string[];
  /** Listed under "Optional" in llms.txt: useful, but skippable for a short context. */
  optional?: boolean;
  /** The HTML page gets a short note about llms.txt and the Markdown copies. */
  llmsNote?: boolean;
}

export type DocGroup = 'Tutorials' | 'How-to' | 'Concepts' | 'Reference' | 'Agents' | 'Project';

export const DOC_GROUPS: readonly DocGroup[] = ['Tutorials', 'How-to', 'Concepts', 'Reference', 'Agents', 'Project'];

const page = (source: string, slug: string, group: DocGroup, extra: Partial<DocPage> = {}): DocPage => ({ source, slug, group, ...extra });
const doc = (group: DocGroup, folder: string, name: string, slugFolder = folder, extra: Partial<DocPage> = {}): DocPage =>
  page(`docs/${folder}/${name}.md`, `docs/${slugFolder}/${name}`, group, extra);

/**
 * Tutorials are found by scanning docs/tutorials: every `*.md` file except README.md is a page. The
 * order is the list under "## Tutorials" in docs/README.md, the one place that holds it. A tutorial
 * that the list does not name follows the listed ones, in file name order (a test fails for it).
 * The slug is the file name. The repository root is the parent of the site folder: Astro, the scripts
 * and Vitest all run there.
 */
const TUTORIALS_DIR = 'docs/tutorials';

/** File names of the tutorials in the order of the "## Tutorials" list of docs/README.md. */
export function listedTutorials(root: string = resolve(process.cwd(), '..')): string[] {
  const index = resolve(root, 'docs', 'README.md');
  if (!existsSync(index)) return [];
  const section = /^## Tutorials\n([\s\S]*?)(?=^## |$(?![\s\S]))/m.exec(readFileSync(index, 'utf8'))?.[1] ?? '';
  return [...section.matchAll(/\]\(tutorials\/([^)#\s]+\.md)\)/g)].map((m) => m[1] ?? '');
}

export function discoverTutorials(root: string = resolve(process.cwd(), '..')): DocPage[] {
  const dir = resolve(root, TUTORIALS_DIR);
  if (!existsSync(dir)) return [];
  const files = readdirSync(dir).filter((name) => name.endsWith('.md') && name.toLowerCase() !== 'readme.md');
  const listed = listedTutorials(root).filter((name) => files.includes(name));
  const rest = files.filter((name) => !listed.includes(name)).sort();
  return [...listed, ...rest].map((name) => {
    const stem = name.replace(/\.md$/, '');
    return page(`${TUTORIALS_DIR}/${name}`, `docs/tutorials/${stem}`, 'Tutorials', stem === 'getting-started' ? { optional: true } : {});
  });
}

export const DOC_PAGES: readonly DocPage[] = [
  ...discoverTutorials(),
  doc('How-to', 'how-to', 'use-the-dashboard'),
  doc('How-to', 'how-to', 'set-up-notifications'),
  doc('How-to', 'how-to', 'use-the-analyst-mcp-server'),
  doc('Concepts', 'explanation', 'how-it-works', 'concepts'),
  doc('Concepts', 'explanation', 'architecture', 'concepts'),
  doc('Concepts', 'explanation', 'redaction', 'concepts'),
  doc('Concepts', 'explanation', 'untrusted-content', 'concepts'),
  doc('Concepts', 'explanation', 'threat-model', 'concepts'),
  doc('Concepts', 'explanation', 'what-we-do-not-stop', 'concepts'),
  doc('Concepts', 'explanation', 'rules-bundles', 'concepts'),
  doc('Concepts', 'explanation', 'supply-chain', 'concepts'),
  doc('Concepts', 'explanation', 'licensing', 'concepts'),
  doc('Concepts', 'explanation', 'comparison', 'concepts'),
  doc('Concepts', 'explanation', 'session-secret-fingerprints', 'concepts'),
  doc('Concepts', 'explanation', 'blast-radius', 'concepts'),
  doc('Concepts', 'explanation', 'dashboard-security', 'concepts'),
  doc('Concepts', 'explanation', 'evidence', 'concepts'),
  doc('Reference', 'reference', 'cli'),
  doc('Reference', 'reference', 'verdicts'),
  doc('Reference', 'reference', 'policy'),
  doc('Reference', 'reference', 'mcp'),
  doc('Reference', 'reference', 'approvals'),
  doc('Reference', 'reference', 'notify'),
  doc('Reference', 'reference', 'dashboard-api'),
  doc('Reference', 'reference', 'guarantees'),
  doc('Reference', 'reference', 'frameworks'),
  doc('Reference', 'reference', 'evaluation'),
  doc('Reference', 'reference', 'agent-runs'),
  doc('Reference', 'reference', 'platforms'),
  doc('Reference', 'reference', 'compatibility'),
  page('docs/agents/README.md', 'docs/agents/rules', 'Agents', { llmsNote: true }),
  doc('Agents', 'agents', 'reasons'),
  doc('Agents', 'agents', 'denials'),
  doc('Agents', 'agents', 'safety'),
  doc('Agents', 'agents', 'skill'),
  page('docs/glossary.md', 'docs/glossary', 'Project', { optional: true }),
  page('docs/brand.md', 'docs/brand', 'Project', { optional: true }),
  page('CHANGELOG.md', 'changelog', 'Project', { optional: true }),
];
