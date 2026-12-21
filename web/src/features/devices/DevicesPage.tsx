import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { PageHeader } from "@/app/PageHeader";
import { QueryState } from "@/app/QueryState";
import { useGroups } from "@/features/groups/queries";
import { useTimezone } from "@/features/me/queries";
import { usePeople } from "@/features/people/queries";
import { DeviceTable } from "./components/DeviceTable";
import { PeopleCard } from "./components/PeopleCard";
import { ThisDeviceCard } from "./components/ThisDeviceCard";
import { useDevices } from "./queries";
import type { DeviceListItem } from "./types";

/** Unassigned devices with catalogue traffic first: a new or rotated private address. */
function splitDevices(devices: DeviceListItem[]) {
  const unassigned = devices
    .filter((d) => d.person_id === null)
    .sort((a, b) => Number(b.recent.length > 0) - Number(a.recent.length > 0));
  return { unassigned, assigned: devices.filter((d) => d.person_id !== null) };
}

export function DevicesPage() {
  const devices = useDevices();
  const people = usePeople();
  const groups = useGroups();
  const timeZone = useTimezone();
  return (
    <>
      <PageHeader title="Devices" description="Devices are seen when they use a catalogue domain." />
      <div className="grid gap-4">
        <div className="grid gap-4 lg:grid-cols-2">
          <ThisDeviceCard />
          <PeopleCard />
        </div>
        <QueryState query={devices}>
          {(list) => {
            const { unassigned, assigned } = splitDevices(list);
            const shared = { people: people.data ?? [], groups: groups.data ?? [], timeZone };
            return (
              <>
                <Card>
                  <CardHeader>
                    <CardTitle>Unassigned</CardTitle>
                    <CardDescription>Their minutes are not charged to anyone.</CardDescription>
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
              </>
            );
          }}
        </QueryState>
      </div>
    </>
  );
}
