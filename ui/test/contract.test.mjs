import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { check } from './helpers/schema.mjs';
import { createFakeServer } from '../api/fake-server.js';
import { ROUTES } from '../api/api.js';

const DIR = new URL('../contract/', import.meta.url).pathname;
const HAVE = existsSync(`${DIR}api.v1.schema.json`) && existsSync(`${DIR}routes.json`);
/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

const opts = { skip: HAVE ? false : 'the contract (ui/contract) is not on this branch yet' };

/** Every route the pages call, with a request the fake must answer, and the contract definition of the answer. */
const CALLS = [
  ['GET', '/api/v1/session', null, 'SessionInfo'],
  ['GET', '/api/v1/overview?days=1', null, 'Overview'],
  ['GET', '/api/v1/overview?days=14', null, 'Overview'],
  ['GET', '/api/v1/health', null, 'Health'],
  ['GET', '/api/v1/approvals', null, 'ApprovalList'],
  ['GET', '/api/v1/needs-you', null, 'NeedsYou'],
  ['GET', '/api/v1/learn', null, 'LearnState'],
  ['GET', '/api/v1/activity?event=pre&limit=5', null, 'ActivityList'],
  ['GET', '/api/v1/activity?event=pre&verdict=ask&q=kubectl&limit=5&cursor=5', null, 'ActivityList'],
  ['GET', '/api/v1/sessions?limit=100', null, 'SessionList'],
  ['GET', '/api/v1/rules', null, 'RuleList'],
  ['POST', '/api/v1/rules/try', { text: 'git push --force x', command: 'git push --force x', tool: 'Bash' }, 'RuleTry'],
  ['POST', '/api/v1/rules/try', { text: 'echo hi', command: 'echo hi', tool: 'Bash' }, 'RuleTry'],
];

test('the fake server answers every route the pages call with the shape of the contract', opts, async () => {
  const schema = JSON.parse(readFileSync(`${DIR}api.v1.schema.json`, 'utf8'));
  const server = createFakeServer({ live: false });
  const problems = [];
  const call = async (/** @type {string} */ method, /** @type {string} */ path, /** @type {any} */ body, /** @type {string} */ def, status = 200) => {
    const res = await server.fetch(path, { method, headers: { 'X-Zaslon-CSRF': 't' }, body: body ? JSON.stringify(body) : undefined });
    assert.equal(res.status, status, `${method} ${path}`);
    const json = await res.json();
    problems.push(...check(schema.$defs[def], json, schema).map((p) => `${method} ${path} ${def}: ${p}`));
    return json;
  };
  for (const [method, path, body, def] of CALLS) await call(method, path, body, def);
  const first = (await call('GET', '/api/v1/activity?event=pre&limit=1', null, 'ActivityList')).items[0];
  await call('GET', `/api/v1/activity/${first.id}`, null, 'EventDetail');
  const session = (await call('GET', '/api/v1/sessions', null, 'SessionList')).items[0];
  await call('GET', `/api/v1/sessions/${session.id}`, null, 'SessionDetail');
  await call('POST', '/api/v1/session/changes', { enabled: true }, 'SessionInfo');
  await call('POST', '/api/v1/learn/ls-1/apply', null, 'ApprovalResult');
  await call('POST', '/api/v1/learn/ls-2/dismiss', { for_days: 0 }, 'LearnState');
  const need = (await call('GET', '/api/v1/needs-you', null, 'NeedsYou')).items[0];
  await call('POST', `/api/v1/needs-you/${need.id}/later`, { hours: 24 }, 'NeedsYou');
  assert.deepEqual(problems, []);
});

test('the fake refuses writes while the session is read-only, and a write without the token', opts, async () => {
  const schema = JSON.parse(readFileSync(`${DIR}api.v1.schema.json`, 'utf8'));
  const server = createFakeServer({ live: false });
  const write = (/** @type {Record<string, string>} */ headers) => server.fetch('/api/v1/learn/ls-1/apply', { method: 'POST', headers, body: '{}' });
  const readOnly = await write({ 'X-Zaslon-CSRF': 't' });
  assert.equal(readOnly.status, 403);
  const body = await readOnly.json();
  assert.deepEqual(check(schema.$defs.Error, body, schema), []);
  assert.equal(body.error.code, 'read_only');
  assert.equal((await write({})).status, 403);
  assert.equal((await server.fetch('/api/v1/activity/e-none', { headers: { 'X-Zaslon-CSRF': 't' } })).status, 404);
  assert.equal((await server.fetch('/api/v1/activity/e-none')).status, 403, 'a read needs the key as well');
});

test('the routes the client uses exist in the contract with the same method', opts, () => {
  const routes = JSON.parse(readFileSync(`${DIR}routes.json`, 'utf8')).routes;
  const known = new Set(routes.map((/** @type {any} */ r) => `${r.method} ${r.path.split('?')[0]}`));
  const used = [['GET', ROUTES.session], ['POST', ROUTES.changes], ['GET', ROUTES.health], ['GET', ROUTES.overview], ['GET', ROUTES.approvals], ['GET', ROUTES.needs], ['POST', ROUTES.later], ['GET', ROUTES.activity], ['GET', ROUTES.event], ['GET', ROUTES.sessions], ['GET', ROUTES.sessionDetail], ['GET', ROUTES.learn], ['POST', ROUTES.learnApply], ['POST', ROUTES.learnDismiss], ['GET', ROUTES.rules], ['POST', ROUTES.rulesTry], ['GET', ROUTES.events], ['GET', ROUTES.learnEvidence], ['GET', ROUTES.rulesPolicy], ['PUT', ROUTES.rulesPolicy], ['POST', ROUTES.rulesValidate], ['POST', ROUTES.rulesReplay], ['POST', ROUTES.rulesDraft], ['POST', ROUTES.releases], ['DELETE', ROUTES.approval], ['GET', ROUTES.queryViews], ['POST', ROUTES.query], ['GET', ROUTES.healthLog], ['GET', ROUTES.settings], ['PUT', ROUTES.settings], ['POST', ROUTES.settingsLogo], ['GET', ROUTES.notify], ['PUT', ROUTES.notify], ['POST', ROUTES.notifyTest], ['GET', ROUTES.trustedHosts], ['POST', ROUTES.trustedHostsCheck], ['POST', ROUTES.trustedHosts], ['POST', ROUTES.trustedHostsRemove], ['PUT', ROUTES.trustedHostsNote], ['GET', ROUTES.grants], ['POST', ROUTES.grantsCheck], ['POST', ROUTES.grants], ['POST', ROUTES.grantsExtend], ['POST', ROUTES.grantsRevoke], ['GET', ROUTES.taint], ['POST', ROUTES.sessionRelease]];
  const missing = used.filter(([m, p]) => !known.has(`${m} ${p}`));
  assert.deepEqual(missing, []);
});
