import type { MasteryCell } from "../api";
import { MasteryGrid } from "./MasteryGrid";

const range = (from: number, to: number) => Array.from({ length: to - from + 1 }, (_, i) => from + i);

/** What each round asks, as a part of the table. */
const parts = [
  { title: "Round 1: 3 to 9", rows: range(3, 9), columns: range(3, 9) },
  { title: "Round 2: 10 to 12 times 3 to 9", rows: range(10, 12), columns: range(3, 9) },
  { title: "Round 3: 3 to 6 times 13 to 19", rows: range(3, 6), columns: range(13, 19) },
];

export function TimesTables({ cells }: { cells: MasteryCell[] }) {
  return (
    <div className="ar-tables-parts">
      {parts.map((p) => (
        <MasteryGrid key={p.title} {...p} cells={cells} />
      ))}
    </div>
  );
}
