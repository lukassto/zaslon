import { ui } from '../index.js';
import { createAutosave } from '../lib/autosave.js';
import { clock } from '../lib/clock.js';
import { contrast, inkFor } from '../lib/color.js';
import { COLOR_TOKENS } from '../lib/themefile.js';
import { messageOf, note } from './kit.js';
import { t } from '../lib/i18n.js';

/** Group title keys with the colour tokens they hold; the texts are looked up at render time. */
const GROUPS = Object.freeze([['settings.theme.group.surfaces', ['bg', 'surface', 'surface2', 'border']], ['settings.theme.group.text', ['text', 'text2', 'text3']], ['settings.theme.group.accent', ['accent', 'accentInk', 'signal', 'signalInk']], ['settings.theme.group.verdicts', ['allow', 'ask', 'askInk', 'deny', 'denyInk']]]);
const LABEL_KEYS = Object.freeze({ bg: 'settings.theme.token.bg', surface: 'settings.theme.token.surface', surface2: 'settings.theme.token.surface2', border: 'settings.theme.token.border', text: 'settings.theme.token.text', text2: 'settings.theme.token.text2', text3: 'settings.theme.token.text3', accent: 'settings.theme.token.accent', accentInk: 'settings.theme.token.accent_ink', signal: 'settings.theme.token.signal', signalInk: 'settings.theme.token.signal_ink', allow: 'settings.theme.token.allow', ask: 'settings.theme.token.ask', askInk: 'settings.theme.token.ask_ink', deny: 'settings.theme.token.deny', denyInk: 'settings.theme.token.deny_ink' });
const MODE_IDS = Object.freeze(['dark', 'light', 'system']);
const LOW_CONTRAST = 4.5;
const PREVIEW_ROWS = Object.freeze([['10:42:11', 'allow', 'git.read', 'git status'], ['10:42:19', 'ask', 'git.push-force', 'git push --force origin feat/ledger'], ['10:43:02', 'deny', 'secrets.cloud-credentials', 'cat ~/.aws/credentials']]);
const WINDOW_MIN = 60000;

/** @param {ReturnType<typeof import('../lib/theme.js').createTheme>} theme @param {string} version The running version, as the server reports it. @returns {HTMLElement} */
function previewOf(theme, version) {
  const s = theme.get();
  const now = clock().now();
  return ui.Themepreview({
    brand: ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Logo(s.logo ? { src: s.logo } : {}), ui.LogoName(s.appName)] }), footer: t('settings.theme.preview.footer', { version }), nav: [t('settings.theme.preview.nav.overview'), t('settings.theme.preview.nav.activity'), t('settings.theme.preview.nav.rules')],
    cardTitle: t('settings.theme.preview.card_title'), counter: t('settings.theme.preview.counter', { n: 1, total: 4 }), text: t('settings.theme.preview.text', { cmd: 'pnpm install --frozen-lockfile', n: 23 }),
    rows: PREVIEW_ROWS.map(([time, verdict, rule, cmd]) => ({ time, verdict: /** @type {'allow'} */ (verdict), rule, cmd })),
    ring: { createdAt: now - 100 * WINDOW_MIN, expiresAt: now + 8 * WINDOW_MIN },
  });
}

/** Branding: logo upload and app name. */
function branding(/** @type {import('../app/context.js').AppContext} */ ctx) {
  const { theme } = ctx;
  const zone = ui.Dropzone({
    title: t('settings.theme.logo.title'), text: t('settings.theme.logo.text', { svg: 'SVG', png: 'PNG', px: 512, kib: 256 }), accept: 'image/svg+xml,image/png', preview: ui.Logo(theme.get().logo ? { src: theme.get().logo ?? undefined } : {}),
    actions: [ui.Button({ label: t('settings.theme.logo.stack'), size: 'sm', onClick: () => { theme.setLogo(null); zone.say(t('settings.theme.logo.back')); } })],
    onFile: async (file) => {
      try {
        const r = await ctx.admin.uploadLogo(file);
        theme.setLogo(r.dataUrl);
        zone.say(r.note);
      } catch (e) {
        zone.say(t('settings.theme.logo.rejected', { message: messageOf(e) }));
      }
    },
  });
  const name = ui.Input({ label: t('settings.theme.name.label'), maxLength: 24, value: theme.get().appName, onInput: (v) => theme.setAppName(v) });
  return { el: ui.Stack({ children: [zone.el, ui.Field({ label: t('settings.theme.name.field', { n: 24, product: 'Zaslon' }), control: name })] }), name };
}

