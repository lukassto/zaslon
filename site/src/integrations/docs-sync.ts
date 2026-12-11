import type { AstroIntegration } from 'astro';
import { fileURLToPath } from 'node:url';
import { syncDocs } from '../../scripts/sync-docs.ts';

const DOCS_DIR = fileURLToPath(new URL('../../../docs/', import.meta.url));

/** Runs the docs sync before every build and again whenever a file under ../docs changes in dev. */
export function docsSync(): AstroIntegration {
  return {
    name: 'zaslon-docs-sync',
    hooks: {
      'astro:config:setup': ({ logger }) => {
        logger.info(`${syncDocs()} pages copied from docs/`);
      },
      'astro:server:setup': ({ server, logger }) => {
        server.watcher.add(DOCS_DIR);
        server.watcher.on('change', (file) => {
          if (!file.startsWith(DOCS_DIR)) return;
          logger.info(`${syncDocs()} pages copied from docs/`);
        });
      },
    },
  };
}
