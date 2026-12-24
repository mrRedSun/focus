import { advance, callout, countUp, newRun, quickMs, sceneLevel, type Run } from "./run";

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
    expect([0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 40].map(sceneLevel)).toEqual([0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 4, 4]);
  });
});

describe("callout", () => {
  const call = (before: Run, prompt = "3 × 4", ms = 9000) => callout(before, right(before, prompt), prompt, ms);

  it("names a new level, and a plain hit in between", () => {
    expect(call(streak(0))).toEqual({ text: "Crack!", kind: "hit", quick: false });
    expect(call(streak(1))).toEqual({ text: "Warmed up!", kind: "level", quick: false });
    expect(call(streak(2)).kind).toBe("hit");
    expect(call(streak(7)).text).toBe("Unstoppable!");
  });

  it("puts a repaired question before everything else", () => {
    expect(call(wrong(streak(3)), "7 × 8")).toMatchObject({ text: "Fixed!", kind: "fixed" });
  });

  it("marks quick answers and never slow ones", () => {
    expect(call(newRun, "3 × 4", quickMs - 1).quick).toBe(true);
    expect(call(newRun, "3 × 4", quickMs).quick).toBe(false);
    expect(call(newRun, "3 × 4", 600_000)).toEqual(call(newRun));
  });
});

describe("countUp", () => {
  it("ends exactly at the total", () => {
    expect([0, 0.1, 0.5, 0.99, 1, 1.2].map((p) => countUp(5, p))).toEqual([0, 1, 3, 5, 5, 5]);
  });
});
