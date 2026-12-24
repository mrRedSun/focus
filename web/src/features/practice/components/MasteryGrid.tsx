import { cn } from "@/lib/utils";
import type { MasteryCell } from "../api";
import { levelLabels, levelStyles } from "./levels";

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
                  className={cn("h-7 w-7 rounded-sm sm:h-9 sm:w-9", levelStyles[level])}
                  title={`${String(a)} × ${String(b)} = ${String(a * b)}: ${levelLabels[level]}${detail}`}
                  aria-label={`${String(a)} × ${String(b)}: ${levelLabels[level]}`}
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
