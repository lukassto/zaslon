import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { contrast, inkFor } from '../lib/color.js';
import { COLOR_TOKENS } from '../lib/themefile.js';
import { messageOf, note } from './kit.js';

const GROUPS = Object.freeze([['Surfaces', ['bg', 'surface', 'surface2', 'border']], ['Text', ['text', 'text2', 'text3']], ['Accent and signal', ['accent', 'accentInk', 'signal', 'signalInk']], ['Verdicts', ['allow', 'ask', 'askInk', 'deny', 'denyInk']]]);
const LABELS = Object.freeze({ bg: 'Background', surface: 'Surface', surface2: 'Surface raised', border: 'Border', text: 'Text', text2: 'Text secondary', text3: 'Text tertiary', accent: 'Accent', accentInk: 'Text on accent', signal: 'Signal (human needed)', signalInk: 'Text on signal', allow: 'Verdict allow', ask: 'Verdict ask', askInk: 'Text on ask', deny: 'Verdict deny', denyInk: 'Text on deny' });
const MODES = Object.freeze([{ value: 'dark', label: 'Dark' }, { value: 'light', label: 'Light' }, { value: 'system', label: 'System' }]);
const LOW_CONTRAST = 4.5;
const PREVIEW_ROWS = Object.freeze([['10:42:11', 'allow', 'git.read', 'git status'], ['10:42:19', 'ask', 'git.push-force', 'git push --force origin feat/ledger'], ['10:43:02', 'deny', 'secrets.cloud-credentials', 'cat ~/.aws/credentials']]);
const WINDOW_MIN = 60000;

/** @param {ReturnType<typeof import('../lib/theme.js').createTheme>} theme @param {string} version The running version, as the server reports it. @returns {HTMLElement} */
function previewOf(theme, version) {
  const s = theme.get();
  const now = clock().now();
  return ui.Themepreview({
    brand: ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Logo(s.logo ? { src: s.logo } : {}), ui.LogoName(s.appName)] }), footer: `Zaslon ${version}`, nav: ['Overview', 'Activity', 'Rules'],
    cardTitle: 'Needs you', counter: '1 of 4', text: 'You allowed "pnpm install --frozen-lockfile" 23 times',
    rows: PREVIEW_ROWS.map(([time, verdict, rule, cmd]) => ({ time, verdict: /** @type {'allow'} */ (verdict), rule, cmd })),
    ring: { createdAt: now - 100 * WINDOW_MIN, expiresAt: now + 8 * WINDOW_MIN },
  });
}

/** Branding: logo upload and app name. */
function branding(/** @type {import('../app/context.js').AppContext} */ ctx) {
  const { theme } = ctx;
  const zone = ui.Dropzone({
    title: 'Logo', text: 'Drop an SVG or PNG, or choose a file. SVG is sanitised, PNG capped at 512 px and 256 KiB.', accept: 'image/svg+xml,image/png', preview: ui.Logo(theme.get().logo ? { src: theme.get().logo ?? undefined } : {}),
    actions: [ui.Button({ label: 'Stack mark', size: 'sm', onClick: () => { theme.setLogo(null); zone.say('Back to the Stack mark.'); } })],
    onFile: async (file) => {
      try {
        const r = await ctx.admin.uploadLogo(file);
        theme.setLogo(r.dataUrl);
        zone.say(r.note);
      } catch (e) {
        zone.say(`Rejected: ${messageOf(e)}`);
      }
    },
  });
  const name = ui.Input({ label: 'App name', maxLength: 24, value: theme.get().appName, onInput: (v) => theme.setAppName(v) });
  return { el: ui.Stack({ children: [zone.el, ui.Field({ label: 'App name (24 characters, "Zaslon" stays in the footer)', control: name })] }), name };
}

/** Export, import and reset of the theme file, kept quiet below the preview. @param {import('../app/context.js').AppContext} ctx */
function importExport(ctx) {
  const { theme } = ctx;
  const box = ui.Input({ kind: 'textarea', label: 'theme.yml', value: '' });
  box.hidden = true;
  const boxNote = note('');
  return ui.Stack({ gap: 'sm', children: [ui.Stack({ dir: 'row', gap: 'md', children: [
    ui.Link({ label: 'Export', variant: 'quiet', onClick: () => { box.hidden = false; box.value = theme.exportText(); boxNote.textContent = 'Exported to the box.'; } }),
    ui.Link({ label: 'Import', variant: 'quiet', onClick: () => { box.hidden = false; boxNote.textContent = 'Paste a theme.yml here, then press Apply import.'; } }),
    ui.Link({ label: 'Apply import', variant: 'quiet', onClick: () => { const r = theme.importText(box.value); boxNote.textContent = r.ok ? 'Imported.' : `Import failed: ${r.error}`; } }),
    ui.Link({ label: 'Download', variant: 'quiet', onClick: () => ctx.download('theme.yml', theme.exportText(), 'text/yaml') }),
    ui.Spacer(), ui.Link({ label: 'Reset to preset', variant: 'quiet', onClick: () => { theme.reset(); ctx.toast('Reset to the preset', { kind: 'info' }); } }),
  ] }), box, boxNote] });
}

