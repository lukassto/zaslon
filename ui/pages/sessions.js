/** Sessions: one lane per session over time and a hairline list to open one. A session has its own page (`session-detail.js`). */
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { renderSessionDetail } from './session-detail.js';
import { createPager } from './activity-pager.js';
import { createAutoLoad, footOf } from './pager-foot.js';
import { AUTO_LOAD_CAP } from './activity-model.js';
import { createProjectFilter } from './project-filter.js';
import { DEFAULT_LANE_RANGE, LANE_RANGES } from './sessions-lanes.js';
import { syncParams } from '../lib/urlstate.js';

/** Sessions per request; the list loads the next page while the reader nears its end. */
const PAGE_SIZE = 25;

/** The words below the list: they name sessions. A function, so they follow the language. */
const footWords = () => ({
  cap: (/** @type {number} */ n) => t('sessions.cap.note', { n }),
  capMore: t('sessions.cap.more'),
  more: (/** @type {number} */ n) => t('sessions.show_more', { n }),
  end: (/** @type {number} */ n) => t('sessions.end', { n }),
});

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ autoLoadCap?: number, pageSize?: number }} [options] The session count after which loading needs a click, and the page length; tests lower them.
 * @returns {Promise<import('../app/context.js').PageInstance>}
 */
export async function render(ctx, { autoLoadCap = AUTO_LOAD_CAP, pageSize = PAGE_SIZE } = {}) {
  if (ctx.params.session) return renderSessionDetail(ctx, ctx.params.session);
  let range = DEFAULT_LANE_RANGE;
  let project = ctx.params.project ?? '';
  let serial = 0;
  const heading = ui.Stack({ children: [] });
  const list = ui.SessionList({ onSelect: (id) => ctx.go('sessions', { session: id }) });
  const lanes = ui.Lanes({
    ranges: LANE_RANGES(), range, onRange: (next) => { range = next; void loadLanes(); },
    onSelect: (id) => ctx.go('sessions', { session: id }),
    onTick: (id) => void ctx.api.explain(id).then((ex) => ex && ctx.openEntry(ex.entry)),
  });

  /** The lanes follow the project like the list does. */
  async function loadLanes() {
    const mine = ++serial;
    const all = await ctx.api.lanes(range);
    if (mine === serial) lanes.update(project ? all.filter((l) => l.session.projects.includes(project)) : all, range);
  }

  const foot = ui.Stack({ children: [] });
  const pager = createPager({
    fetchPage: (cursor) => ctx.api.sessionsPage({ cursor, limit: pageSize, project }),
    onChange: (state, result) => {
      if (result) {
        list.update(state.rows);
        heading.replaceChildren(ui.Heading({ text: t('sessions.title'), variant: 'section', hint: t('sessions.count', { n: state.total }), action: filter.el }));
      }
      foot.replaceChildren(...[footOf(state, { observed: auto.observed, cap: autoLoadCap, more: () => void pager.more(), retry: () => void pager.retry() }, footWords())].filter((n) => n !== null));
      auto.refresh();
    },
  });
  const auto = createAutoLoad({ pager, cap: autoLoadCap });
  auto.watch(foot);

  /** @param {string} next */
  async function setProject(next) {
    project = next;
    syncParams('sessions', { project });
    await Promise.all([pager.reset(), loadLanes()]);
    if (!pager.state.rows.length) list.el.replaceChildren(ui.Empty({ text: t('sessions.none_in_project') }));
  }
  const filter = createProjectFilter(ctx, { value: project, onChange: (v) => void setProject(v) });
  await pager.reset();
  await loadLanes();
  return {
    el: ui.Stack({ gap: 'lg', children: [lanes.el, ui.Stack({ gap: 'xs', children: [heading, list.el, foot] })] }),
    destroy: () => { pager.dispose(); auto.dispose(); },
  };
}
