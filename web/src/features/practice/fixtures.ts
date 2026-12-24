import type { AnswerResult, Round, StarStep } from "./api";

/** Invented data for the tests. */
export const round: Round = {
  id: "0123456789abcdef0123456789abcdef",
  game: "multiplication",
  group_id: 1,
  status: "active",
  rewarded: true,
  seq: 1,
  question_game: "multiplication",
  kind: "number",
  prompt: "7 × 8",
  options: [],
  image: null,
  correct: 0,
  total: 30,
  answered: 0,
  wrong: 0,
  retry: 0,
  stage: 1,
  stages: 3,
  stage_total: 10,
  stage_correct: 0,
  limit_ms: 8000,
  full_speed_ms: 5000,
  remaining_ms: null,
  score: 0,
  max_score: 3000,
  expires_at: "2026-12-21T20:15:00Z",
};

/** The address of the flag of a question, as the server writes it. */
export function flagAddress(seq: number): string {
  return `/api/games/rounds/${round.id}/questions/${String(seq)}/image`;
}

export const flagRound: Round = {
  ...round,
  game: "flags",
  question_game: "flags",
  kind: "choice",
  prompt: "Which country's flag is this?",
  options: ["Mali", "Chad", "Peru", "Fiji"],
  image: flagAddress(1),
  limit_ms: 6000,
  full_speed_ms: 0,
};

export const capitalRound: Round = {
  ...flagRound,
  game: "capitals",
  question_game: "capitals",
  prompt: "Ukraine",
  options: ["Kyiv", "Minsk", "Sofia", "Riga"],
  image: null,
  limit_ms: 8000,
};

export const starSteps: StarStep[] = [40, 50, 60, 70, 85].map((min_percent, i) => ({ stars: i + 1, min_percent, seconds: (i + 1) * 60 }));

export function answerResult(over: Partial<AnswerResult> = {}): AnswerResult {
  return {
    correct: true,
    prompt: "7 × 8",
    expected: "56",
    points: 80,
    speed_points: 30,
    timed_out: false,
    won: false,
    result: null,
    round: { ...round, seq: 2, prompt: "4 × 9", correct: 1, stage_correct: 1, answered: 1, score: 80 },
    grant: null,
    no_reward: "",
    ...over,
  };
}

export function wrongResult(over: Partial<AnswerResult> = {}): AnswerResult {
  return answerResult({ correct: false, points: 0, speed_points: 0, round: { ...round, seq: 2, prompt: "4 × 9", answered: 1, wrong: 1, retry: 1 }, ...over });
}

/** The last answer of a game that ends with this many stars. */
export function doneResult(stars: number, over: Partial<AnswerResult> = {}): AnswerResult {
  const score = [900, 1300, 1600, 1950, 2300, 2700][stars] ?? 0;
  return answerResult({
    won: true,
    result: { score, max_score: 3000, stars, max_stars: 5, earned_seconds: stars * 60 },
    round: { ...round, status: "won", seq: 33, question_game: "", kind: "", prompt: "", options: [], image: null, correct: 30, stage: 3, stage_correct: 10, answered: 32, wrong: 2, limit_ms: null, full_speed_ms: null, score },
    grant: stars === 0 ? null : { start: "2026-12-21T20:00:00Z", until: `2026-12-21T20:0${String(stars)}:00Z` },
    no_reward: stars === 0 ? "low_score" : "",
    ...over,
  });
}
