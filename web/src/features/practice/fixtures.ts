import type { AnswerResult, Round } from "./api";

/** Invented data for the tests. */
export const round: Round = {
  id: "0123456789abcdef0123456789abcdef",
  game: "multiplication",
  group_id: 1,
  status: "active",
  rewarded: true,
  seq: 1,
  prompt: "7 × 8",
  correct: 0,
  total: 10,
  answered: 0,
  wrong: 0,
  retry: 0,
  expires_at: "2026-12-21T20:15:00Z",
};

export function answerResult(over: Partial<AnswerResult> = {}): AnswerResult {
  return { correct: true, prompt: "7 × 8", expected: 56, won: false, round: { ...round, seq: 2, correct: 1, answered: 1 }, grant: null, no_reward: "", ...over };
}
