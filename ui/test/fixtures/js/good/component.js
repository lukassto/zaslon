import { h, setLocal } from '../lib/dom.js';

export function Demo() {
  const el = h('button', { class: 'z-demo', attrs: { type: 'button' } });
  setLocal(el, 'x', 1);
  return el;
}
