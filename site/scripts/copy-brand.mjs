// Copies the documentation figures that the landing page and the docs show from the repository's
// assets/ into public/assets (git-ignored), and the JSON Schemas into public/docs/reference/schema.
// The logo files are not copied here: the favicon and the social preview live in public/brand (see README.md of the site).
import { copyFileSync, existsSync, mkdirSync, readdirSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const siteDir = resolve(dirname(fileURLToPath(import.meta.url)), '..');

/** Figures that the landing page uses and that have no light and dark pair. The pairs are found by name. */
export const FIGURES = ['demo.svg', 'dashboard-activity.png'];

export function copyBrand(root = join(siteDir, '..', 'assets'), target = join(siteDir, 'public', 'assets')) {
  mkdirSync(target, { recursive: true });
  const missing = FIGURES.filter((file) => !existsSync(join(root, file)));
  if (missing.length > 0) throw new Error(`assets/ is missing: ${missing.join(', ')}`);
  // Every light and dark pair (`name-light.svg`, `name-dark.svg`) is a figure of the docs.
  const pairs = readdirSync(root).filter((name) => /-(?:light|dark)\.svg$/.test(name));
  const files = [...new Set([...FIGURES, ...pairs])];
  for (const file of files) copyFileSync(join(root, file), join(target, file));
  return files.length + copySchemas();
}

/** The JSON Schemas of docs/reference/schema, served as downloads below /docs/reference/schema/. */
export function copySchemas(
  source = join(siteDir, '..', 'docs', 'reference', 'schema'),
  target = join(siteDir, 'public', 'docs', 'reference', 'schema'),
) {
  mkdirSync(target, { recursive: true });
  const files = readdirSync(source).filter((name) => name.endsWith('.json'));
  for (const file of files) copyFileSync(join(source, file), join(target, file));
  return files.length;
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  console.log(`copy-brand: ${copyBrand()} figures from assets/`);
}
