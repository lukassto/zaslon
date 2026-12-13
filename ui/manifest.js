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
import * as armbar from './components/armbar/index.js';
import * as badge from './components/badge/index.js';
import * as breakdown from './components/breakdown/index.js';
import * as button from './components/button/index.js';
import * as card from './components/card/index.js';
import * as check from './components/check/index.js';
import * as checkrow from './components/checkrow/index.js';
import * as chip from './components/chip/index.js';
import * as cli from './components/cli/index.js';
import * as codeblock from './components/codeblock/index.js';
import * as consolePane from './components/console/index.js';
import * as dialog from './components/dialog/index.js';
import * as drawer from './components/drawer/index.js';
import * as empty from './components/empty/index.js';
import * as feed from './components/feed/index.js';
import * as feedrow from './components/feedrow/index.js';
import * as facts from './components/facts/index.js';
import * as field from './components/field/index.js';
import * as formrow from './components/formrow/index.js';
import * as icon from './components/icon/index.js';
import * as iconbutton from './components/iconbutton/index.js';
import * as input from './components/input/index.js';
import * as kbd from './components/kbd/index.js';
import * as link from './components/link/index.js';
import * as livedot from './components/livedot/index.js';
import * as logo from './components/logo/index.js';
import * as nav from './components/nav/index.js';
import * as needcard from './components/needcard/index.js';
import * as needstack from './components/needstack/index.js';
import * as palette from './components/palette/index.js';
import * as pill from './components/pill/index.js';
import * as rail from './components/rail/index.js';
import * as resolved from './components/resolved/index.js';
import * as ring from './components/ring/index.js';
import * as savebar from './components/savebar/index.js';
import * as section from './components/section/index.js';
import * as segmented from './components/segmented/index.js';
import * as shell from './components/shell/index.js';
import * as sharebar from './components/sharebar/index.js';
import * as sidebar from './components/sidebar/index.js';
import * as signal from './components/signal/index.js';
import * as skeleton from './components/skeleton/index.js';
import * as spacer from './components/spacer/index.js';
import * as stack from './components/stack/index.js';
import * as stats from './components/stats/index.js';
import * as switchC from './components/switch/index.js';
import * as table from './components/table/index.js';
import * as tabs from './components/tabs/index.js';
import * as tag from './components/tag/index.js';
import * as text from './components/text/index.js';
import * as tile from './components/tile/index.js';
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
  def({ name: 'allclear', variants: {}, states: [{ name: 'with-sub', props: { sub: 'One decision will be sent in a few seconds.' } }], sample: { title: 'All clear', text: SAMPLE.text }, parts: ['mark', 'sub', 'title'], render: (p) => allclear.Allclear(/** @type {any} */ (p)).el  }),
  def({ name: 'armbar', variants: {}, states: [{ name: 'armed', props: { armed: true } }], sample: { armed: false }, parts: ['idle', 'label', 'lock', 'state'], render: (p) => { const a = armbar.Armbar({ onToggle: noop }); a.setArmed(Boolean(p.armed)); a.setIdle('idle stop 29:00'); return a.el; }  }),
  def({ name: 'badge', variants: {}, states: [], sample: { count: 3 }, parts: [], render: (p) => badge.Badge(/** @type {number} */ (p.count))  }),
  def({ name: 'breakdown', variants: {}, states: [], sample: { title: 'Decided by, last 24 h', unit: 'decisions', topN: 3, rows: [{ key: 'rule', label: 'rule', count: 120 }, { key: 'human_yes', label: 'human: yes', count: 40 }, { key: 'typed', label: 'typed approval', count: 20 }, { key: 'learned', label: 'learned', count: 9 }, { key: 'release', label: 'scoped release', count: 4 }] }, parts: ['bar', 'count', 'head', 'label', 'list', 'other', 'percent', 'rest', 'restin', 'row', 'swatch', 'title', 'total'], render: (p) => breakdown.Breakdown(/** @type {any} */ (p))  }),
  def({ name: 'button', variants: { variant: keys(button.VARIANTS), size: keys(button.SIZES) }, states: [{ name: 'disabled', props: { disabled: true } }, { name: 'write', props: { write: true } }, { name: 'icon', props: { icon: 'search' } }, { name: 'kbd', props: { kbd: 'a' } }, { name: 'download', props: { href: '#', download: 'audit.jsonl' } }], sample: { label: SAMPLE.label }, parts: [], render: (p) => button.Button(/** @type {any} */ (p))  }),
  def({ name: 'card', variants: {}, states: [], sample: { title: 'Live decisions', body: 'Card body' }, parts: ['body', 'header'], render: (p) => card.Card(/** @type {any} */ (p))  }),
  def({ name: 'check', variants: {}, states: [{ name: 'checked', props: { checked: true } }], sample: { label: 'Dry run' }, parts: [], render: (p) => check.Check(/** @type {any} */ (p))  }),
  def({ name: 'checkrow', variants: { status: keys(checkrow.STATUSES) }, states: [], sample: { title: 'Popup', detail: 'zaslon-popup not running', status: 'warn' }, parts: ['detail', 'status'], render: (p) => checkrow.Checkrow(/** @type {any} */ (p))  }),
  def({ name: 'chip', variants: { verdict: keys(chip.VERDICTS), outcome: keys(chip.OUTCOMES) }, states: [{ name: 'monitored', props: { monitored: true } }], sample: { verdict: 'allow' }, parts: [], render: (p) => chip.Chip(/** @type {any} */ (p))  }),
  def({ name: 'cli', variants: {}, states: [], sample: { text: 'zaslon learn' }, parts: ['copy', 'prefix'], render: (p) => cli.Cli(/** @type {any} */ (p))  }),
  def({ name: 'codeblock', variants: { variant: keys(codeblock.VARIANTS) }, states: [{ name: 'span', props: { variant: 'detail', span: { start: 4, end: 10 } } }], sample: { text: SAMPLE.cmd, fields: [['rule', 'git.force-push', 'str'], ['tainted', 'false', 'lit'], ['approval', 'null', 'null']], lines: [['matched git.force-push', 'win'], ['checked fs.write-outside', 'dim'], ['hit shell.pipe', 'hit'], ['step 1 parse', 'step']] }, parts: ['dim', 'hit', 'key', 'pre', 'span', 'step', 'win'], render: (p) => codeblock.Codeblock(/** @type {any} */ (p))  }),
  def({ name: 'console', variants: {}, states: [{ name: 'open', props: { open: true } }], sample: { open: false }, parts: ['body', 'empty', 'form', 'heading', 'laneaxis', 'lanelabel', 'lanetrack', 'log', 'out', 'section', 'tick', 'toggle', 'top'], render: (p) => { const c = consolePane.Console({ onCommand: noop, placeholder: 'explain e-4821' }); c.section('fields', document.createTextNode('subject')); c.section('lane', c.lane({ label: 'session s-7f3a2c', ticks: [{ at: 10, verdict: 'allow' }, { at: 50, verdict: 'ask', me: true }, { at: 80, verdict: 'deny' }], axis: ['10:00', '11:00'] })); c.print('ok', 'ok'); c.print('error', 'err'); if (p.open) c.open(); return c.el; }  }),
  def({ name: 'dialog', variants: {}, states: [{ name: 'loosen', props: { loosens: 'git pushes stop asking.' } }], sample: { title: 'Approve: release this directory', lines: ['Lowers asks for 4 h.'], never: 'deny verdicts, guard files.', cap: 'UI approvals in the last 24 h: 2 of 5.', cta: 'Approve' }, parts: ['body', 'cap', 'confirm', 'error', 'foot', 'grace', 'lines', 'lockbar', 'never', 'warn'], render: (p) => dialog.Dialog(/** @type {any} */ (p)).el  }),
  def({ name: 'drawer', variants: {}, states: [{ name: 'open', props: { open: true } }], sample: { title: 'Explain', linkLabel: 'Open in Console (c)' }, parts: ['body', 'head'], render: (p) => { const d = drawer.Drawer(/** @type {any} */ (p)); d.body.textContent = 'Drawer body'; if (p.open) d.open(); return d.el; }  }),
  def({ name: 'empty', variants: {}, states: [], sample: { text: 'Nothing here yet.' }, parts: [], render: (p) => empty.Empty(/** @type {any} */ (p))  }),
  def({ name: 'feed', variants: { variant: keys(feed.VARIANTS) }, states: [{ name: 'paused', props: { paused: true, pending: 3 } }], sample: { status: 'Live' }, parts: ['audit', 'bar', 'dayhead', 'item', 'itemin', 'list', 'mini', 'more', 'new', 'status'], render: (p) => { const f = feed.Feed(/** @type {any} */ (p)); f.dayhead('Today'); f.prepend(document.createTextNode('row'), { fresh: true }); f.more('Show more', noop); if (p.paused) f.setPaused(true); f.setPending(Number(p.pending ?? 0)); return f.el; }  }),
  def({ name: 'feedrow', variants: {}, states: [{ name: 'tainted', props: { tainted: true } }, { name: 'selected', props: { selected: true } }], sample: { time: '10:42:11', chip: { verdict: 'ask', outcome: 'ran' }, rule: SAMPLE.rule, cmd: SAMPLE.cmd, by: 'human: yes', session: 's-7f3a2c' }, parts: ['by', 'cmd', 'rule', 'session', 'time'], render: (p) => feedrow.Feedrow(/** @type {any} */ (p))  }),
  def({ name: 'facts', variants: {}, states: [], sample: { rows: [['Rule', 'git.push-force'], ['Session', 's-7f3a2c']] }, parts: [], render: (p) => facts.Facts(/** @type {any} */ (p))  }),
  def({ name: 'field', variants: {}, states: [], sample: { label: 'Name', hint: 'Shown in the title.' }, parts: [], render: (p) => field.Field({ label: String(p.label), hint: String(p.hint), control: input.Input({ label: 'Name', value: 'Zaslon' }) })  }),
  def({ name: 'formrow', variants: {}, states: [{ name: 'narrow', props: { narrow: true } }], sample: { label: 'Idle stop', hint: 'Minutes before the server stops.' }, parts: ['form', 'label', 'number', 'section', 'static'], render: (p) => formrow.Form([formrow.FormSection({ title: 'General', rows: [formrow.FormRow({ label: String(p.label), hint: String(p.hint), narrow: Boolean(p.narrow), control: input.Input({ label: 'Idle', value: '30' }) }), formrow.FormRow({ label: 'Version', control: formrow.FormStatic('0.3.0') })] })])  }),
  def({ name: 'icon', variants: { name: ICON_NAMES }, states: [], sample: { name: 'overview' }, parts: [], render: (p) => icon.Icon(/** @type {any} */ (p))  }),
  def({ name: 'iconbutton', variants: {}, states: [], sample: { label: 'Close', icon: 'close' }, parts: [], render: (p) => iconbutton.IconButton(/** @type {any} */ (p))  }),
  def({ name: 'input', variants: { kind: keys(input.KINDS) }, states: [], sample: { label: 'Field', value: 'value', options: ['one', 'two'] }, parts: [], render: (p) => input.Input(/** @type {any} */ (p))  }),
  def({ name: 'kbd', variants: {}, states: [], sample: { text: 'Cmd K' }, parts: [], render: (p) => kbd.Kbd(String(p.text))  }),
  def({ name: 'link', variants: { variant: keys(link.VARIANTS) }, states: [{ name: 'anchor', props: { href: '#/rules' } }], sample: { label: 'Popup settings' }, parts: [], render: (p) => link.Link(/** @type {any} */ (p))  }),
  def({ name: 'livedot', variants: { variant: keys(livedot.VARIANTS) }, states: [], sample: {}, parts: [], render: (p) => livedot.LiveDot(/** @type {any} */ (p))  }),
  def({ name: 'logo', variants: {}, states: [{ name: 'image', props: { src: 'data:image/svg+xml;utf8,%3Csvg xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%2F%3E' } }], sample: {}, parts: ['img', 'mark', 'name'], render: (p) => { const w = document.createElement('span'); w.append(logo.Logo(/** @type {any} */ (p)), logo.LogoName('Zaslon')); return w; }  }),
  def({ name: 'nav', variants: {}, states: [], sample: { current: 'activity', items: [{ id: 'overview', label: 'Overview', icon: 'overview', href: '#/overview', key: 'g o' }, { id: 'activity', label: 'Activity', icon: 'activity', href: '#/activity', key: 'g a' }, { id: 'rules', label: 'Rules and policy', icon: 'rules', href: '#/rules', key: 'g r' }] }, parts: ['indicator', 'link'], render: (p) => { const n = nav.Nav(/** @type {any} */ (p)); n.setBadge(2); return n.el; }  }),
  def({ name: 'needcard', variants: { type: keys(needcard.TYPES) }, states: [], sample: { item: { id: 'pb-1', type: 'learn', kicker: 'Suggestion', title: 'Allow git status in this project', evidence: [['Asked', '14 times on 3 days'], ['Shape', 'git status']], sample: 'git status', approve: 'Allow git status for 14 days', dismiss: 'Do not suggest again' } }, parts: ['approve', 'armfill', 'dismiss', 'evidence', 'intent', 'kick', 'note', 'options', 'top', 'will'], render: (p) => needcard.NeedCard({ item: /** @type {any} */ ({ ...(/** @type {any} */ (p).item), type: p.type ?? 'learn' }), onAct: noop })  }),
  def({ name: 'needstack', variants: {}, states: [], sample: { items: [{ id: 'a', type: 'learn', kicker: 'Suggestion', title: 'First decision', evidence: [['Asked', '3 times']], sample: 'ls -la', approve: 'Allow ls', dismiss: 'Ignore' }, { id: 'b', type: 'health', kicker: 'Health notice', title: 'Second decision', evidence: [['Check', 'Popup']], approve: 'Acknowledge', dismiss: 'Dismiss' }] }, parts: ['body', 'counter', 'head', 'keys', 'main', 'stage', 'wrap', 'wrapin'], render: (p) => needstack.NeedStack({ getItems: () => /** @type {any} */ (p.items), confirm: () => Promise.resolve(false), notify: noop }).el  }),
  def({ name: 'palette', variants: {}, states: [], sample: {}, parts: ['foot', 'group', 'hint', 'input', 'item', 'list'], render: () => { const pal = palette.Palette({ search: () => [{ group: 'Pages', label: 'Go to Activity', hint: 'g a', run: noop }, { group: 'Actions', label: 'Try a command', hint: 't', run: noop }] }); pal.render(); return pal.el; }  }),
  def({ name: 'pill', variants: { variant: keys(pill.VARIANTS) }, states: [], sample: { text: 'dry run' }, parts: [], render: (p) => pill.Pill(/** @type {any} */ (p))  }),
  def({ name: 'rail', variants: {}, states: [], sample: { current: 'b', items: [{ id: 'a', title: 'First', state: 'approve' }, { id: 'b', title: 'Second' }, { id: 'c', title: 'Third', state: 'later' }, { id: 'd', title: 'Fourth', state: 'dismiss' }] }, parts: ['dot', 'item'], render: (p) => { const r = rail.Rail(); r.update(/** @type {any} */ (p.items), String(p.current)); return r.el; }  }),
  def({ name: 'resolved', variants: { kind: keys(resolved.KINDS) }, states: [], sample: { title: 'Allow git status in this project' }, parts: ['bar', 'icon', 'inner', 'line', 'row', 'sub', 'text'], render: (p) => { const r = resolved.Resolved(); r.add({ kind: /** @type {any} */ (p.kind ?? 'approve'), title: String(p.title), onUndo: noop }); return r.el; }  }),
  def({ name: 'ring', variants: {}, states: [{ name: 'low', props: { left: 600000 } }], sample: { left: 7200000, total: 14400000 }, parts: ['bar', 'text', 'track'], render: (p) => { const now = Date.now(); const r = ring.Ring({ createdAt: now - (Number(p.total) - Number(p.left)), expiresAt: now + Number(p.left) }); r.destroy(); return r.el; }  }),
  def({ name: 'savebar', variants: {}, states: [{ name: 'on', props: { count: 2 } }], sample: { count: 0 }, parts: ['message'], render: (p) => { const s = savebar.Savebar({ onSave: noop, onDiscard: noop }); s.setCount(Number(p.count)); return s.el; }  }),
  def({ name: 'section', variants: {}, states: [{ name: 'open', props: { open: true } }], sample: { title: 'Today', summary: '112 decisions in 24 h', body: 'Section body' }, parts: ['body', 'chevron', 'collapse', 'collapsein', 'head', 'summary', 'title'], render: (p) => section.Section(/** @type {any} */ (p)).el  }),
  def({ name: 'segmented', variants: {}, states: [], sample: { value: 'dark', items: [{ value: 'dark', label: 'Dark' }, { value: 'light', label: 'Light' }, { value: 'system', label: 'System' }] }, parts: ['item'], render: (p) => segmented.Segmented(/** @type {any} */ (p)).el  }),
  def({ name: 'sharebar', variants: {}, states: [], sample: { segments: [{ by: 'rule', label: 'rule', count: 120 }, { by: 'human_yes', label: 'human: yes', count: 40 }, { by: 'typed', label: 'typed', count: 20 }] }, parts: ['dot', 'legend', 'legenditem', 'segment'], render: (p) => sharebar.Sharebar(/** @type {any} */ (p))  }),
  def({ name: 'shell', variants: {}, states: [{ name: 'console-open', props: { consoleOpen: true } }, { name: 'menu-open', props: { menuOpen: true } }], sample: { title: 'Overview', hint: 'Decisions that can wait come first.' }, parts: ['body', 'main', 'title', 'top', 'view'], render: (p) => { const s = shell.Shell({ sidebar: document.createElement('aside'), title: String(p.title), hint: String(p.hint) }); s.view.textContent = 'View'; if (p.consoleOpen) s.setConsole(true, 'split'); if (p.menuOpen) s.setMenu(true); return s.el; }  }),
  def({ name: 'sidebar', variants: {}, states: [], sample: { appName: 'Zaslon', searchLabel: 'Search or jump', searchKey: 'Cmd K', status: 'hook ok', product: 'Zaslon 0.3.0 · local ui' }, parts: ['brand', 'foot', 'search', 'version'], render: (p) => sidebar.Sidebar({ ...(/** @type {any} */ (p)), nav: document.createElement('nav'), onSearch: noop })  }),
  def({ name: 'signal', variants: {}, states: [], sample: { text: 'human needed' }, parts: [], render: (p) => signal.Signal(String(p.text))  }),
  def({ name: 'skeleton', variants: {}, states: [], sample: { rows: 4 }, parts: ['wrap'], render: (p) => skeleton.Skeleton(/** @type {any} */ (p))  }),
  def({ name: 'spacer', variants: {}, states: [], sample: {}, parts: [], render: () => spacer.Spacer()  }),
  def({ name: 'stack', variants: { gap: keys(stack.GAPS), dir: keys(stack.DIRS) }, states: [], sample: {}, parts: [], render: (p) => stack.Stack({ ...(/** @type {any} */ (p)), children: [SAMPLE.node(), SAMPLE.node()] })  }),
  def({ name: 'stats', variants: {}, states: [], sample: {}, parts: ['by'], render: () => stats.Stats({ items: [chip.Chip({ verdict: 'allow' }), chip.Chip({ verdict: 'ask' })], by: document.createTextNode('by') })  }),
  def({ name: 'switch', variants: {}, states: [{ name: 'on', props: { checked: true } }], sample: { label: 'Enable changes', checked: false }, parts: ['knob'], render: (p) => switchC.Switch(/** @type {any} */ (p)).el  }),
  def({ name: 'table', variants: {}, states: [{ name: 'loosened', props: { loosened: true } }], sample: { columns: ['Rule', 'Before', 'After'], rows: [{ cells: ['git.force-push', 'deny', 'ask'], loosened: false }] }, parts: [], render: (p) => table.Table({ columns: /** @type {any} */ (p.columns), rows: /** @type {any} */ ((/** @type {any} */ (p.rows)).map((/** @type {any} */ r) => ({ ...r, loosened: Boolean(p.loosened) }))) })  }),
  def({ name: 'tabs', variants: {}, states: [], sample: { value: 'general', items: [{ id: 'general', label: 'General' }, { id: 'theme', label: 'Theme' }, { id: 'approvals', label: 'Approvals' }] }, parts: ['indicator', 'tab'], render: (p) => tabs.Tabs(/** @type {any} */ (p)).el  }),
  def({ name: 'tag', variants: {}, states: [], sample: { text: 'network' }, parts: [], render: (p) => tag.Tag(String(p.text))  }),
  def({ name: 'text', variants: { tone: keys(text.TONES), as: keys(text.TAGS) }, states: [{ name: 'mono', props: { mono: true } }, { name: 'num', props: { num: true } }], sample: { text: SAMPLE.text }, parts: [], render: (p) => text.Text(/** @type {any} */ (p))  }),
  def({ name: 'tile', variants: { tone: keys(tile.TONES) }, states: [{ name: 'spark', props: { spark: [1, 4, 2, 6, 3, 5] } }], sample: { label: 'Asks today', value: '42', sub: 'last 24 h' }, parts: ['label', 'ring', 'spark', 'sub', 'value'], render: (p) => tile.Tile(/** @type {any} */ (p))  }),
  def({ name: 'toast', blocks: ['toasts'], variants: { kind: keys(toast.KINDS) }, states: [{ name: 'undo', props: { undo: true } }], sample: { message: 'Saved. Backup written.' }, parts: ['bar', 'close', 'message', 'undo'], render: (p) => { const t = toast.Toasts(); t.show(String(p.message), { kind: /** @type {any} */ (p.kind), undo: p.undo ? noop : undefined }); t.el.removeAttribute('popover'); return t.el; }  }),
].map((e) => Object.freeze({ ...e, block: `z-${e.name}` })));

/** @param {string} name @returns {Entry & { block: string }} */
export function entry(name) {
  const found = MANIFEST.find((e) => e.name === name);
  if (!found) throw new Error(`unknown component ${name}`);
  return /** @type {any} */ (found);
}
