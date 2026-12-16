/** Themes the gallery shows: the ones the token build declares. */
export async function readManifestThemes() {
  const res = await fetch(new URL('../tokens.manifest.json', import.meta.url));
  const manifest = await res.json();
  return /** @type {string[]} */ (manifest.themes);
}
