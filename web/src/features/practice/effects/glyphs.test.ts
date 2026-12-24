import { layoutText } from "./glyphs";

describe("layoutText", () => {
  it("has a glyph for everything the game writes", () => {
    const all = "0123456789×=+-!?:.ABCDEFGHIJKLMNOPQRSTUVWXYZ";
    expect(layoutText(all).glyphs).toHaveLength(all.length);
  });

  it("places characters left to right and leaves a space for unknown ones", () => {
    const { glyphs, width } = layoutText("7 × 8");
    expect(glyphs).toHaveLength(3);
    expect(glyphs.map((g) => g.x)).toEqual([...glyphs.map((g) => g.x)].sort((a, b) => a - b));
    expect(width).toBeGreaterThan(glyphs[2]?.x ?? 0);
  });
});
