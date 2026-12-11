import { BRAND, SOCIAL_CARD, THEME_COLOUR } from './brand.ts';
import { SITE } from './site.ts';

/**
 * Runs before the first paint. It records the visitor's platform and the stored theme choice.
 * The site is dark first: without a stored choice the theme is dark.
 */
const BOOT = `(()=>{var d=document.documentElement,n=navigator,p=(n.userAgentData&&n.userAgentData.platform)||n.platform||'',u=n.userAgent||'';d.dataset.platform=/mac|iphone|ipad|ipod/i.test(p)||/Mac OS X|iPhone|iPad|iPod/.test(u)?'mac':'other';var s=function(k){try{return localStorage.getItem(k)}catch(e){return null}};var t=s('starlight-theme');d.dataset.themeChoice=t==='light'?'light':'dark'})()`;

const image = `${SITE.origin}${SITE.base}/${SOCIAL_CARD.file}`;

interface HeadTag { tag: 'meta' | 'link' | 'script'; attrs?: Record<string, string>; content?: string }

export const headTags: HeadTag[] = [
  // The SVG comes first: browsers that read SVG icons take it, the PNGs below are the fallback.
  { tag: 'link', attrs: { rel: 'icon', href: `${SITE.base}${BRAND.dir}/${BRAND.favicon}`, type: 'image/svg+xml', sizes: 'any' } },
  { tag: 'script', content: BOOT },
  { tag: 'meta', attrs: { property: 'og:image', content: image } },
  { tag: 'meta', attrs: { property: 'og:image:width', content: String(SOCIAL_CARD.width) } },
  { tag: 'meta', attrs: { property: 'og:image:height', content: String(SOCIAL_CARD.height) } },
  { tag: 'meta', attrs: { property: 'og:image:alt', content: `${SITE.name}: ${SITE.tagline}` } },
  { tag: 'meta', attrs: { name: 'twitter:image', content: image } },
  { tag: 'meta', attrs: { name: 'theme-color', content: THEME_COLOUR.dark } },
  { tag: 'link', attrs: { rel: 'icon', href: `${SITE.base}${BRAND.dir}/${BRAND.favicon16}`, sizes: '16x16', type: 'image/png' } },
  { tag: 'link', attrs: { rel: 'icon', href: `${SITE.base}${BRAND.dir}/${BRAND.favicon32}`, sizes: '32x32', type: 'image/png' } },
];
