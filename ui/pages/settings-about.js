import { ui } from '../index.js';
import { t } from '../lib/i18n.js';

const REPO = 'https://github.com/lukassto/zaslon';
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

/** @returns {HTMLElement} The card with the mark, the version, what the product is and its motto. */
function hero(/** @type {string} */ version) {
  const text = ui.Stack({ gap: 'xs', align: 'start', children: [
    ui.Text({ text: t('settings.about.hero.name', { version }), as: 'h3' }),
    ui.Text({ text: t('settings.about.hero.desc'), tone: 'dim', as: 'p' }),
    ui.Text({ text: t('settings.about.hero.motto'), tone: 'accent', as: 'p' }),
  ] });
  return ui.Card({ title: t('settings.about.hero.title'), body: ui.Stack({ dir: 'row', gap: 'lg', children: [ui.Logo({ size: 'lg' }), text] }) });
}

/** @returns {HTMLElement} Every way the product talks to the outside. */
function network(/** @type {import('../app/context.js').AppContext} */ ctx) {
  const rows = NETWORK_ROWS.map((r) => (r.proof ? provedRow : badgeRow)(t(`settings.about.network.${r.id}.label`), r.value ?? t(`settings.about.network.${r.id}.value`), t(`settings.about.network.${r.id}.hint`)));
  rows.push(ui.FormRow({ label: t('settings.about.update.label'), hint: t('settings.about.update.hint'), control: ui.Cli({ text: 'zaslon update', onCopy: ctx.copy }) }));
  return ui.Card({ title: t('settings.about.network.title'), body: ui.Form([ui.FormSection({ title: t('settings.about.network.section'), rows })]) });
}

/** @returns {HTMLElement} How releases are checked, how the audit log is protected and where the files are. */
function trust(/** @type {any} */ about) {
  const checks = RELEASE_CHECKS.map((c) => badgeRow(t(`settings.about.trust.${c.id}.label`), c.value ?? t(`settings.about.trust.${c.id}.value`), t(`settings.about.trust.${c.id}.hint`)));
  const audit = ui.FormRow({ label: t('settings.about.trust.audit.label'), hint: t('settings.about.trust.audit.hint'), control: ui.Link({ label: t('settings.about.trust.audit.link'), href: '#/health' }) });
  const files = [['state', about.state_dir], ['audit', about.audit_file], ['config', about.config_dir], ['policy', about.policy_file]].map(([id, path]) => badgeRow(t(`settings.about.files.${id}`), path));
  files.push(ui.FormRow({ label: t('settings.about.format.label'), control: ui.FormStatic(t('settings.about.format.value', { n: 1 })) }));
  return ui.Card({ title: t('settings.about.trust.title'), body: ui.Form([
    ui.FormSection({ title: t('settings.about.trust.downloads'), rows: checks }),
    ui.FormSection({ title: t('settings.about.trust.audit.section'), rows: [audit] }),
    ui.FormSection({ title: t('settings.about.files.title'), rows: files }),
  ]) });
}

/** @returns {HTMLElement} The licence, the notices and the places to read more. */
function credits(/** @type {import('../app/context.js').AppContext} */ ctx) {
  const links = LINKS.map((l) => ui.FormRow({ label: t(`settings.about.links.${l.id}`), control: ui.Link({ label: t('common.open'), href: l.href, external: true }) }));
  return ui.Card({ title: t('settings.about.credits.title'), body: ui.Form([
    ui.FormSection({ title: t('settings.about.credits.license'), rows: [
      badgeRow(t('settings.about.credits.license_label'), 'MIT'),
      ui.FormRow({ label: t('settings.about.credits.notices.label'), hint: t('settings.about.credits.notices.hint'), control: ui.Cli({ text: 'zaslon licenses', onCopy: ctx.copy }) }),
    ] }),
    ui.FormSection({ title: t('settings.about.links.title'), rows: links }),
  ]) });
}

/**
 * The About tab: what the product is, who it talks to, what it trusts, and where to read more.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {any} about The `about` member of the settings document.
 * @returns {HTMLElement}
 */
export function aboutTab(ctx, about) {
  return ui.Stack({ gap: 'lg', children: [hero(about.version), network(ctx), trust(about), credits(ctx)] });
}
