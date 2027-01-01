import { useCollectorStatus } from "@/features/collector/queries";
import type { Group } from "@/features/groups/types";
import { InfoCard } from "../components/InfoCard";
import { LiveGroups } from "../components/LiveCard";
import { PageLink, Row, Section } from "../components/Section";
import { describeBlockEnd, describeLimit, describeReward, describeSeconds } from "../describe";
import { BlockDiagram } from "../diagrams/BlockDiagram";
import { LifetimeDiagram } from "../diagrams/LifetimeDiagram";
import { blockLifetimePolls, blockLifetimeSec, gameLimitMin, gameRounds, maxBlockedAddresses, questionPoints, roundQuestions, starPercents } from "../rules";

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
              <li>you earn minutes, until you have used them;</li>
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
              Once the quota is used, you can earn more minutes on the <PageLink to="/practice">Practice</PageLink> page. There are four
              games: Multiplication, Flags (whose flag is this?), Capitals, and Mixed with all three. A game has {gameRounds}{" "}
              rounds of {roundQuestions} questions, each round harder, and must be finished within {gameLimitMin} minutes.
            </p>
            <p>
              Every question has a clock. A right first answer gives {questionPoints.right} points and up to {questionPoints.speed} more
              for speed. A wrong answer, or a clock that runs out, gives none: the question comes back later, without a clock,
              until you know the answer.
            </p>
            <p>
              The score gives stars: {starPercents.join(", ").replace(/, (\d+)$/, " and $1")}% of all points are one to {starPercents.length} stars.
              Each star is one part in {starPercents.length} of the group's minutes, rounded up. Without a star nothing is
              earned, and the game does not count as a rewarded one.
            </p>
            <p>
              Earned minutes are added to your allowance: with a limit of 30 minutes and 4 earned, you have 34. The block ends
              on all your devices and comes back when you have used them. No clock runs while you do something else. Wins add
              up. Minutes counted during the block, before you won, do not use up what you earn. A daily quota starts again
              with its plain limit at the reset; with a moving window, earned minutes count for the length of one window.
            </p>
            <p>
              A game earns minutes only if you start it in Enforce mode while the quota is used. In Shadow mode, or after the
              daily number of rewarded games, it is only practice.
            </p>
          </>
        }
        visual={<LiveGroups title="What a game earns" describe={describeReward} />}
      />
    </Section>
  );
}
