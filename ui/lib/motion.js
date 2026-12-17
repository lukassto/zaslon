/**
 * Motion mode: `data-motion` on the root (`full`, `reduced`, `off`) plus the operating system setting.
 * The same rules drive the CSS tokens, so script and style agree.
 */

/** @returns {boolean} False when motion is off or the system asks for less and the theme does not force it. */
export function motionOn() {
  const mode = document.documentElement.dataset.motion;
  if (mode === 'off') return false;
  const reduce = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
  return !(reduce && mode !== 'full');
}

/** @returns {boolean} True only for the full motion path (choreography, stagger, shake). */
export function motionFull() {
  return motionOn() && document.documentElement.dataset.motion !== 'reduced';
}
