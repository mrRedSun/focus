import { blockLifetimePolls } from "../rules";
import { Bar, Canvas, Figure, Label, Mark, Wire } from "./parts";

const refreshes = [0, 1, 2, 3];
/** focus stops between two polls. */
const stop = 3.5;
const end = (refreshes.at(-1) ?? 0) + blockLifetimePolls;

function Drawing({ w, unit }: { w: number; unit: number }) {
  const x = (polls: number) => 8 + polls * unit;
  return (
    <Canvas w={w} h={212}>
      <Label x={8} y={14} anchor="start" strong>focus sends the block at every poll</Label>
      <Wire points={[[x(0), 36], [x(stop), 36]]} arrow={false} />
      {refreshes.map((r) => (
        <circle key={r} cx={x(r) + 4} cy={36} r={4} className="fill-foreground" />
      ))}
      <Mark x={x(stop)} y={36} ok={false} />
      <Label x={x(stop) + 20} y={40} anchor="start">focus stops</Label>
      <Label x={8} y={76} anchor="start" strong>{`each one lives for ${blockLifetimePolls} polls`}</Label>
      {refreshes.map((r) => (
        <Bar key={r} x={x(r)} y={88 + r * 14} w={blockLifetimePolls * unit} h={8} tone="quiet" />
      ))}
      <Label x={8} y={164} anchor="start" strong>on the router</Label>
      <Bar x={x(0)} y={174} w={end * unit} h={12} tone="blocked" />
      <Bar x={x(end)} y={174} w={unit} h={12} tone="plain" />
      <Label x={8} y={206} anchor="start">blocked</Label>
      <Label x={x(end + 1)} y={206} anchor="end">open again</Label>
    </Canvas>
  );
}

export function LifetimeDiagram() {
  return (
    <Figure
      label="A block is refreshed at every poll and ends by itself when focus stops"
      text={
        <ol>
          <li>focus sends the block to the router at every poll. Each time it lives for {blockLifetimePolls} polls.</li>
          <li>focus stops. Nothing refreshes the block any more.</li>
          <li>The last lifetime ends and the website is open again.</li>
        </ol>
      }
      caption="The router removes the block without help from focus."
      wide={<Drawing w={640} unit={89} />}
      narrow={<Drawing w={320} unit={43} />}
    />
  );
}
