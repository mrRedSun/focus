import { useDevices } from "@/features/devices/queries";
import { deviceName, type DeviceListItem } from "@/features/devices/types";
import { usePeople } from "@/features/people/queries";
import { useSelectedPerson } from "@/features/people/useSelectedPerson";
import { InfoCard } from "../components/InfoCard";
import { LiveCard, LiveItem, LiveList } from "../components/LiveCard";
import { PageLink, Row, Section } from "../components/Section";
import { NewAddressDiagram } from "../diagrams/NewAddressDiagram";
import { silentMin } from "../rules";

function DeviceList({ devices, person }: { devices: DeviceListItem[]; person: { id: number; name: string } | undefined }) {
  const mine = devices.filter((d) => person !== undefined && d.person_id === person.id);
  const unassigned = devices.filter((d) => d.person_id === null && !d.ignored).length;
  return (
    <>
      {mine.length === 0 ? (
        <p className="text-muted-foreground">
          {person ? `${person.name} has no devices yet, so nothing is counted.` : "No person is selected."}
        </p>
      ) : (
        <LiveList>
          {mine.map((d) => (
            <LiveItem key={d.id} name={deviceName(d)}>
              {d.kind === "wireguard" ? "WireGuard tunnel address" : "Hardware address"}{" "}
              <span className="font-mono text-xs">{d.ident}</span>
              {d.recognised && ", recognised by its name"}
            </LiveItem>
          ))}
        </LiveList>
      )}
      <p>
        {unassigned === 0
          ? "No device is waiting for an owner."
          : `${unassigned} ${unassigned === 1 ? "device has" : "devices have"} no owner. Nothing is counted for ${unassigned === 1 ? "it" : "them"}.`}{" "}
        See the <PageLink to="/devices">Devices</PageLink> page.
      </p>
    </>
  );
}

function SelectedDevices() {
  const devices = useDevices();
  const people = usePeople();
  const { personId } = useSelectedPerson();
  const person = people.data?.find((p) => p.id === personId);
  return (
    <LiveCard title={person ? `Devices of ${person.name}` : "Your devices"} query={devices}>
      {(list) => <DeviceList devices={list} person={person} />}
    </LiveCard>
  );
}

export function PeopleSection() {
  return (
    <Section
      id="who-is-who"
      lead="focus knows devices, and you tell it who owns them. It recognises a device by its hardware address, and everything the device does counts for its owner."
    >
      <Row
        title="Devices and people"
        text={
          <>
            <ul>
              <li>
                At home, a device is its hardware address, also called MAC address. The router knows which device has which
                network address at the moment.
              </li>
              <li>
                Through the home WireGuard VPN, a device is its fixed tunnel address. The same phone can therefore appear
                twice: once at home and once in the tunnel. Assign both.
              </li>
              <li>All devices of one person share the quota.</li>
              <li>
                Without an owner nothing is counted and nothing is blocked. Counting starts when you assign the device.
                Earlier minutes cannot be recovered, because focus did not store them.
              </li>
            </ul>
          </>
        }
        visual={<SelectedDevices />}
      />
      <Row
        title="A device with a new address"
        text={
          <>
            <p>
              Phones and laptops can use a private Wi-Fi address and change it. For the router this is a new device. focus
              tries to find out who it is, so you do not have to assign it again.
            </p>
            <p>
              focus asks the device for its name with one small network question (mDNS), sent only to that device. If one
              of your devices gave the same name before, and nothing speaks against it, focus assigns the new address to
              you. This happens about {silentMin} minutes after the old address went silent.
            </p>
            <p>
              If it is wrong, press "Not this device" on the <PageLink to="/devices">Devices</PageLink> page. focus takes the
              owner away, deletes the per-minute data it stored for this device, and never assigns this address by itself
              again. Minutes that were counted for you more than an hour ago stay.
            </p>
          </>
        }
        visual={<NewAddressDiagram />}
        aside={
          <InfoCard title="All of this must be true">
            <ul>
              <li>The new address is a private one, and you never took its owner away.</li>
              <li>Its name is special, like "juniper-laptop".</li>
              <li>All assigned devices with this name belong to one person.</li>
              <li>They are not a different model, as far as focus knows.</li>
              <li>They sent nothing for {silentMin} minutes, and the new device is on the network.</li>
              <li>No other device without an owner has the same name on the network.</li>
              <li>You did not press "Not this device" for another device with this name.</li>
            </ul>
          </InfoCard>
        }
      />
      <Row
        title="When you have to do it yourself"
        text={
          <>
            <p>
              Assign the device on the <PageLink to="/devices">Devices</PageLink> page. The easiest way is to open the
              dashboard on that device and press "This is my device".
            </p>
            <p>
              That button works only if focus sees the home address of your device. Through another VPN, or from outside,
              focus sees the address of the VPN or of your internet connection. It cannot know which device is behind it.
              Switch the VPN off and use the home DNS, or choose the device from the list. The home WireGuard VPN works.
            </p>
            <p>If the server configuration names admins, only they can assign devices.</p>
          </>
        }
        visual={
          <InfoCard title="focus cannot recognise a device by its name if">
            <ul>
              <li>the name is general, like "iPhone" or "MacBook Pro";</li>
              <li>the device never answered while it had the old address;</li>
              <li>the device is asleep, or does not answer such questions, as many Android phones do not;</li>
              <li>the old address still sends data;</li>
              <li>you renamed the device at the same time;</li>
              <li>recognition is switched off in the server configuration.</li>
            </ul>
          </InfoCard>
        }
      />
    </Section>
  );
}
