// The drawing kit of the About page: every diagram uses these shapes, on
// a 4-pixel grid, so they look alike. Colours mean the same everywhere:
// blue counts for the group, amber is unclear, red is blocked, grey is not used.
import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export type Tone = "plain" | "quiet" | "group" | "unclear" | "blocked";

const boxTone: Record<Tone, string> = {
  plain: "fill-card stroke-foreground/30",
  quiet: "fill-muted stroke-foreground/15",
  group: "fill-chart-1/10 stroke-chart-1",
  unclear: "fill-chart-3/15 stroke-chart-3",
  blocked: "fill-destructive/10 stroke-destructive",
};

const lineTone: Record<Tone, { line: string; fill: string }> = {
  plain: { line: "stroke-foreground/50", fill: "fill-foreground/50" },
  quiet: { line: "stroke-foreground/30", fill: "fill-foreground/30" },
  group: { line: "stroke-chart-1", fill: "fill-chart-1" },
  unclear: { line: "stroke-chart-3", fill: "fill-chart-3" },
  blocked: { line: "stroke-destructive", fill: "fill-destructive" },
};

interface FigureProps {
  /** What the picture shows, in one sentence. */
  label: string;
  /** The same content in words, for people who cannot see the picture. */
  text: ReactNode;
  caption: ReactNode;
  wide: ReactNode;
  /** The same picture restacked for a phone. */
  narrow: ReactNode;
}

export function Figure({ label, text, caption, wide, narrow }: FigureProps) {
  return (
    <figure className="relative grid gap-4 rounded-xl border bg-card p-4 text-card-foreground shadow-sm sm:p-5">
      <div className="@container">
        <div role="img" aria-label={label}>
          <div className="hidden @min-[35rem]:block">{wide}</div>
          <div className="@min-[35rem]:hidden">{narrow}</div>
        </div>
      </div>
      <div className="sr-only">{text}</div>
      <figcaption className="text-sm leading-6 text-muted-foreground">{caption}</figcaption>
    </figure>
  );
}

export function Canvas({ w, h, top = 0, children }: { w: number; h: number; top?: number; children: ReactNode }) {
  // Never drawn much larger than its design size, so text matches the page.
  return (
    <svg viewBox={`0 ${top} ${w} ${h}`} aria-hidden="true" className="mx-auto block h-auto w-full" style={{ maxWidth: w * 1.2 }}>
      {children}
    </svg>
  );
}

interface LabelProps {
  x: number;
  y: number;
  children: string;
  anchor?: "start" | "middle" | "end";
  strong?: boolean;
  /** Off for text on a tinted box, where no line runs behind it. */
  halo?: boolean;
}

/** Small text; the halo keeps it readable on top of a line. */
export function Label({ x, y, children, anchor = "middle", strong = false, halo = true }: LabelProps) {
  return (
    <text
      x={x}
      y={y}
      textAnchor={anchor}
      strokeWidth={5}
      strokeLinejoin="round"
      style={{ paintOrder: "stroke" }}
      className={cn("text-[12px]", halo && "stroke-card", strong ? "fill-foreground font-medium" : "fill-muted-foreground")}
    >
      {children}
    </text>
  );
}

interface NodeProps {
  x: number;
  y: number;
  w: number;
  h: number;
  title: string;
  sub?: string;
  tone?: Tone;
}

/** A box with a title and an optional second line, both centred vertically. */
export function Node({ x, y, w, h, title, sub, tone = "plain" }: NodeProps) {
  const middle = y + h / 2;
  return (
    <g data-node="">
      <rect x={x} y={y} width={w} height={h} rx={8} strokeWidth={1.25} className={boxTone[tone]} />
      <text x={x + 12} y={sub ? middle - 4 : middle + 4.5} className="fill-foreground text-[13px] font-medium">
        {title}
      </text>
      {sub && (
        <text x={x + 12} y={middle + 14} className="fill-muted-foreground text-[12px]">
          {sub}
        </text>
      )}
    </g>
  );
}

/** A box around other boxes, titled at the top left. */
export function Frame({ x, y, w, h, title }: { x: number; y: number; w: number; h: number; title: string }) {
  return (
    <g>
      <rect x={x} y={y} width={w} height={h} rx={12} strokeWidth={1.25} className="fill-muted/60 stroke-foreground/15" />
      <text x={x + 12} y={y + 22} className="fill-foreground text-[13px] font-semibold">
        {title}
      </text>
    </g>
  );
}

type Point = readonly [number, number];

interface WireProps {
  points: readonly Point[];
  tone?: Tone;
  dashed?: boolean;
  arrow?: boolean;
  /** Seconds before a dot starts to travel along the wire; leave out for none. */
  flow?: number;
}

/** A line of horizontal and vertical pieces with an arrowhead at its end. */
export function Wire({ points, tone = "plain", dashed = false, arrow = true, flow }: WireProps) {
  const d = `M${points.map((p) => p.join(" ")).join("L")}`;
  const [x, y] = points.at(-1) ?? [0, 0];
  const [px, py] = points.at(-2) ?? [0, 0];
  const angle = (Math.atan2(y - py, x - px) * 180) / Math.PI;
  const t = lineTone[tone];
  return (
    <g fill="none">
      <path d={d} strokeWidth={1.5} strokeLinejoin="round" strokeDasharray={dashed ? "4 4" : undefined} className={t.line} />
      {arrow && <path d="M0 0L-8 -4.5L-8 4.5Z" transform={`translate(${x} ${y}) rotate(${angle})`} className={t.fill} />}
      {flow !== undefined && (
        <path
          d={d}
          pathLength={100}
          strokeWidth={6}
          strokeLinecap="round"
          strokeDasharray="0 100"
          style={{ animationDelay: `${flow}s` }}
          className="stroke-chart-1 motion-safe:animate-packet motion-reduce:hidden"
        />
      )}
    </g>
  );
}

/** A thick bar on a time line. */
export function Bar({ x, y, w, h, tone }: { x: number; y: number; w: number; h: number; tone: Tone }) {
  return <rect x={x} y={y} width={w} height={h} rx={Math.min(w, h, 8) / 2} className={lineTone[tone].fill} />;
}

/** A round mark: a tick for "passes", a cross for "stopped". */
export function Mark({ x, y, ok }: { x: number; y: number; ok: boolean }) {
  return (
    <g strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" fill="none">
      <circle cx={x} cy={y} r={11} strokeWidth={1.5} className={ok ? "fill-card stroke-foreground/50" : "fill-destructive stroke-destructive"} />
      <path
        d={ok ? `M${x - 4.5} ${y}l3 3.5l6 -7` : `M${x - 4} ${y - 4}l8 8M${x + 4} ${y - 4}l-8 8`}
        className={ok ? "stroke-foreground" : "stroke-white"}
      />
    </g>
  );
}
