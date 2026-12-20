/**
 * The rows of the Activity list under their day headings. A page that arrives is added below what is there: only the
 * last row group is touched, because a run of identical calls can continue across the page boundary.
 */
import { collapseRuns } from './activity-model.js';

/**
 * @typedef {object} RowListOptions
 * @property {ReturnType<typeof import('../index.js').ui.Feed>} feed
 * @property {(ts: number) => string} dayOf Names the day heading of a row.
 * @property {(entry: import('../api/types.js').Entry, repeat: { count: number, oldest: number } | undefined) => Node} makeRow
 * @property {() => Node} makeEmpty What an empty list shows.
 */

/**
 * @param {RowListOptions} options
 */
export function createRowList({ feed, dayOf, makeRow, makeEmpty }) {
  /** @type {{ id: string, count: number, nodes: Element[] }[]} */
  let shown = [];

  /** @param {{ entry: import('../api/types.js').Entry, count: number, oldest: number }[]} groups @param {number} from */
  function paint(groups, from) {
    let day = from > 0 ? dayOf(groups[from - 1].entry.ts) : '';
    for (const { entry, count, oldest } of groups.slice(from)) {
      const label = dayOf(entry.ts);
      /** @type {Element[]} */
      const nodes = [];
      if (label !== day) { day = label; nodes.push(feed.dayhead(label)); }
      nodes.push(feed.append(makeRow(entry, count > 1 ? { count, oldest } : undefined)));
      shown.push({ id: entry.id, count, nodes });
    }
  }

  return {
    /** @param {readonly import('../api/types.js').Entry[]} rows Newest first. */
    rebuild(rows) {
      feed.reset();
      shown = [];
      if (!rows.length) { feed.list.appendChild(makeEmpty()); return; }
      paint(collapseRuns(rows, dayOf), 0);
    },
    /**
     * A decision that just happened goes to the top of the list, under the heading of its day. The loaded pages do not
     * know it: it is not part of `shown`, so `extend` keeps working from the pages alone.
     * @param {import('../api/types.js').Entry} entry
     * @param {{ fresh?: boolean }} [options] `fresh` plays the slide and the flash of a row that arrives while it is watched.
     */
    prepend(entry, { fresh = true } = {}) {
      for (const n of feed.list.querySelectorAll(':scope > .z-empty')) n.remove();
      const label = dayOf(entry.ts);
      const top = feed.list.firstElementChild;
      const head = top?.classList.contains('z-feed__dayhead') && top.textContent === label ? top : feed.dayhead(label, { top: true });
      feed.prepend(makeRow(entry, undefined), { fresh, after: head });
    },
    /** @param {readonly import('../api/types.js').Entry[]} rows All loaded rows; the ones already shown come first and are unchanged. */
    extend(rows) {
      const groups = collapseRuns(rows, dayOf);
      let keep = shown.length;
      const last = shown.at(-1);
      // The last group grew when the new page continued its run: draw it again, nothing above it moves.
      if (last && (groups[keep - 1]?.entry.id !== last.id || groups[keep - 1].count !== last.count)) {
        for (const n of last.nodes) n.remove();
        shown.pop();
        keep -= 1;
      }
      paint(groups, keep);
    },
  };
}
