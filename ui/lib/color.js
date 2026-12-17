const CHANNEL_MAX = 255;
const LINEAR_KNEE = 0.03928;

/** @param {string} hex `#rrggbb` with an optional alpha pair. @returns {[number, number, number]} */
function rgb(hex) {
  const n = parseInt(hex.slice(1, 7), 16);
  return [(n >> 16) & CHANNEL_MAX, (n >> 8) & CHANNEL_MAX, n & CHANNEL_MAX];
}

/** @param {string} hex @returns {number} Relative luminance. */
function luminance(hex) {
  const [r, g, b] = rgb(hex).map((c) => {
    const v = c / CHANNEL_MAX;
    return v <= LINEAR_KNEE ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** @param {string} a @param {string} b @returns {number} Contrast ratio, 1 to 21. */
export function contrast(a, b) {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

/**
 * The readable ink for text on a colour.
 * @param {string} hex
 * @param {readonly [string, string]} inks Dark and light ink.
 * @returns {string}
 */
export const inkFor = (hex, inks) => (contrast(hex, inks[0]) >= contrast(hex, inks[1]) ? inks[0] : inks[1]);
