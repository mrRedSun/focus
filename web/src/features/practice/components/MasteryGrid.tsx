import { cn } from "@/lib/utils";
import type { Level, MasteryCell } from "../api";

const styles: Record<Level, string> = {
  new: "bg-muted text-muted-foreground",
  learning: "bg-red-200 text-red-950 dark:bg-red-900/70 dark:text-red-50",
  good: "bg-amber-200 text-amber-950 dark:bg-amber-800/70 dark:text-amber-50",
  mastered: "bg-emerald-300 text-emerald-950 dark:bg-emerald-700 dark:text-emerald-50",
};

const labels: Record<Level, string> = { new: "Not asked yet", learning: "Learning", good: "Good", mastered: "Mastered" };

/**
 * A part of the multiplication table, each cell coloured by how well it is
 * known (a×b and b×a share a record). It shows the products, so it is not for
 * use during a game.
 */
export function MasteryGrid({ title, rows, columns, cells }: { title: string; rows: readonly number[]; columns: readonly number[]; cells: MasteryCell[] }) {
  const byFact = new Map(cells.map((c) => [c.fact, c]));
  const cell = (a: number, b: number) => byFact.get(`${String(Math.min(a, b))}x${String(Math.max(a, b))}`);
  return (
    <table className="border-separate border-spacing-0.5 text-center text-xs tabular-nums sm:text-sm">
      <caption className="mb-2 text-sm font-medium">{title}</caption>
      <thead>
        <tr>
          <th scope="col" className="w-7 text-muted-foreground">
            ×
          </th>
          {columns.map((b) => (
            <th key={b} scope="col" className="w-7 font-medium text-muted-foreground sm:w-9">
              {b}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((a) => (
          <tr key={a}>
            <th scope="row" className="font-medium text-muted-foreground">
              {a}
            </th>
            {columns.map((b) => {
              const c = cell(a, b);
              const level = c?.level ?? "new";
              const detail = c && c.attempts > 0 ? `, ${String(c.attempts - c.wrong)} of ${String(c.attempts)} right` : "";
              return (
                <td
                  key={b}
                  className={cn("h-7 w-7 rounded-sm sm:h-9 sm:w-9", styles[level])}
                  title={`${String(a)} × ${String(b)} = ${String(a * b)}: ${labels[level]}${detail}`}
                  aria-label={`${String(a)} × ${String(b)}: ${labels[level]}`}
                >
                  {a * b}
                </td>
              );
            })}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function MasteryLegend() {
  return (
    <ul className="flex flex-wrap justify-center gap-3 text-xs text-muted-foreground" aria-label="Legend">
      {(Object.keys(labels) as Level[]).map((l) => (
        <li key={l} className="flex items-center gap-1.5">
          <span className={cn("inline-block size-3 rounded-sm", styles[l])} aria-hidden />
          {labels[l]}
        </li>
      ))}
    </ul>
  );
}
