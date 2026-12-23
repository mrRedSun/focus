import { silentMin } from "../rules";
import { Bar, Canvas, Figure, Label, Node, Wire } from "./parts";

const name = "“juniper-laptop”";

function Wide() {
  const change = 264;
  const ask = 376;
  const known = 500;
  return (
    <Canvas w={640} h={208} top={28}>
      <Node x={8} y={40} w={132} h={52} title="Old address" sub="02:00:…:00:0a" />
      <Node x={8} y={116} w={132} h={52} title="New address" sub="02:00:…:00:0b" />
      {[change, known].map((x) => (
        <Wire key={x} points={[[x, 36], [x, 192]]} tone="quiet" dashed arrow={false} />
      ))}
      <Wire points={[[ask, 142], [ask, 192]]} tone="quiet" dashed arrow={false} />
      <Bar x={156} y={60} w={change - 156} h={12} tone="group" />
      <Wire points={[[change + 6, 66], [known - 6, 66]]} tone="quiet" dashed arrow={false} />
      <Label x={210} y={50}>counted for you</Label>
      <Label x={382} y={50}>{`silent for about ${silentMin} minutes`}</Label>
      <Bar x={change} y={136} w={known - change} h={12} tone="quiet" />
      <Bar x={known} y={136} w={632 - known} h={12} tone="group" />
      <Label x={382} y={126}>no owner, not counted</Label>
      <Label x={566} y={126}>counted for you</Label>
      <Label x={change} y={210} strong>Address changes</Label>
      <Label x={ask + 8} y={210} strong>focus asks its name</Label>
      <Label x={ask + 8} y={228}>{name}</Label>
      <Label x={known + 8} y={210} anchor="start" strong>Recognised</Label>
      <Label x={known + 8} y={228} anchor="start">same name</Label>
    </Canvas>
  );
}

function Narrow() {
  const events = [
    { y: 104, title: "Address changes", sub: "no owner yet, not counted" },
    { y: 184, title: "focus asks its name", sub: name },
    { y: 288, title: "Recognised: same name", sub: `old one silent for ${silentMin} minutes` },
  ];
  return (
    <Canvas w={320} h={352}>
      <Label x={24} y={14} strong>Old</Label>
      <Label x={76} y={14} strong>New</Label>
      <Bar x={18} y={28} w={12} h={76} tone="group" />
      <Wire points={[[24, 110], [24, 282]]} tone="quiet" dashed arrow={false} />
      <Bar x={70} y={104} w={12} h={184} tone="quiet" />
      <Bar x={70} y={288} w={12} h={56} tone="group" />
      <Label x={120} y={60} anchor="start">old one is counted for you</Label>
      {events.map((e) => (
        <g key={e.title}>
          <Wire points={[[88, e.y], [112, e.y]]} tone="quiet" arrow={false} />
          <Label x={120} y={e.y + 4} anchor="start" strong>{e.title}</Label>
          <Label x={120} y={e.y + 22} anchor="start">{e.sub}</Label>
        </g>
      ))}
      <Label x={120} y={336} anchor="start">new one is counted for you</Label>
    </Canvas>
  );
}

export function NewAddressDiagram() {
  return (
    <Figure
      label="A laptop comes back with a new Wi-Fi address and focus recognises it by its name"
      text={
        <ol>
          <li>The laptop uses its old address. Its minutes are counted for you.</li>
          <li>The laptop changes to a new address. The old one goes silent. The new one has no owner, so nothing is counted.</li>
          <li>focus asks the device at the new address for its name. It answers {name}, the name your laptop gave before.</li>
          <li>When the old address has been silent for about {silentMin} minutes, focus assigns the new address to you. Counting starts again.</li>
        </ol>
      }
      caption="Time runs from the old address to the new one. The minutes in the grey part are lost."
      wide={<Wide />}
      narrow={<Narrow />}
    />
  );
}
