import { parseGame, readLastGame, storeLastGame } from "./games";

describe("games", () => {
  afterEach(() => {
    localStorage.clear();
  });

  it("knows a game by its name only", () => {
    expect(["flags", "mixed", "chess", "toString", "", null].map(parseGame)).toEqual(["flags", "mixed", null, null, null, null]);
  });

  it("remembers the last game", () => {
    expect(readLastGame()).toBeNull();
    storeLastGame("capitals");
    expect(readLastGame()).toBe("capitals");
  });
});
