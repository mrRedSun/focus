import { Link } from "react-router";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { deviceName } from "@/features/devices/types";
import { formatBytes, formatMinutes, formatTime } from "@/lib/format";
import type { Person } from "@/features/people/api";
import type { GroupToday } from "../types";
import { EnforcementPanel } from "./EnforcementPanel";
import { QuotaSummary } from "./QuotaSummary";
import { Timeline } from "./Timeline";
import { UnblockDialog } from "./UnblockDialog";

interface Props {
  group: GroupToday;
  person: Person;
  dayStart: string;
  dayEnd: string;
  timeZone: string;
  /** Admins may lift a block ("Unblock for today"). */
  canUnblock?: boolean;
}

export function GroupTodayCard({ group, person, dayStart, dayEnd, timeZone, canUnblock = false }: Props) {
  const e = group.enforcement;
  const canEarn = e !== null && (e.status === "blocking" || (e.status === "excepted" && e.exception?.kind === "earned"));
  return (
    <Card>
      <CardHeader>
        <CardTitle>{group.name}</CardTitle>
        <CardDescription>
          {formatMinutes(group.charged_min)} charged today
          {group.mode === "shadow" && " · shadow mode"}
          {group.earned_min > 0 && ` · ${formatMinutes(group.earned_min)} in earned breaks`}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-5">
        <QuotaSummary quota={group.quota} mode={group.mode} timeZone={timeZone} />
        {e && (
          <EnforcementPanel
            enforcement={e}
            timeZone={timeZone}
            actions={
              (canEarn || (canUnblock && e.exception?.kind !== "unblock")) && (
                <div className="flex flex-wrap gap-2">
                  {canEarn && (
                    <Button asChild size="sm">
                      <Link to={`/practice?group=${String(group.group_id)}`}>Earn {group.reward.minutes} minutes</Link>
                    </Button>
                  )}
                  {canUnblock && e.exception?.kind !== "unblock" && (
                    <UnblockDialog
                      personId={person.id}
                      personName={person.name}
                      groupId={group.group_id}
                      groupName={group.name}
                      until={e.until}
                      timeZone={timeZone}
                    />
                  )}
                </div>
              )
            }
          />
        )}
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
                {group.mode === "shadow" ? "Would have blocked" : "Quota used"} {formatTime(b.start, timeZone)}–
                {formatTime(b.end, timeZone)}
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
