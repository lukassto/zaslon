import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { DOC_PAGES, type DocGroup } from '../config/docs-map.ts';
import { firstSentence } from './docs-transform.ts';
import { presentPages, preparePage } from './docs-pages.ts';

export interface GroupInfo {
  /** Path segment of the group's overview page below /docs/. */
  slug: string;
  group: DocGroup;
  lead: string;
}

/** Groups with an overview page of their own. The Agents group is introduced by its first page, docs/agents. */
export const GROUP_INFO: readonly GroupInfo[] = [
  { slug: 'tutorials', group: 'Tutorials', lead: 'Step-by-step guides, in the order to follow them.' },
  { slug: 'how-to', group: 'How-to', lead: 'Short guides for one task each.' },
  { slug: 'concepts', group: 'Concepts', lead: 'How Zaslon works and why, in prose.' },
  { slug: 'reference', group: 'Reference', lead: 'Commands, formats and guarantees to look up.' },
  { slug: 'agents', group: 'Agents', lead: 'The rules for an agent that runs under Zaslon.' },
];

export interface IndexEntry {
  label: string;
  /** Path below the base path, with slashes at both ends. */
  path: string;
  /** First sentence of the page, plain text. */
  summary: string;
  /** The whole opening paragraph (the page description), plain text. */
  description: string;
}

/** Entries of one group in sidebar order, each with the first sentence of its source page. */
export function groupEntries(group: DocGroup, root: string = resolve(process.cwd(), '..')): IndexEntry[] {
  return presentPages(root, DOC_PAGES)
    .filter((page) => page.group === group)
    .map((page) => {
      const prepared = preparePage(root, page);
      return { label: prepared.title, path: `/${page.slug}/`, summary: firstSentence(prepared.body), description: prepared.description };
    });
}

/** One entry by slug, for rows that pick pages from several groups. */
export function entryFor(slug: string, root: string = resolve(process.cwd(), '..')): IndexEntry | undefined {
  const page = presentPages(root, DOC_PAGES).find((p) => p.slug === slug);
  if (!page) return undefined;
  const prepared = preparePage(root, page);
  return { label: prepared.title, path: `/${page.slug}/`, summary: firstSentence(prepared.body), description: prepared.description };
}

export interface SchemaEntry {
  file: string;
  title: string;
  /** What the schema is for, from docs/reference/policy.md "Schemas and checks at load". */
  purpose: string;
}

const SCHEMA_PURPOSE: Readonly<Record<string, string>> = {
  'policy-pack.schema.json': 'A built-in rule pack.',
  'policy-file.schema.json': 'A user, project or managed policy file.',
  'engine-config.schema.json': 'The engine defaults and presets.',
  'config.schema.json': 'The config.yml file.',
};

export function schemaEntries(root: string = resolve(process.cwd(), '..')): SchemaEntry[] {
  return Object.entries(SCHEMA_PURPOSE).map(([file, purpose]) => {
    const json = JSON.parse(readFileSync(resolve(root, 'docs', 'reference', 'schema', file), 'utf8')) as { title?: string };
    return { file, title: json.title ?? file, purpose };
  });
}

const plain = (text: string): string =>
  text
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/[`*_]/g, '')
    .replace(/\s+/g, ' ')
    .trim();

/**
 * The "Before you start" section of getting-started.md as plain paragraphs, plus the sentence of the
 * platforms page that names the release archives. Nothing is written here by hand, so the box on the
 * tutorials page cannot drift from the tutorial.
 */
export function beforeYouStart(root: string = resolve(process.cwd(), '..')): string[] {
  const out: string[] = [];
  const tutorial = readFileSync(resolve(root, 'docs', 'tutorials', 'getting-started.md'), 'utf8');
  const section = /^## Before you start\n+([\s\S]*?)(?=^## |$(?![\s\S]))/m.exec(tutorial)?.[1];
  for (const paragraph of (section ?? '').split(/\n{2,}/)) if (paragraph.trim()) out.push(plain(paragraph));
  const platforms = readFileSync(resolve(root, 'docs', 'reference', 'platforms.md'), 'utf8');
  const sentence = /(The release archives cover[^.]*\.)/.exec(plain(platforms))?.[1];
  if (sentence) out.push(sentence);
  return out;
}
