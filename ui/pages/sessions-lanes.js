/** The range choices of the session lanes, shared by the list page and the page of one session. */
import { t } from '../lib/i18n.js';

const HOUR_MS = 3600000;
/** A function, not a constant: the labels follow the active language. */
export const LANE_RANGES = () => [
  { value: 6 * HOUR_MS, label: t('sessions.range.hours', { n: 6 }) },
  { value: 24 * HOUR_MS, label: t('sessions.range.hours', { n: 24 }) },
  { value: 168 * HOUR_MS, label: t('sessions.range.days', { n: 7 }) },
];
export const DEFAULT_LANE_RANGE = 24 * HOUR_MS;
