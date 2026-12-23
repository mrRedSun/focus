import type { ReactNode } from "react";
import { InfoCard } from "../components/InfoCard";
import { PageLink, Section } from "../components/Section";

const checks: { title: string; text: ReactNode }[] = [
  {
    title: "1. The device has an owner",
    text: (
      <>
        Look at Unassigned on the <PageLink to="/devices">Devices</PageLink> page. If your device is there, assign it. Counting starts at that moment.
      </>
    ),
  },
  {
    title: "2. The device uses the home network",
    text: "Mobile data is invisible to focus, and so is a VPN that carries all traffic. Turn them off and try again.",
  },
  {
    title: "3. focus reads the router",
    text: (
      <>
        Polling on the <PageLink to="/collector">Collector</PageLink> page must say Ready, and the last success must be
        recent.
      </>
    ),
  },
  {
    title: "4. A few minutes have passed",
    text: "AdGuard writes its log in batches. The minutes then appear at the time when they happened.",
  },
  {
    title: "5. The address is not ambiguous",
    text: (
      <>
        Look at the Ambig. column on the <PageLink to="/history">History</PageLink> page. Then open Collisions on the{" "}
        <PageLink to="/collector">Collector</PageLink> page. Add a listed domain to the group if it is the same service.
      </>
    ),
  },
  {
    title: "6. There was enough data",
    text: (
      <>
        <PageLink to="/devices">Devices</PageLink> shows the data of the last 24 hours. If there is data but no minutes,
        compare it with the threshold on the <PageLink to="/groups">Groups</PageLink> page.
      </>
    ),
  },
];

export function ChecklistSection() {
  return (
    <Section id="not-counted" lead="Each line must be true. Check them in this order; the first one is the most common reason.">
      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        {checks.map((c) => (
          <InfoCard key={c.title} title={c.title}>
            <p>{c.text}</p>
          </InfoCard>
        ))}
      </div>
    </Section>
  );
}
