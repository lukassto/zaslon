import { ui } from '../index.js';
import { t } from '../lib/i18n.js';

const REPO = 'https://github.com/lukassto/zaslon';
/** The author's site; the link opens in a new tab. */
const AUTHOR_HREF = 'https://lukasstoll.com';
/** Where the pages that this tab names live in the public repository. */
const LINKS = Object.freeze([
  { id: 'repo', href: REPO },
  { id: 'docs', href: `${REPO}/tree/main/docs` },
  { id: 'supply_chain', href: `${REPO}/blob/main/docs/explanation/supply-chain.md` },
  { id: 'security', href: `${REPO}/blob/main/SECURITY.md` },
]);
/** The checks of a release, in the order `zaslon update` runs them. The id is the key part of `settings.about.trust.<id>`; a fixed value is a name that is never translated. */
const RELEASE_CHECKS = Object.freeze([
  { id: 'signature', value: ['cosign', 'release-please.yml', 'main'].join(' · ') },
  { id: 'checksum', value: 'SHA-256' },
  { id: 'attestation', value: null },
  { id: 'rebuild', value: null },
]);
/** The ways the product reaches the outside, with the badge value that stays the same in every language. */
const NETWORK_ROWS = Object.freeze([
  { id: 'hook', value: null, proof: true },
  { id: 'dashboard', value: ['127.0.0.1', '47600-47699'].join(':'), proof: true },
  { id: 'update', value: 'github.com', proof: false },
  { id: 'telemetry', value: null, proof: true },
]);
/** The page that shows how each network claim is enforced and tested. */
const NETWORK_PROOF = `${REPO}/blob/main/docs/explanation/architecture.md#the-network-precisely`;

/**
 * @param {string} label
 * @param {string} text
 * @param {string} [hint]
 * @returns {HTMLElement} A row with a quiet mono badge.
 */
const badgeRow = (label, text, hint) => ui.FormRow({ label, hint, control: ui.Tag(text, { mono: true }) });

/**
 * A claim with the page that shows how it is checked, next to its badge.
 * @param {string} label @param {string} text @param {string} hint
 */
const provedRow = (label, text, hint) => ui.FormRow({ label, hint, control: ui.Stack({ dir: 'row', gap: 'sm', align: 'center', children: [ui.Tag(text, { mono: true }), ui.Link({ label: t('settings.about.network.proof'), href: NETWORK_PROOF, external: true })] }) });

/** @returns {HTMLElement} The lockup, centred, with what the product is, its motto and who made it under it. */
function hero() {
  return ui.Stack({ gap: 'sm', align: 'middle', children: [
    ui.Logo({ size: 'lockup' }),
    ui.Text({ text: t('settings.about.hero.desc'), tone: 'dim', as: 'p' }),
    ui.Text({ text: t('settings.about.hero.motto'), tone: 'dim', as: 'p' }),
    ui.Stack({ dir: 'row', gap: 'xs', children: [ui.Text({ text: t('settings.about.made_by'), tone: 'dim' }), ui.Link({ label: t('settings.about.author'), href: AUTHOR_HREF, external: true, variant: 'quiet' })] }),
  ] });
}

/** @returns {HTMLElement} The version, how to update, and who made it. */
function product(/** @type {import('../app/context.js').AppContext} */ ctx, /** @type {any} */ about) {
  const rows = [
    ui.FormRow({ label: t('settings.about.version.label'), hint: t('settings.about.version.hint'), control: ui.Tag(t('settings.about.hero.name', { version: about.version }), { mono: true }) }),
    ui.FormRow({ label: t('settings.about.update.label'), hint: t('settings.about.update.hint'), control: ui.Cli({ text: 'zaslon update', onCopy: ctx.copy }) }),
  ];
  return ui.FormSection({ title: t('settings.about.hero.title'), rows });
}

/** @returns {HTMLElement} Every way the product talks to the outside. */
function network() {
  const rows = NETWORK_ROWS.map((r) => (r.proof ? provedRow : badgeRow)(t(`settings.about.network.${r.id}.label`), r.value ?? t(`settings.about.network.${r.id}.value`), t(`settings.about.network.${r.id}.hint`)));
  return ui.FormSection({ title: t('settings.about.network.title'), rows });
}

/** @returns {HTMLElement[]} How releases are checked, how the audit log is protected and where the files are. */
function trust(/** @type {any} */ about) {
  const checks = RELEASE_CHECKS.map((c) => badgeRow(t(`settings.about.trust.${c.id}.label`), c.value ?? t(`settings.about.trust.${c.id}.value`), t(`settings.about.trust.${c.id}.hint`)));
  const audit = ui.FormRow({ label: t('settings.about.trust.audit.label'), hint: t('settings.about.trust.audit.hint'), control: ui.Link({ label: t('settings.about.trust.audit.link'), href: '#/health' }) });
  const files = [['state', about.state_dir], ['audit', about.audit_file], ['config', about.config_dir], ['policy', about.policy_file]].map(([id, path]) => badgeRow(t(`settings.about.files.${id}`), path));
  files.push(ui.FormRow({ label: t('settings.about.format.label'), control: ui.FormStatic(t('settings.about.format.value', { n: 1 })) }));
  return [
    ui.FormSection({ title: t('settings.about.trust.title'), rows: [...checks, audit] }),
    ui.FormSection({ title: t('settings.about.files.title'), rows: files }),
  ];
}

/** @returns {HTMLElement} The licence, the notices and the places to read more. */
function credits(/** @type {import('../app/context.js').AppContext} */ ctx) {
  const links = LINKS.map((l) => ui.FormRow({ label: t(`settings.about.links.${l.id}`), control: ui.Link({ label: t('common.open'), href: l.href, external: true }) }));
  return ui.FormSection({ title: t('settings.about.credits.title'), rows: [
    badgeRow(t('settings.about.credits.license_label'), 'MIT', t('settings.about.credits.license')),
    ui.FormRow({ label: t('settings.about.credits.notices.label'), hint: t('settings.about.credits.notices.hint'), control: ui.Cli({ text: 'zaslon licenses', onCopy: ctx.copy }) }),
    ...links,
  ] });
}

/**
 * The About page: the lockup with who made it, then the version, the network, what the product trusts, and where to read
 * more. Hairline sections, no cards.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {any} about The `about` member of the settings document.
 * @returns {HTMLElement}
 */
export function aboutTab(ctx, about) {
  return ui.Stack({ gap: 'xl', children: [hero(), ui.Form([product(ctx, about), network(), ...trust(about), credits(ctx)])] });
}
