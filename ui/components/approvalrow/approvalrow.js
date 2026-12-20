import { h, toggleState } from '../../lib/dom.js';
import { Button } from '../button/index.js';
import { t } from '../../lib/i18n.js';
import { Ring } from '../ring/index.js';

/**
 * @typedef {object} ApprovalrowProps
 * @property {string} id
 * @property {string} title Command shape or scope.
 * @property {string} sub Id, scope, creator and use count.
 * @property {number} createdAt Epoch ms.
 * @property {number} expiresAt Epoch ms.
 * @property {string} until Absolute end time, shown beside the ring.
 * @property {() => void} onRevoke
 * @property {() => void} [onExpired]
 */

/**
 * One running approval or release as a hairline row: countdown ring, what it covers and when it ends. Revoke shows while the row is hovered or focused, so a list of rows stays calm.
 * @param {ApprovalrowProps} props
 */
export function Approvalrow({ id, title, sub, createdAt, expiresAt, until, onRevoke, onExpired }) {
  const ring = Ring({ createdAt, expiresAt, onExpired });
  const el = h('div', { class: 'z-approvalrow', data: { id } }, [
    ring.el,
    h('div', { class: 'z-approvalrow__main' }, [h('div', { class: 'z-approvalrow__title', data: { mono: true }, attrs: { title }, text: title }), h('div', { class: 'z-approvalrow__sub', text: sub })]),
    h('span', { class: 'z-approvalrow__until', text: t('approvalrow.until', { until }) }),
    h('span', { class: 'z-approvalrow__revoke' }, Button({ label: t('common.revoke'), size: 'sm', variant: 'ghost', write: true, onClick: onRevoke })),
  ]);
  return { el, destroy: ring.destroy, leave: () => toggleState(el, 'leaving', true) };
}