/** Export, import and reset of the theme file, kept quiet below the preview. @param {import('../app/context.js').AppContext} ctx */
function importExport(ctx) {
  const { theme } = ctx;
  const box = ui.Input({ kind: 'textarea', label: 'theme.yml', value: '' });
  box.hidden = true;
  const boxNote = note('');
  return ui.Stack({ gap: 'sm', children: [ui.Stack({ dir: 'row', gap: 'md', children: [
    ui.Link({ label: t('settings.theme.io.export'), variant: 'quiet', onClick: () => { box.hidden = false; box.value = theme.exportText(); boxNote.textContent = t('settings.theme.io.exported'); } }),
    ui.Link({ label: t('settings.theme.io.import'), variant: 'quiet', onClick: () => { box.hidden = false; boxNote.textContent = t('settings.theme.io.paste', { file: 'theme.yml', apply: t('settings.theme.io.apply') }); } }),
    ui.Link({ label: t('settings.theme.io.apply'), variant: 'quiet', onClick: () => { const r = theme.importText(box.value); boxNote.textContent = r.ok ? t('settings.theme.io.imported') : t('settings.theme.io.failed', { error: r.error }); } }),
    ui.Link({ label: t('settings.theme.io.download'), variant: 'quiet', onClick: () => ctx.download('theme.yml', theme.exportText(), 'text/yaml') }),
    ui.Spacer(), ui.Link({ label: t('settings.theme.io.reset'), variant: 'quiet', onClick: () => { theme.reset(); ctx.toast(t('settings.theme.io.reset_done'), { kind: 'info' }); } }),
  ] }), box, boxNote] });
}

/**
 * The theme part of Appearance: preset tiles, mode, live preview, collapsed Customize and Branding, quiet import and export. It saves itself.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ presets: readonly import('../lib/theme.js').Preset[], accents: readonly string[], inks: readonly [string, string], version: string }} data The version is the one the server reports.
 */
