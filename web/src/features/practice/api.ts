import { http, withQuery } from "@/lib/api/client";

export type GameName = "multiplication" | "flags" | "capitals" | "mixed";

export type QuestionKind = "number" | "choice";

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
  game: GameName;
  group_id: number | null;
  status: "active" | "won" | "expired" | "abandoned";
  rewarded: boolean;
  seq: number;
  /** The game the current question is from, which a mixed game changes; empty when the game is over. */
  question_game: Exclude<GameName, "mixed"> | "";
  /** How the question is answered; empty when the game is over. */
  kind: QuestionKind | "";
  prompt: string;
  /** What a choice offers; otherwise empty. */
  options: string[];
  /** Where the flag of a flag question is; the address does not name the country. */
  image: string | null;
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
  /** "France", or "7 × 8". */
  label: string;
  answer: string;
  /** Empty for products. */
  region: string;
  level: Level;
  attempts: number;
  wrong: number;
  avg_ms: number;
}

/** How many facts of a game are known how well. */
export interface GameProgress extends Record<Level, number> {
  name: GameName;
  total: number;
}

export interface GamesOverview {
  eligibility: Eligibility;
  active: Round | null;
  /** In the order they are offered. */
  games: GameProgress[];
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
  /** The right answer. */
  expected: string;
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

export const practiceApi = {
  games: (person: number, group: number | null, signal?: AbortSignal) =>
    http.get<GamesOverview>(withQuery("/api/games", { person, group: group ?? undefined }), signal),
  /** What the player knows of one game, with the answers. */
  mastery: (person: number, game: GameName, signal?: AbortSignal) =>
    http.get<{ mastery: MasteryCell[] }>(withQuery(`/api/games/${game}`, { person }), signal).then((r) => r.mastery),
  /** Continues a round of the same game; one of another game ends. */
  start: (person: number, group: number | null, game: GameName) =>
    http.post<Round>(`/api/games/${game}/rounds`, { person_id: person, group_id: group }),
  /** Starts the clock of the question now on screen; repeating it returns the running clock. */
  startClock: (id: string, seq: number) => http.post<Round>(`/api/games/rounds/${id}/questions/${String(seq)}/start`, {}),
  /** answer is null when the clock ran out. */
  answer: (id: string, seq: number, answer: string | null) =>
    http.post<AnswerResult>(`/api/games/rounds/${id}/answers`, answer === null ? { seq, answer: "", timed_out: true } : { seq, answer }),
  abandon: (id: string) => http.post<{ status: string }>(`/api/games/rounds/${id}/abandon`, {}),
};
