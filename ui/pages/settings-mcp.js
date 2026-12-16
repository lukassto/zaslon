import { ui } from '../index.js';
import { t } from '../lib/i18n.js';

const KEY = 'mcp.on';
const CONFIG = '{ "mcpServers": { "zaslon-analyst": { "command": "zaslon", "args": ["ui", "mcp", "--stdio", "--read-only"] } } }';

/**
 * Analyst access: off by default. Turning it on only shows how to add the command to a separate agent; nothing is exposed here.
 * @param {import('../app/context.js').AppContext} ctx
 */
export function mcpSection(ctx) {
  const body = ui.Stack({ gap: 'sm', children: [
    ui.Text({ text: t('settings.mcp.add_hint'), tone: 'dim' }), ui.Cli({ text: 'zaslon ui mcp --stdio --read-only', onCopy: ctx.copy }), ui.Codeblock({ variant: 'card', text: CONFIG }),
    ui.Text({ text: t('settings.mcp.tools_title'), tone: 'dim' }),
    ui.Bullets([t('settings.mcp.tool.query', { name: 'query' }), t('settings.mcp.tool.explain', { name: 'explain' }), t('settings.mcp.tool.draft_rule', { name: 'draft_rule' })]),
    ui.Notice({ tone: 'warn', body: t('settings.mcp.never_guarded') }),
  ] });
  body.hidden = ctx.storage.get(KEY) !== '1';
  const sw = ui.Switch({ label: t('settings.mcp.switch'), checked: !body.hidden, onChange: async (on) => {
    if (!on) {
      ctx.storage.set(KEY, '0');
      body.hidden = true;
      return ctx.toast(t('settings.mcp.off_again'), { kind: 'info' });
    }
    const ok = await ctx.guard.ask({ title: t('settings.mcp.ask.title'), lines: [t('settings.mcp.ask.line_shows'), t('settings.mcp.ask.line_gets', { query: 'query', explain: 'explain', draft_rule: 'draft_rule' }), t('settings.mcp.ask.line_never')], loosens: t('settings.mcp.ask.loosens'), cta: t('settings.mcp.ask.cta') });
    sw.set(ok);
    if (ok) ctx.storage.set(KEY, '1');
    body.hidden = !ok;
  } });
  return ui.Form([ui.FormSection({ title: t('settings.mcp.switch'), rows: [ui.FormRow({ label: t('settings.mcp.row.label'), hint: t('settings.mcp.row.hint'), control: sw.el }), body] })]);
}

