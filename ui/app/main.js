/**
 * Entry of the dashboard. The server puts the CSRF token of the session into the
 * meta tag of index.html. Pages mount here and call the API under /api/v1/ with
 * `X-Zaslon-CSRF` on every write, see docs/reference/dashboard-api.md.
 */
export const csrfToken = () => document.querySelector('meta[name="zaslon-csrf"]')?.getAttribute('content') ?? '';
