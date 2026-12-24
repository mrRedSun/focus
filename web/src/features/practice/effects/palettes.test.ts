import type { SceneLevel } from "../game/run";
import { contrast, luminance, parseHex, redShare } from "./color";
import { gameColors, outsidePalette, tunnelPalette, type Palette, type Theme } from "./palettes";

const all = (["light", "dark"] as Theme[]).flatMap((theme): [string, Palette][] => [
  ...([0, 1, 2, 3, 4] as SceneLevel[]).map((l): [string, Palette] => [`${theme} level ${String(l)}`, tunnelPalette(theme, l)]),
  [`${theme} outside`, outsidePalette(theme)],
]);

describe.each(all)("%s", (_, p) => {
  it("keeps text readable", () => {
    for (const tone of p.tunnel) expect(contrast(parseHex(p.text), parseHex(tone))).toBeGreaterThan(4.5);
    expect(contrast(parseHex(p.ink), parseHex(p.wall))).toBeGreaterThan(7);
    expect(contrast(parseHex(p.accent), parseHex(p.wall))).toBeGreaterThan(4.5);
  });

  it("does not flicker when the tunnel tones pass by", () => {
    // WCAG counts a flash from a change of 10% in relative luminance.
    const [a, b] = p.tunnel.map((t) => luminance(parseHex(t))) as [number, number];
    expect(Math.abs(a - b)).toBeLessThan(0.1);
    for (const tone of p.tunnel) expect(redShare(parseHex(tone))).toBeLessThan(0.8);
  });
});

it("keeps the ink readable on the wall of every game", () => {
  for (const color of Object.values(gameColors)) expect(contrast(parseHex(tunnelPalette("light", 0).ink), parseHex(color))).toBeGreaterThan(7);
});
