import { t } from '../../lib/i18n.js';
import { h } from '../../lib/dom.js';

/** Copy-as-CLI chip. */
const PREFIX = '$';

/**
 * @typedef {object} CliProps
 * @property {string} text The command.
 * @property {(text: string) => void} [onCopy]
 */

/**
 * @param {CliProps} props
 * @returns {HTMLButtonElement}
 */
export function Cli({ text, onCopy }) {
  return h('button', {
    class: 'z-cli',
    attrs: { type: 'button', title: t('cli.copy_title') },
    on: { click: () => onCopy?.(text) },
  }, [h('span', { class: 'z-cli__prefix', text: PREFIX }), h('code', { text }), h('span', { class: 'z-cli__copy', text: t('cli.copy') })]);
}
