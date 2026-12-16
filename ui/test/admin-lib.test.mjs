import { test } from 'node:test';
import assert from 'node:assert/strict';
import { contrast, inkFor } from '../lib/color.js';
import { FILE_HEAD, readRule, splitRules, upsertRule } from '../lib/policyfile.js';
import { candidates, pickChart, toCsv, tokenize } from '../lib/sql.js';
import { exportTheme, importTheme } from '../lib/themefile.js';
import { runSql } from '../api/fake-sql.js';
import { validatePolicy } from '../api/fake-policy.js';

const VIEWS = [{ name: 'calls', columns: [{ name: 'rule' }, { name: 'verdict' }, { name: 'day' }] }];

test('tokenize keeps the text and colours keywords, strings, numbers, views and columns', () => {
  const sql = "SELECT rule, count(*) FROM calls WHERE verdict = 'ask' LIMIT 5";
  const tokens = tokenize(sql, VIEWS);
  assert.equal(tokens.map((t) => t.text).join(''), sql);
  const tone = (/** @type {string} */ text) => tokens.find((t) => t.text === text)?.tone;
  assert.deepEqual(['SELECT', 'calls', 'rule', "'ask'", '5', 'count'].map(tone), ['kw', 'table', 'col', 'str', 'num', 'fn']);
});

test('candidates scope columns to the view after FROM and skip a complete word', () => {
  assert.deepEqual(candidates('SELECT ve', VIEWS).map((c) => c.label), ['verdict']);
  assert.ok(candidates('SEL', VIEWS).some((c) => c.label === 'SELECT' && c.hint === 'keyword'));
  assert.deepEqual(candidates('SELECT 1 FROM calls WHERE ', VIEWS), []);
  assert.deepEqual(candidates('select', VIEWS).filter((c) => c.label.toLowerCase() === 'select'), []);
});

test('toCsv quotes commas, quotes and line breaks and ends with a newline', () => {
  assert.equal(toCsv(['a', 'b'], [['x,y', 'say "hi"'], [null, 'l1\nl2']]), 'a,b\n"x,y","say ""hi"""\n,"l1\nl2"\n');
});

test('pickChart: a line for days, bars for text, nothing for one row or no number', () => {
  assert.equal(pickChart(['day', 'n'], [['2026-12-02', 2], ['2026-12-01', 1]])?.kind, 'line');
  assert.deepEqual(pickChart(['day', 'n'], [['2026-12-02', 2], ['2026-12-01', 1]])?.labels, ['2026-12-01', '2026-12-02']);
  assert.equal(pickChart(['rule', 'n'], [['a', 2], ['b', 1]])?.kind, 'bars');
  assert.equal(pickChart(['rule', 'n'], [['a', 2]]), null);
  assert.equal(pickChart(['rule', 'ts'], [['a', 2], ['b', 1]]), null);
});

test('the fake SQL engine groups, filters, orders and limits, and refuses what it cannot read', () => {
  const rows = [{ rule: 'a', verdict: 'ask', n: 1 }, { rule: 'a', verdict: 'ask', n: 2 }, { rule: 'b', verdict: 'allow', n: 3 }];
  const views = { calls: { columns: ['rule', 'verdict', 'n'], rows } };
  const run = (/** @type {string} */ sql) => runSql(sql, views, { maxRows: 1000, now: 0 });
  assert.deepEqual(run("SELECT rule, count(*) AS c FROM calls WHERE verdict = 'ask' GROUP BY rule ORDER BY c DESC").rows, [['a', 2]]);
  assert.deepEqual(run('SELECT rule FROM calls ORDER BY n DESC LIMIT 2').rows, [['b'], ['a']]);
  assert.equal(run('SELECT * FROM calls LIMIT 1').truncated, true);
  assert.throws(() => run('SELECT nope FROM calls'), /Unknown column/);
  assert.throws(() => run('DROP TABLE calls'), /Expected SELECT/);
  assert.throws(() => run('SELECT * FROM secrets'), /Unknown view/);
});

test('policy file: one rule block round trips and an upsert keeps the other rules', () => {
  const rule = { id: 'user.a', verdict: 'ask', commands: 'git', words: 'push, --force', reason: 'say "no"', alternative: '', match: ['git push --force'], notMatch: ['git push'] };
  const text = upsertRule(FILE_HEAD, rule);
  assert.deepEqual(readRule(splitRules(text).blocks[0].text), rule);
  const two = upsertRule(text, { ...rule, id: 'user.b', verdict: 'deny' });
  const again = upsertRule(two, { ...rule, verdict: 'allow' });
  assert.deepEqual(splitRules(again).blocks.map((b) => b.id), ['user.a', 'user.b']);
  assert.equal(readRule(splitRules(again).blocks[0].text).verdict, 'allow');
});

test('the policy check reports a line for each problem', () => {
  const bad = upsertRule(FILE_HEAD, { id: 'Bad Id', verdict: 'maybe', commands: '', words: '', reason: '', alternative: '', match: [], notMatch: [] });
  const r = validatePolicy(bad);
  assert.equal(r.ok, false);
  assert.ok(r.errors.length >= 4 && r.errors.every((e) => e.line >= 1));
  assert.equal(validatePolicy(upsertRule(FILE_HEAD, { id: 'user.ok', verdict: 'ask', commands: 'make', words: 'deploy', reason: 'r', alternative: '', match: ['make deploy'], notMatch: ['make test'] })).ok, true);
});

test('theme file: export then import returns the same theme, bad input is named', () => {
  const t = { preset: 'gate', mode: 'dark', density: 'default', motion: 'full', appName: 'Zaslon', tokens: { '--c-accent': '#112233' } };
  assert.deepEqual(importTheme(exportTheme(t), ['gate']), { ok: true, theme: t });
  const bad = (/** @type {string} */ text) => /** @type {any} */ (importTheme(text, ['gate'])).error;
  assert.match(bad(exportTheme(t).replace('#112233', 'red')), /needs a hex colour/);
  assert.match(bad(exportTheme(t).replace('--c-accent', '--c-url')), /not a colour token/);
  assert.match(bad(exportTheme(t).replace('preset: gate', 'preset: nope')), /unknown preset/);
  assert.match(bad(exportTheme(t).replace('app_name: Zaslon', 'app_name: <b>')), /app_name/);
  assert.match(bad('nonsense'), /expected key: value/);
});

test('contrast and the readable ink', () => {
  assert.ok(contrast('#000000', '#FFFFFF') > 20);
  assert.equal(inkFor('#F5B83D', ['#0D1117', '#FFFFFF']), '#0D1117');
  assert.equal(inkFor('#0F766E', ['#0D1117', '#FFFFFF']), '#FFFFFF');
});
