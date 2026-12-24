import type { Round } from "../api";

/** Longer than a double tap, shorter than anyone needs to see and answer a new question. */
export const settleMs = 350;

/**
 * Whether a tap or key is meant for what is on screen now. One tap answers a
 * choice, so the second tap on the last question must not count for the next
 * one. Typed answers need a key to send them and may begin at once.
 */
export function takesInput(shown: Round["kind"], before: Round["kind"] | undefined, sinceMs: number): boolean {
  return sinceMs >= settleMs || (shown !== "choice" && before !== "choice");
}

/**
 * How large the options of a question are written, from 0 to 1: all four
 * alike, smaller when one has a long word or many of them.
 */
export function optionScale(options: readonly string[]): number {
  const word = Math.max(...options.flatMap((o) => o.split(/[\s-]/)).map((w) => w.length), 1);
  const total = Math.max(...options.map((o) => o.length), 1);
  return Math.min(1, 13 / word, Math.sqrt(22 / total));
}
