import { http, withQuery } from "@/lib/api/client";

export type Level = "new" | "learning" | "good" | "mastered";

export type NoRewardReason = "" | "no_group" | "shadow" | "not_blocked" | "cap_reached" | "block_ends";

export interface Eligibility {
  rewardable: boolean;
  reason: NoRewardReason;
  group_name: string;
  reward_min: number;
  rounds_today: number;
  /** 0 means no limit. */
  max_rounds: number;
  blocked_until: string | null;
}

/** A round as the server shows it: only the current prompt, never answers. */
export interface Round {
  id: string;
  game: string;
  group_id: number | null;
  status: "active" | "won" | "expired" | "abandoned";
  rewarded: boolean;
  seq: number;
  prompt: string;
  correct: number;
  total: number;
  answered: number;
  /** All wrong answers in the round. */
  wrong: number;
  /** Missed questions still waiting to be answered right. */
  retry: number;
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

export interface AnswerResult {
  correct: boolean;
  prompt: string;
  /** The right answer. A number from older servers, text from newer ones. */
  expected: number | string;
  won: boolean;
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
  answer: (id: string, seq: number, answer: string) => http.post<AnswerResult>(`/api/games/rounds/${id}/answers`, { seq, answer }),
  abandon: (id: string) => http.post<{ status: string }>(`/api/games/rounds/${id}/abandon`, {}),
};
