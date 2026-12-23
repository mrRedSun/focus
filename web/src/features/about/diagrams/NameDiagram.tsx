import { Canvas, Figure, Label, Node, Wire } from "./parts";

const reddit = { title: "203.0.113.10", sub: "only Reddit names" };
const mixed = { title: "203.0.113.20", sub: "Reddit and other" };
const other = { title: "198.51.100.7", sub: "no Reddit name" };
const counted = { title: "Reddit", sub: "download counts", tone: "group" } as const;
const ambiguous = { title: "Ambiguous", sub: "not counted", tone: "unclear" } as const;
const unknown = { title: "Not in a group", sub: "not counted", tone: "quiet" } as const;

function Wide() {
  const name = { x: 8, w: 184 };
  const address = { x: 248, w: 144, h: 56 };
  const verdict = { x: 448, w: 184, h: 56 };
  return (
    <Canvas w={640} h={304}>
      <Label x={8} y={18} anchor="start">Name your device looks up</Label>
      <Label x={248} y={18} anchor="start">Address it gets</Label>
      <Label x={448} y={18} anchor="start">What focus decides</Label>
      <Node {...name} y={32} h={56} title="www.reddit.com" sub="→ reddit.map.fastly.net" />
      <Node {...address} y={32} {...reddit} />
      <Node {...verdict} y={32} {...counted} />
      <Wire points={[[192, 60], [248, 60]]} flow={0} />
      <Wire points={[[392, 60], [448, 60]]} tone="group" />
      <Node {...name} y={116} h={44} title="i.redd.it" />
      <Node {...name} y={172} h={44} title="shop.example" />
      <Node {...address} y={138} {...mixed} />
      <Node {...verdict} y={138} {...ambiguous} />
      <Wire points={[[192, 138], [220, 138], [220, 156], [248, 156]]} flow={1} />
      <Wire points={[[192, 194], [220, 194], [220, 176], [248, 176]]} flow={1} />
      <Wire points={[[392, 166], [448, 166]]} tone="unclear" />
      <Node {...name} y={240} h={56} title="news.example" />
      <Node {...address} y={240} {...other} />
      <Node {...verdict} y={240} {...unknown} />
      <Wire points={[[192, 268], [248, 268]]} flow={2} />
      <Wire points={[[392, 268], [448, 268]]} tone="quiet" />
    </Canvas>
  );
}

function Narrow() {
  const name = { x: 8, w: 136 };
  const address = { x: 180, w: 132, h: 56 };
  const verdict = { x: 180, w: 132, h: 52 };
  const down = (y: number) => [[246, y], [246, y + 24]] as const;
  return (
    <Canvas w={320} h={500}>
      <Label x={8} y={14} anchor="start">Name</Label>
      <Label x={180} y={14} anchor="start">Address, then result</Label>
      <Node {...name} y={24} h={56} title="www.reddit.com" sub="→ …map.fastly.net" />
      <Node {...address} y={24} {...reddit} />
      <Node {...verdict} y={104} {...counted} />
      <Wire points={[[144, 52], [180, 52]]} flow={0} />
      <Wire points={down(80)} tone="group" />
      <Node {...name} y={188} h={44} title="i.redd.it" />
      <Node {...name} y={244} h={44} title="shop.example" />
      <Node {...address} y={210} {...mixed} />
      <Node {...verdict} y={290} {...ambiguous} />
      <Wire points={[[144, 210], [162, 210], [162, 228], [180, 228]]} flow={1} />
      <Wire points={[[144, 266], [162, 266], [162, 248], [180, 248]]} flow={1} />
      <Wire points={down(266)} tone="unclear" />
      <Node {...name} y={364} h={56} title="news.example" />
      <Node {...address} y={364} {...other} />
      <Node {...verdict} y={444} {...unknown} />
      <Wire points={[[144, 392], [180, 392]]} flow={2} />
      <Wire points={down(420)} tone="quiet" />
    </Canvas>
  );
}

export function NameDiagram() {
  return (
    <Figure
      label="How a looked-up name gives an address, and the address gives a website"
      text={
        <ul>
          <li>www.reddit.com points to reddit.map.fastly.net, which gives 203.0.113.10. Only Reddit names gave this address, so its download counts as Reddit.</li>
          <li>i.redd.it and shop.example both give 203.0.113.20. The address is ambiguous and is not counted.</li>
          <li>news.example gives 198.51.100.7. No group has this name, so it is not counted.</li>
        </ul>
      }
      caption="Three lookups by one device. The addresses and the .example names are invented."
      wide={<Wide />}
      narrow={<Narrow />}
    />
  );
}
