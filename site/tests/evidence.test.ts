import { readFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { HELDOUT, OTHERS_MISSED, STATS, SUMMARY } from '../src/data/evidence.ts';
import { COMPARED, INSTALL_LINES, SETUP_LINES } from '../src/data/landing.ts';

const root = resolve(import.meta.dirname, '..', '..');
const evidence = readFileSync(join(root, 'docs', 'explanation', 'evidence.md'), 'utf8');
const readme = readFileSync(join(root, 'README.md'), 'utf8');

describe('landing numbers', () => {
  it('shows only figures that the evidence page states', () => {
    for (const stat of STATS) {
      expect(evidence, stat.value).toContain(stat.value);
    }
    for (const other of OTHERS_MISSED) expect(evidence, other.guard).toContain(`${other.value.replace('%', '')} percent`);
  });
  it('has the Zaslon row of the held-out table: 136 denied, 169 asked, 15 missed, 17 of 400 stopped', () => {
    expect(evidence).toContain('| Zaslon (configured) | 136, 42.5% | 169, 52.8% | 15, 4.7% [2.9, 7.6] | 17 of 400, 4.2% [2.7, 6.7] |');
  });
  it('states the corpus facts as the evidence page does', () => {
    expect(evidence).toContain(`The corpus has ${HELDOUT.attacks} attacks and ${HELDOUT.harmless} harmless commands`);
    expect(evidence).toContain(`\`${HELDOUT.commit}\``);
  });
  it('quotes the summary word for word', () => {
    expect(evidence).toContain(SUMMARY);
  });
  it('links to a heading that exists on the evidence page', () => {
    expect(evidence).toContain('### What these numbers do not show');
  });
});

describe('landing install and README claims', () => {
  it('shows exactly the four install lines of the README, in order', () => {
    const block = INSTALL_LINES.join('\n');
    expect(readme).toContain(block);
  });
  it('offers no pipe into a shell', () => {
    for (const line of INSTALL_LINES) expect(line).not.toMatch(/\|\s*(?:ba|z)?sh\b/);
  });
  it('lists the setup commands of the README', () => {
    for (const step of SETUP_LINES) expect(readme).toContain(step.command);
  });
  it('quotes the comparison bullets of the README', () => {
    for (const item of COMPARED) expect(readme).toContain(item.title);
  });
});
