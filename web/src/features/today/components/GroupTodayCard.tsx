import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { deviceName } from "@/features/devices/types";
import { formatBytes, formatMinutes, formatTime } from "@/lib/format";
import type { GroupToday } from "../types";
import { QuotaSummary } from "./QuotaSummary";
import { Timeline } from "./Timeline";

interface Props {
  group: GroupToday;
  dayStart: string;
  dayEnd: string;
  timeZone: string;
}

export function GroupTodayCard({ group, dayStart, dayEnd, timeZone }: Props) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{group.name}</CardTitle>
        <CardDescription>{formatMinutes(group.charged_min)} charged today</CardDescription>
      </CardHeader>
      <CardContent className="space-y-5">
        <QuotaSummary quota={group.quota} timeZone={timeZone} />
        <Timeline
          dayStart={dayStart}
          dayEnd={dayEnd}
          rows={[
            { label: "Charged", spans: group.charged, tone: "charged" },
            ...group.devices.map((d) => ({ label: deviceName(d.device), spans: d.active, tone: "device" as const })),
          ]}
        />
        {group.would_be_blocks.length > 0 && (
          <ul className="space-y-1 text-sm">
            {group.would_be_blocks.map((b) => (
              <li key={b.start} className="text-muted-foreground">
                Would have blocked {formatTime(b.start, timeZone)}–{formatTime(b.end, timeZone)}
              </li>
            ))}
          </ul>
        )}
        {group.devices.length > 0 && (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Device</TableHead>
                <TableHead className="text-right">Active</TableHead>
                <TableHead className="text-right">Exempt</TableHead>
                <TableHead className="text-right">Data</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {group.devices.map((d) => (
                <TableRow key={d.device.id}>
                  <TableCell className="max-w-32 truncate">{deviceName(d.device)}</TableCell>
                  <TableCell className="text-right tabular-nums">{formatMinutes(d.active_min)}</TableCell>
                  <TableCell className="text-right tabular-nums">{formatMinutes(d.exempt_min)}</TableCell>
                  <TableCell className="text-right tabular-nums">{formatBytes(d.bytes)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}
