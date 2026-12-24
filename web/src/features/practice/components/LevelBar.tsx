import type { Level } from "../api";
import { levels } from "../game/mastery";
import { levelLabels, levelStyles } from "./levels";

interface Props {
  counts: Record<Level, number>;
  total: number;
  className?: string;
}

/** How much is mastered, good and still being learned, as one bar. Its numbers belong in a text next to it. */
export function LevelBar({ counts, total, className = "" }: Props) {
  return (
    <span className={`flex h-2.5 overflow-hidden bg-muted ${className}`} aria-hidden>
      {levels.filter((l) => l !== "new" && counts[l] > 0).map((l) => (
        <span key={l} className={levelStyles[l]} title={`${levelLabels[l]}: ${String(counts[l])}`} style={{ width: `${String((100 * counts[l]) / total)}%` }} />
      ))}
    </span>
  );
}
