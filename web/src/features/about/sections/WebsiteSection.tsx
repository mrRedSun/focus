import { useCollectorStatus } from "@/features/collector/queries";
import { domainClasses } from "@/features/groups/domain-classes";
import { useGroups } from "@/features/groups/queries";
import type { DomainClass } from "@/features/groups/types";
import { InfoCard } from "../components/InfoCard";
import { LiveCard, LiveItem, LiveList } from "../components/LiveCard";
import { PageLink, Row, Section } from "../components/Section";
import { NameDiagram } from "../diagrams/NameDiagram";
import { addressHoldMin, maxCauses, sharedMinSightings, sharedRetentionDays } from "../rules";

// What each class means for counting: internal/domain/group.go (Class),
// internal/attribution/attribution.go (Tracker.Observe and Lookup).
const meaning: Record<DomainClass, string> = {
  strong: "The servers behind this name serve only this group, or almost only. Data from them counts.",
  shared:
    "The servers behind this name also serve other things. YouTube's web page, for example, shares servers with Gmail. The lookup shows that the website is in use, but data from these servers never counts.",
  exempt_marker:
    "A lookup of this name shows that the device plays music. Minutes with little data are then not counted.",
  cohosted:
    "Another service on the group's own servers, such as Chrome downloads on YouTube's video servers. The lookup teaches focus the address, but the device that made it is not charged for that data.",
};

function KnownAddresses() {
  const collector = useCollectorStatus();
  return (
    <LiveCard title="Addresses focus knows now" query={collector}>
      {({ shared }) =>
        shared.groups.length === 0 ? (
          <p className="text-muted-foreground">No groups yet, so there is nothing to learn addresses for.</p>
        ) : (
          <>
            <LiveList>
              {shared.groups.map((g) => (
                <LiveItem key={g.group_id} name={g.name}>
                  {g.exclusive} {g.exclusive === 1 ? "address is" : "addresses are"} only {g.name}. {g.ambiguous} more{" "}
                  {g.ambiguous === 1 ? "is" : "are"} ambiguous or seen too rarely.
                </LiveItem>
              ))}
            </LiveList>
            {!shared.fallback && (
              <p className="text-muted-foreground">The shared list is switched off for counting. focus still uses it for blocking.</p>
            )}
          </>
        )
      }
    </LiveCard>
  );
}

function ClassCards() {
  const groups = useGroups().data ?? [];
  return (
    <div className="grid gap-4 md:grid-cols-2">
      {domainClasses.map((c) => (
        <InfoCard key={c.value} title={c.label}>
          <p>{meaning[c.value]}</p>
          {groups.map((g) => {
            const names = g.domains.filter((d) => d.class === c.value).map((d) => d.suffix);
            return (
              names.length > 0 && (
                <p key={g.id} className="break-words text-muted-foreground">
                  <span className="font-semibold text-foreground">{g.name}:</span> {names.join(", ")}
                </p>
              )
            );
          })}
        </InfoCard>
      ))}
    </div>
  );
}

export function WebsiteSection() {
  return (
    <Section
      id="which-website"
      lead="focus learns it from DNS answers. If your device asks for a Reddit name and gets an address, that address is Reddit for this device."
    >
      <Row
        title="From a name to an address to a website"
        text={
          <>
            <ol>
              <li>
                Your device asks where <code>www.reddit.com</code> is. The name can point to another name first. focus
                follows these steps to the final address.
              </li>
              <li>
                focus remembers the address for this device as long as the DNS answer is valid, and at least{" "}
                {addressHoldMin} minutes by default.
              </li>
              <li>
                When this device connects to the address, focus counts the connection as Reddit. The connection stays
                Reddit until it closes, even after hours, unless the address becomes ambiguous.
              </li>
            </ol>
            <p>
              Sometimes the same address also answers a name that is not one of the group's strong names. Then focus cannot
              tell which website the data belongs to. The address is ambiguous, and its data is not counted.
            </p>
            <p>
              Many websites share the servers of a CDN, a company that delivers their files. focus never takes a whole CDN
              as Reddit. It looks at single addresses and leaves out those that other websites use too.
            </p>
            <p>
              The <PageLink to="/collector">Collector</PageLink> page lists the names that make addresses ambiguous, under
              Collisions. If a name there belongs to the same service, add it to the group.
            </p>
          </>
        }
        visual={<NameDiagram />}
        aside={<KnownAddresses />}
      />
      <Row
        title="The four kinds of names"
        text={
          <>
            <p>
              Each domain in a group has a kind. You choose it on the <PageLink to="/groups">Groups</PageLink> page. Only
              strong names make data count.
            </p>
            <p>
              A domain also covers everything under it: <code>reddit.com</code> covers <code>www.reddit.com</code>. If two
              entries fit, the longer one wins, so <code>music.youtube.com</code> can have another kind than{" "}
              <code>youtube.com</code>.
            </p>
          </>
        }
        visual={<ClassCards />}
      />
      <Row
        title="Devices whose lookups focus cannot see"
        text={
          <>
            <p>
              Some devices do not ask AdGuard. A work VPN brings its own DNS, and a browser can use its own encrypted DNS.
              focus then sees the connection and its address, but no name.
            </p>
            <p>
              For these connections focus uses the shared list. It learns this list from the DNS answers of all devices on
              the home network, also from devices without an owner. The list says which address belongs to which group. It
              does not record who looked it up.
            </p>
            <p>If the device made its own lookup, that result always wins over the shared list.</p>
          </>
        }
        visual={
          <InfoCard title="The shared list is used for an address only if">
            <ul>
              <li>
                at least {sharedMinSightings} lookups (default) of the group's strong or co-hosted names gave this
                address, at different times;
              </li>
              <li>
                in the last {sharedRetentionDays} days (default), no other name gave it: no name of another group, no name
                outside your groups, no shared name and no exempt marker.
              </li>
            </ul>
            <p className="text-muted-foreground">
              For addresses of your groups, focus also keeps up to {maxCauses} other site names that gave the same
              address. It needs them for the Collisions list. It does not keep which device asked.
            </p>
          </InfoCard>
        }
      />
    </Section>
  );
}
