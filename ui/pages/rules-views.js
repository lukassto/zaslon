import { ui } from '../index.js';
import { t } from '../lib/i18n.js';

/** Views of the Rules page in tab order; the label is `rules.tab.<id>`. */
export const VIEWS = Object.freeze(['browse', 'try', 'policy']);

/**
 * The view an address asks for: a tab named in it, else the one a link implies (a call to turn into a rule or a draft
 * from Query opens the policy file, "try" opens the try box), else the browser.
 * @param {Record<string, string>} params
 * @returns {string}
 */
export function firstView(params) {
  if (VIEWS.includes(params.tab)) return params.tab;
  if (params.try) return 'try';
  if (params.from || params.draft) return 'policy';
  return 'browse';
}

/**
 * The page header of a view: one primary action each, and none on the page of a single rule.
 * @param {string} view
 * @param {{ newRule: () => void, draft: () => void, save: () => void }} actions
 * @returns {import('../components/pageheader/pageheader.js').PageHeaderProps}
 */
export function headerOf(view, { newRule, draft, save }) {
  const title = t('page.rules.title');
  if (view === 'try') return { title, sub: t('rules.sub.try'), primary: ui.Button({ label: t('rules.draft.button'), variant: 'primary', onClick: draft }) };
  if (view === 'policy') return { title, sub: t('rules.sub.policy'), primary: ui.Button({ label: t('rules.editor.save'), variant: 'primary', write: true, onClick: save }) };
  return { title, sub: t('rules.sub.browse'), primary: ui.Button({ label: t('rules.new'), variant: 'primary', onClick: newRule }) };
}
