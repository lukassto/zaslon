const TOAST_MS = 2200;
let timer: number | undefined;

/**
 * Shows a short message in the page's single polite status region (rendered by the header).
 * Works from Astro scripts and from React islands alike.
 */
export function notify(message: string): void {
  const region = document.getElementById('toast-region');
  if (!region) return;
  window.clearTimeout(timer);
  // A fresh node makes screen readers announce a repeated message again.
  const toast = document.createElement('p');
  toast.className = 'toast';
  toast.textContent = message;
  region.replaceChildren(toast);
  timer = window.setTimeout(() => {
    region.replaceChildren();
  }, TOAST_MS);
}

/** Copies text and reports the outcome. Returns whether it worked. */
export async function copyText(text: string, what: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    notify(`${what} copied`);
    return true;
  } catch {
    notify('Copy failed. Select the text and copy it manually.');
    return false;
  }
}
