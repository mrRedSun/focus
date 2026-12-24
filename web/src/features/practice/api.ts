import { http, withQuery } from "@/lib/api/client";

export type Level = "new" | "learning" | "good" | "mastered";

export type NoRewardReason = "" | "no_group" | "shadow" | "not_blocked" | "cap_reached" | "block_ends" | "low_score";

/** What a score of at least min_percent of the maximum earns. */
export interface StarStep {
  stars: number;
  min_percent: number;
  /** All of the break earned with this many stars, not only this star's part. */
  seconds: number;
}

export interface Eligibility {
  rewardable: boolean;
  reason: NoRewardReason;
  group_name: string;
  /** The most a game can earn. */
  reward_min: number;
  /** Games that earned something today. */
  rounds_today: number;
  /** 0 means no limit. */
  max_rounds: number;
  blocked_until: string | null;
  /** From one star to all of them. */
  stars: StarStep[];
}

/**
 * A whole game as the server shows it: only the current prompt, never
 * answers. The API calls the game a round and its three rounds stages.
 */
export interface Round {
  id: string;
  game: string;
  group_id: number | null;
  status: "active" | "won" | "expired" | "abandoned";
  rewarded: boolean;
  seq: number;
  /** How the question is answered; empty when the game is over. */
  kind: "number" | "choice" | "";
  prompt: string;
  correct: number;
  total: number;
  answered: number;
  /** All wrong answers in the round. */
  wrong: number;
  /** Missed questions still waiting to be answered right. */
  retry: number;
  /** The current round of the game, from 1 to stages. */
  stage: number;
  stages: number;
  stage_total: number;
  stage_correct: number;
  /** Time for the current question; null when it has no clock (a returning question). */
  limit_ms: number | null;
  /** How long the speed points stay at their full value before they start to fall; null without a clock. */
  full_speed_ms: number | null;
  /** Null while the clock has not started. */
  remaining_ms: number | null;
  score: number;
  max_score: number;
  expires_at: string;
}

export interface MasteryCell {
  fact: string;
  level: Level;
  attempts: number;
  wrong: number;
  avg_ms: number;
}

export interface GameStatus {
  eligibility: Eligibility;
  active: Round | null;
  mastery: MasteryCell[];
}

export interface GameResult {
  score: number;
  max_score: number;
  stars: number;
  max_stars: number;
  earned_seconds: number;
}

export interface AnswerResult {
  correct: boolean;
  prompt: string;
  /** The right answer. A number from older servers, text from newer ones. */
  expected: number | string;
  points: number;
  /** The part of points that was for speed. */
  speed_points: number;
  timed_out: boolean;
  /** The game is finished, whatever the score. */
  won: boolean;
  /** Set with the last answer of the game. */
  result: GameResult | null;
  round: Round;
  grant: { start: string; until: string } | null;
  no_reward: NoRewardReason;
}

const game = "multiplication";

export const practiceApi = {
  status: (person: number, group: number | null, signal?: AbortSignal) =>
    http.get<GameStatus>(withQuery(`/api/games/${game}`, { person, group: group ?? undefined }), signal),
  start: (person: number, group: number | null) =>
    http.post<Round>(`/api/games/${game}/rounds`, { person_id: person, group_id: group }),
  /** Starts the clock of the question now on screen; repeating it returns the running clock. */
  startClock: (id: string, seq: number) => http.post<Round>(`/api/games/rounds/${id}/questions/${String(seq)}/start`, {}),
  /** answer is null when the clock ran out. */
  answer: (id: string, seq: number, answer: string | null) =>
    http.post<AnswerResult>(`/api/games/rounds/${id}/answers`, answer === null ? { seq, answer: "", timed_out: true } : { seq, answer }),
  abandon: (id: string) => http.post<{ status: string }>(`/api/games/rounds/${id}/abandon`, {}),
};
