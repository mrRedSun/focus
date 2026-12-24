import type { MasteryCell } from "../api";
import { MasteryGrid } from "./MasteryGrid";

/** What the player knows already. Only shown between games, because it holds the answers. */
export function TimesTables({ cells }: { cells: MasteryCell[] }) {
  return (
    <section className="ar-tables" aria-labelledby="ar-tables-title">
      <h2 id="ar-tables-title">Times tables</h2>
      <MasteryGrid cells={cells} />
    </section>
  );
}
