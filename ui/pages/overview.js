/**
 * Overview: a greeting, the Needs-you stack, and four quiet sections below (Today, Live decisions, Running
 * releases, Health) that fold away and remember whether they were open.
 */
import { clock } from '../lib/clock.js';
import { t } from '../lib/i18n.js';
import { ui } from '../index.js';
import { NEED_PAGE } from '../api/need-text.js';
import { createLiveFeed } from './live-feed.js';
import { secondarySections } from './overview-sections.js';

const NOON = 12;
const EVENING = 18;
const LIVE_LIMIT = 10;
const DAY_MS = 86400000;

/** @param {number} count @param {number} now */
export function greetingText(count, now) {
  const hour = new Date(now).getHours();
  const part = hour < NOON ? 'morning' : hour < EVENING ? 'afternoon' : 'evening';
  return t('overview.greeting', { part, count });
}

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {Promise<import('../app/context.js').PageInstance>}
 */
export async function render(ctx) {
  const { api, needs, guard, storage } = ctx;
  const [overview, approvals, health, denied] = await Promise.all([api.overview(1), api.approvals(), api.health(), api.audit({ rangeMs: DAY_MS, filters: { verdict: ['deny'] }, limit: 1 })]);
  const greeting = ui.Greeting({ text: greetingText(needs.count(), clock().now()), note: t('overview.greeting_note'), link: { label: t('overview.popup_settings'), href: '#/settings?tab=approvals' } });
  const subjectOf = (/** @type {{ id: string }} */ item) => needs.subjectOf(item.id);
  const stack = ui.NeedStack({
    getItems: () => needs.items(),
    cli: ui.Cli({ text: 'zaslon learn' }),
    empty: t('overview.empty'),
    notify: (message, options) => ctx.toast(message, options),
    onOpen: (item) => { const n = needs.get(item.id); if (n) ctx.go(NEED_PAGE[n.kind]); },
    confirm: (item) => guard.ask({ title: t('overview.approve.title', { title: item.title }), lines: [item.approve, t('overview.approve.undo'), t('overview.approve.recorded')], loosens: item.loosens ?? undefined, never: item.loosens ? t('overview.approve.never') : undefined, cta: t('overview.approve.cta') }),
    onDetails: (item) => { const s = subjectOf(item); if (s) ctx.openEntry(s); },
    onConsole: (item) => { const s = subjectOf(item); if (s) ctx.showInConsole(s); },
  });
  const live = createLiveFeed({ api, onOpen: ctx.openEntry, limit: LIVE_LIMIT });
  const sections = secondarySections({ ctx, data: { overview, approvals, health, stops: denied.facets.rule ?? {} }, live, storage });
  const stop = needs.subscribe(() => {
    greeting.setText(greetingText(needs.count(), clock().now()));
    stack.sync();
  });
  const el = ui.Stack({ gap: 'xl', measure: 'reading', children: [greeting.el, stack.el, sections.el] });
  return {
    el,
    handleKey: (key) => key.toLowerCase() !== 'c' && stack.handleKey(key),
    consoleSubject: () => { const front = stack.front(); return front ? subjectOf(front) : null; },
    destroy() {
      stop();
      stack.destroy();
      live.destroy();
      sections.destroy();
    },
  };
}
