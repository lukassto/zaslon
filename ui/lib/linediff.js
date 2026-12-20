/** A line diff for the policy file: what the draft adds and removes against the saved text. */

/** Unchanged lines kept around a change, so a hunk reads in place. */
const CONTEXT = 1;
/** Above this many lines the table of the longest common subsequence gets large; the file is then shown as replaced. */
const MAX_LINES = 1500;

/** @typedef {[' ' | '+' | '-', string]} Line */

/**
 * @param {string[]} a
 * @param {string[]} b
 * @returns {number[][]} `table[i][j]` is the length of the longest common run of `a` from i and `b` from j.
 */
function commonTable(a, b) {
  const table = Array.from({ length: a.length + 1 }, () => new Array(b.length + 1).fill(0));
  for (let i = a.length - 1; i >= 0; i--) for (let j = b.length - 1; j >= 0; j--) table[i][j] = a[i] === b[j] ? table[i + 1][j + 1] + 1 : Math.max(table[i + 1][j], table[i][j + 1]);
  return table;
}

/**
 * Whether the next step drops a line of the old text. On a tie it drops first, so a changed line reads as a removal
 * followed by its replacement.
 * @param {number[][]} table
 * @param {number} i
 * @param {number} j
 */
function removes(table, i, j) {
  if (j === table[0].length - 1) return true;
  return i < table.length - 1 && table[i + 1][j] >= table[i][j + 1];
}

/**
 * @param {string[]} a
 * @param {string[]} b
 * @returns {Line[]}
 */
function walk(a, b) {
  const table = commonTable(a, b);
  /** @type {Line[]} */
  const out = [];
  let i = 0;
  let j = 0;
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) out.push([' ', a[i++]]), j++;
    else if (removes(table, i, j)) out.push(['-', a[i++]]);
    else out.push(['+', b[j++]]);
  }
  return out;
}

/**
 * @param {string} before The saved text.
 * @param {string} after The draft text.
 * @returns {Line[]} Every line with its mark, in order.
 */
function marked(before, after) {
  const a = before.split('\n');
  const b = after.split('\n');
  if (a.length > MAX_LINES || b.length > MAX_LINES) return [...a.map((l) => /** @type {Line} */ (['-', l])), ...b.map((l) => /** @type {Line} */ (['+', l]))];
  return walk(a, b);
}

/**
 * The changed lines with a little context. An unchanged file gives an empty list.
 * @param {string} before
 * @param {string} after
 * @returns {Line[]}
 */
export function lineDiff(before, after) {
  const all = marked(before, after);
  return all.filter((_, i) => all.slice(Math.max(0, i - CONTEXT), i + CONTEXT + 1).some(([m]) => m !== ' '));
}
