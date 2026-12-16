import { t } from '../lib/i18n.js';
import { ui } from '../index.js';

/** @param {number} seconds @returns {string} Lifetime as days, hours or minutes. */
export function lifetime(seconds) {
  if (seconds >= 86400) return t('common.lifetime.days', { n: Math.round(seconds / 86400) });
  if (seconds >= 3600) return t('common.lifetime.hours', { n: Math.round(seconds / 3600) });
  return t('common.lifetime.minutes', { n: Math.round(seconds / 60) });
}

/** @param {unknown} e @returns {string} A sentence that is safe to show. */
export const messageOf = (e) => (e instanceof Error ? e.message : t('common.something_went_wrong'));

/**
 * A box that shows a skeleton, then what `render` makes from the loaded data, or the error.
 * `reload()` fetches again and keeps the old content visible until the new one is ready.
 * @template T
 * @param {() => Promise<T>} load
 * @param {(data: T) => Node | readonly Node[]} render
 * @returns {{ el: HTMLElement, reload: () => Promise<void> }}
 */
export function Loaded(load, render) {
  const el = ui.Stack({ children: [ui.Skeleton({ rows: 3 })] });
  async function reload() {
    try {
      const data = await load();
      el.replaceChildren(...[render(data)].flat());
    } catch (e) {
      el.replaceChildren(ui.Notice({ tone: 'bad', title: t('common.could_not_load'), body: messageOf(e) }));
    }
  }
  reload();
  return { el, reload };
}

/** @param {string} text @returns {HTMLElement} A quiet explanatory line. */
export const note = (text) => ui.Text({ text, tone: 'note', as: 'p' });
