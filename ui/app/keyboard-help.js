import { t } from '../lib/i18n.js';
import { ui } from '../index.js';

/** @param {readonly import('./context.js').PageDef[]} pages The shortcut list, as a dialog. */
export async function showKeyboardHelp(pages) {
  const dialog = ui.Dialog({
    title: t('keys.title'),
    lines: [t('keys.palette'), t('keys.chord', { pages: pages.map((p) => `${p.key} ${p.title}`).join(', ') }), t('keys.search'), t('keys.try'), t('keys.rows'), t('keys.open'), t('keys.close'), t('keys.help')],
    cta: t('common.close'),
    lockMs: 0,
  });
  await dialog.show();
}
