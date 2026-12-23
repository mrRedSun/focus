import type { ReactNode } from "react";
import { Card, CardContent } from "@/components/ui/card";
import { Section, PageLink } from "../components/Section";
import { backfillMin, blockLifetimePolls } from "../rules";

interface Limit {
  cause: string;
  why: string;
  notice: string;
  where: ReactNode;
}

const limits: Limit[] = [
  {
    cause: "AdGuard writes its log late",
    why: `AdGuard collects answers and writes them in batches. focus keeps the data of unknown connections for ${backfillMin} minutes by default and waits for the answer.`,
    notice: "Minutes appear a few minutes late, at the time when they happened. A block can start late too.",
    where: (
      <>
        <PageLink to="/collector">Collector</PageLink>, Late attribution
      </>
    ),
  },
  {
    cause: "The device has no owner",
    why: "It is new, or it has a new Wi-Fi address that focus did not recognise.",
    notice: "Nothing is counted or blocked on this device.",
    where: (
      <>
        <PageLink to="/devices">Devices</PageLink>, Unassigned
      </>
    ),
  },
  {
    cause: "Mobile data, or a VPN for all traffic",
    why: "The traffic does not pass the home router, or the router sees only the VPN server.",
    notice: "No minutes and no data for that time.",
    where: "No page can show it. Devices shows when focus last saw the device use a group.",
  },
  {
    cause: "Ambiguous addresses",
    why: "Another website uses the same address, so focus does not count it.",
    notice: "You used the website, but there are too few minutes or none.",
    where: (
      <>
        <PageLink to="/history">History</PageLink>, Ambig. column; <PageLink to="/collector">Collector</PageLink>, Collisions
      </>
    ),
  },
  {
    cause: "Very short connections",
    why: "A connection that starts and disappears from the router's table between two polls is never seen.",
    notice: "Slightly less data than in reality. A minute close to the threshold can be missed.",
    where: (
      <>
        <PageLink to="/collector">Collector</PageLink>, New flows
      </>
    ),
  },
  {
    cause: "focus cannot reach the router",
    why: `If more than ${blockLifetimePolls} poll intervals pass without a successful poll, focus does not count the data of that time.`,
    notice: "A hole in the timeline of all devices.",
    where: (
      <>
        <PageLink to="/collector">Collector</PageLink>, Polling
      </>
    ),
  },
];

export function LimitsSection() {
  return (
    <Section
      id="limits"
      lead="focus works with what the router can see, so some minutes come late and some are missed. If it is not sure, it does not count."
    >
      <Card className="py-2">
        <CardContent className="px-5">
          <table className="block w-full text-left text-sm leading-6 lg:table">
            <thead className="sr-only lg:not-sr-only lg:table-header-group">
              <tr className="border-b [&>th]:py-3 [&>th]:pr-8 [&>th]:font-semibold">
                <th scope="col">Cause</th>
                <th scope="col">Why</th>
                <th scope="col">What you notice</th>
                <th scope="col">Where to look</th>
              </tr>
            </thead>
            <tbody className="block lg:table-row-group">
              {limits.map((l) => (
                <tr
                  key={l.cause}
                  className="grid gap-1 border-b py-4 align-top last:border-0 lg:table-row lg:[&>*]:py-3 lg:[&>*]:pr-8"
                >
                  <th scope="row" className="font-semibold lg:w-[20%]">
                    {l.cause}
                  </th>
                  <td className="text-muted-foreground lg:w-[32%]">{l.why}</td>
                  <td className="lg:w-[26%]">{l.notice}</td>
                  <td>{l.where}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>
    </Section>
  );
}
