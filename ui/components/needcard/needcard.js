import { h } from '../../lib/dom.js';
import { Kbd } from '../kbd/index.js';

export const TYPES = Object.freeze({ probation: 1, taint: 1, learn: 1, toolclass: 1, expiring: 1, health: 1 });

/**
 * A decision that can wait. Types without a sample command show no command block.
 * @typedef {object} NeedItem
 * @property {string} id
 * @property {keyof typeof TYPES} type
 * @property {string} kicker
 * @property {string} title
 * @property {readonly (readonly [string, string])[]} evidence
 * @property {string} [sample]
 * @property {string} approve What Approve does.
 * @property {string} dismiss What Dismiss does.
 * @property {string | null} [loosens] Set when approving loosens policy.
 * @property {readonly ('approve' | 'dismiss' | 'later' | 'open')[]} [actions] What the card offers; all three decisions when not given. Without `approve` the main button is `Open`.
 * @property {() => void} [apply]
 * @property {() => void} [drop]
 */

/**
 * What Approve and Dismiss will do. A card that only opens a page has nothing to promise, so it gets no empty strip.
 * @param {{ approve: string, dismiss: string }} item
 * @param {readonly string[]} offers
 * @param {boolean} opens
 */
function promises(item, offers, opens) {
  return [opens ? null : h('div', {}, [h('b', { text: 'Approve: ' }), item.approve]), offers.includes('dismiss') ? h('div', {}, [h('b', { text: 'Dismiss: ' }), item.dismiss]) : null].filter(Boolean);
}

/** Types whose card shows no command block. */
const NO_SAMPLE = Object.freeze(new Set(['taint', 'health', 'expiring']));

/**
 * @typedef {object} NeedCardProps
 * @property {NeedItem} item
 * @property {(kind: 'approve' | 'dismiss' | 'later') => void} onAct
 * @property {() => void} [onDetails]
 * @property {Node | string} [body] The full case, shown between the facts and the decision; pages that need more than the facts pass it.
 */

/**
 * @param {NeedCardProps} props
 * @returns {HTMLElement}
 */
export function NeedCard({ item, onAct, onDetails, body }) {
  const open = () => onDetails?.();
  const offers = item.actions ?? ['approve', 'dismiss', 'later'];
  const opens = !offers.includes('approve');
  const armFill = h('span', { class: 'z-needcard__armfill' });
  const approve = h('button', { class: 'z-button z-needcard__approve', data: { variant: 'primary', size: 'md', write: !opens }, attrs: { type: 'button' }, on: { click: () => onAct('approve') } }, [armFill, h('span', { text: opens ? 'Open' : 'Approve' }), Kbd('a')]);
  const dismiss = h('button', { class: 'z-button z-needcard__dismiss', data: { variant: 'default', size: 'md' }, attrs: { type: 'button' }, on: { click: () => onAct('dismiss') } }, ['Dismiss', Kbd('d')]);
  const later = h('button', { class: 'z-button', data: { variant: 'default', size: 'md' }, attrs: { type: 'button' }, on: { click: () => onAct('later') } }, ['Later', Kbd('l')]);
  const will = promises(item, offers, opens);
  return h('article', { class: 'z-needcard', data: { id: item.id, type: item.type } }, [
    h('div', { class: 'z-needcard__top' }, [h('span', { class: 'z-needcard__kick', data: { state: item.type }, text: item.kicker }), h('span', { class: 'z-needcard__note', text: 'not time-critical' })]),
    h('h3', { class: 'z-needcard__intent', data: { clickable: true }, attrs: { title: 'Open details' }, text: item.title, on: { click: open } }),
    h('dl', { class: 'z-needcard__evidence', data: { clickable: true }, attrs: { title: 'Open details' }, on: { click: open } }, item.evidence.map(([k, v]) => [h('dt', { text: k }), h('dd', { text: v })])),
    item.sample && !NO_SAMPLE.has(item.type) ? h('pre', { class: 'z-codeblock', data: { variant: 'card', mono: true }, text: item.sample }) : null,
    body ? h('div', { class: 'z-needcard__case' }, body) : null,
    will.length ? h('div', { class: 'z-needcard__will' }, will) : null,
    h('div', { class: 'z-needcard__options' }, [offers.includes('dismiss') ? dismiss : null, offers.includes('later') ? later : null, approve]),
  ]);
}
