import type { Span } from "../types";

interface Row {
  label: string;
  spans: Span[];
  tone: "charged" | "device";
}

interface TimelineProps {
  dayStart: string;
  dayEnd: string;
  rows: Row[];
}

const ticks = [0, 6, 12, 18, 24];

/** A day-long strip per row with the active spans marked. */
export function Timeline({ dayStart, dayEnd, rows }: TimelineProps) {
  const start = Date.parse(dayStart);
  const length = Date.parse(dayEnd) - start;
  const pct = (iso: string) => ((Date.parse(iso) - start) / length) * 100;
  return (
    <div className="space-y-1.5" role="group" aria-label="Timeline of active minutes">
      {rows.map((row) => (
        <div key={row.label} className="grid grid-cols-[6rem_1fr] items-center gap-2 text-xs">
          <span className="truncate text-muted-foreground" title={row.label}>
            {row.label}
          </span>
          <div className="relative h-3 rounded-sm bg-muted">
            {row.spans.map((s) => (
              <span
                key={s.start}
                className={
                  row.tone === "charged"
                    ? "absolute inset-y-0 rounded-sm bg-primary"
                    : "absolute inset-y-0 rounded-sm bg-chart-1/70"
                }
                style={{ left: `${String(pct(s.start))}%`, width: `${String(Math.max(pct(s.end) - pct(s.start), 0.15))}%` }}
              />
            ))}
          </div>
        </div>
      ))}
      <div className="grid grid-cols-[6rem_1fr] gap-2 text-[10px] text-muted-foreground">
        <span />
        <div className="flex justify-between">
          {ticks.map((h) => (
            <span key={h}>{String(h).padStart(2, "0")}</span>
          ))}
        </div>
      </div>
    </div>
  );
}
