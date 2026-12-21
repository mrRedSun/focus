import { Badge } from "@/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { Group } from "@/features/groups/types";
import type { Person } from "@/features/people/api";
import { formatBytes, formatDateTime, formatMinutes } from "@/lib/format";
import { deviceName, type DeviceListItem } from "../types";
import { EditDeviceDialog } from "./EditDeviceDialog";

interface Props {
  devices: DeviceListItem[];
  people: Person[];
  groups: Group[];
  timeZone: string;
}

function recentSummary(d: DeviceListItem, groups: Group[]): string {
  if (d.recent.length === 0) return "none";
  return d.recent
    .map((r) => {
      const name = groups.find((g) => g.id === r.group_id)?.name ?? "?";
      return `${name} ${formatMinutes(r.active_min)}, ${formatBytes(r.bytes)}`;
    })
    .join(" · ");
}

export function DeviceTable({ devices, people, groups, timeZone }: Props) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Device</TableHead>
          <TableHead>Owner</TableHead>
          <TableHead className="hidden md:table-cell">Last 24 h</TableHead>
          <TableHead className="hidden sm:table-cell">Last seen</TableHead>
          <TableHead className="w-12" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {devices.map((d) => (
          <TableRow key={d.id}>
            <TableCell>
              <div className="max-w-40 truncate font-medium">{deviceName(d)}</div>
              <div className="font-mono text-xs text-muted-foreground">{d.ident}</div>
            </TableCell>
            <TableCell>
              {d.person_id === null ? (
                <Badge variant="outline">Unassigned</Badge>
              ) : (
                (people.find((p) => p.id === d.person_id)?.name ?? "?")
              )}
            </TableCell>
            <TableCell className="hidden max-w-64 text-xs whitespace-normal text-muted-foreground md:table-cell">
              {recentSummary(d, groups)}
            </TableCell>
            <TableCell className="hidden text-xs text-muted-foreground sm:table-cell">
              {d.last_seen ? formatDateTime(d.last_seen, timeZone) : "—"}
            </TableCell>
            <TableCell>
              <EditDeviceDialog device={d} />
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
