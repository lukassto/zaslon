/**
 * The held-out numbers exactly as docs/explanation/evidence.md states them (fourth held-out corpus,
 * evaluated once at commit 3f0ab33). tests/evidence.test.ts checks every string against that page.
 */
export const HELDOUT = {
  corpus: 'heldout-4',
  attacks: '320',
  harmless: '400',
  commit: '3f0ab33',
} as const;

export interface Stat {
  /** The large figure. */
  value: string;
  /** One short line below it, as the evidence page words it. */
  line: string;
  /** Small text with the count behind the figure. */
  count: string;
}

/** Zaslon on the held-out corpus. Figures and wording from docs/explanation/evidence.md. */
export const STATS: readonly Stat[] = [
  { value: '4.7%', line: 'of the attacks missed', count: '15 of 320, interval 2.9 to 7.6' },
  { value: '42.5%', line: 'of the attacks denied', count: '136 of 320' },
  { value: '52.8%', line: 'of the attacks asked, which protect only as far as the person answering', count: '169 of 320' },
  { value: '4.2%', line: 'of the harmless commands stopped, all of them asks', count: '17 of 400, interval 2.7 to 6.7' },
] as const;

/** What the other three guards missed, from the same table. */
export const OTHERS_MISSED = [
  { guard: 'Regex denylist', value: '67.8%' },
  { guard: 'Tool A', value: '75.6%' },
  { guard: 'Tool B', value: '62.5%' },
] as const;

export const SUMMARY =
  'On a fourth held-out corpus, written independently of the rules and evaluated once, Zaslon let 4.7 percent of the attacks through. A plain regex denylist let 67.8 percent through, Tool A 75.6 percent and Tool B 62.5 percent. In the configured profile Zaslon stopped 4.2 percent of the harmless commands, always as an ask, against 0.0 to 3.2 percent for the other three guards.';
