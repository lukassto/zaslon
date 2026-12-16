import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { formatAbs, formatAgo, formatCount, formatDateHm, formatDay, formatLeft } from '../lib/format.js';
import { i18n } from '../lib/i18n.js';
import { installDom } from './helpers/dom.mjs';

for (const l of ['de', 'ru']) i18n.register(l, JSON.parse(readFileSync(new URL(`../i18n/${l}.json`, import.meta.url), 'utf8')));

/** @type {ReturnType<typeof installDom>} */
let dom;
beforeEach(() => { dom = installDom(); });
afterEach(() => { i18n.setLocale('en'); dom.restore(); });

const NOW = new Date(2026, 11, 16, 14, 30, 0).getTime();
const SEC = 1000;
const MIN = 60 * SEC;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;
/** @param {number} ms @returns {string} `formatAgo` for a time that long ago, with no-break spaces made plain. */
const ago = (ms) => formatAgo(NOW - ms, NOW).replace(/\s/g, ' ');

test('English output is the compact form the dashboard always showed', () => {
  assert.deepEqual([3 * SEC, 12 * SEC, 5 * MIN, 3 * HOUR, 2 * DAY].map(ago), ['just now', '12 s ago', '5 min ago', '3 h ago', '2 d ago']);
  assert.equal(formatCount(1234567), '1,234,567');
  assert.equal(formatLeft(0), 'expired');
  assert.equal(formatDay(NOW, NOW), 'Today');
  assert.equal(formatDay(NOW - DAY, NOW), 'Yesterday');
  assert.equal(formatDay(NOW - 3 * DAY, NOW).replace(/\s/g, ' '), '13 Dec');
  assert.equal(formatAbs(NOW).replace(/\s/g, ' '), '16 Dec 2026, 14:30');
});

test('German relative time, dates and numbers', () => {
  i18n.setLocale('de');
  assert.deepEqual([3 * SEC, 12 * SEC, 5 * MIN, 3 * HOUR, 1 * DAY, 2 * DAY].map(ago), ['gerade eben', 'vor 12 Sek.', 'vor 5 Min.', 'vor 3 Std.', 'vor 1 Tag', 'vor 2 Tagen']);
  assert.equal(formatCount(1234567), '1.234.567');
  assert.equal(formatLeft(0), 'abgelaufen');
  assert.equal(formatDay(NOW, NOW), 'Heute');
  assert.equal(formatDay(NOW - DAY, NOW), 'Gestern');
  assert.equal(formatDay(NOW - 3 * DAY, NOW).replace(/\s/g, ' '), '13. Dez.');
  assert.equal(formatAbs(NOW).replace(/\s/g, ' '), '16.12.2026, 14:30');
});

test('Russian relative time with plural forms, dates and numbers', () => {
  i18n.setLocale('ru');
  assert.deepEqual([3 * SEC, 12 * SEC, 5 * MIN, 3 * HOUR].map(ago), ['только что', '12 с назад', '5 мин назад', '3 ч назад']);
  const days = [1, 2, 4, 5, 11, 21, 22, 25].map((d) => ago(d * DAY));
  assert.deepEqual(days, ['1 день назад', '2 дня назад', '4 дня назад', '5 дней назад', '11 дней назад', '21 день назад', '22 дня назад', '25 дней назад']);
  assert.equal(formatCount(1234567).replace(/\s/g, ' '), '1 234 567');
  assert.equal(formatLeft(0), 'истёк');
  assert.equal(formatDay(NOW, NOW), 'Сегодня');
  assert.equal(formatDay(NOW - DAY, NOW), 'Вчера');
  assert.match(formatAbs(NOW).replace(/\s/g, ' '), /^16 дек\. 2026 г\., 14:30$/);
});

test('the clock stays 24 hours in every language', () => {
  for (const l of ['en', 'de', 'ru']) {
    i18n.setLocale(l);
    assert.match(formatAbs(new Date(2026, 11, 16, 18, 5).getTime()), /18:05/);
  }
});

test('a language change shows in the next call, without a reload', () => {
  assert.equal(ago(2 * HOUR), '2 h ago');
  i18n.setLocale('de');
  assert.equal(ago(2 * HOUR), 'vor 2 Std.');
  i18n.setLocale('en');
  assert.equal(ago(2 * HOUR), '2 h ago');
});

test('the countdown keeps its digits in every language', () => {
  i18n.setLocale('ru');
  assert.equal(formatLeft(65 * SEC), '01:05');
  assert.equal(formatLeft(HOUR + 5 * MIN), '1h 05m');
});

test('day dividers: Today and Yesterday in words, other days as day and month, the year only outside the current year', () => {
  const now = new Date(2026, 11, 16, 12).getTime();
  const at = (/** @type {number} */ y, /** @type {number} */ m, /** @type {number} */ d) => new Date(y, m, d, 12).getTime();
  const expected = {
    en: { today: 'Today', yesterday: 'Yesterday', thisYear: '11 Dec', prevYear: '30 Nov 2025' },
    de: { today: 'Heute', yesterday: 'Gestern', thisYear: '11. Dez.', prevYear: '30. Nov. 2025' },
    ru: { today: 'Сегодня', yesterday: 'Вчера', thisYear: '11 дек.', prevYear: '30 нояб. 2025 г.' },
  };
  for (const [l, want] of Object.entries(expected)) {
    i18n.setLocale(l);
    assert.equal(formatDay(now - 3600000, now), want.today, l);
    assert.equal(formatDay(at(2026, 11, 15), now), want.yesterday, l);
    assert.equal(formatDay(at(2026, 11, 11), now), want.thisYear, l);
    assert.equal(formatDay(at(2025, 10, 30), now), want.prevYear, l);
  }
});

test('rows without day dividers carry the day above the time, in every language, and today only the time', () => {
  const prev = NOW - 3 * DAY - 10 * HOUR;
  assert.equal(formatDateHm(NOW - HOUR, NOW), '13:30');
  assert.equal(formatDateHm(prev, NOW).replace(/[^\S\n]/g, ' '), '13 Dec\n04:30');
  i18n.setLocale('de');
  assert.equal(formatDateHm(prev, NOW).replace(/[^\S\n]/g, ' '), '13. Dez.\n04:30');
  i18n.setLocale('ru');
  assert.match(formatDateHm(prev, NOW), /^13 дек\.\n04:30$/);
  assert.match(formatDateHm(new Date(2025, 11, 1, 9, 5).getTime(), NOW), /2025.*\n09:05$/, 'another year names the year');
});
