import type { GameProgress } from "../api";
import { gameInfo } from "../game/games";
import { LevelBar } from "./LevelBar";

/** How far the player is in each game, without a single answer. */
export function ProgressSummary({ games }: { games: readonly GameProgress[] }) {
  return (
    <ul className="ar-summary">
      {games.filter((g) => g.name !== "mixed").map((g) => (
        <li key={g.name}>
          <p className="flex items-baseline justify-between gap-3 font-semibold">
            {gameInfo(g.name).title}
            <span className="text-sm font-normal text-muted-foreground tabular-nums">
              {g.mastered} of {g.total} mastered
            </span>
          </p>
          <LevelBar counts={g} total={g.total} className="my-1.5 h-4 rounded-sm" />
          <p className="text-sm text-muted-foreground">
            {g.good} good, {g.learning} learning, {g.new} not asked yet
          </p>
        </li>
      ))}
    </ul>
  );
}
