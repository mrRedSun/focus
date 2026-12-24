import { starSteps } from "../fixtures";
import { breakLength, dangerMs, isQuick, starProgress, tension, worth } from "./score";

describe("worth", () => {
  it("falls evenly from the start without a full-speed part", () => {
    const clock = { limitMs: 8000, fullSpeedMs: 0 };
    expect([8000, 6000, 4000, 0, -500, 9000].map((left) => worth(clock, left))).toEqual([100, 88, 75, 50, 50, 100]);
  });

  it("stays full for the first seconds and then falls evenly to the limit", () => {
    const clock = { limitMs: 25_000, fullSpeedMs: 5000 };
    expect([25_000, 20_000, 10_000, 0].map((left) => worth(clock, left))).toEqual([100, 100, 75, 50]);
  });
});

describe("isQuick", () => {
  it("asks for less when the points fall from the start", () => {
    expect([isQuick(45, 5000), isQuick(44, 5000)]).toEqual([true, false]);
    expect([isQuick(33, 0), isQuick(32, 0), isQuick(0, null)]).toEqual([true, false, false]);
  });
});

describe("tension", () => {
  it("only rises in the last stretch, which is shorter for a short clock", () => {
    expect(dangerMs(25_000)).toBe(3000);
    expect(dangerMs(5000)).toBe(2000);
    expect([25_000, 3000, 1500, 0].map((left) => tension(25_000, left))).toEqual([0, 0, 0.5, 1]);
  });
});

describe("starProgress", () => {
  it("counts the stars reached and what the next one takes", () => {
    expect(starProgress(0, 3000, starSteps)).toEqual({ earned: 0, next: { star: 1, missing: 1200, extraSeconds: 60 } });
    expect(starProgress(1199, 3000, starSteps).earned).toBe(0);
    expect(starProgress(1200, 3000, starSteps)).toEqual({ earned: 1, next: { star: 2, missing: 300, extraSeconds: 60 } });
    expect(starProgress(2100, 3000, starSteps)).toEqual({ earned: 4, next: { star: 5, missing: 450, extraSeconds: 60 } });
    expect(starProgress(2550, 3000, starSteps)).toEqual({ earned: 5, next: null });
  });
});

describe("breakLength", () => {
  it("names minutes and seconds only when there are any", () => {
    expect([0, 36, 60, 72, 300].map(breakLength)).toEqual(["0 s", "36 s", "1 min", "1 min 12 s", "5 min"]);
  });
});