/**
 * The Theme tab: preset tiles, mode, live preview, collapsed Customize and Branding, quiet import and export, save bar on change.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ presets: readonly import('../lib/theme.js').Preset[], accents: readonly string[], inks: readonly [string, string], version: string }} data The version is the one the server reports.
 */
export function themeTab(ctx, { presets, accents, inks, version }) {
  const { theme } = ctx;
  const tiles = ui.Stack({ dir: 'tiles', children: [] });
  const which = note('');
  const modeSeg = ui.Segmented({ items: MODES, value: theme.get().mode, onChange: (m) => theme.setMode(m) });
  const previewHost = ui.Stack({ children: [] });
  const swatches = ui.Swatchrow({ colors: accents, value: theme.color('accent'), customLabel: 'Custom accent', onPick: (hex) => { theme.setColor('accent', hex); theme.setColor('accentInk', inkFor(hex, inks)); } });
  const contrastNote = note('');
  const tokens = new Map(Object.keys(COLOR_TOKENS).map((k) => [k, ui.Colortoken({ label: LABELS[/** @type {'bg'} */ (k)], value: theme.color(/** @type {'bg'} */ (k)), onChange: (hex) => theme.setColor(/** @type {'bg'} */ (k), hex) })]));
  const advanced = ui.Section({ title: 'Advanced colors', summary: 'every token', body: ui.Stack({ children: [contrastNote, ui.Stack({ dir: 'cols', children: GROUPS.map(([g, keys]) => ui.Stack({ gap: 'sm', children: [ui.Text({ text: /** @type {string} */ (g), tone: 'dim' }), ...(/** @type {string[]} */ (keys)).map((k) => /** @type {any} */ (tokens.get(k)).el)] })) })] }) });
  const brand = branding(ctx);
  const quiet = importExport(ctx);

  const bar = ui.Savebar({
    onDiscard: () => { theme.discard(); ctx.toast('Changes discarded', { kind: 'info' }); },
    onSave: async () => {
      const s = theme.get();
      const ok = await ctx.guard.ask({ title: 'Save the theme', lines: ['Writes only the theme settings and the cleaned logo copy.', 'Verdict labels and the product name stay fixed.'], cta: 'Save theme' });
      if (!ok) return;
      try {
        await ctx.admin.saveSettings({ theme: { preset: s.preset, mode: /** @type {any} */ (s.mode), density: /** @type {any} */ (s.density), motion: /** @type {any} */ (s.motion), tokens: s.tokens, app_name: s.appName } });
        theme.markSaved();
        ctx.toast('Theme saved', { kind: 'ok' });
      } catch (e) {
        ctx.toast(`Not saved: ${messageOf(e)}`, { kind: 'warn' });
      }
    },
  });

  function paint() {
    const s = theme.get();
    const current = presets.find((p) => p.id === s.preset);
    const shown = /** @type {'dark' | 'light'} */ (theme.resolvedMode());
    tiles.replaceChildren(...presets.map((p) => ui.Presettile({ id: p.id, name: p.name, note: p.note, palette: /** @type {any} */ (p.palettes[shown]), current: p.id === s.preset, onPick: (id) => theme.preset(id) })));
    which.textContent = `Current: ${current?.name ?? s.preset}${Object.keys(s.tokens).length ? ', based on your changes' : ''}.`;
    modeSeg.set(s.mode);
    previewHost.replaceChildren(previewOf(theme, version));
    swatches.set(theme.color('accent'));
    for (const [k, t] of tokens) t.set(theme.color(/** @type {'bg'} */ (k)));
    const cr = contrast(theme.color('text'), theme.color('bg'));
    contrastNote.textContent = `Text on background: ${cr.toFixed(1)}:1${cr < LOW_CONTRAST ? ' (low, a warning only)' : ''}`;
    bar.setCount(theme.changes());
  }
  const stop = theme.onChange(paint);
  paint();
  const el = ui.Stack({ gap: 'lg', children: [
    ui.Stack({ dir: 'row', gap: 'sm', justify: 'between', children: [ui.Stack({ gap: 'sm', children: [ui.Text({ text: 'Choose a look', as: 'p' }), which] }), modeSeg.el] }),
    tiles, ui.Text({ text: 'Preview', tone: 'dim' }), previewHost,
    ui.Stack({ gap: 'sm', children: [ui.Section({ title: 'Customize', summary: 'accent colour', body: ui.Stack({ children: [ui.Text({ text: 'Accent', tone: 'dim' }), swatches.el, advanced.el] }) }).el, ui.Section({ title: 'Branding', summary: 'logo and app name', body: brand.el }).el] }),
    quiet, bar.el,
  ] });
  return { el, destroy: stop };
}
