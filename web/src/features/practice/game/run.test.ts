import { advance, callout, newRun, sceneLevel, type Run } from "./run";

const right = (run: Run, prompt = "3 × 4") => advance(run, { correct: true, prompt });
const wrong = (run: Run, prompt = "7 × 8") => advance(run, { correct: false, prompt });
const streak = (n: number) => Array.from({ length: n }).reduce<Run>((r) => right(r), newRun);

describe("combo", () => {
  it("counts right answers in a row and starts again after a miss", () => {
    const six = streak(6);
    expect(six).toMatchObject({ combo: 6, best: 6 });
    const broken = wrong(six);
    expect(broken).toMatchObject({ combo: 0, best: 6 });
    expect(right(broken)).toMatchObject({ combo: 1, best: 6 });
  });

  it("remembers a missed question once until it is right", () => {
    const missed = wrong(wrong(newRun));
    expect(missed.toFix).toEqual(["7 × 8"]);
    expect(right(missed, "3 × 4").toFix).toEqual(["7 × 8"]);
    expect(right(missed, "7 × 8").toFix).toEqual([]);
  });
});

describe("sceneLevel", () => {
  it("rises in steps and stays at the top", () => {
    expect([0, 1, 2, 3, 4, 6, 7, 9, 10, 30].map(sceneLevel)).toEqual([0, 0, 1, 1, 2, 2, 3, 3, 4, 4]);
  });
});

describe("callout", () => {
  const call = (before: Run, over: Partial<Parameters<typeof callout>[2]> = {}) => {
    const answer = { prompt: "3 × 4", speedPoints: 10, newStar: null, ...over };
    return callout(before, right(before, answer.prompt), answer);
  };

  it("names a new level, and a plain hit in between", () => {
    expect(call(streak(0))).toEqual({ text: "Crack!", kind: "hit", quick: false });
    expect(call(streak(1))).toEqual({ text: "Warmed up!", kind: "level", quick: false });
    expect(call(streak(2)).kind).toBe("hit");
    expect(call(streak(9)).text).toBe("Unstoppable!");
  });

  it("puts a star before a repaired question, and that before a level", () => {
    const before = wrong(streak(3));
    expect(call(before, { prompt: "7 × 8" })).toMatchObject({ text: "Fixed!", kind: "fixed" });
    expect(call(before, { prompt: "7 × 8", newStar: 2 })).toMatchObject({ text: "Star 2!", kind: "star" });
  });

  it("marks quick answers", () => {
    expect(call(newRun, { speedPoints: 45 }).quick).toBe(true);
    expect(call(newRun, { speedPoints: 44 }).quick).toBe(false);
  });
});
