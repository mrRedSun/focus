import { advance, callout, newRun, sceneLevel, type Run } from "./run";

const right = (run: Run) => advance(run, true);
const wrong = (run: Run) => advance(run, false);
const streak = (n: number) => Array.from({ length: n }).reduce<Run>((r) => right(r), newRun);

describe("combo", () => {
  it("counts right answers in a row and starts again after a miss", () => {
    const six = streak(6);
    expect(six).toMatchObject({ combo: 6, best: 6 });
    const broken = wrong(six);
    expect(broken).toMatchObject({ combo: 0, best: 6 });
    expect(right(broken)).toMatchObject({ combo: 1, best: 6 });
  });
});

describe("sceneLevel", () => {
  it("rises in steps and stays at the top", () => {
    expect([0, 1, 2, 3, 4, 6, 7, 9, 10, 30].map(sceneLevel)).toEqual([0, 0, 1, 1, 2, 2, 3, 3, 4, 4]);
  });
});

describe("callout", () => {
  const call = (before: Run, over: Partial<Parameters<typeof callout>[2]> = {}) => {
    return callout(before, right(before), { returning: false, quick: false, newStar: null, ...over });
  };

  it("names a new level, and a plain hit in between", () => {
    expect(call(streak(0))).toEqual({ text: "Crack!", kind: "hit", quick: false });
    expect(call(streak(1))).toEqual({ text: "Warmed up!", kind: "level", quick: false });
    expect(call(streak(2)).kind).toBe("hit");
    expect(call(streak(9)).text).toBe("Unstoppable!");
  });

  it("puts a star before a repaired question, and that before a level", () => {
    const before = streak(1);
    expect(call(before, { returning: true })).toMatchObject({ text: "Fixed!", kind: "fixed" });
    expect(call(before, { returning: true, newStar: 2 })).toMatchObject({ text: "Star 2!", kind: "star" });
  });

  it("marks quick answers", () => {
    expect(call(newRun, { quick: true }).quick).toBe(true);
  });
});