export function themeTab(ctx, { presets, accents, inks, version }) {
  const { theme } = ctx;
  const tiles = ui.Stack({ dir: 'tiles', children: [] });
  const which = note('');
  const modeSeg = ui.Segmented({ items: MODE_IDS.map((id) => ({ value: id, label: t(`settings.theme.mode.${id}`) })), value: theme.get().mode, onChange: (m) => theme.setMode(m) });
  const previewHost = ui.Stack({ children: [] });
  const swatches = ui.Swatchrow({ colors: accents, value: theme.color('accent'), customLabel: t('settings.theme.accent.custom'), onPick: (hex) => { theme.setColor('accent', hex); theme.setColor('accentInk', inkFor(hex, inks)); } });
  const contrastNote = note('');
  const tokens = new Map(Object.keys(COLOR_TOKENS).map((k) => [k, ui.Colortoken({ label: t(LABEL_KEYS[/** @type {'bg'} */ (k)]), value: theme.color(/** @type {'bg'} */ (k)), onChange: (hex) => theme.setColor(/** @type {'bg'} */ (k), hex) })]));
  const advanced = ui.Section({ title: t('settings.theme.advanced.title'), summary: t('settings.theme.advanced.summary'), body: ui.Stack({ children: [contrastNote, ui.Stack({ dir: 'cols', children: GROUPS.map(([g, keys]) => ui.Stack({ gap: 'sm', children: [ui.Text({ text: t(/** @type {string} */ (g)), tone: 'dim' }), ...(/** @type {string[]} */ (keys)).map((k) => /** @type {any} */ (tokens.get(k)).el)] })) })] }) });
  const brand = branding(ctx);
  const quiet = importExport(ctx);

  // A look is saved a moment after the last change. Declining the confirmation puts the stored look back, so the page
  // never keeps a look that is only in this tab; a failed write keeps it and the next change tries again.
  // A look that differs from the stored one on arrival (the sidebar button keeps its mode in this browser) is not a
  // request to save: only a change made on this page is.
  let seen = theme.changes();
  let edited = false;
  const auto = createAutosave(async () => {
    if (!edited || !theme.changes()) return;
    edited = false;
    const s = theme.get();
    const ok = await ctx.guard.ask({ title: t('settings.theme.ask.title'), lines: [t('settings.theme.ask.line_writes'), t('settings.theme.ask.line_fixed')], cta: t('settings.theme.ask.cta') });
    if (!ok) return theme.discard();
    try {
      await ctx.admin.saveSettings({ theme: { preset: s.preset, mode: /** @type {any} */ (s.mode), density: /** @type {any} */ (s.density), motion: /** @type {any} */ (s.motion), tokens: s.tokens, app_name: s.appName } });
      theme.markSaved();
      ctx.toast(t('common.saved'), { kind: 'ok' });
    } catch (e) {
      ctx.toast(t('settings.toast.not_saved', { message: messageOf(e) }), { kind: 'warn' });
    }
    return undefined;
  });

  function paint() {
    const s = theme.get();
    const current = presets.find((p) => p.id === s.preset);
    const shown = /** @type {'dark' | 'light'} */ (theme.resolvedMode());
    tiles.replaceChildren(...presets.map((p) => ui.Presettile({ id: p.id, name: p.name, note: p.note, palette: /** @type {any} */ (p.palettes[shown]), current: p.id === s.preset, onPick: (id) => theme.preset(id) })));
    which.textContent = t('settings.theme.current', { name: current?.name ?? s.preset, changed: Object.keys(s.tokens).length ? 'yes' : 'no' });
    modeSeg.set(s.mode);
    previewHost.replaceChildren(previewOf(theme, version));
    swatches.set(theme.color('accent'));
    for (const [k, t] of tokens) t.set(theme.color(/** @type {'bg'} */ (k)));
    const cr = contrast(theme.color('text'), theme.color('bg'));
    contrastNote.textContent = t('settings.theme.contrast', { ratio: cr.toFixed(1), low: cr < LOW_CONTRAST ? 'yes' : 'no' });
    const now = theme.changes();
    if (now && now !== seen) {
      edited = true;
      auto.schedule();
    }
    seen = now;
  }
  const stop = theme.onChange(paint);
  paint();
  const el = ui.Stack({ gap: 'lg', children: [
    ui.Stack({ dir: 'row', gap: 'sm', justify: 'between', children: [ui.Stack({ gap: 'sm', children: [ui.Text({ text: t('settings.theme.choose'), as: 'p' }), which] }), modeSeg.el] }),
    tiles, ui.Text({ text: t('settings.theme.preview.title'), tone: 'dim' }), previewHost,
    ui.Stack({ gap: 'sm', children: [ui.Section({ title: t('settings.theme.customize.title'), summary: t('settings.theme.customize.summary'), body: ui.Stack({ children: [ui.Text({ text: t('settings.theme.customize.accent'), tone: 'dim' }), swatches.el, advanced.el] }) }).el, ui.Section({ title: t('settings.theme.branding.title'), summary: t('settings.theme.branding.summary'), body: brand.el }).el] }),
    quiet,
  ] });
  return { el, destroy: () => { stop(); void auto.flush(); } };
}
