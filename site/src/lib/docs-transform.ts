import { posix } from 'node:path';
import type { DocPage } from '../config/docs-map.ts';

const DESCRIPTION_MAX = 180;

/** Reads a leading YAML front matter block: only `key: value` lines, the values stay strings. */
export function readFrontmatter(markdown: string): { fields: Record<string, string>; rest: string } {
  const block = /^---\n([\s\S]*?)\n---\n/.exec(markdown);
  if (!block) return { fields: {}, rest: markdown };
  const fields: Record<string, string> = {};
  for (const line of (block[1] ?? '').split('\n')) {
    const pair = /^([A-Za-z][\w-]*):\s*(.*)$/.exec(line);
    if (pair?.[1]) fields[pair[1]] = (pair[2] ?? '').replace(/^["']|["']$/g, '').trim();
  }
  return { fields, rest: markdown.slice(block[0].length) };
}

/** Splits "# Title" from the body. Front matter and HTML comments before the title are dropped. */
export function splitTitle(raw: string, source: string): { title: string; body: string } {
  const markdown = readFrontmatter(raw).rest;
  const match = /^\s*(?:<!--[\s\S]*?-->\s*)*# (.+)\n/.exec(markdown);
  if (!match?.[1]) throw new Error(`${source}: first line must be a level 1 heading`);
  return { title: match[1].trim(), body: markdown.slice(match[0].length) };
}

const plain = (text: string): string =>
  text
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/[`*_]/g, '')
    .replace(/\s+/g, ' ')
    .trim();

/** First prose paragraph, cut at a word boundary, for the page description. */
export function describe(body: string): string {
  const paragraph = body.split(/\n{2,}/).find((block) => /^[A-Za-z]/.test(block.trim()) && !block.trim().startsWith("This page is generated")) ?? '';
  const text = plain(paragraph);
  if (text.length <= DESCRIPTION_MAX) return text;
  const cut = text.slice(0, DESCRIPTION_MAX);
  return `${cut.slice(0, cut.lastIndexOf(' '))}...`;
}

/** First sentence of the first prose paragraph, plain text, for one-line summaries. */
export function firstSentence(body: string, max = 150): string {
  const text = describe(body).replace(/\.\.\.$/, '');
  // A sentence ends at ". " before a letter, unless the period belongs to "e.g." or "i.e.".
  const end = /^(.+?(?<!\b(?:e\.g|i\.e|vs))[.!?])(?:\s+[A-Za-z`"(<]|$)/.exec(text)?.[1] ?? text;
  if (end.endsWith(':')) return `${end.slice(0, -1)}.`;
  if (end.length <= max) return end;
  const cut = end.slice(0, max);
  return `${cut.slice(0, cut.lastIndexOf(' '))}...`;
}

/** Drops whole sections by heading text, up to the next heading of the same or a higher level. */
export function omitSections(body: string, headings: readonly string[], warn: (m: string) => void): string {
  let result = body;
  for (const heading of headings) {
    const lines = result.split('\n');
    const start = lines.findIndex(
      (line) => /^#{2,6} /.test(line) && line.replace(/^#+ /, '').trim() === heading,
    );
    if (start === -1) {
      warn(`no section "${heading}" to leave out`);
      continue;
    }
    const level = /^#+/.exec(lines[start] ?? '')?.[0].length ?? 2;
    let end = lines.length;
    for (let i = start + 1; i < lines.length; i += 1) {
      const hashes = /^(#{1,6}) /.exec(lines[i] ?? '')?.[1];
      if (hashes && hashes.length <= level) {
        end = i;
        break;
      }
    }
    lines.splice(start, end - start);
    result = lines.join('\n');
  }
  return result;
}

export interface LinkContext {
  base: string;
  repoBlobUrl: string;
  pages: readonly Pick<DocPage, 'source' | 'slug'>[];
  /** Address of a published page, without the anchor. Default: the site route below `base`. */
  route?: (slug: string) => string;
  /** Address of a file of the repository's assets/ folder. Default: below `base`, where copy-brand puts it. */
  asset?: (file: string) => string;
  /** Address of a static file or folder the site serves from the repository (the JSON Schemas), by repository path. */
  staticFile?: (path: string) => string | undefined;
}

/** Relative links to published pages become site routes, all other repository links go to GitHub. */
export function rewriteLinks(body: string, from: string, ctx: LinkContext): string {
  const fromDir = posix.dirname(from);
  const bySource = new Map(ctx.pages.map((page) => [page.source, page]));
  const asset = ctx.asset ?? ((file: string): string => `${ctx.base}/assets/${file}`);
  const withAssets = body.replace(/\b(src|srcset)="(?:\.\.\/)+assets\/([^"]+)"/g, (_whole, attr: string, file: string) => `${attr}="${asset(file)}"`);
  return withAssets.replace(/\]\(([^)\s]+)\)/g, (whole, target: string) => {
    if (/^(?:[a-z]+:|#|\/)/i.test(target)) return whole;
    const [path = '', hash = ''] = target.split('#');
    const resolved = posix.normalize(posix.join(fromDir, path));
    const anchor = hash ? `#${hash}` : '';
    const staticTarget = ctx.staticFile?.(resolved);
    if (staticTarget !== undefined) return `](${staticTarget}${anchor})`;
    const known = bySource.get(resolved);
    if (known) return `](${ctx.route ? ctx.route(known.slug) : `${ctx.base}/${known.slug}/`}${anchor})`;
    return `](${ctx.repoBlobUrl}/${resolved}${anchor})`;
  });
}

/**
 * A GitHub style `<picture>` (a dark source and a light image) becomes two images that the site
 * shows by theme: the light one has class `pic-light`, the dark one `pic-dark` and no alt text, so a
 * screen reader reads one description. The result is one inline element without blank lines.
 */
export function themePictures(body: string): string {
  const picture = /<picture>\s*<source media="\(prefers-color-scheme: dark\)" srcset="([^"]+)">\s*<img src="([^"]+)"([^>]*)>\s*<\/picture>/g;
  return body.replace(picture, (_whole, dark: string, light: string, attrs: string) => {
    const quiet = attrs.replace(/\salt="[^"]*"/, '');
    return `<span class="theme-pic"><img class="pic-light" src="${light}"${attrs}><img class="pic-dark" src="${dark}" alt="" aria-hidden="true"${quiet}></span>`;
  });
}

export function frontmatter(fields: Record<string, string>): string {
  const lines = Object.entries(fields).map(([key, value]) => `${key}: ${JSON.stringify(value)}`);
  return ['---', ...lines, '---', ''].join('\n');
}

/** What replaces a contact address that is still a placeholder. */
const CONTACT_FALLBACK = 'Contact: see the repository.';

/**
 * A sentence that holds the placeholder `<project-domain>` instead of a real contact address is
 * replaced by a neutral line. No address is ever invented.
 */
export function stripPlaceholderContact(body: string): string {
  return body
    .split('\n')
    .map((line) => {
      if (!line.includes('project-domain')) return line;
      const sentences = line.split(/(?<=[.!?])\s+/);
      const kept = sentences.map((sentence) => (sentence.includes('project-domain') ? CONTACT_FALLBACK : sentence));
      return kept.join(' ');
    })
    .join('\n');
}
