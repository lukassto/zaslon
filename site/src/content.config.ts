import { defineCollection } from 'astro:content';
import { docsLoader } from '@astrojs/starlight/loaders';
import { docsSchema } from '@astrojs/starlight/schema';

// src/content/docs is generated from ../docs by scripts/sync-docs.ts.
export const collections = {
  docs: defineCollection({ loader: docsLoader(), schema: docsSchema() }),
};
