// The three rounds of a game, as the player meets them: walls of a harder
// material each time.
import type { GameName } from "../api";

export type Material = "brick" | "concrete" | "steel";

const materials: readonly Material[] = ["brick", "concrete", "steel"];

export function materialOf(stage: number): Material {
  return materials[Math.min(Math.max(stage, 1), materials.length) - 1] ?? "brick";
}

const contents: Record<GameName, readonly string[]> = {
  multiplication: ["3 × 3 to 12 × 12", "13 to 19 times 3 to 9", "13 to 19 times 13 to 19"],
  flags: ["Mostly flags everyone has seen", "Mostly less known flags", "Mostly rare flags, next to the ones they look like"],
  capitals: ["Mostly well-known countries", "Mostly less known countries", "Mostly rarely known countries"],
  mixed: ["Small products and well-known countries", "Larger products and less known countries", "The hardest products, flags and capitals"],
};

/** What a round asks, for example "13 to 19 times 3 to 9". */
export function stageContents(game: GameName, stage: number): string {
  return contents[game][stage - 1] ?? "";
}
