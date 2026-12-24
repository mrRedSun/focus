// What the clock and the score mean on screen. The server decides both; these
// functions only show the player what it will decide. Pure.
import type { StarStep } from "../api";
import type { Clock } from "./clock";

/** Points of a right first answer: half for being right, up to half for speed. */
export const answerPoints = 50;
export const maxSpeedPoints = 50;

/**
 * What the question is worth with this much time left: everything during the
 * full-speed part of the clock, then falling evenly to the points for a right
 * answer alone.
 */
export function worth({ limitMs, fullSpeedMs }: Pick<Clock, "limitMs" | "fullSpeedMs">, remainingMs: number): number {
  const left = Math.min(1, Math.max(0, remainingMs / Math.max(1, limitMs - fullSpeedMs)));
  return answerPoints + Math.round(maxSpeedPoints * left);
}

/**
 * Whether an answer was a quick one. Without a full-speed part the points
 * fall while the player still reads, so fewer of them are quick already.
 */
export function isQuick(speedPoints: number, fullSpeedMs: number | null): boolean {
  return speedPoints >= (fullSpeedMs ? 45 : 33);
}

/** The last stretch of the clock, in which the scene gets tense. */
export function dangerMs(limitMs: number): number {
  return Math.min(3000, limitMs * 0.4);
}

/** 0 while there is time, rising to 1 as the clock runs out. */
export function tension(limitMs: number, remainingMs: number): number {
  const danger = dangerMs(limitMs);
  return Math.min(1, Math.max(0, 1 - remainingMs / danger));
}

export function pointsFor(step: StarStep, maxScore: number): number {
  return Math.ceil((step.min_percent * maxScore) / 100);
}

export interface StarProgress {
  earned: number;
  /** Null once every star is earned. */
  next: { star: number; missing: number; extraSeconds: number } | null;
}

/** The stars a score has reached, and the way to the next one. */
export function starProgress(score: number, maxScore: number, steps: readonly StarStep[]): StarProgress {
  const at = steps.findIndex((s) => score < pointsFor(s, maxScore));
  const next = steps[at];
  if (!next) return { earned: steps.length, next: null };
  return {
    earned: at,
    next: { star: next.stars, missing: pointsFor(next, maxScore) - score, extraSeconds: next.seconds - (steps[at - 1]?.seconds ?? 0) },
  };
}

/** "3 min", "36 s" or "1 min 12 s". */
export function breakLength(seconds: number): string {
  const m = Math.floor(seconds / 60);
  const s = Math.round(seconds % 60);
  return [m > 0 && `${String(m)} min`, (s > 0 || m === 0) && `${String(s)} s`].filter(Boolean).join(" ");
}
