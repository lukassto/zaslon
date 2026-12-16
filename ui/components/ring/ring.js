import { clock } from '../../lib/clock.js';
import { formatLeft } from '../../lib/format.js';
import { h, s, setLocal, toggleState } from '../../lib/dom.js';

/** Geometry of the design: a 20 unit box, circle radius 8. */
const BOX = 20;
const CENTER = BOX / 2;
const RADIUS = 8;
const CIRCUMFERENCE = 2 * Math.PI * RADIUS;
/** Below this many ms left the ring turns to the warning tone; under the last minute it pulses once. */
export const LOW_MS = 15 * 60000;
export const PULSE_MS = 60000;
const TICK_MS = 1000;
const PULSE_SHOW_MS = 400;

/**
 * @typedef {object} RingProps
 * @property {number} createdAt Epoch ms.
 * @property {number} expiresAt Epoch ms.
 * @property {() => void} [onExpired]
 */

/**
 * Countdown ring. One animation runs over the whole lifetime, started in the past by the elapsed time.
 * @param {RingProps} props
 * @returns {{ el: HTMLSpanElement, tick: () => void, destroy: () => void }}
 */
export function Ring({ createdAt, expiresAt, onExpired }) {
  const total = expiresAt - createdAt;
  const bar = s('circle', { class: 'z-ring__bar', attrs: { cx: CENTER, cy: CENTER, r: RADIUS, transform: `rotate(-90 ${CENTER} ${CENTER})` } });
  setLocal(bar, 'c', CIRCUMFERENCE.toFixed(2));
  setLocal(bar, 'total', `${total}ms`);
  setLocal(bar, 'delay', `-${clock().now() - createdAt}ms`);
  const svg = s('svg', { attrs: { viewBox: `0 0 ${BOX} ${BOX}`, 'aria-hidden': 'true' } }, [s('circle', { class: 'z-ring__track', attrs: { cx: CENTER, cy: CENTER, r: RADIUS } }), bar]);
  const text = h('span', { class: 'z-ring__text', data: { num: true }, text: formatLeft(expiresAt - clock().now()) });
  const el = h('span', { class: 'z-ring' }, [svg, text]);
  let pulsed = false;
  let done = false;
  /** @type {unknown} */
  let interval;

  function tick() {
    const left = expiresAt - clock().now();
    text.textContent = formatLeft(left);
    toggleState(el, 'low', left < LOW_MS && left > 0);
    if (left < PULSE_MS && left > 0 && !pulsed) {
      pulsed = true;
      toggleState(el, 'pulse', true);
      clock().setTimeout(() => toggleState(el, 'pulse', false), PULSE_SHOW_MS);
    }
    if (left <= 0 && !done) {
      done = true;
      destroy();
      onExpired?.();
    }
  }
  function destroy() {
    clock().clearInterval(interval);
  }
  interval = clock().setInterval(tick, TICK_MS);
  tick();
  return { el, tick, destroy };
}
