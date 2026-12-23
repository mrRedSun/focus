import { Canvas, Figure, Frame, Label, Mark, Node, Wire } from "./parts";

const rows = [
  { device: { title: "Your phone", sub: "quota used" }, address: { title: "203.0.113.10", sub: "only Reddit" }, ok: false },
  { device: { title: "Your phone", sub: "quota used" }, address: { title: "198.51.100.7", sub: "many websites" }, ok: true },
  { device: { title: "Other phone", sub: "another person" }, address: { title: "203.0.113.10", sub: "only Reddit" }, ok: true },
];

interface Layout {
  w: number;
  box: number;
  router: { x: number; w: number };
}

function Drawing({ w, box, router }: Layout) {
  const right = w - 8 - box;
  const middle = router.x + router.w / 2;
  return (
    <Canvas w={w} h={264}>
      <Frame {...router} y={8} h={248} title="Router" />
      {rows.map((r, i) => {
        const y = 40 + i * 72;
        const line = y + 26;
        return (
          <g key={`${r.device.title} ${r.address.title}`}>
            <Node x={8} y={y} w={box} h={52} {...r.device} />
            <Node x={right} y={y} w={box} h={52} {...r.address} tone={r.address.sub === "only Reddit" ? "group" : "quiet"} />
            {r.ok ? (
              <Wire points={[[8 + box, line], [right, line]]} flow={i * 0.8} />
            ) : (
              <Wire points={[[8 + box, line], [middle - 12, line]]} tone="blocked" />
            )}
            <Mark x={middle} y={line} ok={r.ok} />
            <Label x={middle} y={line + 27} halo={false}>{r.ok ? "passes" : "rejected"}</Label>
          </g>
        );
      })}
    </Canvas>
  );
}

export function BlockDiagram() {
  return (
    <Figure
      label="The router rejects one device and address pair and lets the others pass"
      text={
        <ul>
          <li>Your phone to 203.0.113.10, an address only Reddit uses: rejected.</li>
          <li>Your phone to 198.51.100.7, an address many websites use: passes.</li>
          <li>Another person's phone to 203.0.113.10: passes.</li>
        </ul>
      }
      caption="A block is a list of pairs: this device, this address. Everything else passes. The addresses are invented."
      wide={<Drawing w={640} box={176} router={{ x: 256, w: 128 }} />}
      narrow={<Drawing w={320} box={108} router={{ x: 128, w: 64 }} />}
    />
  );
}
