import { ui } from '../index.js';

/** @param {readonly import('./context.js').PageDef[]} pages The shortcut list, as a dialog. */
export async function showKeyboardHelp(pages) {
  const dialog = ui.Dialog({
    title: 'Keyboard',
    lines: ['Cmd/Ctrl K: Command palette', `g then letter: ${pages.map((p) => `${p.key} ${p.title}`).join(', ')}`, '/: Focus search', 't: Try a command', 'j / k: Next / previous row', 'Enter: Open row', 'Esc: Close drawer or dialog', '?: This list'],
    cta: 'Close',
    lockMs: 0,
  });
  await dialog.show();
}
