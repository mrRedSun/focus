import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { PageHeader } from "@/app/PageHeader";
import { QueryState } from "@/app/QueryState";
import { useGroups } from "@/features/groups/queries";
import { useTimezone } from "@/features/me/queries";
import { usePeople } from "@/features/people/queries";
import { DeviceTable } from "./components/DeviceTable";
import { IgnoredCard } from "./components/IgnoredCard";
import { PeopleCard } from "./components/PeopleCard";
import { ThisDeviceCard } from "./components/ThisDeviceCard";
import { useDevices } from "./queries";
import type { DeviceListItem } from "./types";

function lastTouched(d: DeviceListItem): string {
  return d.touched[0]?.last_seen ?? "";
}

/** Unassigned devices that used a group most recently first: a new or rotated private address. */
function splitDevices(devices: DeviceListItem[]) {
  const unassigned = devices
    .filter((d) => d.person_id === null && !d.ignored)
    .sort((a, b) => lastTouched(b).localeCompare(lastTouched(a)));
  return {
    unassigned,
    assigned: devices.filter((d) => d.person_id !== null),
    ignored: devices.filter((d) => d.ignored),
  };
}

export function DevicesPage() {
  const devices = useDevices();
  const people = usePeople();
  const groups = useGroups();
  const timeZone = useTimezone();
  return (
    <>
      <PageHeader
        title="Devices"
        description="Devices are seen when they use a catalogue domain. Usage is stored only for devices assigned to a person."
      />
      <div className="grid gap-4">
        <div className="grid gap-4 lg:grid-cols-2">
          <ThisDeviceCard />
          <PeopleCard />
        </div>
        <QueryState query={devices}>
          {(list) => {
            const { unassigned, assigned, ignored } = splitDevices(list);
            const shared = { people: people.data ?? [], groups: groups.data ?? [], timeZone };
            return (
              <>
                <Card>
                  <CardHeader>
                    <CardTitle>Unassigned</CardTitle>
                    <CardDescription>
                      Only the name they give on the network, which groups they used and when are kept: no minutes,
                      no bytes. Assigning a device stores its usage from then on, with no history. Ignore a device to
                      keep nothing about it.
                    </CardDescription>
                  </CardHeader>
                  <CardContent>
                    {unassigned.length === 0 ? (
                      <p className="text-sm text-muted-foreground">None.</p>
                    ) : (
                      <DeviceTable devices={unassigned} {...shared} />
                    )}
                  </CardContent>
                </Card>
                <Card>
                  <CardHeader>
                    <CardTitle>Assigned</CardTitle>
                  </CardHeader>
                  <CardContent>
                    {assigned.length === 0 ? (
                      <p className="text-sm text-muted-foreground">None yet.</p>
                    ) : (
                      <DeviceTable devices={assigned} {...shared} />
                    )}
                  </CardContent>
                </Card>
                {ignored.length > 0 && <IgnoredCard devices={ignored} />}
              </>
            );
          }}
        </QueryState>
      </div>
    </>
  );
}
