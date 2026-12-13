import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { answerDialog, flush, spyApi } from './helpers/app.mjs';
import { createFakeApi } from '../api/fake.js';
import { Guard } from '../app/guard.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

/** @param {import('../api/api.js').Api} [api] */
function make(api = spyApi().api) {
  const view = { armed: false, idle: '', nudges: 0, setArmed(/** @type {boolean} */ a) { this.armed = a; }, setIdle(/** @type {string} */ t) { this.idle = t; }, nudge() { this.nudges += 1; } };
  /** @type {string[]} */ const toasts = [];
  const guard = new Guard({ api, view, toast: (m) => void toasts.push(m) });
  return { guard, view, toasts };
}

test('Enable changes asks for the code, rejects a wrong one inside the dialog and arms on a right one', async () => {
  const { guard, view } = make();
  await guard.start();
  const pending = guard.toggle(true);
  assert.equal(await answerDialog(clock, { code: '12ab' }), 'Enter the 6 digit code.');
  assert.equal(await answerDialog(clock, { code: '000000' }), 'Code rejected. Nothing was changed.');
  assert.equal(guard.isArmed(), false);
  assert.equal(await answerDialog(clock, { code: '123456' }), '');
  await pending;
  assert.equal(guard.isArmed(), true);
  assert.equal(view.armed, true);
  assert.equal(document.documentElement.dataset.armed, '1', 'write buttons lose their lock');
  guard.stop();
});

test('a write while read-only nudges the switch and asks nothing; after Enable it asks once and remembers', async () => {
  const { guard, view, toasts } = make();
  await guard.start();
  assert.equal(await guard.ask({ title: 'Do it' }), false);
  assert.equal(view.nudges, 1);
  assert.deepEqual(toasts, ['Read-only. Switch on "Enable changes" first.']);
  const enable = guard.toggle(true);
  await answerDialog(clock, { code: '123456' });
  await enable;
  assert.ok(guard.graceLeft() > 0, 'the confirmation is remembered');
  const write = guard.ask({ title: 'Approve something', cta: 'Approve' });
  await flush();
  assert.equal(document.querySelector('dialog .z-input'), null, 'no code while remembered');
  assert.match(document.querySelector('.z-dialog__grace')?.textContent ?? '', /No code needed: confirmation is remembered/);
  assert.match(document.querySelector('.z-dialog__cap')?.textContent ?? '', /UI approvals in the last 24 h: \d of 5/);
  await answerDialog(clock);
  assert.equal(await write, true);
  await guard.endGrace();
  assert.equal(guard.graceLeft(), 0);
  const again = guard.ask({ title: 'Again' });
  await flush();
  assert.ok(document.querySelector('dialog .z-input'), 'the code is asked again after the confirmation ended');
  document.querySelector('dialog')?.dispatchEvent(new window.Event('cancel', { cancelable: true }));
  assert.equal(await again, false);
  guard.stop();
});

test('the switch turns itself off after idle time and activity keeps it on', async () => {
  const { guard, view, toasts } = make(createFakeApi({ live: false }));
  await guard.start();
  const enable = guard.toggle(true);
  await answerDialog(clock, { code: '123456' });
  await enable;
  guard.touch();
  clock.tick(1000);
  assert.equal(view.idle, 'idle stop 29:59');
  clock.tick(20 * 60000);
  guard.touch();
  clock.tick(20 * 60000);
  await flush();
  assert.equal(guard.isArmed(), true, 'activity moved the deadline');
  assert.equal(view.idle, 'idle stop 10:00');
  clock.tick(10 * 60000 + 1000);
  await flush();
  assert.equal(guard.isArmed(), false);
  assert.equal(view.armed, false);
  assert.equal(document.documentElement.dataset.armed, undefined);
  assert.ok(toasts.includes('Changes disabled after idle time.'));
  guard.stop();
});

test('turning the switch off is immediate and says so', async () => {
  const { guard, toasts } = make();
  await guard.start();
  const enable = guard.toggle(true);
  await answerDialog(clock, { code: '123456' });
  await enable;
  await guard.toggle(false);
  assert.equal(guard.isArmed(), false);
  assert.equal(toasts.at(-1), 'Read-only again.');
  guard.stop();
});
