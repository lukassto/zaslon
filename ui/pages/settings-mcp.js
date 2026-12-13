import { ui } from '../index.js';

const KEY = 'mcp.on';
const CONFIG = '{ "mcpServers": { "zaslon-analyst": { "command": "zaslon", "args": ["ui", "mcp", "--stdio", "--read-only"] } } }';

/**
 * Analyst access: off by default. Turning it on only shows how to add the command to a separate agent; nothing is exposed here.
 * @param {import('../app/context.js').AppContext} ctx
 */
export function mcpSection(ctx) {
  const body = ui.Stack({ gap: 'sm', children: [
    ui.Text({ text: 'Add this to a separate analyst agent', tone: 'dim' }), ui.Cli({ text: 'zaslon ui mcp --stdio --read-only', onCopy: ctx.copy }), ui.Codeblock({ variant: 'card', text: CONFIG }),
    ui.Text({ text: 'Read-only tools it gets', tone: 'dim' }),
    ui.Bullets(['query runs SQL over the search index (same limits as the Query page)', 'explain shows the explain trace for a call', 'draft_rule returns a YAML draft as text. It cannot save, approve or release.']),
    ui.Notice({ tone: 'warn', body: 'Never available inside a guarded agent session. The command and its socket are denied by the guard there, so a guarded agent cannot read the audit through it.' }),
  ] });
  body.hidden = ctx.storage.get(KEY) !== '1';
  const sw = ui.Switch({ label: 'Analyst access (MCP)', checked: !body.hidden, onChange: async (on) => {
    if (!on) {
      ctx.storage.set(KEY, '0');
      body.hidden = true;
      return ctx.toast('Analyst access is off again', { kind: 'info' });
    }
    const ok = await ctx.guard.ask({ title: 'Turn on analyst access (MCP)', lines: ['Shows the command that exposes the read-only index to an agent you add it to.', 'It gets query, explain and draft_rule. It can write nothing.', 'It is never available inside a guarded agent session.'], loosens: 'an agent you choose can read the audit history.', cta: 'Turn on' });
    sw.set(ok);
    if (ok) ctx.storage.set(KEY, '1');
    body.hidden = !ok;
  } });
  return ui.Form([ui.FormSection({ title: 'Analyst access (MCP)', rows: [ui.FormRow({ label: 'Let a separate analyst agent query the index', hint: 'Off by default. For a second agent you run yourself, outside the guard.', control: sw.el }), body] })]);
}

