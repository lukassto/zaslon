/**
 * The closed catalogue: the only list of components. It drives the gallery, the tests and the catalogue check.
 * A component exists when it has an entry here and a folder under components/. New ones need a proposal.
 *
 * Entry fields:
 *   name      folder name, also the CSS block (`z-<name>`)
 *   variants  prop name -> allowed values; the values are the data-attribute values CSS may select on
 *   states    named prop sets that reach a visual state (rendered by the gallery and the tests)
 *   sample    base props
 *   parts     the `z-<name>__<part>` classes the component may emit
 *   render    builds the node from props (adapts factories that return `{ el }` or take a plain argument)
 */
import * as allclear from './components/allclear/index.js';
import * as approvalrow from './components/approvalrow/index.js';
import * as badge from './components/badge/index.js';
import * as breakdown from './components/breakdown/index.js';
import * as bullets from './components/bullets/index.js';
import * as button from './components/button/index.js';
import * as card from './components/card/index.js';
import * as chart from './components/chart/index.js';
import * as check from './components/check/index.js';
import * as checkrow from './components/checkrow/index.js';
import * as chip from './components/chip/index.js';
import * as cli from './components/cli/index.js';
import * as codeblock from './components/codeblock/index.js';
import * as colortoken from './components/colortoken/index.js';
import * as consolePane from './components/console/index.js';
import * as datagrid from './components/datagrid/index.js';
import * as dialog from './components/dialog/index.js';
import * as dropzone from './components/dropzone/index.js';
import * as editor from './components/editor/index.js';
import * as explain from './components/explain/index.js';
import * as drawer from './components/drawer/index.js';
import * as empty from './components/empty/index.js';
import * as feed from './components/feed/index.js';
import * as feedrow from './components/feedrow/index.js';
import * as facts from './components/facts/index.js';
import * as filterbar from './components/filterbar/index.js';
import * as historyrow from './components/historyrow/index.js';
import * as hostrow from './components/hostrow/index.js';
import * as hourbars from './components/hourbars/index.js';
import * as lanes from './components/lanes/index.js';
import * as field from './components/field/index.js';
import * as formrow from './components/formrow/index.js';
import * as globchips from './components/globchips/index.js';
import * as grantrow from './components/grantrow/index.js';
import * as heading from './components/heading/index.js';
import * as icon from './components/icon/index.js';
import * as iconbutton from './components/iconbutton/index.js';
import * as input from './components/input/index.js';
import * as kbd from './components/kbd/index.js';
import * as layerlist from './components/layerlist/index.js';
import * as link from './components/link/index.js';
import * as livedot from './components/livedot/index.js';
import * as logo from './components/logo/index.js';
import * as logview from './components/logview/index.js';
import * as nav from './components/nav/index.js';
import * as needcard from './components/needcard/index.js';
import * as needrow from './components/needrow/index.js';
import * as needstack from './components/needstack/index.js';
import * as menu from './components/menu/index.js';
import * as notice from './components/notice/index.js';
import * as banner from './components/banner/index.js';
import * as pageheader from './components/pageheader/index.js';
import * as statusbar from './components/statusbar/index.js';
import * as palette from './components/palette/index.js';
import * as picklist from './components/picklist/index.js';
import * as pill from './components/pill/index.js';
import * as presettile from './components/presettile/index.js';
import * as quickchip from './components/quickchip/index.js';
import * as resolved from './components/resolved/index.js';
import * as ring from './components/ring/index.js';
import * as schematree from './components/schematree/index.js';
import * as section from './components/section/index.js';
import * as segmented from './components/segmented/index.js';
import * as sessionlist from './components/sessionlist/index.js';
import * as shell from './components/shell/index.js';
import * as shortid from './components/shortid/index.js';
import * as sidebar from './components/sidebar/index.js';
import * as skeleton from './components/skeleton/index.js';
import * as spacer from './components/spacer/index.js';
import * as stack from './components/stack/index.js';
import * as statrow from './components/statrow/index.js';
import * as swatchrow from './components/swatchrow/index.js';
import * as switchC from './components/switch/index.js';
import * as table from './components/table/index.js';
import * as tabs from './components/tabs/index.js';
import * as tag from './components/tag/index.js';
import * as text from './components/text/index.js';
import * as themepreview from './components/themepreview/index.js';
import * as toast from './components/toast/index.js';
import { NAMES as ICON_NAMES } from './components/icon/index.js';

/** @typedef {Record<string, unknown>} Props */
/**
 * @typedef {object} Entry
 * @property {string} name
 * @property {Record<string, readonly string[]>} variants
 * @property {readonly { name: string, props: Props }[]} states
 * @property {Props} sample
 * @property {readonly string[]} [blocks] Further `z-*` blocks the component owns (the toast host).
 * @property {readonly string[]} parts
 * @property {(props: Props) => Node} render
 */

/** @param {object} map @returns {string[]} */
const keys = (map) => Object.keys(map);

/** Placeholder content shared by samples, so the gallery and the tests read the same data. */
const SAMPLE = Object.freeze({
  label: 'Approve',
  text: 'Sample text',
  cmd: 'git push --force origin main',
  rule: 'git.force-push',
  node: () => document.createTextNode('Content'),
});

const noop = () => {};

/**
 * Typing helper: contextual types for each entry.
 * @param {Omit<Entry, 'block'>} e
 * @returns {Omit<Entry, 'block'>}
 */
const def = (e) => e;

