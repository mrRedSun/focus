import { useCollectorStatus } from "@/features/collector/queries";
import type { Group } from "@/features/groups/types";
import { InfoCard } from "../components/InfoCard";
import { LiveGroups } from "../components/LiveCard";
import { PageLink, Row, Section } from "../components/Section";
import { describeBlockEnd, describeLimit, describeReward, describeSeconds } from "../describe";
import { BlockDiagram } from "../diagrams/BlockDiagram";
import { LifetimeDiagram } from "../diagrams/LifetimeDiagram";
import { blockLifetimePolls, blockLifetimeSec, maxBlockedAddresses, roundLimitMin, roundQuestions } from "../rules";

function blockingOf(g: Group): string {
  return g.mode === "enforce"
    ? `Blocking (Enforce). After ${describeLimit(g)}, blocked ${describeBlockEnd(g)}.`
    : `Measuring only (Shadow). After ${describeLimit(g)}, the Today page shows that it would be blocked ${describeBlockEnd(g)}.`;
}

export function BlockingSection() {
  const collector = useCollectorStatus().data;
  const lifetime = collector && describeSeconds(blockLifetimeSec(collector.poll_interval_sec));
  const sightings = collector?.enforcement.min_sightings;
  return (
    <Section
      id="blocking"
      lead="When the quota is used and the group is set to Enforce, the router rejects connections from your devices to the group's addresses."
    >
      <Row
        title="What exactly is blocked"
        text={
          <>
            <p>
              A block is a pair: one device and one address. The router rejects only these pairs, also for connections
              that are already open. It never blocks an address range or a whole CDN, and it does not block names in DNS.
            </p>
            <p>
              Blocking needs more proof than counting. An address must be on the shared list for this group alone. It also
              needs{" "}
              {sightings
                ? `at least ${sightings} ${sightings === 1 ? "lookup" : "lookups"} of a strong name`
                : "several lookups of a strong name"}
              . focus blocks at most {maxBlockedAddresses} addresses per group.
            </p>
            <p>
              So a website can be counted and still open in part, because focus does not know some of its addresses well
              enough. The <PageLink to="/">Today</PageLink> page shows which addresses the router confirmed, or why nothing
              is blocked.
            </p>
            <p>
              A group in Shadow mode is only measured. The Today page then shows when a block would start. New groups start
              in this mode.
            </p>
          </>
        }
        visual={<BlockDiagram />}
        aside={<LiveGroups title="Blocking in your groups" describe={blockingOf} />}
      />
      <Row
        title="Blocks end by themselves"
        text={
          <>
            <p>
              Each block has a short lifetime of {blockLifetimePolls} polls{lifetime ? `, now ${lifetime}` : ""}. While the
              quota is used, focus sends it again at every poll. If focus or its connection to the router fails, the last
              block runs out and the website is open again.
            </p>
            <p>
              A quota is counted per day or in a moving time window. A daily quota starts again at the group's reset time.
              With a moving window, the block lasts a fixed time, and then counting starts from zero.
            </p>
          </>
        }
        visual={<LifetimeDiagram />}
        aside={
          <InfoCard title="A block ends when">
            <ul>
              <li>the quota resets, or the fixed block time is over;</li>
              <li>you earn a break, for a few minutes;</li>
              <li>the group is set to Shadow;</li>
              <li>a change to the quota or to the owner of a device lifts it;</li>
              <li>focus stops and the lifetime runs out.</li>
            </ul>
          </InfoCard>
        }
      />
      <Row
        title="Earning minutes"
        text={
          <>
            <p>
              During a block you can earn a break on the <PageLink to="/practice">Practice</PageLink> page. A round has{" "}
              {roundQuestions} multiplication questions and a limit of {roundLimitMin} minutes. A wrong answer comes back later. You win when all
              questions are answered correctly.
            </p>
            <p>
              A won round opens the group for all your devices for a few minutes. The break never goes past the end of the
              block. Minutes you use in a break are still counted.
            </p>
            <p>
              A round earns a break only if you start it in Enforce mode while the quota is used. In Shadow mode, or after the daily
              number of rewarded rounds, it is only practice.
            </p>
          </>
        }
        visual={<LiveGroups title="What a won round earns" describe={describeReward} />}
      />
    </Section>
  );
}
