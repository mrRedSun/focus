import type { MasteryCell } from "../api";
import { MasteryGrid, MasteryLegend } from "./MasteryGrid";

const range = (from: number, to: number) => Array.from({ length: to - from + 1 }, (_, i) => from + i);

/** What each round asks, as a part of the table. */
const parts = [
  { title: "Round 1: 3 to 12", rows: range(3, 12), columns: range(3, 12) },
  { title: "Round 2: 3 to 9 times 13 to 19", rows: range(3, 9), columns: range(13, 19) },
  { title: "Round 3: 13 to 19", rows: range(13, 19), columns: range(13, 19) },
];

/** What the player knows already. Only shown between games, because it holds the answers. */
export function TimesTables({ cells }: { cells: MasteryCell[] }) {
  return (
    <section className="ar-tables" aria-labelledby="ar-tables-title">
      <h2 id="ar-tables-title">Times tables</h2>
      <div className="ar-tables-parts">
        {parts.map((p) => (
          <MasteryGrid key={p.title} {...p} cells={cells} />
        ))}
      </div>
      <MasteryLegend />
    </section>
  );
}
