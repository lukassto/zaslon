/**
 * Roving focus for a row of choices: arrows wrap, Home and End jump.
 * @param {string} key
 * @param {number} index Current position.
 * @param {number} count
 * @returns {number | null} The new position, or null when the key does not move.
 */
export function roveIndex(key, index, count) {
  if (key === 'ArrowRight') return (index + 1) % count;
  if (key === 'ArrowLeft') return (index - 1 + count) % count;
  if (key === 'Home') return 0;
  if (key === 'End') return count - 1;
  return null;
}

/**
 * @param {string} key
 * @param {number} count
 * @returns {number | null} Zero based position for the digit keys 1 to 9, or null when it is not a digit or out of range.
 */
export function digitIndex(key, count) {
  if (!/^[1-9]$/.test(key)) return null;
  const at = Number(key) - 1;
  return at < count ? at : null;
}
