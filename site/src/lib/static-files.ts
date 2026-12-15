/** The JSON Schemas of docs/reference/schema are served as static downloads, not as docs pages. */
export const SCHEMA_DIR = 'docs/reference/schema';
export const SCHEMA_ROUTE = 'docs/reference/schema';

/**
 * Where a repository path that the site serves itself ends up, below `prefix` (the base path, or
 * origin plus base path for the Markdown copies). Undefined for every other path.
 */
export function staticRoute(prefix: string, resolved: string): string | undefined {
  if (resolved === SCHEMA_DIR || resolved === `${SCHEMA_DIR}/`) return `${prefix}/${SCHEMA_ROUTE}/`;
  if (resolved.startsWith(`${SCHEMA_DIR}/`) && resolved.endsWith('.json')) return `${prefix}/${resolved}`;
  return undefined;
}
