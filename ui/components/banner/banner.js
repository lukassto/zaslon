import { t } from '../../lib/i18n.js';
import { h } from '../../lib/dom.js';
import { Button } from '../button/index.js';
import { IconButton } from '../iconbutton/index.js';

/**
 * @typedef {object} BannerProps
 * @property {() => void} onTurnOff Switches changes off.
 */

/**
 * The strip over the bottom edge of the view while changes are enabled. It floats, so showing it moves nothing.
 * @param {BannerProps} props
 */
export function Banner({ onTurnOff }) {
  const left = h('span', { class: 'z-banner__left', data: { num: true } });
  const el = h('div', { class: 'z-banner', attrs: { role: 'status' } }, [
    h('span', { class: 'z-banner__msg' }, [h('b', { text: t('banner.title') }), ' ', t('banner.text'), ' ', left]),
    Button({ label: t('banner.turn_off'), size: 'sm', onClick: onTurnOff }),
    IconButton({ label: t('banner.dismiss'), onClick: () => api.show(false, true) }),
  ]);
  let armed = false;
  let dismissed = false;
  /** @param {boolean} on @param {boolean} [byPerson] */
  function paint(on, byPerson = false) {
    armed = on;
    if (!on) dismissed = false;
    else if (byPerson) dismissed = true;
    el.hidden = !armed || dismissed;
  }
  el.hidden = true;
  const api = {
    el,
    show: paint,
    /** @param {string} text The time until the idle stop, for example `29:41 left`. */
    setLeft(text) {
      left.textContent = text;
    },
  };
  return api;
}
