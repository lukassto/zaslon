/**
 * A code block that scrolls sideways must be reachable with the keyboard. Each such block becomes
 * a focusable region with its own name, so the regions stay distinguishable in a landmark list.
 * Blocks that fit get no tab stop.
 */
const SELECTOR = '.expressive-code pre';

function update(pre: HTMLElement, index: number): void {
  const scrolls = pre.scrollWidth > pre.clientWidth;
  if (!scrolls) {
    for (const name of ['tabindex', 'role', 'aria-label']) pre.removeAttribute(name);
    return;
  }
  const title = pre.closest('figure')?.querySelector('figcaption .title')?.textContent.trim();
  pre.tabIndex = 0;
  pre.setAttribute('role', 'region');
  pre.setAttribute('aria-label', title ? `Code: ${title}, block ${index + 1}` : `Code block ${index + 1}`);
}

export function labelCodeRegions(): void {
  const blocks = [...document.querySelectorAll<HTMLElement>(SELECTOR)];
  const refresh = (): void => {
    blocks.forEach(update);
  };
  refresh();
  const observer = new ResizeObserver(refresh);
  for (const pre of blocks) observer.observe(pre);
  // Expressive Code sets the same attributes without a name: put the name back when it does.
  const attributes = new MutationObserver((records) => {
    for (const record of records) {
      const pre = record.target as HTMLElement;
      if (pre.getAttribute('role') === 'region' && !pre.hasAttribute('aria-label')) update(pre, blocks.indexOf(pre));
    }
  });
  for (const pre of blocks) attributes.observe(pre, { attributes: true, attributeFilter: ['role', 'aria-label'] });
}
