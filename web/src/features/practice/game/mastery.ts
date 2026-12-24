import type { Level, MasteryCell } from "../api";

export const levels: readonly Level[] = ["mastered", "good", "learning", "new"];

export type LevelCounts = Record<Level, number>;

export function countLevels(cells: readonly MasteryCell[]): LevelCounts {
  const counts: LevelCounts = { new: 0, learning: 0, good: 0, mastered: 0 };
  for (const c of cells) counts[c.level]++;
  return counts;
}

export interface Region {
  name: string;
  cells: MasteryCell[];
}

/** The countries by region, both by name. */
export function byRegion(cells: readonly MasteryCell[]): Region[] {
  return [...new Set(cells.map((c) => c.region))]
    .sort((a, b) => a.localeCompare(b, "en"))
    .map((name) => ({ name, cells: cells.filter((c) => c.region === name).sort((a, b) => a.label.localeCompare(b.label, "en")) }));
}
