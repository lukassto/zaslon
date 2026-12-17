import { toggleState } from './dom.js';

/** Pixels of rounding slack before a strip counts as scrolled to its end. */
const SLACK = 2;

/**
 * Marks a horizontally scrolling strip with `data-state="more"` while content hides past its end edge and with
 * `data-state="before"` while content hides before its start edge, so the style can fade those edges out. The strip
 * repaints on scroll and when its size changes.
 * @param {HTMLElement} el
 * @returns {() => void} Repaints now, for a strip whose content just changed.
 */
export function scrollHint(el) {
  const paint = () => {
    toggleState(el, 'more', el.scrollWidth - el.clientWidth - el.scrollLeft > SLACK);
    toggleState(el, 'before', el.scrollLeft > SLACK);
  };
  el.addEventListener('scroll', paint, { passive: true });
  if (typeof ResizeObserver === 'function') new ResizeObserver(paint).observe(el);
  paint();
  return paint;
}