/** @type {readonly (Entry & { block: string })[]} */
export const MANIFEST = Object.freeze([
  def({ name: 'allclear', variants: {}, states: [{ name: 'with-sub', props: { sub: 'One decision will be sent in a few seconds.' } }], sample: { title: 'All clear', text: SAMPLE.text }, parts: ['mark', 'sub', 'text', 'title'], render: (p) => allclear.Allclear(/** @type {any} */ (p)).el  }),
  def({ name: 'approvalrow', variants: {}, states: [], sample: { id: 'r-1', title: 'directory ~/work/app', sub: 'r-1 · directory, 4 h · by ui', createdAt: 0, expiresAt: 1, until: '14:30', onRevoke: noop }, parts: ['main', 'revoke', 'sub', 'title', 'until'], render: (p) => { const r = approvalrow.Approvalrow(/** @type {any} */ ({ ...p, createdAt: Date.now() - 60000, expiresAt: Date.now() + 3600000 })); r.destroy(); return r.el; }  }),
  def({ name: 'badge', variants: { tone: keys(badge.TONES) }, states: [], sample: { count: 3 }, parts: [], render: (p) => badge.Badge(/** @type {number} */ (p.count), { tone: /** @type {any} */ (p.tone) })  }),
  def({ name: 'banner', variants: {}, states: [], sample: {}, parts: ['left', 'msg'], render: () => { const b = banner.Banner({ onTurnOff: noop }); b.show(true); b.setLeft('29:41 left'); return b.el; }  }),
  def({ name: 'breakdown', variants: {}, states: [], sample: { title: 'Decided by, last 24 h', unit: 'decisions', topN: 3, rows: [{ key: 'rule', label: 'rule', count: 120 }, { key: 'human_yes', label: 'human: yes', count: 40 }, { key: 'typed', label: 'typed approval', count: 20 }, { key: 'learned', label: 'learned', count: 9 }, { key: 'release', label: 'scoped release', count: 4 }] }, parts: ['bar', 'count', 'head', 'label', 'list', 'other', 'percent', 'rest', 'restin', 'row', 'swatch', 'title', 'total'], render: (p) => breakdown.Breakdown(/** @type {any} */ (p))  }),
  def({ name: 'bullets', variants: {}, states: [], sample: { items: ['First', 'Second'] }, parts: [], render: (p) => bullets.Bullets(/** @type {any} */ (p.items))  }),
  def({ name: 'button', variants: { variant: keys(button.VARIANTS), size: keys(button.SIZES) }, states: [{ name: 'disabled', props: { disabled: true } }, { name: 'loading', props: { loading: true } }, { name: 'write', props: { write: true } }, { name: 'icon', props: { icon: 'search' } }, { name: 'kbd', props: { kbd: 'a' } }, { name: 'fill', props: { fill: true } }, { name: 'download', props: { href: '#', download: 'audit.jsonl' } }], sample: { label: SAMPLE.label }, parts: ['fill', 'label'], render: (p) => button.Button(/** @type {any} */ (p))  }),
  def({ name: 'card', variants: { variant: keys(card.VARIANTS) }, states: [], sample: { title: 'Live decisions', body: 'Card body' }, parts: ['body', 'header'], render: (p) => card.Card(/** @type {any} */ (p))  }),
  def({ name: 'chart', variants: {}, states: [{ name: 'budget', props: { budget: 10 } }], sample: { title: 'Calls per day', series: [{ name: 'calls', values: [3, 8, 5, 12, 9] }, { name: 'p90', values: [2, 4, 3, 6, 5] }], labels: ['Mon', 'Fri'], summary: 'max 12' }, parts: ['budget', 'head', 'labels', 'line', 'plot', 'summary', 'title'], render: (p) => chart.Chart(/** @type {any} */ (p))  }),
  def({ name: 'check', variants: {}, states: [{ name: 'checked', props: { checked: true } }], sample: { label: 'Dry run' }, parts: [], render: (p) => check.Check(/** @type {any} */ (p))  }),
  def({ name: 'checkrow', variants: { status: keys(checkrow.STATUSES) }, states: [], sample: { title: 'Popup', detail: 'zaslon-popup not running', status: 'warn' }, parts: ['actions', 'body', 'detail', 'status'], render: (p) => checkrow.Checkrow(/** @type {any} */ (p))  }),
  def({ name: 'chip', variants: { verdict: keys(chip.VERDICTS), outcome: keys(chip.OUTCOMES) }, states: [{ name: 'monitored', props: { monitored: true } }, { name: 'pip', props: { pip: true } }], sample: { verdict: 'allow' }, parts: [], render: (p) => chip.Chip(/** @type {any} */ (p))  }),
  def({ name: 'cli', variants: {}, states: [], sample: { text: 'zaslon learn' }, parts: ['copy', 'prefix'], render: (p) => cli.Cli(/** @type {any} */ (p))  }),
  def({ name: 'codeblock', variants: { variant: keys(codeblock.VARIANTS) }, states: [{ name: 'span', props: { variant: 'detail', span: { start: 4, end: 10 } } }], sample: { text: SAMPLE.cmd, fields: [['rule', 'git.force-push', 'str'], ['tainted', 'false', 'lit'], ['approval', 'null', 'null']], lines: [['matched git.force-push', 'win'], ['checked fs.write-outside', 'dim'], ['hit shell.pipe', 'hit'], ['step 1 parse', 'step']], diff: [[' ', 'approvals:'], ['+', '  - kind: learned'], ['-', '  - kind: typed']] }, parts: ['dim', 'hit', 'key', 'line', 'mark', 'pre', 'span', 'step', 'win'], render: (p) => codeblock.Codeblock(/** @type {any} */ (p))  }),
  def({ name: 'colortoken', variants: {}, states: [], sample: { label: 'Accent', value: '#C65BFF', onChange: noop }, parts: ['hex', 'label', 'swatch'], render: (p) => colortoken.Colortoken(/** @type {any} */ (p)).el  }),
  def({ name: 'console', variants: {}, states: [{ name: 'open', props: { open: true } }], sample: { open: false }, parts: ['body', 'empty', 'form', 'heading', 'laneaxis', 'lanelabel', 'lanetrack', 'log', 'out', 'section', 'tick', 'top'], render: (p) => { const c = consolePane.Console({ onCommand: noop, placeholder: 'explain e-4821' }); c.section('fields', document.createTextNode('subject')); c.section('lane', c.lane({ label: 'session s-7f3a2c', ticks: [{ at: 10, verdict: 'allow' }, { at: 50, verdict: 'ask', me: true }, { at: 80, verdict: 'deny' }], axis: ['10:00', '11:00'] })); c.print('ok', 'ok'); c.print('error', 'err'); if (p.open) c.open(); return c.el; }  }),
  def({ name: 'datagrid', variants: {}, states: [{ name: 'selectable', props: { selectable: true } }], sample: { columns: [{ key: 'rule' }, { key: 'asks', numeric: true }], rows: [{ rule: 'git.push-force', asks: 12 }, { rule: 'fs.rm', asks: null }] }, parts: ['cb', 'null', 'sort', 'table'], render: (p) => datagrid.Datagrid(/** @type {any} */ (p)).el  }),
  def({ name: 'dialog', variants: {}, states: [{ name: 'loosen', props: { loosens: 'git pushes stop asking.' } }], sample: { title: 'Approve: release this directory', lines: ['Lowers asks for 4 h.'], never: 'deny verdicts, guard files.', cap: 'UI approvals in the last 24 h: 2 of 5.', cta: 'Approve' }, parts: ['body', 'cap', 'confirm', 'error', 'foot', 'grace', 'lines', 'lockbar', 'never', 'warn'], render: (p) => dialog.Dialog(/** @type {any} */ (p)).el  }),
  def({ name: 'drawer', variants: {}, states: [{ name: 'open', props: { open: true } }], sample: { title: 'Explain', linkLabel: 'Open in Console (c)' }, parts: ['body', 'head'], render: (p) => { const d = drawer.Drawer(/** @type {any} */ (p)); d.body.textContent = 'Drawer body'; if (p.open) d.open(); return d.el; }  }),
  def({ name: 'dropzone', variants: {}, states: [], sample: { title: 'Logo', text: 'Drop an SVG or PNG.', preview: 'Logo', accept: 'image/png', onFile: noop }, parts: ['actions', 'body', 'file', 'note', 'preview', 'text'], render: (p) => dropzone.Dropzone(/** @type {any} */ (p)).el  }),
  def({ name: 'editor', variants: { kind: keys(editor.KINDS) }, states: [{ name: 'invalid', props: { invalid: true } }], sample: { label: 'Rule YAML', value: 'id: user.example\nverdict: ask' }, parts: ['gutter', 'hint', 'line', 'option', 'overlay', 'popup', 'text'], render: (p) => { const e = editor.Editor(/** @type {any} */ ({ ...p, tokenize: (/** @type {string} */ t) => [{ text: t, tone: 'kw' }] })); if (p.invalid) e.setErrors([1]); return e.el; }  }),
  def({ name: 'empty', variants: {}, states: [], sample: { text: 'Nothing here yet.' }, parts: [], render: (p) => empty.Empty(/** @type {any} */ (p))  }),
  def({ name: 'feed', variants: { variant: keys(feed.VARIANTS) }, states: [{ name: 'paused', props: { paused: true, pending: 3 } }, { name: 'pausable', props: { pausable: true } }], sample: { status: 'Live' }, parts: ['audit', 'bar', 'dayhead', 'foot', 'item', 'itemin', 'list', 'mini', 'more', 'new', 'status', 'top', 'toplabel'], render: (p) => { const f = feed.Feed({ ...(/** @type {any} */ (p)), onPause: p.pausable ? noop : undefined }); f.dayhead('Today'); f.prepend(document.createTextNode('row'), { fresh: true }); f.more('Show more', noop); f.foot(document.createTextNode('Loading')); if (p.paused) f.setPaused(true); f.setPending(Number(p.pending ?? 0)); return f.el; }  }),
  def({ name: 'feedrow', variants: {}, states: [{ name: 'tainted', props: { tainted: true } }, { name: 'selected', props: { selected: true } }, { name: 'repeat', props: { repeat: { count: 8, since: '10:31' } } }, { name: 'action', props: { action: { label: 'Make a rule', onClick: noop } } }], sample: { id: 'e-4821', time: '10:42:11', chip: { verdict: 'ask', outcome: 'ran' }, rule: SAMPLE.rule, cmd: SAMPLE.cmd, by: 'you said yes', session: 's-7f3a2c' }, parts: ['action', 'by', 'cmd', 'cmdtext', 'count', 'rule', 'session', 'time', 'wrap'], render: (p) => feedrow.Feedrow(/** @type {any} */ (p))  }),
  def({ name: 'explain', variants: {}, states: [], sample: { explanation: { entry: { id: 'e-4821', ts: 1700000000000, session: 's-7f3a2c', host: 'claude-code', tool: 'Bash', event: 'pre', cmd: 'git push --force origin main', rule: 'git.push-force', verdict: 'ask', deferred: false, monitored: false, tainted: false, project: '~/work/payments-api', approval: '', confirmedBy: '', reason: 'ask', toolUse: 'tu-1', inputHash: '' }, session: null, ruleSummary: 'A force push can rewrite shared history.', reasonText: 'Decided by git.push-force.', ranAfterAsk: true, approval: null, evaluation: { verdict: 'ask', rule: 'git.push-force', reason: 'rule', span: { start: 0, end: 16 }, layers: [{ name: 'embedded', verdict: 'ask', rule: 'git.push-force', decided: true }] }, related: [] } }, parts: ['actions', 'desc', 'foot', 'head', 'layer', 'layers', 'lowered', 'note', 'replay', 'why'], render: (p) => explain.Explain({ ...(/** @type {any} */ (p)), onRule: noop, onSession: noop, onSuggest: noop, onMakeRule: noop })  }),
  def({ name: 'facts', variants: { variant: keys(facts.VARIANTS) }, states: [], sample: { rows: [['Rule', 'git.push-force'], ['Session', 's-7f3a2c']] }, parts: [], render: (p) => facts.Facts(/** @type {any} */ (p))  }),
  def({ name: 'field', variants: {}, states: [], sample: { label: 'Name', hint: 'Shown in the title.' }, parts: [], render: (p) => field.Field({ label: String(p.label), hint: String(p.hint), control: input.Input({ label: 'Name', value: 'Zaslon' }) })  }),
  def({ name: 'filterbar', variants: {}, states: [], sample: {}, parts: ['caret', 'chip', 'chiptext', 'empty', 'group', 'list', 'more', 'num', 'option', 'row', 'text'], render: () => { const f = filterbar.Filterbar({ lead: [], primary: ['verdict', 'by'], onPick: noop, onClear: noop }); f.update([{ id: 'verdict', label: 'Verdict', options: [{ value: 'allow', label: 'allow', count: 120, verdict: 'allow' }, { value: 'ask', label: 'ask', count: 31, verdict: 'ask' }] }, { id: 'by', label: 'Decided by', options: [{ value: 'rule', label: 'rule', count: 90 }, { value: 'human_yes', label: 'you said yes', count: 30 }] }, { id: 'tool', label: 'Tool', options: [{ value: 'Bash', label: 'Bash', count: 5 }] }], { by: ['rule'] }); return f.el; }  }),
  def({ name: 'formrow', variants: {}, states: [{ name: 'narrow', props: { narrow: true } }], sample: { label: 'Idle stop', hint: 'Minutes before the server stops.' }, parts: ['form', 'label', 'number', 'section', 'static'], render: (p) => formrow.Form([formrow.FormSection({ title: 'General', rows: [formrow.FormRow({ label: String(p.label), hint: String(p.hint), narrow: Boolean(p.narrow), control: input.Input({ label: 'Idle', value: '30' }) }), formrow.FormRow({ label: 'Version', control: formrow.FormStatic('0.3.0') })] })])  }),
  def({ name: 'globchips', variants: {}, states: [{ name: 'removable', props: { onRemove: noop } }], sample: { globs: ['AGENTS.md', '.husky/*'] }, parts: ['chip', 'remove'], render: (p) => globchips.Globchips(/** @type {any} */ (p))  }),
  def({ name: 'grantrow', variants: {}, states: [{ name: 'new', props: { fresh: true } }, { name: 'expired', props: { expired: true } }, { name: 'forever', props: { forever: true, ends: 'Forever', endsAbs: '' } }, { name: 'soon', props: { soon: true } }], sample: { scope: '~/work/worktrees', id: '4c8e0a17d93b52f6', globs: 'AGENTS.md, .husky/*', lowers: ['config files', 'instruction files'], lowersTitle: 'persistence.config-file-write', ends: 'Ends in 1 h 20 min', endsAbs: 'Sat 18:40', used: 'Last used 4 min ago', items: [{ id: 'copy', label: 'Copy ID' }], onPick: noop, onCopyId: noop }, parts: ['abs', 'ends', 'globs', 'id', 'lowers', 'rel', 'scope', 'used'], render: (p) => { const box = document.createElement('div'); box.append(grantrow.GrantrowHead(), grantrow.Grantrow(/** @type {any} */ (p)).el); return box; }  }),
  def({ name: 'heading', variants: { variant: keys(heading.VARIANTS) }, states: [{ name: 'with-hint', props: { variant: 'section', hint: 'Directory or session, max 24 h' } }, { name: 'with-info', props: { variant: 'section', info: 'Only you can change this list.' } }], sample: { text: 'Recent calls' }, parts: ['hint', 'info', 'title'], render: (p) => heading.Heading(/** @type {any} */ (p))  }),
  def({ name: 'historyrow', variants: {}, states: [{ name: 'revoked', props: { state: 'revoked' } }], sample: { state: 'expired', title: 'git push --force-with-lease', sub: 'a-0411 · lowered 3 · 2 h ago' }, parts: ['state', 'sub', 'title'], render: (p) => historyrow.Historyrow(/** @type {any} */ (p))  }),
  def({ name: 'hostrow', variants: {}, states: [{ name: 'new', props: { fresh: true } }], sample: { pattern: '10.66.0.0/16', type: 'CIDR', scope: '65 536 addresses', note: 'WireGuard to my servers', added: 'Added 18 days ago', used: 'Last used 2 h ago', onPick: noop, onNote: noop }, parts: ['added', 'headtype', 'note', 'notebtn', 'pattern', 'scope', 'used'], render: (p) => { const box = document.createElement('div'); box.append(hostrow.HostrowHead(), hostrow.Hostrow(/** @type {any} */ (p)).el); return box; }  }),
  def({ name: 'statrow', variants: {}, states: [{ name: 'with-unit', props: { unit: true } }], sample: {}, parts: ['cap', 'label', 'stat', 'unit', 'value'], render: (p) => statrow.StatRow({ items: [{ value: '198', label: 'Decisions', cap: '155 allowed' }, { value: '37', label: 'Asks', cap: '21 answered by you' }, { value: '6', label: 'Denies', cap: '3 rules hit' }, { value: '3.4', unit: p.unit ? 'ms' : undefined, label: 'Hook p50', cap: 'p95 9.1 ms' }] })  }),
  def({ name: 'hourbars', variants: { variant: keys(hourbars.VARIANTS) }, states: [], sample: {}, parts: ['axis', 'bars', 'bin', 'head', 'hint', 'key', 'legend', 'readout', 'title'], render: (p) => { const b = hourbars.Hourbars({ labels: ['24 h ago', 'asks and denies per hour', 'now'], title: 'Decisions', hint: 'last 24 h', variant: /** @type {any} */ (p.variant) }); b.update(Array.from({ length: 24 }, (_, i) => ({ allow: (i * 3) % 7, ask: i % 4, deny: i % 9 === 0 ? 2 : 0 }))); return b.el; }  }),
  def({ name: 'icon', variants: { name: ICON_NAMES }, states: [], sample: { name: 'overview' }, parts: [], render: (p) => icon.Icon(/** @type {any} */ (p))  }),
  def({ name: 'iconbutton', variants: {}, states: [], sample: { label: 'Close', icon: 'close' }, parts: [], render: (p) => iconbutton.IconButton(/** @type {any} */ (p))  }),
  def({ name: 'input', variants: { kind: keys(input.KINDS), size: keys(input.SIZES) }, states: [], sample: { label: 'Field', value: 'value', options: ['one', 'two'] }, parts: [], render: (p) => input.Input(/** @type {any} */ (p))  }),
  def({ name: 'kbd', variants: {}, states: [], sample: { text: 'Cmd K' }, parts: [], render: (p) => kbd.Kbd(String(p.text))  }),
  def({ name: 'lanes', variants: {}, states: [], sample: {}, parts: ['axis', 'head', 'hint', 'label', 'lane', 'mark', 'release', 'rows', 'taint', 'tick', 'track'], render: () => { const l = lanes.Lanes({ ranges: [{ value: 21600000, label: 'Last 6 h' }, { value: 86400000, label: 'Last 24 h' }], range: 21600000, onRange: noop, onSelect: noop, onTick: noop }); const now = Date.now(); l.update([{ session: { id: 's-7f3a2c', hosts: ['claude-code'], projects: ['~/work/app'], first: now - 7200000, last: now, live: true, tainted: true, taintAt: null, stats: { calls: 3, asks: 1, denies: 1 } }, ticks: [{ id: 'e-1', ts: now - 18000000, verdict: 'allow', cmd: 'ls' }, { id: 'e-2', ts: now - 9000000, verdict: 'ask', outcome: 'stopped', cmd: 'git push' }, { id: 'e-3', ts: now - 3000000, verdict: 'deny', sub: 'Plan', cmd: 'rm -rf ~/' }], releases: [{ id: 'r-1', title: 'directory', from: now - 12000000, to: now }], taintAt: now - 15000000 }], 21600000); return l.el; }  }),
  def({ name: 'layerlist', variants: {}, states: [], sample: { hits: [{ id: 'git.push-force', chip: 'ask', layer: 'embedded', wins: true }, { id: 'user.git', chip: 'allow', layer: 'user' }] }, parts: ['item', 'layer'], render: (p) => layerlist.Layerlist(/** @type {any} */ (p.hits))  }),
  def({ name: 'link', variants: { variant: keys(link.VARIANTS) }, states: [{ name: 'anchor', props: { href: '#/rules' } }, { name: 'external', props: { href: 'https://example.org/', external: true } }], sample: { label: 'Popup settings' }, parts: [], render: (p) => link.Link(/** @type {any} */ (p))  }),
  def({ name: 'livedot', variants: { variant: keys(livedot.VARIANTS) }, states: [], sample: {}, parts: [], render: (p) => livedot.LiveDot(/** @type {any} */ (p))  }),
  def({ name: 'logo', variants: { size: keys(logo.SIZES) }, states: [{ name: 'image', props: { src: 'data:image/svg+xml;utf8,%3Csvg xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%2F%3E' } }], sample: {}, parts: ['img', 'mark', 'name'], render: (p) => { const w = document.createElement('span'); w.append(logo.Logo(/** @type {any} */ (p)), logo.LogoName('Zaslon')); return w; }  }),
  def({ name: 'logview', variants: {}, states: [{ name: 'warn', props: { level: 'warn' } }], sample: { lines: [{ level: 'info', time: '10:42:11', source: 'hook', text: 'hook_ms=3.2' }], level: 'info' }, parts: ['level', 'line', 'source'], render: (p) => logview.Logview({ lines: [{ level: /** @type {any} */ (p.level), time: '10:42:11', source: 'hook', text: 'hook_ms=3.2' }] }).el  }),
  def({ name: 'nav', variants: {}, states: [], sample: { current: 'activity', groups: [{ id: 'work', label: 'Work', items: [{ id: 'overview', label: 'Overview', icon: 'overview', href: '#/overview', key: 'g o' }, { id: 'activity', label: 'Activity', icon: 'activity', href: '#/activity', key: 'g a' }] }, { id: 'policy', label: 'Policy', items: [{ id: 'rules', label: 'Rules', icon: 'rules', href: '#/rules', key: 'g r' }, { id: 'learn', label: 'Learn', icon: 'learn', href: '#/learn', key: 'g l' }] }], bottom: [{ id: 'health', label: 'Health', icon: 'health', href: '#/health' }, { id: 'settings', label: 'Settings', icon: 'settings', href: '#/settings' }] }, parts: ['bottom', 'group', 'heading', 'label', 'link'], render: (p) => { const n = nav.Nav(/** @type {any} */ (p)); n.setBadge(2); n.setLearn(3); n.setHealth('warn'); return n.el; }  }),
  def({ name: 'needcard', variants: { type: keys(needcard.TYPES) }, states: [{ name: 'case', props: { body: 'The full case' } }], sample: { item: { id: 'pb-1', type: 'learn', kicker: 'Suggestion', title: 'Allow git status in this project', evidence: [['Asked', '14 times on 3 days'], ['Shape', 'git status']], sample: 'git status', approve: 'Allow git status for 14 days', dismiss: 'Do not suggest again' } }, parts: ['approve', 'armfill', 'case', 'dismiss', 'evidence', 'intent', 'kick', 'options', 'top', 'will'], render: (p) => needcard.NeedCard({ item: /** @type {any} */ ({ ...(/** @type {any} */ (p).item), type: p.type ?? 'learn' }), onAct: noop, body: /** @type {any} */ (p.body) })  }),
  def({ name: 'needrow', variants: {}, states: [], sample: { kicker: 'Untrusted session', meta: '5 h ago', title: 'Session s-c2e8f1', sub: 'infra-k8s · 12 calls · last call 3 min ago', actions: [] }, parts: ['actions', 'kick', 'main', 'meta', 'sub', 'title', 'top'], render: (p) => needrow.Needrow({ ...(/** @type {any} */ (p)), actions: [button.Button({ label: 'Open session', variant: 'ghost', size: 'sm' }), button.Button({ label: 'Release session', size: 'sm' })] })  }),
  def({ name: 'needstack', variants: {}, states: [], sample: { items: [{ id: 'a', type: 'learn', kicker: 'Suggestion', title: 'First decision', evidence: [['Asked', '3 times']], sample: 'ls -la', approve: 'Allow ls', dismiss: 'Ignore' }, { id: 'b', type: 'health', kicker: 'Health notice', title: 'Second decision', evidence: [['Check', 'Popup']], approve: 'Acknowledge', dismiss: 'Dismiss' }] }, parts: ['head', 'main', 'pager', 'position', 'stage', 'wrap', 'wrapin'], render: (p) => needstack.NeedStack({ getItems: () => /** @type {any} */ (p.items), confirm: () => Promise.resolve(false), notify: noop }).el  }),
  def({ name: 'menu', variants: { variant: keys(menu.VARIANTS) }, states: [], sample: { label: 'Export', items: [{ id: 'csv', label: 'Spreadsheet (CSV)', hint: 'Opens in Excel or Numbers.' }, { id: 'jsonl', label: 'Lines of JSON (JSONL)' }], onPick: noop }, parts: ['hint', 'item', 'label', 'list'], render: (p) => menu.Menu(/** @type {any} */ (p)).el  }),
  def({ name: 'notice', variants: { tone: keys(notice.TONES) }, states: [], sample: { title: 'Drafts only.', body: 'Nothing is saved.' }, parts: [], render: (p) => notice.Notice(/** @type {any} */ (p))  }),
  def({ name: 'palette', variants: {}, states: [], sample: {}, parts: ['foot', 'group', 'hint', 'input', 'item', 'list'], render: () => { const pal = palette.Palette({ search: () => [{ group: 'Pages', label: 'Go to Activity', hint: 'g a', run: noop }, { group: 'Actions', label: 'Try a command', hint: 't', run: noop }] }); pal.render(); return pal.el; }  }),
  def({ name: 'pageheader', variants: {}, states: [{ name: 'actions', props: { primary: true, secondary: true } }, { name: 'crumb', props: { crumb: 'Rules' } }], sample: { title: 'Approvals', sub: 'Releases, typed approvals and trusted hosts.' }, parts: ['actions', 'crumb', 'sub', 'text', 'title'], render: (p) => pageheader.PageHeader({ title: String(p.title), sub: String(p.sub), crumb: /** @type {any} */ (p.crumb), primary: p.primary ? button.Button({ label: 'New release', variant: 'primary' }) : undefined, secondary: p.secondary ? [button.Button({ label: 'Export', variant: 'ghost' })] : [] })  }),
  def({ name: 'picklist', variants: { size: keys(picklist.SIZES) }, states: [{ name: 'empty', props: { items: [] } }], sample: { items: [{ id: 'a', label: 'git.push-force', aux: 'user', meta: '41' }, { id: 'b', label: 'fs.rm' }], metaLabel: 'hits, 30 d', value: 'a', onPick: noop }, parts: ['aux', 'empty', 'head', 'item', 'label', 'main', 'meta'], render: (p) => picklist.Picklist(/** @type {any} */ (p)).el  }),
  def({ name: 'pill', variants: { variant: keys(pill.VARIANTS) }, states: [], sample: { text: 'dry run' }, parts: [], render: (p) => pill.Pill(/** @type {any} */ (p))  }),
  def({ name: 'presettile', variants: {}, states: [{ name: 'current', props: { current: true } }], sample: { id: 'gate', name: 'Gate', note: 'Zaslon default.', palette: { bg: '#0D1117', surface: '#171C26', text: '#F4F3F8', text3: '#868DA6', accent: '#C65BFF', allow: '#4ADE80', ask: '#F5B83D', deny: '#FF6161', border: '#868DA64D' }, onPick: noop }, parts: ['button', 'chip', 'dim', 'line', 'logo', 'main', 'mini', 'name', 'note', 'row', 'side'], render: (p) => presettile.Presettile(/** @type {any} */ (p))  }),
  def({ name: 'quickchip', variants: {}, states: [{ name: 'on', props: { pressed: true } }, { name: 'removable', props: { removable: true } }], sample: { label: 'info' }, parts: [], render: (p) => quickchip.Quickchip(/** @type {any} */ (p))  }),
  def({ name: 'resolved', variants: { kind: keys(resolved.KINDS) }, states: [], sample: { title: 'Allow git status in this project' }, parts: ['bar', 'icon', 'inner', 'line', 'row', 'sub', 'text'], render: (p) => { const r = resolved.Resolved(); r.add({ kind: /** @type {any} */ (p.kind ?? 'approve'), title: String(p.title), onUndo: noop }); return r.el; }  }),
  def({ name: 'ring', variants: {}, states: [{ name: 'low', props: { left: 600000 } }], sample: { left: 7200000, total: 14400000 }, parts: ['bar', 'text', 'track'], render: (p) => { const now = Date.now(); const r = ring.Ring({ createdAt: now - (Number(p.total) - Number(p.left)), expiresAt: now + Number(p.left) }); r.destroy(); return r.el; }  }),
  def({ name: 'schematree', variants: {}, states: [], sample: { views: [{ name: 'calls', note: 'every call', columns: ['id', { name: 'ts', hint: 'text' }, 'rule'] }], onInsert: noop }, parts: ['chevron', 'col', 'cols', 'count', 'hint', 'note', 'view'], render: (p) => schematree.Schematree(/** @type {any} */ (p))  }),
  def({ name: 'section', variants: {}, states: [{ name: 'open', props: { open: true } }], sample: { title: 'Today', summary: '112 decisions in 24 h', body: 'Section body' }, parts: ['body', 'chevron', 'collapse', 'collapsein', 'head', 'summary', 'title'], render: (p) => section.Section(/** @type {any} */ (p)).el  }),
  def({ name: 'segmented', variants: {}, states: [], sample: { value: 'dark', items: [{ value: 'dark', label: 'Dark' }, { value: 'light', label: 'Light' }, { value: 'system', label: 'System' }] }, parts: ['item'], render: (p) => segmented.Segmented(/** @type {any} */ (p)).el  }),
  def({ name: 'sessionlist', variants: {}, states: [], sample: {}, parts: ['cwd', 'id', 'item', 'main', 'state', 'stats', 'title'], render: () => { const l = sessionlist.SessionList({ onSelect: noop }); l.update([{ id: 's-7f3a2c', hosts: ['claude-code'], projects: ['~/work/payments-api'], first: Date.now() - 3600000, last: Date.now(), live: true, tainted: false, taintAt: null, stats: { calls: 40, asks: 6, denies: 1 } }, { id: 's-c2e8f1', hosts: ['codex'], projects: ['~/work/infra'], first: Date.now() - 86400000, last: Date.now() - 80000000, live: false, tainted: true, taintAt: null, stats: { calls: 9, asks: 2, denies: 0 } }]); return l.el; }  }),
  def({ name: 'shell', variants: {}, states: [{ name: 'console-open', props: { consoleOpen: true } }], sample: { title: 'Overview', hint: 'Decisions that can wait come first.' }, parts: ['body', 'content', 'head', 'main', 'page', 'view'], render: (p) => { const s = shell.Shell({ sidebar: document.createElement('aside'), statusbar: document.createElement('footer'), title: String(p.title), hint: String(p.hint) }); s.place(document.createTextNode('View')); if (p.consoleOpen) s.setConsole(true); return s.el; }  }),
  def({ name: 'statusbar', variants: {}, states: [{ name: 'armed', props: { armed: true } }, { name: 'grace', props: { grace: true } }], sample: { armed: false }, parts: ['console', 'grace', 'hint', 'hints', 'hintword', 'item', 'knob', 'state', 'track', 'write'], render: (p) => { const b = statusbar.StatusBar({ onWrite: noop, onConsole: noop }); b.setArmed(Boolean(p.armed)); b.setIdle('stops in 29:41'); if (p.grace) b.setGrace('Confirmed, 12:00 left'); b.setHook('Hook p50 3.4 ms'); b.setLast('Last event 12 s ago'); b.setHints([['a', 'approve'], ['d', 'dismiss']]); return b.el; }  }),
  def({ name: 'shortid', variants: {}, states: [{ name: 'copy', props: { onCopy: noop } }], sample: { id: '4c8e0a17d93b52f6' }, parts: ['head', 'rest'], render: (p) => shortid.Shortid(/** @type {any} */ (p))  }),
  def({ name: 'sidebar', variants: {}, states: [], sample: { appName: 'Zaslon', version: 'v0.4.2', versionHref: '#/settings?tab=about', docsHref: 'https://example.org/docs' }, parts: ['brand', 'docs', 'foot', 'line', 'status', 'statustext', 'theme', 'version'], render: (p) => { const s = sidebar.Sidebar({ ...(/** @type {any} */ (p)), nav: document.createElement('nav'), onSearch: noop, onHelp: noop, onTheme: noop }); s.setStatus('ok', 'Guard active'); return s.el; }  }),
  def({ name: 'skeleton', variants: {}, states: [], sample: { rows: 4 }, parts: ['wrap'], render: (p) => skeleton.Skeleton(/** @type {any} */ (p))  }),
  def({ name: 'spacer', variants: {}, states: [], sample: {}, parts: [], render: () => spacer.Spacer()  }),
  def({ name: 'stack', variants: { gap: keys(stack.GAPS), dir: keys(stack.DIRS), measure: keys(stack.MEASURES), align: keys(stack.ALIGNS), justify: keys(stack.JUSTIFY) }, states: [], sample: {}, parts: [], render: (p) => stack.Stack({ ...(/** @type {any} */ (p)), children: [SAMPLE.node(), SAMPLE.node()] })  }),
  def({ name: 'swatchrow', variants: {}, states: [], sample: { colors: ['#C65BFF', '#7C9CFF'], value: '#C65BFF', customLabel: 'Custom accent', onPick: noop }, parts: ['custom', 'label', 'swatch'], render: (p) => swatchrow.Swatchrow(/** @type {any} */ (p)).el  }),
  def({ name: 'switch', variants: {}, states: [{ name: 'on', props: { checked: true } }], sample: { label: 'Enable changes', checked: false }, parts: ['knob'], render: (p) => switchC.Switch(/** @type {any} */ (p)).el  }),
  def({ name: 'table', variants: {}, states: [{ name: 'loosened', props: { loosened: true } }], sample: { columns: ['Rule', 'Before', 'After'], rows: [{ cells: ['git.force-push', 'deny', 'ask'], loosened: false }] }, parts: [], render: (p) => table.Table({ columns: /** @type {any} */ (p.columns), rows: /** @type {any} */ ((/** @type {any} */ (p.rows)).map((/** @type {any} */ r) => ({ ...r, loosened: Boolean(p.loosened) }))) })  }),
  def({ name: 'tabs', variants: { dir: keys(tabs.DIRS) }, states: [], sample: { value: 'general', items: [{ id: 'general', label: 'General' }, { id: 'theme', label: 'Theme' }, { id: 'approvals', label: 'Approvals', badge: 2 }] }, parts: ['badge', 'indicator', 'tab'], render: (p) => tabs.Tabs(/** @type {any} */ (p)).el  }),
  def({ name: 'tag', variants: { tone: keys(tag.TONES) }, states: [{ name: 'mono', props: { mono: true } }], sample: { text: 'network' }, parts: [], render: (p) => tag.Tag(String(p.text), { mono: Boolean(p.mono), tone: /** @type {any} */ (p.tone) })  }),
  def({ name: 'text', variants: { tone: keys(text.TONES), as: keys(text.TAGS) }, states: [{ name: 'mono', props: { mono: true } }, { name: 'num', props: { num: true } }], sample: { text: SAMPLE.text }, parts: [], render: (p) => text.Text(/** @type {any} */ (p))  }),
  def({ name: 'themepreview', variants: {}, states: [], sample: { brand: 'Zaslon', footer: 'Zaslon 0.3.0', nav: ['Overview', 'Activity', 'Rules'], cardTitle: 'Needs you', counter: '1 of 4', text: 'You allowed "git status" 23 times', rows: [{ time: '10:42:11', verdict: 'allow', rule: 'git.status', cmd: 'git status' }], ring: { createdAt: 0, expiresAt: 1 } }, parts: ['actions', 'brand', 'card', 'cmd', 'counter', 'foot', 'main', 'nav', 'row', 'rows', 'rule', 'side', 'text', 'time'], render: (p) => themepreview.Themepreview(/** @type {any} */ ({ ...p, ring: { createdAt: Date.now() - 6000000, expiresAt: Date.now() + 480000 } }))  }),
  def({ name: 'toast', blocks: ['toasts'], variants: { kind: keys(toast.KINDS) }, states: [{ name: 'undo', props: { undo: true } }], sample: { message: 'Saved. Backup written.' }, parts: ['bar', 'close', 'message', 'undo'], render: (p) => { const t = toast.Toasts(); t.show(String(p.message), { kind: /** @type {any} */ (p.kind), undo: p.undo ? noop : undefined }); t.el.removeAttribute('popover'); return t.el; }  }),
].map((e) => Object.freeze({ ...e, block: `z-${e.name}` })));

/** @param {string} name @returns {Entry & { block: string }} */
export function entry(name) {
  const found = MANIFEST.find((e) => e.name === name);
  if (!found) throw new Error(`unknown component ${name}`);
  return /** @type {any} */ (found);
}
