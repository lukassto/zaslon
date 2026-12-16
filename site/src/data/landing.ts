import { SITE } from '../config/site.ts';

/** Text of the landing page. Every claim is listed with its source in site/CLAIMS.md. */
export const LANDING = {
  headline: ['Ask before your agent', 'does anything irreversible.'],
  lead: 'Zaslon is a guard for AI coding agents, written in Go. It runs as a hook on every tool call and asks you first when it matters: secret reads, destructive git, database and cloud commands, curl | sh, edits to its own configuration.',
  primaryAction: { label: 'Read the docs', path: '/docs/' },
  secondaryAction: { label: 'How it works', path: '/docs/concepts/how-it-works/' },
} as const;

/** The four install lines of README.md "Install", exactly. One block, never a one-liner into a shell. */
export const INSTALL_LINES = [
  'curl -fsSLO https://github.com/lukassto/zaslon/releases/latest/download/install.sh',
  'gh attestation verify install.sh --repo lukassto/zaslon',
  'less install.sh',
  'sh install.sh',
] as const;

export const INSTALL_NOTE =
  'The script verifies the cosign signature of checksums.txt, the SHA-256 of the archive and, when gh is installed and logged in, the GitHub attestation of the archive. It installs one file, ~/.local/bin/zaslon, and changes nothing else.';

export const SETUP_LINES = [
  { command: 'zaslon init', note: 'shows the change to your Claude Code settings, asks, keeps a backup' },
  { command: 'zaslon doctor', note: 'checks that the hook is registered and fails safe' },
  { command: 'zaslon try', note: 'shows what it stops and what it lets through, runs nothing' },
] as const;

export const LINKS = {
  otherWays: `${SITE.repoBlobUrl}/README.md#install`,
  verifying: `${SITE.repoBlobUrl}/SECURITY.md#verifying-a-release`,
  evidence: '/docs/concepts/evidence/',
  howItWorks: '/docs/concepts/how-it-works/',
  architecture: '/docs/concepts/architecture/',
  untrusted: '/docs/concepts/untrusted-content/',
  comparison: '/docs/concepts/comparison/',
  whatWeDoNotStop: '/docs/concepts/what-we-do-not-stop/',
  gettingStarted: '/docs/tutorials/getting-started/',
  agents: '/docs/agents/rules/',
  dashboard: '/docs/how-to/use-the-dashboard/',
} as const;

export const FACTS = [
  { value: 'Deterministic', label: 'The same call always gets the same verdict' },
  { value: 'Local', label: 'It runs on your machine' },
  { value: 'No model calls', label: 'No model decides anything' },
  { value: 'Ask on error', label: 'If anything goes wrong on the way, the answer is ask' },
] as const;

/** README "Why not a sandbox or a deny-list alone?" */
export const COMPARED = [
  { title: 'A sandbox limits what a process can reach, not whether you meant it.', text: 'It cannot ask before a DROP TABLE against a database the agent may reach. Zaslon is meant to sit on top of a sandbox.' },
  { title: 'A deny-list only knows the commands someone thought of.', text: 'Zaslon parses shell into a syntax tree and asks on anything dynamic or unparseable.' },
  { title: 'Detecting prompt injection is a losing game.', text: 'Zaslon aims for architecture over detection: once untrusted content is in the session, the bar for secret reads, network egress and config edits goes up.' },
] as const;
