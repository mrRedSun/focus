import { formatBytes } from "@/lib/format";
import { exampleCounted, exampleMinutes, verdictText } from "../example";
import type { MinuteVerdict } from "../minutes";
import { Canvas, Figure, Label, Node, type Tone } from "./parts";

const tones: Record<MinuteVerdict, Tone> = { active: "group", bridged: "group", exempt: "quiet", idle: "quiet" };

/** "9 MB", "1.2 MB", "100 kB"; a dash for no data. */
function amount(bytes: number): string {
  return bytes === 0 ? "–" : formatBytes(bytes).replace(".0 ", " ");
}

function Cell({ x, y, w, h, verdict, text }: { x: number; y: number; w: number; h: number; verdict: MinuteVerdict; text: string }) {
  return (
    <g>
      <Node x={x} y={y} w={w} h={h} title="" tone={tones[verdict]} />
      <text x={x + w / 2} y={y + h / 2 + 4} textAnchor="middle" className="fill-foreground text-[12px] font-medium">
        {text}
      </text>
    </g>
  );
}

function Wide() {
  const pitch = 48;
  const left = 64;
  return (
    <Canvas w={640} h={148}>
      <Label x={0} y={50} anchor="start" strong>Phone</Label>
      <Label x={0} y={78} anchor="start" strong>Laptop</Label>
      <Label x={0} y={120} anchor="start" strong>Counts?</Label>
      {exampleMinutes.map((m, i) => {
        const x = left + i * pitch;
        return (
          <g key={m.time}>
            <Label x={x + 22} y={18}>{m.time}</Label>
            <AmountWide x={x + 22} y={50} bytes={m.phone} />
            <AmountWide x={x + 22} y={78} bytes={m.laptop} />
            <Cell x={x} y={98} w={44} h={36} verdict={m.verdict} text={verdictText[m.verdict].short} />
          </g>
        );
      })}
    </Canvas>
  );
}

function AmountWide({ x, y, bytes }: { x: number; y: number; bytes: number }) {
  return (
    <text x={x} y={y} textAnchor="middle" className="fill-foreground text-[11.5px]">
      {amount(bytes)}
    </text>
  );
}

function Narrow() {
  return (
    <Canvas w={320} h={24 + exampleMinutes.length * 32}>
      <Label x={0} y={14} anchor="start" strong>Time</Label>
      <Label x={108} y={14} anchor="end" strong>Phone</Label>
      <Label x={168} y={14} anchor="end" strong>Laptop</Label>
      <Label x={184} y={14} anchor="start" strong>Counts?</Label>
      {exampleMinutes.map((m, i) => {
        const y = 24 + i * 32;
        return (
          <g key={m.time}>
            <Label x={0} y={y + 18} anchor="start">{m.time}</Label>
            <text x={108} y={y + 18} textAnchor="end" className="fill-foreground text-[12px]">{amount(m.phone)}</text>
            <text x={168} y={y + 18} textAnchor="end" className="fill-foreground text-[12px]">{amount(m.laptop)}</text>
            <Cell x={184} y={y} w={135} h={28} verdict={m.verdict} text={verdictText[m.verdict].long} />
          </g>
        );
      })}
    </Canvas>
  );
}

export function MinutesDiagram() {
  return (
    <Figure
      label={`Twelve example minutes of YouTube on a phone and a laptop; ${exampleCounted} of them count`}
      text={
        <ol aria-label="Example minutes">
          {exampleMinutes.map((m) => (
            <li key={m.time}>
              {m.time}: phone {formatBytes(m.phone)}, laptop {formatBytes(m.laptop)}. {verdictText[m.verdict].long}.
            </li>
          ))}
        </ol>
      }
      caption={`Data one person downloads from YouTube's video addresses, per minute. ${exampleCounted} of ${exampleMinutes.length} minutes count.`}
      wide={<Wide />}
      narrow={<Narrow />}
    />
  );
}
