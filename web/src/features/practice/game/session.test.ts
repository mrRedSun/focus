import { answerResult, capitalRound, doneResult, flagRound, round, starSteps, wrongResult } from "../fixtures";
import { announcement, answerSession, goOn, isLast, isReturning, resumeSession, startSession, turnOf, type BreakSession, type PlaySession } from "./session";

const answer = (r = answerResult(), from = startSession(round, 0), given = "56", now = 5000) => answerSession(from, r, given, starSteps, now);

describe("answerSession", () => {
  it("moves on after a right answer and says so once", () => {
    const s = answer();
    expect(s).toMatchObject({ phase: "play", round: { seq: 2 }, run: { combo: 1 }, last: { kind: "hit", points: 80, speedPoints: 30 } });
    expect(announcement(s)).toBe("Right! 80 points. Next: 4 × 9");
  });

  it("calls out a star when the score reaches it", () => {
    const from = startSession({ ...round, score: 1150 }, 0);
    const s = answer(answerResult({ round: { ...round, seq: 2, prompt: "4 × 9", score: 1230 } }), from);
    expect(s).toMatchObject({ last: { callout: { text: "Star 1!", kind: "star" } } });
    expect(announcement(s)).toBe("Right! 80 points. Star 1! Next: 4 × 9");
  });

  it("keeps the right answer after a mistake", () => {
    const s = answer(wrongResult(), undefined, "55") as PlaySession;
    expect(s.last).toEqual({ kind: "miss", question: round, given: "55", expected: "56", timedOut: false, endedCombo: 0, again: false });
    expect(announcement(s)).toBe("Not quite. 7 × 8 = 56. It comes back later, without a clock: your chance to fix it. Next: 4 × 9");
  });

  it("does not take the next flag for the missed one, though both are asked with the same words", () => {
    const s = answer(wrongResult({ prompt: flagRound.prompt, expected: "Chad", round: { ...flagRound, seq: 2 } }), startSession(flagRound, 0), "Mali");
    expect(s).toMatchObject({ last: { again: false } });
    expect(announcement(s)).toBe("Not quite. The answer is Chad. It comes back later, without a clock: your chance to fix it. Next: Which country's flag is this?");
  });

  it("calls a returning question that is right fixed", () => {
    const from = startSession({ ...flagRound, limit_ms: null, full_speed_ms: null }, 0);
    expect(answer(answerResult({ points: 0, speed_points: 0 }), from)).toMatchObject({ last: { callout: { kind: "fixed" } } });
  });

  it("says when the clock ran out", () => {
    const s = answer(wrongResult({ timed_out: true }), undefined, "");
    expect(announcement(s)).toMatch(/^Time is up\. 7 × 8 = 56\./);
  });

  it("says that a missed last question is asked again at once", () => {
    const last = { ...round, stage: 3, stage_correct: 9, seq: 30 };
    const s = answer(wrongResult({ round: { ...last, seq: 31, limit_ms: null } }), startSession(last, 0)) as PlaySession;
    expect(isLast(s.round)).toBe(true);
    expect(isReturning(s.round)).toBe(true);
    expect(announcement(s)).toBe("Not quite. 7 × 8 = 56. Here it is again, without a clock. Last question: 7 × 8");
  });

  it("stops for a break when the next round begins, and leaves the break out of the time", () => {
    const from = { ...startSession({ ...round, score: 700, wrong: 1, stage_correct: 9 }, 0), stageStart: { score: 0, wrong: 0 } };
    const s = answer(answerResult({ round: { ...round, stage: 2, seq: 12, score: 790, wrong: 1 } }), from) as BreakSession;
    expect(s).toMatchObject({ phase: "break", cleared: { stage: 1, points: 790, misses: 1 }, run: { combo: 1 }, playedMs: 5000 });
    const on = goOn(s, 65_000);
    expect(on).toMatchObject({ phase: "play", stageStart: { score: 790, wrong: 1 }, run: { combo: 1 }, last: null });
    expect(answer(doneResult(3), on, "56", 70_000)).toMatchObject({ phase: "done", playedMs: 10_000 });
  });

  it("sums up the game at the end", () => {
    expect(answer(doneResult(4))).toMatchObject({ phase: "done", result: { stars: 4 }, bestCombo: 1, misses: 2, playedMs: 5000 });
  });
});

describe("turnOf", () => {
  const mixed = (r: typeof round) => ({ ...r, game: "mixed" as const });
  const after = (r: typeof round) => answer(answerResult({ round: r }), startSession(mixed(flagRound), 0)) as PlaySession;

  it("names the game of a mixed game's question when it changes", () => {
    expect(turnOf(startSession(mixed(flagRound), 0))).toBe("flags");
    expect(turnOf(after(mixed(flagRound)))).toBeNull();
    expect(turnOf(after(mixed(capitalRound)))).toBe("capitals");
  });

  it("is quiet in a game of one kind", () => {
    expect(turnOf(startSession(flagRound, 0))).toBeNull();
  });
});

describe("resumeSession", () => {
  it("waits for the player unless the clock already runs", () => {
    const waiting = resumeSession(round, 0);
    expect(waiting.phase).toBe("ready");
    expect(resumeSession({ ...round, remaining_ms: 4000 }, 0).phase).toBe("play");
    // The start of the game was not seen, so no time is claimed at the end.
    expect(answer(doneResult(1), resumeSession({ ...round, remaining_ms: 4000 }, 0) as PlaySession)).toMatchObject({ playedMs: null });
  });
});
