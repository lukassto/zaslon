import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { answerDialog, flush, spyApi } from './helpers/app.mjs';
import { Guard } from '../app/guard.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

function make() {
  const spy = spyApi();
  const view = { armed: false, idle: '', nudges: 0, setArmed(/** @type {boolean} */ a) { this.armed = a; }, setIdle(/** @type {string} */ t) { this.idle = t; }, nudge() { this.nudges += 1; } };
  /** @type {string[]} */ const toasts = [];
  const guard = new Guard({ api: spy.api, view, toast: (m) => void toasts.push(m) });
  return { guard, view, toasts, ...spy };
}
async function enable(/** @type {ReturnType<typeof make>} */ t) {
  const pending = t.guard.toggle(true);
  await answerDialog(clock);
  await pending;
}

test('Enable changes asks once, says that the system asks too, and arms the session on the server', async () => {
  const t = make();
  await t.guard.start();
  const pending = t.guard.toggle(true);
  await flush();
  assert.match(document.querySelector('.z-dialog__lines')?.textContent ?? '', /Your system asks once more with a prompt that a script cannot answer\./);
  assert.ok(document.querySelector('dialog.z-dialog input') === null, 'no code field: the proof is the system prompt');
  assert.equal(t.guard.isArmed(), false, 'not before the answer');
  await answerDialog(clock);
  await pending;
  assert.equal(t.guard.isArmed(), true);
  assert.equal(t.view.armed, true);
  assert.equal(document.documentElement.dataset.armed, '1', 'write buttons lose their lock');
  assert.deepEqual(t.calls.filter(([n]) => n === 'setChanges').map(([, a]) => a[0]), [true]);
  t.guard.stop();
});

test('declining the dialog changes nothing', async () => {
  const t = make();
  await t.guard.start();
  const pending = t.guard.toggle(true);
  await flush();
  document.querySelector('dialog.z-dialog')?.dispatchEvent(new window.Event('cancel', { cancelable: true }));
  await pending;
  assert.equal(t.guard.isArmed(), false);
  assert.equal(t.calls.filter(([n]) => n === 'setChanges').length, 0);
  t.guard.stop();
});

test('a write while read-only nudges the switch and asks nothing; once enabled it asks; a remembered confirmation is shown', async () => {
  const t = make();
  await t.guard.start();
  assert.equal(await t.guard.ask({ title: 'Do it' }), false);
  assert.equal(t.view.nudges, 1);
  assert.deepEqual(t.toasts, ['Read-only. Switch on "Enable changes" first.']);
  await enable(t);
  const write = t.guard.ask({ title: 'Approve something', cta: 'Approve' });
  await flush();
  assert.match(document.querySelector('.z-dialog__lines')?.textContent ?? '', /system asks once more/);
  assert.ok(document.querySelector('.z-dialog__cap') === null, 'the contract has no write counter to show');
  await answerDialog(clock);
  assert.equal(await write, true);
  t.guard.noteGrace(new Date(clock.now() + 4 * 60000).toISOString());
  assert.equal(t.guard.graceLeft(), 4 * 60000);
  const again = t.guard.ask({ title: 'Again' });
  await flush();
  assert.match(document.querySelector('.z-dialog__grace')?.textContent ?? '', /No system prompt while the confirmation is remembered, 04:00 left/);
  assert.doesNotMatch(document.querySelector('.z-dialog__lines')?.textContent ?? '', /system asks once more/);
  await answerDialog(clock);
  await again;
  clock.tick(5 * 60000);
  assert.equal(t.guard.graceLeft(), 0, 'the memory runs out on its own');
  t.guard.stop();
});

test('the switch turns itself off after idle time and activity keeps it on', async () => {
  const t = make();
  await t.guard.start();
  await enable(t);
  t.guard.touch();
  clock.tick(1000);
  assert.equal(t.view.idle, 'stops in 29:59');
  clock.tick(20 * 60000);
  t.guard.touch();
  clock.tick(20 * 60000);
  await flush();
  assert.equal(t.guard.isArmed(), true, 'activity moved the deadline');
  clock.tick(10 * 60000 + 1000);
  await flush();
  assert.equal(t.guard.isArmed(), false);
  assert.equal(t.view.armed, false);
  assert.equal(document.documentElement.dataset.armed, undefined);
  assert.ok(t.toasts.includes('Changes disabled after idle time.'));
  t.guard.stop();
});

test('turning the switch off, and ending the confirmation, switch changes off on the server', async () => {
  const t = make();
  await t.guard.start();
  await enable(t);
  await t.guard.toggle(false);
  assert.equal(t.guard.isArmed(), false);
  assert.equal(t.toasts.at(-1), 'Read-only again.');
  await enable(t);
  await t.guard.endGrace();
  assert.equal(t.guard.isArmed(), false);
  assert.match(t.toasts.at(-1) ?? '', /Confirmation ended and changes are off/);
  t.guard.stop();
});

test('quick is the Enable-changes check alone: true when armed, a nudge and a notice when not', async () => {
  const t = make();
  await t.guard.start();
  assert.equal(t.guard.quick(), false);
  assert.equal(t.view.nudges, 1);
  assert.match(t.toasts.at(-1) ?? '', /Read-only/);
  await enable(t);
  assert.equal(t.guard.quick(), true);
  assert.equal(t.view.nudges, 1, 'no nudge when armed');
});

test('need: the Changes are off dialog enables changes and resumes the action; Not now leaves it', async () => {
  const t = make();
  await t.guard.start();
  let resumed = 0;
  const pending = t.guard.need(() => { resumed += 1; });
  await flush();
  const first = document.querySelector('dialog.z-dialog');
  assert.match(first?.querySelector('.z-dialog__title, h2')?.textContent ?? '', /Changes are off/);
  assert.match(first?.textContent ?? '', /Not now/);
  /** @type {HTMLElement} */ (first?.querySelector('.z-dialog__cancel, .z-button[data-variant="ghost"]')).click();
  await pending;
  assert.equal(resumed, 0);
  assert.equal(t.guard.isArmed(), false);

  const again = t.guard.need(() => { resumed += 1; });
  await flush();
  clock.tick(1);
  /** @type {HTMLElement} */ (document.querySelector('dialog.z-dialog .z-dialog__confirm')).click();
  await flush();
  await answerDialog(clock);
  await again;
  assert.equal(t.guard.isArmed(), true, 'changes are on after the second confirmation');
  assert.equal(resumed, 1, 'the interrupted action resumed');
  t.guard.stop();
});
