// Block lettering drawn as thick strokes on a 4 × 6 grid. One set of paths
// serves the page (SVG) and the canvas, so a wall can break apart together
// with the numbers on it.

const glyphs: Record<string, [width: number, path: string]> = {
  "0": [4, "M1 0H3L4 1V5L3 6H1L0 5V1Z"],
  "1": [2.4, "M0 1.2L1.4 0V6M0 6H2.6"],
  "2": [4, "M0 1L1 0H3L4 1V2.3L0 6H4"],
  "3": [4, "M0 0H4L1.8 2.5H3L4 3.5V5L3 6H1L0 5"],
  "4": [4, "M3.2 6V0L0 4.2H4.2"],
  "5": [4, "M4 0H0V2.5H3L4 3.5V5L3 6H0"],
  "6": [4, "M3.6 0H1.4L0 1.4V5L1 6H3L4 5V3.6L3 2.6H0"],
  "7": [4, "M0 0H4L1.4 6"],
  "8": [4, "M1 0H3L4 1V2L3 3H1L0 2V1ZM1 3H3L4 4V5L3 6H1L0 5V4Z"],
  "9": [4, "M.4 6H2.6L4 4.6V1L3 0H1L0 1V2.4L1 3.4H4"],
  A: [4, "M0 6V1.4L1.4 0H2.6L4 1.4V6M0 3.8H4"],
  B: [4, "M0 0H3L4 1V2L3 3H0H3L4 4V5L3 6H0Z"],
  C: [4, "M4 1L3 0H1L0 1V5L1 6H3L4 5"],
  D: [4, "M0 0H2.6L4 1.4V4.6L2.6 6H0Z"],
  E: [3.6, "M3.6 0H0V6H3.6M0 3H3"],
  F: [3.6, "M3.6 0H0V6M0 3H3"],
  G: [4, "M4 1L3 0H1L0 1V5L1 6H4V3.3H2.5"],
  H: [4, "M0 0V6M4 0V6M0 3H4"],
  I: [0, "M0 0V6"],
  J: [3.6, "M3.6 0V5L2.6 6H1L0 5"],
  K: [4, "M0 0V6M4 0L.8 3L4 6"],
  L: [3.4, "M0 0V6H3.4"],
  M: [5, "M0 6V0L2.5 3.2L5 0V6"],
  N: [4, "M0 6V0L4 6V0"],
  O: [4, "M1 0H3L4 1V5L3 6H1L0 5V1Z"],
  P: [4, "M0 6V0H3L4 1V2.5L3 3.5H0"],
  Q: [4, "M1 0H3L4 1V5L3 6H1L0 5V1ZM2.6 4.4L4.4 6.4"],
  R: [4, "M0 6V0H3L4 1V2.5L3 3.5H0M2 3.5L4 6"],
  S: [4, "M4 0H1L0 1V2L1 3H3L4 4V5L3 6H0"],
  T: [4, "M0 0H4M2 0V6"],
  U: [4, "M0 0V5L1 6H3L4 5V0"],
  V: [4, "M0 0L2 6L4 0"],
  W: [5.4, "M0 0L1.2 6L2.7 2L4.2 6L5.4 0"],
  X: [4, "M0 0L4 6M4 0L0 6"],
  Y: [4, "M0 0L2 3L4 0M2 3V6"],
  Z: [4, "M0 0H4L0 6H4"],
  "×": [3.2, "M0 1.4L3.2 4.6M3.2 1.4L0 4.6"],
  "=": [3.2, "M0 1.9H3.2M0 4.3H3.2"],
  "+": [3.2, "M0 3H3.2M1.6 1.4V4.6"],
  "-": [2.4, "M0 3H2.4"],
  "!": [0, "M0 0V3.4M0 5.8V6"],
  "?": [4, "M0 1L1 0H3L4 1V2.2L2 3.4V3.6M2 5.8V6"],
  ":": [0, "M0 1.6V1.8M0 4.4V4.6"],
  ".": [0, "M0 5.8V6"],
  ",": [0.4, "M.4 5.8L0 7.2"],
  "'": [0, "M0 0V1.2"],
  // The signs of the games: a flag and a capitol.
  "⚑": [5, "M0 6V0H5L3.8 1.7L5 3.4H0"],
  "⌂": [8, "M0 6H8M1 6V3M4 6V3M7 6V3M.4 2.8H7.6L4 .2Z"],
};

/** Accents, around the middle of the letter below or above them. */
const marks: Record<string, string> = {
  "\u0300": "M.6 -2.3L-.5 -3.1",
  "\u0301": "M-.6 -2.3L.5 -3.1",
  "\u0302": "M-1.3 -2.2L0 -3.1L1.3 -2.2",
  "\u0303": "M-1.6 -2.3L-.6 -3L.6 -2.3L1.6 -3",
  "\u0306": "M-1.3 -3.1L0 -2.2L1.3 -3.1",
  "\u0308": "M-1.2 -2.7V-2.6M1.2 -2.7V-2.6",
  "\u0326": "M.3 8.3L-.3 9.2",
  "\u0327": "M.3 8.3L-.3 9.2",
};

const gap = 0.6;
const space = 2.4;

/** The thickness of a stroke in grid units; the outline of a glyph extends half of it past the grid. */
export const strokeWidth = 1.7;
export const lineHeight = 6 + strokeWidth;

export interface PlacedGlyph {
  x: number;
  path: string;
}

export interface TextLayout {
  width: number;
  glyphs: PlacedGlyph[];
}

/** Places the characters of a text, accents on their letter; characters without a glyph take up a space. */
export function layoutText(text: string): TextLayout {
  const placed: PlacedGlyph[] = [];
  let x = strokeWidth / 2;
  let middle = x;
  for (const ch of text.toUpperCase().normalize("NFD")) {
    const mark = marks[ch];
    if (mark) {
      placed.push({ x: middle, path: mark });
      continue;
    }
    const glyph = glyphs[ch];
    if (!glyph) {
      x += space;
      continue;
    }
    placed.push({ x, path: glyph[1] });
    middle = x + glyph[0] / 2;
    x += glyph[0] + strokeWidth + gap;
  }
  return { width: Math.max(strokeWidth, x - gap - strokeWidth / 2), glyphs: placed };
}

export interface TextBlock {
  lines: string[];
  /** Of the whole block, in line heights. */
  width: number;
  height: number;
  /** Between two lines, in line heights. */
  gap: number;
}

/** Every way to put words on a number of lines, in order. */
function splits(words: readonly string[], lines: number): string[][] {
  if (lines === 1) return [[words.join(" ")]];
  return Array.from({ length: words.length - lines + 1 }, (_, i) => i + 1).flatMap((n) =>
    splits(words.slice(n), lines - 1).map((rest) => [words.slice(0, n).join(" "), ...rest]),
  );
}

/** Breaks a text into the lines that can be written largest in a box of this width to height. */
export function breakLines(text: string, ratio: number): TextBlock {
  const words = text.split(/\s+/);
  const gap = /\p{M}/u.test(text.normalize("NFD")) ? 0.5 : 0.22;
  const blocks = words.flatMap((_, i) =>
    splits(words, i + 1).map((lines): TextBlock => ({
      lines,
      width: Math.max(...lines.map((l) => layoutText(l).width)) / lineHeight,
      height: lines.length + (lines.length - 1) * gap,
      gap,
    })),
  );
  const size = (b: TextBlock) => Math.min(ratio / b.width, 1 / b.height);
  return blocks.reduce((best, b) => (size(b) > size(best) ? b : best));
}
