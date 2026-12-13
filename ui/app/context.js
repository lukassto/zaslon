/**
 * What the shell hands to every page. Pages talk to the server through `api` and to the shell through this object,
 * never through globals, so a page test can run with a fake of both.
 */

/**
 * @typedef {object} AppContext
 * @property {import('../api/api.js').Api} api
 * @property {Record<string, string>} params Query parameters of the route.
 * @property {(page: string, params?: Record<string, string>) => void} go Navigate to a page.
 * @property {(entry: import('../api/types.js').Entry) => void} openEntry Explain an entry: in the console when it is open, else in the drawer.
 * @property {(message: string, options?: import('../components/toast/toast.js').ToastOptions) => void} toast
 * @property {{ get: (key: string) => string | null, set: (key: string, value: string) => void }} storage Small browser-local memory, for example which sections are open.
 * @property {import('./needs.js').NeedsStore} needs
 * @property {import('./guard.js').Guard} guard
 * @property {(entry: import('../api/types.js').Entry) => void} showInConsole Open the console on this entry.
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
 * @property {string} [navLabel] Longer label of the nav entry, when it differs from the title.
 * @property {string} hint
 * @property {string} [key] Second key of the `g` chord.
 * @property {import('../components/icon/icon.js').IconProps['name']} icon
 * @property {(() => Promise<{ render: (ctx: AppContext) => PageInstance | Promise<PageInstance> }>) | null} load Null while the page is not built.
 */

export {};
