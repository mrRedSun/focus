// The three rounds of a game, as the player meets them: walls of a harder
// material each time.
import type { GameName } from "../api";

export type Material = "brick" | "concrete" | "steel";

const materials: readonly Material[] = ["brick", "concrete", "steel"];

export function materialOf(stage: number): Material {
  return materials[Math.min(Math.max(stage, 1), materials.length) - 1] ?? "brick";
}

const contents: Record<GameName, readonly string[]> = {
  multiplication: ["3 to 9 times 3 to 9", "3 to 9 times 10 to 12", "3 to 6 times 13 to 19"],
  flags: ["Mostly flags everyone has seen", "Familiar flags with a rare one among them", "Familiar and rare flags, with look-alikes of those you know"],
  capitals: ["Mostly well-known countries", "Familiar countries with a rare one among them", "Familiar and rarely known countries"],
  mixed: ["Small products and familiar countries", "Times tables up to 12 and at most one rare country", "Times tables up to 19 and at most two rare countries"],
};

/** What a round asks, for example "3 to 9 times 10 to 12". */
export function stageContents(game: GameName, stage: number): string {
  return contents[game][stage - 1] ?? "";
}
