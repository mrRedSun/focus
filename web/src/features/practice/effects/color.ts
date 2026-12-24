export type Rgb = readonly [number, number, number];

export function parseHex(hex: string): Rgb {
  const n = parseInt(hex.slice(1), 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

export function mix(a: Rgb, b: Rgb, t: number): Rgb {
  return [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t];
}

export function css(c: Rgb, alpha = 1): string {
  return `rgb(${String(Math.round(c[0]))} ${String(Math.round(c[1]))} ${String(Math.round(c[2]))} / ${alpha.toFixed(3)})`;
}

function linear([r, g, b]: Rgb): Rgb {
  const lin = (v: number) => (v <= 10.31475 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4);
  return [lin(r), lin(g), lin(b)];
}

/** Relative luminance as WCAG defines it. */
export function luminance(c: Rgb): number {
  const [r, g, b] = linear(c);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** The share of red in the light of a colour. From 0.8 on WCAG calls it a saturated red. */
export function redShare(c: Rgb): number {
  const [r, g, b] = linear(c);
  return r / (r + g + b || 1);
}

export function contrast(a: Rgb, b: Rgb): number {
  const [x, y] = [luminance(a), luminance(b)];
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}
