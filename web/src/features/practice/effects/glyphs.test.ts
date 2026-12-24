import { breakLines, layoutText } from "./glyphs";

describe("layoutText", () => {
  it("has a glyph for everything the game writes", () => {
    const all = "0123456789×=+-!?:.,'⚑⌂ABCDEFGHIJKLMNOPQRSTUVWXYZ";
    expect(layoutText(all).glyphs).toHaveLength(all.length);
  });

  it("places characters left to right and leaves a space for unknown ones", () => {
    const { glyphs, width } = layoutText("7 × 8");
    expect(glyphs).toHaveLength(3);
    expect(glyphs.map((g) => g.x)).toEqual([...glyphs.map((g) => g.x)].sort((a, b) => a - b));
    expect(width).toBeGreaterThan(glyphs[2]?.x ?? 0);
  });

  it("puts accents on their letters, without making the text wider", () => {
    const plain = layoutText("Sao Tome, Cote d'Ivoire, Bogota, Yaounde, Turkiye, Chisinau");
    const accented = layoutText("São Tomé, Côte d'Ivoire, Bogotá, Yaoundé, Türkiye, Chișinău");
    expect(accented.width).toBe(plain.width);
    expect(accented.glyphs.length - plain.glyphs.length).toBe(8);
  });
});

describe("breakLines", () => {
  it("fills the box: one line when it is flat, more when it is not", () => {
    expect(breakLines("Papua New Guinea", 12).lines).toEqual(["Papua New Guinea"]);
    expect(breakLines("Papua New Guinea", 3).lines).toEqual(["Papua", "New", "Guinea"]);
    expect(breakLines("Saint Vincent and the Grenadines", 3).lines).toHaveLength(3);
    expect(breakLines("Chad", 1).lines).toEqual(["Chad"]);
  });

  it("leaves room for accents between lines", () => {
    expect(breakLines("San José", 2).gap).toBeGreaterThan(breakLines("San Jose", 2).gap);
  });
});
