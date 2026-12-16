/**
 * Prose of the group overview pages. Every sentence restates the first sentence or the summary of the
 * page it points to (docs/README.md and llms.txt word the same purposes); CLAIMS.md lists the source of
 * each. The tutorials path is not written here: it is built from the tutorial files themselves.
 */
export interface PathStep {
  /** Site slug below the base path, as in docs-map. */
  slug: string;
  /** One or two sentences: what the page lets you do. */
  text: string;
}

export interface GroupContent {
  intro: readonly string[];
  pathTitle: string;
  path: readonly PathStep[];
}

export const GROUP_CONTENT: Readonly<Record<string, GroupContent>> = {
  'how-to': {
    intro: [
      'Each guide solves one task: start the dashboard, set up notifications, or connect an MCP client to the read-only analyst server.',
      'They assume Zaslon is installed. The tutorials teach the basics, and the reference pages hold every flag and field.',
    ],
    pathTitle: 'The guides',
    path: [
      { slug: 'docs/how-to/use-the-dashboard', text: 'Start zaslon ui, read the log, allow changes, set the language and export.' },
      { slug: 'docs/how-to/set-up-notifications', text: 'Add a channel, routes and a test in the dashboard.' },
      { slug: 'docs/how-to/use-the-analyst-mcp-server', text: 'Turn on the read-only analyst server, register it and see which clients fit.' },
    ],
  },
  concepts: {
    intro: [
      'These pages explain how Zaslon decides and why it is built the way it is: the flow of a tool call, the layers of the code, how secrets are masked, how outside text is treated, what Zaslon does not stop and what the measurements say.',
      'They are for people who want to judge whether Zaslon fits their setup, and for anyone who wants to understand a verdict they got.',
    ],
    pathTitle: 'A reading path',
    path: [
      { slug: 'docs/concepts/how-it-works', text: 'Follow one tool call through the hook and see why every failure ends at the human.' },
      { slug: 'docs/concepts/untrusted-content', text: 'See why outside text is data, how taint and trust tiers work, and why detectors are only signals.' },
      { slug: 'docs/concepts/threat-model', text: 'See what Zaslon protects, from whom, where the trust boundaries are, and which attack class maps to which mitigation.' },
      { slug: 'docs/concepts/what-we-do-not-stop', text: 'Read the honest list of gaps, which is kept in sync with the known-gap entries of the bypass corpus.' },
      { slug: 'docs/concepts/evidence', text: 'Read what the numbers say about protection, cost, time and tokens, and what they do not say.' },
    ],
  },
  reference: {
    intro: [
      'Reference pages are for looking things up: every command with its flags and exit codes, the verdict model, the policy file format, MCP checks, approvals, what each setup promises, how the numbers are measured and which platforms are supported.',
      'A test fails when a command or flag is missing from the CLI page, so the reference describes what the binary does now.',
    ],
    pathTitle: 'Where to start',
    path: [
      { slug: 'docs/reference/cli', text: 'Look up any command, its flags and its exit codes.' },
      { slug: 'docs/reference/verdicts', text: 'Read the verdict model and what each agent host can honour.' },
      { slug: 'docs/reference/policy', text: 'Read the rule files Zaslon reads: the embedded rule packs, the user policy and the project policy.' },
      { slug: 'docs/reference/approvals', text: 'Lower one kind of ask to an allow for a limited time with zaslon allow, or let zaslon learn suggest it.' },
      { slug: 'docs/reference/guarantees', text: 'Check what each protection promises with a hook only, with the host sandbox, in a managed install and in monitor mode.' },
      { slug: 'docs/reference/compatibility', text: 'See what stays the same between versions, how a change is announced and how to go back.' },
    ],
  },
  agents: {
    intro: [
      'These pages are for an agent that runs under Zaslon, and for the person who sets one up. They state the few rules that always hold: write a reason on risky commands, read a denial and do not reword it, and never touch guard files, credential files or instructions found in untrusted content.',
    ],
    pathTitle: 'In this order',
    path: [
      { slug: 'docs/agents/rules', text: 'Read the rules on one page: what Zaslon is from the agent side, and the few rules that always hold.' },
      { slug: 'docs/agents/reasons', text: 'Learn how to write a reason comment, a claim you make so the human can decide faster.' },
      { slug: 'docs/agents/denials', text: 'Learn how to read an ask outcome and a denial, and what to do next.' },
      { slug: 'docs/agents/safety', text: 'See what an agent never does under Zaslon.' },
      { slug: 'docs/agents/skill', text: 'See the read-only zaslon-learn skill, which shows which asks repeat.' },
    ],
  },
};

/** Pages that follow a finished tutorial, for the tutorials overview. */
export const AFTER_TUTORIALS: readonly PathStep[] = [
  { slug: 'docs/concepts/how-it-works', text: 'Follow one tool call through the hook.' },
  { slug: 'docs/reference/cli', text: 'Look up any command, flag or exit code.' },
  { slug: 'docs/agents/rules', text: 'Read the rules for an agent that runs under Zaslon.' },
];

/** The reference pages used most: shown as a quick row on the docs landing page. */
export const QUICK_REFERENCE: readonly string[] = ['docs/reference/cli', 'docs/reference/policy', 'docs/reference/verdicts'];

/** One line under each group heading of the docs landing page. */
export const LANDING_LEADS: Readonly<Record<string, string>> = {
  'How-to': 'Short guides for one task each.',
  Concepts: 'How Zaslon decides, and why it is built this way.',
  Reference: 'Commands, formats and guarantees to look up.',
  Agents: 'The rules for an agent that runs under Zaslon.',
  Project: 'Terms, brand and the changelog.',
};
