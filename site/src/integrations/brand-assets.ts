import type { AstroIntegration } from 'astro';
import { copyBrand } from '../../scripts/copy-brand.mjs';

/** Copies the documentation figures from ../assets into public/assets before every build. */
export function brandAssets(): AstroIntegration {
  return {
    name: 'zaslon-brand-assets',
    hooks: {
      'astro:config:setup': ({ logger }) => {
        logger.info(`${copyBrand()} figures copied from assets/`);
      },
    },
  };
}
