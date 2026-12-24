// The three rounds of a game, as the player meets them: walls of a harder
// material each time.

export type Material = "brick" | "concrete" | "steel";

const materials: readonly Material[] = ["brick", "concrete", "steel"];

export function materialOf(stage: number): Material {
  return materials[Math.min(Math.max(stage, 1), materials.length) - 1] ?? "brick";
}

const contents: Partial<Record<string, readonly string[]>> = {
  multiplication: ["3 × 3 to 12 × 12", "13 to 19 times 3 to 9", "13 to 19 times 13 to 19"],
};

/** What a round asks, for example "13 to 19 times 3 to 9"; empty for a game that does not say. */
export function stageContents(game: string, stage: number): string {
  return contents[game]?.[stage - 1] ?? "";
}
