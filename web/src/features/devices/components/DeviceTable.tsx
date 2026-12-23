import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { Group } from "@/features/groups/types";
import type { Person } from "@/features/people/api";
import { formatBytes, formatDateTime, formatMinutes } from "@/lib/format";
import { useSetDeviceIgnored } from "../queries";
import { deviceName, type DeviceListItem } from "../types";
import { EditDeviceDialog } from "./EditDeviceDialog";
import { RecognisedNote } from "./RecognisedNote";

interface Props {
  devices: DeviceListItem[];
  people: Person[];
  groups: Group[];
  timeZone: string;
}

function groupName(groups: Group[], id: number): string {
  return groups.find((g) => g.id === id)?.name ?? "?";
}

/** Assigned devices: usage in the last 24 h. Unassigned devices: only when they last used each group. */
function trafficSummary(d: DeviceListItem, groups: Group[], timeZone: string): string {
  if (d.person_id === null) {
    if (d.touched.length === 0) return "none";
    return d.touched.map((t) => `${groupName(groups, t.group_id)} ${formatDateTime(t.last_seen, timeZone)}`).join(" · ");
  }
  if (d.recent.length === 0) return "none";
  return d.recent
    .map((r) => `${groupName(groups, r.group_id)} ${formatMinutes(r.active_min)}, ${formatBytes(r.bytes)}`)
    .join(" · ");
}

function IgnoreButton({ device }: { device: DeviceListItem }) {
  const setIgnored = useSetDeviceIgnored();
  return (
    <Button
      variant="ghost"
      size="sm"
      disabled={setIgnored.isPending}
      title="Delete what is known about this device and record nothing more"
      onClick={() => { setIgnored.mutate({ id: device.id, ignored: true }); }}
    >
      Ignore
    </Button>
  );
}

export function DeviceTable({ devices, people, groups, timeZone }: Props) {
  const unassignedOnly = devices.every((d) => d.person_id === null);
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Device</TableHead>
          <TableHead>Owner</TableHead>
          <TableHead className="hidden md:table-cell">{unassignedOnly ? "Groups used (last time)" : "Last 24 h"}</TableHead>
          <TableHead className="hidden sm:table-cell">Last seen</TableHead>
          <TableHead className="w-24" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {devices.map((d) => (
          <TableRow key={d.id}>
            <TableCell>
              <div className="max-w-40 truncate font-medium">{deviceName(d)}</div>
              <div className="font-mono text-xs text-muted-foreground">{d.ident}</div>
              {d.recognised && (
                <RecognisedNote
                  device={d}
                  recognition={d.recognised}
                  source={devices.find((s) => s.id === d.recognised?.device_id)}
                  timeZone={timeZone}
                />
              )}
            </TableCell>
            <TableCell>
              {d.person_id === null ? (
                <Badge variant="outline">Unassigned</Badge>
              ) : (
                (people.find((p) => p.id === d.person_id)?.name ?? "?")
              )}
            </TableCell>
            <TableCell className="hidden max-w-64 text-xs whitespace-normal text-muted-foreground md:table-cell">
              {trafficSummary(d, groups, timeZone)}
            </TableCell>
            <TableCell className="hidden text-xs text-muted-foreground sm:table-cell">
              {d.last_seen ? formatDateTime(d.last_seen, timeZone) : "—"}
            </TableCell>
            <TableCell className="whitespace-nowrap">
              <EditDeviceDialog device={d} />
              {d.person_id === null && <IgnoreButton device={d} />}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
