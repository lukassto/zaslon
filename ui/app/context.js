/**
 * What the shell hands to every page. Pages talk to the server through `api` and to the shell through this object,
 * never through globals, so a page test can run with a fake of both.
 */

/**
 * @typedef {object} AppContext
 * @property {import('../api/api.js').Api} api
 * @property {import('../api/admin.js').AdminApi} admin The admin pages' routes: approvals, learn, rules, query, health, settings.
 * @property {ReturnType<typeof import('../lib/theme.js').createTheme>} theme The live theme the Settings page edits.
 * @property {(path: string) => Promise<any>} loadJson Static JSON shipped with the front end (theme presets).
 * @property {(text: string) => void} copy
 * @property {(filename: string, text: string, mime: string) => void} download Hands a text file to the browser as a download; nothing is written to server state.
 * @property {() => void} onWrite Told after a successful write so the shell can refresh its counters.
 * @property {Record<string, string>} params Query parameters of the route.
 * @property {(page: string, params?: Record<string, string>) => void} go Navigate to a page.
 * @property {(entry: import('../api/types.js').Entry) => void} openEntry Explain an entry: in the console when it is open, else in the drawer.
 * @property {(message: string, options?: import('../components/toast/toast.js').ToastOptions) => void} toast
 * @property {{ get: (key: string) => string | null, set: (key: string, value: string) => void }} storage Small browser-local memory, for example which sections are open.
 * @property {import('./needs.js').NeedsStore} needs
 * @property {import('./guard.js').Guard} guard The write guard: `ask` for a write with a confirmation, `quick` for one that can be undone.
 * @property {(entry: import('../api/types.js').Entry) => void} showInConsole Open the console on this entry.
 * @property {(header: import('../components/pageheader/pageheader.js').PageHeaderProps | null) => void} setHeader Replaces the page header with one that carries the page's action; `null` puts the plain title back. A page that changes its action while it is open (a tab) calls it again.
 * @property {(setting: string) => Promise<void>} setLanguage Applies a saved language setting without a reload.
 */

/**
 * @typedef {object} PageInstance
 * @property {Node} el
 * @property {() => void} [destroy]
 * @property {() => void} [focusSearch] Called by the `/` key.
 * @property {(key: string) => boolean} [handleKey] Page letters such as the Needs-you stack; true when the key was used.
 * @property {() => import('../api/types.js').Entry | null} [consoleSubject] The entry the `c` key opens in the console.
 */

/**
 * @typedef {object} PageDef
 * @property {string} id Route id, the `#/<id>` part.
 * @property {string} title
 * @property {string} hint
 * @property {string} [key] Second key of the `g` chord.
 * @property {'work' | 'policy' | 'explore' | 'foot'} group The sidebar group; `foot` pins the page under the groups.
 * @property {readonly (readonly [string, string])[]} hints Keys of the page for the status bar: the key and the name of its text under `hint.<name>`.
 * @property {import('../components/icon/icon.js').IconProps['name']} icon
 * @property {(() => Promise<{ render: (ctx: AppContext) => PageInstance | Promise<PageInstance> }>) | null} load Null while the page is not built.
 */

export {};
