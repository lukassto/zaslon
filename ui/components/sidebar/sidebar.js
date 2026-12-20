import { t } from '../../lib/i18n.js';
import { h } from '../../lib/dom.js';
import { IconButton } from '../iconbutton/index.js';
import { LiveDot } from '../livedot/index.js';
import { Logo, LogoName } from '../logo/index.js';
import { Spacer } from '../spacer/index.js';

/**
 * @typedef {object} SidebarProps
 * @property {string} appName
 * @property {string} [logoSrc]
 * @property {Node} nav
 * @property {() => void} onSearch Opens the command palette; the icon next to the name replaces a search field.
 * @property {string} version The product version, for example `v0.4.2`.
 * @property {string} versionHref Where the version links: Settings, About.
 * @property {string} docsHref
 * @property {() => void} onHelp Opens the list of keyboard shortcuts.
 * @property {() => void} onTheme Switches between the dark and the light look in this browser.
 */

/**
 * @param {SidebarProps} props
 */
export function Sidebar({ appName, logoSrc, nav, onSearch, version, versionHref, docsHref, onHelp, onTheme }) {
  const dot = LiveDot({ variant: 'ok' });
  const statusText = h('span', { class: 'z-sidebar__statustext' });
  const status = h('a', { class: 'z-sidebar__status', attrs: { href: '#/health', title: t('sidebar.status_title') } }, [dot, statusText]);
  const theme = h('span', { class: 'z-sidebar__theme' });
  const el = h('aside', { class: 'z-sidebar', attrs: { 'aria-label': t('sidebar.label') } }, [
    h('div', { class: 'z-sidebar__brand' }, [Logo({ src: logoSrc }), LogoName(appName), Spacer(), IconButton({ label: t('sidebar.search'), icon: 'search', onClick: onSearch })]),
    nav,
    h('div', { class: 'z-sidebar__foot' }, [
      status,
      h('div', { class: 'z-sidebar__line' }, [
        h('a', { class: 'z-sidebar__version', attrs: { href: versionHref, title: t('sidebar.version_title') }, text: version }),
        h('a', { class: 'z-sidebar__docs', attrs: { href: docsHref, target: '_blank', rel: ['noopener', 'noreferrer'].join(' ') }, text: t('sidebar.docs') }),
        Spacer(),
        IconButton({ label: t('sidebar.shortcuts'), icon: 'help', onClick: onHelp }),
        theme,
      ]),
    ]),
  ]);
  const paintTheme = (/** @type {boolean} */ dark) => theme.replaceChildren(IconButton({ label: dark ? t('sidebar.theme_light') : t('sidebar.theme_dark'), icon: dark ? 'sun' : 'moon', onClick: onTheme }));
  paintTheme(true);
  return {
    el,
    /**
     * @param {'ok' | 'warn' | 'fail'} tone The doctor result: fail red, warn amber, ok green.
     * @param {string} text
     */
    setStatus(tone, text) {
      dot.dataset.variant = tone;
      statusText.textContent = text;
      status.dataset.tone = tone;
    },
    /** @param {boolean} dark Whether the dark look is on; the button offers the other one. */
    setTheme(dark) {
      paintTheme(dark);
    },
  };
}
