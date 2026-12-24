import { cn } from "@/lib/utils";
import type { MasteryCell } from "../api";
import { byRegion, countLevels } from "../game/mastery";
import { LevelBar } from "./LevelBar";
import { levelLabels, levelStyles } from "./levels";

function detail(c: MasteryCell): string {
  return c.attempts > 0 ? `${levelLabels[c.level]}, ${String(c.attempts - c.wrong)} of ${String(c.attempts)} right` : levelLabels[c.level];
}

/** Every country by region, coloured by how well it is known. With the capitals it shows the answers, so it is not for use during a game. */
export function CountryMastery({ cells, capitals }: { cells: MasteryCell[]; capitals: boolean }) {
  return (
    <div className="ar-regions">
      {byRegion(cells).map((r) => {
        const counts = countLevels(r.cells);
        return (
          <section key={r.name} aria-label={r.name}>
            <h3 className="flex items-baseline justify-between gap-3 font-semibold">
              {r.name}
              <span className="text-sm font-normal text-muted-foreground tabular-nums">
                {counts.mastered} of {r.cells.length} mastered
              </span>
            </h3>
            <LevelBar counts={counts} total={r.cells.length} className="mt-1.5 mb-3 rounded-sm" />
            <ul className="flex flex-wrap gap-1 text-sm">
              {r.cells.map((c) => (
                <li key={c.fact} className={cn("rounded-sm px-2 py-1 leading-tight", levelStyles[c.level])} title={detail(c)}>
                  <span className={capitals ? "font-semibold" : ""}>{c.label}</span>
                  {capitals && ` ${c.answer}`}
                  <span className="sr-only">: {levelLabels[c.level]}</span>
                </li>
              ))}
            </ul>
          </section>
        );
      })}
    </div>
  );
}
