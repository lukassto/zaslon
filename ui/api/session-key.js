/** Name of the fragment member that carries the session key from the ticket exchange (see internal/uiserver/launch.go). */
export const KEY_FRAGMENT = 'zk';
/** Where the page keeps the key. sessionStorage is per origin, and an origin includes the port, so another local web app cannot read it. */
export const KEY_STORAGE = 'zaslon-session-key';

/**
 * Takes the session key out of the address and keeps it for the tab. The server puts the key in the fragment of
 * the redirect after the ticket exchange: a fragment is never sent to a server, so unlike the cookie the key
 * does not travel to other local ports. The fragment is removed at once, so it stays out of the address bar.
 * @param {{ hash: string, store: Pick<Storage, 'getItem' | 'setItem'>, clear: () => void }} env
 * @returns {string} The key, or an empty string when the tab has none (open the link from the terminal again).
 */
export function takeSessionKey({ hash, store, clear }) {
  const m = new RegExp(`^#${KEY_FRAGMENT}=([0-9a-f]+)$`).exec(hash);
  if (m) {
    try {
      store.setItem(KEY_STORAGE, m[1]);
    } catch {
      // A store that refuses writes: the key lives for this page load only.
    }
    clear();
    return m[1];
  }
  try {
    return store.getItem(KEY_STORAGE) ?? '';
  } catch {
    return '';
  }
}
