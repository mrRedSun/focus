import { hitFrequency, readSoundOn, storeSoundOn } from "./sound";

describe("sound", () => {
  afterEach(() => {
    localStorage.clear();
  });

  it("rises with every answer in the combo", () => {
    const notes = Array.from({ length: 12 }, (_, i) => hitFrequency(i + 1));
    expect(notes).toEqual([...new Set(notes)].sort((a, b) => a - b));
  });

  it("is off until it is switched on, and remembers it", () => {
    expect(readSoundOn()).toBe(false);
    storeSoundOn(true);
    expect(readSoundOn()).toBe(true);
    storeSoundOn(false);
    expect(readSoundOn()).toBe(false);
  });
});
