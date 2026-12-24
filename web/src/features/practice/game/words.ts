// How questions and answers sound in a sentence. Country names come without
// an article ("Netherlands"), so no text puts one into a phrase that needs it.
import type { Round } from "../api";

export function questionText({ question_game: game, prompt }: Round): string {
  return game === "capitals" ? `${prompt}: what is the capital?` : prompt;
}

/** The right answer to a question, as something to learn. */
export function answerText({ question_game: game, prompt }: Round, expected: string): string {
  if (game === "flags") return `The answer is ${expected}.`;
  return game === "capitals" ? `${prompt}: ${expected}.` : `${prompt} = ${expected}.`;
}
