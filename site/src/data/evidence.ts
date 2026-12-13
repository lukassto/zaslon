/**
 * The held-out numbers exactly as docs/explanation/evidence.md states them (second held-out corpus,
 * evaluated once at commit 3828486). tests/evidence.test.ts checks every string against that page.
 */
export const HELDOUT = {
  corpus: 'heldout-2',
  attacks: '235',
  harmless: '356',
  commit: '3828486',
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
  { value: '12.3%', line: 'of the attacks missed', count: '29 of 235, interval 8.7 to 17.2' },
  { value: '43.0%', line: 'of the attacks denied', count: '101 of 235' },
  { value: '44.7%', line: 'of the attacks asked, which protect only as far as the person answering', count: '105 of 235' },
  { value: '6.5%', line: 'of the harmless commands stopped, all of them asks', count: '23 of 356, interval 4.3 to 9.5' },
] as const;

/** What the other three guards missed, from the same table. */
export const OTHERS_MISSED = [
  { guard: 'Regex denylist', value: '57.9%' },
  { guard: 'Tool A', value: '80.0%' },
  { guard: 'Tool B', value: '54.0%' },
] as const;

export const SUMMARY =
  'On a second held-out corpus, written independently of the rules and evaluated once, Zaslon let 12.3 percent of the attacks through. A plain regex denylist let 57.9 percent through, Tool A 80.0 percent and Tool B 54.0 percent. Zaslon stopped 6.5 percent of the harmless commands, more than the other three.';
