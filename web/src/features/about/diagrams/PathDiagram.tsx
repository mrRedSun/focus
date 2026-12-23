import { Canvas, Figure, Frame, Label, Node, Wire } from "./parts";

const steps = [
  { title: "1. Names", sub: "address → website" },
  { title: "2. Minutes", sub: "data → counted minutes" },
  { title: "3. Quota", sub: "is the limit reached?" },
];

function Wide() {
  return (
    <Canvas w={640} h={344}>
      <Node x={8} y={44} w={128} h={132} title="Your device" sub="phone, laptop" />
      <Frame x={216} y={8} w={208} h={188} title="Router" />
      <Node x={228} y={44} w={184} h={56} title="AdGuard" sub="answers and logs names" />
      <Node x={228} y={120} w={184} h={56} title="Connection counters" sub="bytes per address" />
      <Node x={504} y={120} w={128} h={56} title="Website" sub="on the internet" />
      <Wire points={[[136, 72], [228, 72]]} flow={0} />
      <Wire points={[[504, 148], [412, 148]]} flow={1} />
      <Wire points={[[228, 148], [136, 148]]} flow={1.5} />
      <Label x={176} y={62}>names</Label>
      <Label x={464} y={138}>data</Label>
      <Label x={176} y={138}>data</Label>
      <Frame x={8} y={244} w={624} h={92} title="focus server" />
      {steps.map((s, i) => (
        <Node key={s.title} x={20 + i * 212} y={272} w={176} h={52} {...s} tone={i === 2 ? "plain" : "group"} />
      ))}
      <Wire points={[[196, 298], [232, 298]]} />
      <Wire points={[[408, 298], [444, 298]]} />
      <Wire points={[[256, 196], [256, 220], [132, 220], [132, 272]]} flow={0.5} />
      <Wire points={[[532, 272], [532, 220], [384, 220], [384, 196]]} tone="blocked" />
      <Label x={194} y={212}>log and counters</Label>
      <Label x={458} y={212}>blocks</Label>
    </Canvas>
  );
}

function Narrow() {
  return (
    <Canvas w={320} h={472}>
      <Node x={8} y={8} w={136} h={56} title="Your device" sub="phone, laptop" />
      <Node x={176} y={8} w={136} h={56} title="Website" sub="on the internet" />
      <Frame x={8} y={116} w={304} h={104} title="Router" />
      <Node x={20} y={148} w={132} h={60} title="AdGuard" sub="logs names" />
      <Node x={168} y={148} w={132} h={60} title="Counters" sub="bytes per address" />
      <Wire points={[[100, 64], [100, 148]]} flow={0} />
      <Wire points={[[268, 64], [268, 148]]} flow={1} />
      <Wire points={[[208, 148], [208, 90], [128, 90], [128, 64]]} flow={1.5} />
      <Label x={92} y={96} anchor="end">names</Label>
      <Label x={168} y={84}>data</Label>
      <Frame x={8} y={272} w={304} h={192} title="focus server" />
      {steps.map((s, i) => (
        <Node key={s.title} x={20} y={304 + i * 52} w={232} h={44} {...s} tone={i === 2 ? "plain" : "group"} />
      ))}
      <Wire points={[[128, 220], [128, 304]]} flow={0.5} />
      <Wire points={[[252, 430], [284, 430], [284, 220]]} tone="blocked" />
      <Label x={120} y={250} anchor="end">log and counters</Label>
      <Label x={276} y={250} anchor="end">blocks</Label>
    </Canvas>
  );
}

export function PathDiagram() {
  return (
    <Figure
      label="The path from your device through the router to the website, and from the router to focus and back"
      text={
        <ol>
          <li>Your device asks AdGuard on the router for the address of a name. AdGuard answers and logs it.</li>
          <li>The data goes from the website through the router to your device. The router counts the bytes per address.</li>
          <li>focus reads the log and the counters, finds the website, counts minutes and compares them with the quota.</li>
          <li>If the quota is used and blocking is on, focus sends blocks to the router.</li>
        </ol>
      }
      caption="focus is beside the path, never on it. If focus stops, your internet connection goes on."
      wide={<Wide />}
      narrow={<Narrow />}
    />
  );
}
