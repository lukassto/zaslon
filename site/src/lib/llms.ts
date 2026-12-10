import type { DocGroup } from '../config/docs-map.ts';

/** One published page as the llms files need it. Links in `body` already point to Markdown copies. */
export interface LlmsPage {
  slug: string;
  title: string;
  description: string;
  group: DocGroup;
  optional: boolean;
  body: string;
}

export interface LlmsContext {
  name: string;
  /** The one-line summary, shown as the blockquote. */
  summary: string;
  origin: string;
  base: string;
  repoUrl: string;
  groups: readonly DocGroup[];
}

/** Public address of a page, `https://host/base/slug/`. */
const htmlUrl = (ctx: Pick<LlmsContext, 'origin' | 'base'>, slug: string): string => `${ctx.origin}${ctx.base}/${slug}/`;
/** Public address of the Markdown copy of a page. */
export const markdownUrl = (ctx: Pick<LlmsContext, 'origin' | 'base'>, slug: string): string => `${htmlUrl(ctx, slug)}index.md`;
/** Site path of the Markdown copy, relative to the folder that is published. */
export const markdownPath = (slug: string): string => `${slug}/index.md`;

/** The Markdown copy of one page: its title and body. */
export const markdownCopy = (page: LlmsPage): string => `# ${page.title}\n\n${page.body.trim()}\n`;

const entry = (ctx: LlmsContext, page: LlmsPage): string =>
  `- [${page.title}](${markdownUrl(ctx, page.slug)})${page.description ? `: ${page.description}` : ''}`;

/** llms.txt after https://llmstxt.org: H1, blockquote, notes, sections of links, an Optional section. */
export function buildLlmsTxt(ctx: LlmsContext, pages: readonly LlmsPage[]): string {
  const out: string[] = [`# ${ctx.name}`, '', `> ${ctx.summary}`, ''];
  out.push(
    `Every link below points to a Markdown copy of a page of the documentation site ${ctx.origin}${ctx.base}/. The same pages in one file: [llms-full.txt](${ctx.origin}${ctx.base}/llms-full.txt). The source code is at ${ctx.repoUrl}.`,
    '',
  );
  for (const group of ctx.groups) {
    const members = pages.filter((page) => page.group === group && !page.optional);
    if (members.length === 0) continue;
    out.push(`## ${group}`, '', ...members.map((page) => entry(ctx, page)), '');
  }
  const optional = pages.filter((page) => page.optional);
  if (optional.length > 0) out.push('## Optional', '', ...optional.map((page) => entry(ctx, page)), '');
  return `${out.join('\n').trimEnd()}\n`;
}

/** All pages in docs-map order, each with its title and canonical address. */
export function buildLlmsFull(ctx: LlmsContext, pages: readonly LlmsPage[]): string {
  const out: string[] = [`# ${ctx.name}`, '', `> ${ctx.summary}`, '', `This file holds the documentation of ${ctx.origin}${ctx.base}/ in one piece. Each page starts with its title and its address.`, ''];
  for (const page of pages) {
    out.push('---', '', `# ${page.title}`, '', `Source: ${htmlUrl(ctx, page.slug)}`, '', page.body.trim(), '');
  }
  return `${out.join('\n').trimEnd()}\n`;
}

export function buildRobots(ctx: Pick<LlmsContext, 'origin' | 'base'>): string {
  return `User-agent: *\nAllow: /\n\nSitemap: ${ctx.origin}${ctx.base}/sitemap-index.xml\n`;
}

/** The blockquote of the repository's llms.txt, so the site never says something else about the project. */
export function summaryOf(llmsTxt: string): string {
  const line = llmsTxt.split('\n').find((l) => l.startsWith('> '));
  if (!line) throw new Error('llms.txt has no summary blockquote');
  return line.slice(2).trim();
}
