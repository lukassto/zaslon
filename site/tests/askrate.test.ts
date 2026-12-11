import { readFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { BAND, DEN, HOST, ZAS, plotX, toPlot } from '../src/data/askrate.ts';

const root = resolve(import.meta.dirname, '..', '..');
const svg = readFileSync(join(root, 'assets', 'why-ask-rate-light.svg'), 'utf8');
const lists = new Set([...svg.matchAll(/points="([^"]+)"/g)].map((m) => m[1]));

describe('ask-rate chart data', () => {
  it('draws exactly the curves of the redesigned assets/why-ask-rate-light.svg', () => {
    for (const points of [DEN, HOST, ZAS]) expect(lists.has(toPlot(points)), points).toBe(true);
  });
  it('draws exactly the 95 percent bands of assets/why-ask-rate-light.svg', () => {
    for (const [upper, lower] of Object.values(BAND)) {
      // One polygon per band: the upper edge, then the lower edge.
      expect(lists.has(`${toPlot(upper)} ${toPlot(lower)}`)).toBe(true);
    }
  });
  it('stretches the plot from 850 to 1000 units without changing the heights', () => {
    expect(plotX(100)).toBe(120);
    expect(plotX(950)).toBeCloseTo(1120, 5);
    expect(toPlot('100,200 950,300')).toBe('120.0,200.0 1120.0,300.0');
  });
  it('states the numbers of the source', () => {
    const text = readFileSync(join(import.meta.dirname, '..', 'src', 'components', 'landing', 'AskRateChart.astro'), 'utf8');
    for (const s of ['No guard: 10.2', '11 prompts: 6.1', '23 prompts: 7.7', '51 prompts: 8.6', 'all three end at 8.4']) expect(text).toContain(s);
    for (const s of ['10.2', '6.1', '7.7', '8.6', '8.4']) expect(svg).toContain(s);
  });
});
