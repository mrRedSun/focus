import { useCollectorStatus } from "@/features/collector/queries";
import { InfoCard } from "../components/InfoCard";
import { LiveGroups } from "../components/LiveCard";
import { PageLink, Row, Section } from "../components/Section";
import { describeInterval, describeLimit, describeMode } from "../describe";
import { PathDiagram } from "../diagrams/PathDiagram";
import { rawDays, sharedRetentionDays } from "../rules";

export function PathSection() {
  const poll = useCollectorStatus().data?.poll_interval_sec;
  return (
    <Section
      id="path"
      lead="The router knows which addresses each device talks to, how much data comes back, and which names were looked up. focus reads this and turns it into minutes."
    >
      <Row
        title="From your device to a counted minute"
        text={
          <>
            <ol>
              <li>
                Your device asks for the address of a name, such as <code>www.reddit.com</code>. AdGuard, the DNS server
                on the router, answers and writes the answer to its log.
              </li>
              <li>
                Your device connects to that address. The router counts the bytes of every connection.
              </li>
              <li>
                focus reads the log and the counters {poll ? describeInterval(poll) : "about once a minute"}. We
                call one such reading a poll.
              </li>
              <li>focus finds the website behind each address, counts the minutes and compares them with the quota.</li>
              <li>If the quota is used and the group is set to block, focus sends a list of blocks to the router.</li>
            </ol>
            <p>
              A group is a set of websites with one quota. This page uses Reddit and YouTube as examples. Your own groups
              are on the <PageLink to="/groups">Groups</PageLink> page.
            </p>
          </>
        }
        visual={<PathDiagram />}
        aside={
          <LiveGroups title="Your groups now" describe={(g) => `${describeLimit(g)}, ${describeMode(g)}`} />
        }
      />
      <Row
        title="What focus can see, and what it keeps"
        text={
          <>
            <p>
              focus sees three things: addresses, amounts of data, and looked-up names. Websites use HTTPS, so the content
              is encrypted. focus cannot see pages, posts, videos, searches or messages.
            </p>
            <p>
              It reads the whole DNS log to learn addresses. It does not store which device looked up which name. AdGuard
              keeps its own log on the router, and focus does not change that log.
            </p>
          </>
        }
        visual={
          <div className="grid gap-4 md:grid-cols-2">
            <InfoCard title="focus stores">
              <ul>
                <li>
                  For each assigned device, group and minute: the amount of data, and whether a shared or music name was
                  looked up. Kept {rawDays} days.
                </li>
                <li>For each person and group: counted minutes and blocks. Kept about a year.</li>
                <li>For each device: its address, names, model, owner and when it was last seen.</li>
                <li>
                  The shared address list: which address belongs to which group. For other addresses, only the
                  address and a time. Kept {sharedRetentionDays} days by default after the last lookup.
                </li>
                <li>Your practice results and earned minutes.</li>
              </ul>
            </InfoCard>
            <InfoCard title="focus does not store">
              <ul>
                <li>Pages, posts, videos or messages. It never sees them.</li>
                <li>Which device looked up which name.</li>
                <li>How much data a device uses on websites outside your groups.</li>
                <li>Minutes or data of devices without an owner. It keeps only when they last used each group.</li>
                <li>Anything about an ignored device beyond its address and your choices for it.</li>
              </ul>
            </InfoCard>
          </div>
        }
      />
    </Section>
  );
}
