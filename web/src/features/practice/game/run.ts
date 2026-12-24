// The rules of a run of answers: the combo, how strong the scene is and what
// is called out. Pure, so the feel of the game can be tested without a screen.

/** What the player has done since the round appeared on this screen. */
export interface Run {
  /** Right answers in a row. */
  combo: number;
  best: number;
  /** Prompts answered wrong and not yet answered right. */
  toFix: readonly string[];
}

export const newRun: Run = { combo: 0, best: 0, toFix: [] };

export function advance(run: Run, answer: { correct: boolean; prompt: string }): Run {
  if (!answer.correct) {
    return { ...run, combo: 0, toFix: run.toFix.includes(answer.prompt) ? run.toFix : [...run.toFix, answer.prompt] };
  }
  const combo = run.combo + 1;
  return { combo, best: Math.max(run.best, combo), toFix: run.toFix.filter((p) => p !== answer.prompt) };
}

/** How strong the scene is, from calm (0) to everything at once (4). */
export type SceneLevel = 0 | 1 | 2 | 3 | 4;

/** The combo at which levels 1 to 4 begin. */
export const levelStarts = [2, 4, 6, 8] as const;

export function sceneLevel(combo: number): SceneLevel {
  return levelStarts.filter((start) => combo >= start).length as SceneLevel;
}

/** Answers faster than this are called out. Slower ones are never commented on. */
export const quickMs = 2500;

const hits = ["Crack!", "Smash!", "Crunch!", "Boom!", "Wham!"] as const;
const levelUps = ["Warmed up!", "On a roll!", "Wrecker!", "Unstoppable!"] as const;

export interface Callout {
  text: string;
  kind: "hit" | "level" | "fixed";
  quick: boolean;
}

/** What a right answer is called: a missed question put right first, then a new level, then a plain hit. */
export function callout(before: Run, after: Run, prompt: string, tookMs: number): Callout {
  const quick = tookMs < quickMs;
  if (before.toFix.includes(prompt)) return { text: "Fixed!", kind: "fixed", quick };
  const level = sceneLevel(after.combo);
  if (level > sceneLevel(before.combo)) return { text: levelUps[level - 1] ?? "", kind: "level", quick };
  return { text: hits[(after.combo - 1) % hits.length] ?? hits[0], kind: "hit", quick };
}

/** The minutes shown while the reward counts up, for progress from 0 to 1. */
export function countUp(total: number, progress: number): number {
  return Math.min(total, Math.max(0, Math.ceil(total * progress)));
}
