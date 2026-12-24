import type { GameName, Round } from "../api";

interface Game {
  title: string;
  /** What the picker says about the game that is chosen. */
  pitch: string;
  /** Its sign in block lettering. */
  sign: string;
}

const games: Record<GameName, Game> = {
  multiplication: { title: "Multiplication", pitch: "Type the product.", sign: "7×8" },
  flags: { title: "Flags", pitch: "See a flag, tap its country.", sign: "⚑" },
  capitals: { title: "Capitals", pitch: "See a country, tap its capital.", sign: "⌂" },
  mixed: { title: "Mixed", pitch: "Products, flags and capitals in one game. Stay awake!", sign: "×⚑⌂" },
};

export function gameInfo(name: GameName): Game {
  return games[name];
}

/** The game a text names, for texts from outside (an address, the browser's storage). */
export function parseGame(text: string | null): GameName | null {
  return text !== null && Object.hasOwn(games, text) ? (text as GameName) : null;
}

const turns: Record<Round["question_game"], string> = { multiplication: "× Times", flags: "⚑ Flag", capitals: "⌂ Capital", "": "" };

/** The label on a wall of a mixed game. */
export function turnLabel(game: Round["question_game"]): string {
  return turns[game];
}

const storageKey = "focus.practice.game";

export function readLastGame(): GameName | null {
  try {
    return parseGame(localStorage.getItem(storageKey));
  } catch {
    return null;
  }
}

export function storeLastGame(game: GameName): void {
  try {
    localStorage.setItem(storageKey, game);
  } catch {
    // Storage may be unavailable (private mode); then the first game is offered.
  }
}
