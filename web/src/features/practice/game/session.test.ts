import { answerResult, round } from "../fixtures";
import { announcement, answerSession, isLast, isSecondChance, resumeSession, startSession, type PlaySession } from "./session";

const next = (over: object) => ({ ...round, seq: 2, prompt: "4 × 9", answered: 1, ...over });
const missed = answerResult({ correct: false, round: next({ wrong: 1, retry: 1 }) });

describe("answerSession", () => {
  it("moves on after a right answer and says so once", () => {
    const s = answerSession(startSession(round, 0), answerResult({ round: next({ correct: 1 }) }), "56", 9000, 9000) as PlaySession;
    expect(s).toMatchObject({ phase: "play", round: { seq: 2 }, run: { combo: 1 }, miss: null, callout: { text: "Crack!" } });
    expect(announcement(s)).toBe("Right! Next: 4 × 9");
  });

  it("keeps the right answer after a mistake, whether it is a number or text", () => {
    for (const expected of [56, "56"]) {
      const s = answerSession(startSession(round, 0), { ...missed, expected }, "55", 9000, 9000) as PlaySession;
      expect(s.miss).toEqual({ prompt: "7 × 8", given: "55", expected: "56", endedCombo: 0, again: false });
      expect(announcement(s)).toBe("Not quite. 7 × 8 = 56. It comes back later: your chance to fix it. Next: 4 × 9");
    }
  });

  it("knows when a missed question is back", () => {
    const s = answerSession(startSession(round, 0), missed, "55", 9000, 9000) as PlaySession;
    expect(isSecondChance(s)).toBe(false);
    expect(isSecondChance({ ...s, round })).toBe(true);
  });

  it("says that a missed last question is asked again at once", () => {
    const last = { ...round, correct: 9, seq: 10 };
    const s = answerSession(startSession(last, 0), answerResult({ correct: false, round: { ...last, seq: 11 } }), "1", 1, 1) as PlaySession;
    expect(isLast(s.round)).toBe(true);
    expect(s.miss?.again).toBe(true);
    expect(announcement(s)).toBe("Not quite. 7 × 8 = 56. Here it is again: fix it now. Last question: 7 × 8");
  });

  it("sums up the round at the win", () => {
    const won = answerResult({ won: true, round: { ...round, status: "won", correct: 10, wrong: 3 } });
    expect(answerSession(startSession(round, 1000), won, "56", 500, 49_000)).toEqual({ phase: "win", result: won, bestCombo: 1, misses: 3, tookMs: 48_000 });
    // The start of a continued round was not seen, so no time is claimed.
    expect(answerSession(resumeSession(round), won, "56", 500, 49_000)).toMatchObject({ tookMs: null });
  });
});
