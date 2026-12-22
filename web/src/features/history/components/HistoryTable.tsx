import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { formatBytes, formatShare } from "@/lib/format";
import type { HistoryDay } from "../types";

interface Props {
  groupId: number;
  days: HistoryDay[];
}

/** Calibration table: compare "Charged" with Screen Time for the same day. */
export function HistoryTable({ groupId, days }: Props) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Date</TableHead>
          <TableHead className="text-right" title="Minutes counted against the quota">
            Charged
          </TableHead>
          <TableHead className="text-right" title="Active device-minutes before union and gap bridging">
            Raw
          </TableHead>
          <TableHead className="text-right" title="Minutes in an exempt mode (music, background audio)">
            Exempt
          </TableHead>
          <TableHead
            className="text-right"
            title="Device-minutes with ambiguous addresses, and their data (not counted; see Collisions on the Collector page)"
          >
            Ambig.
          </TableHead>
          <TableHead className="hidden text-right sm:table-cell">Data</TableHead>
          <TableHead
            className="hidden text-right sm:table-cell"
            title="Share of the data, and active device-minutes, attributed through the shared address list (traffic the device did not look up through AdGuard itself)"
          >
            Shared
          </TableHead>
          <TableHead className="text-right" title="Blocks started this day: confirmed by the router / computed by the quota (would-be)">
            Blocks
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {days.map((day) => {
          const g = day.groups.find((x) => x.group_id === groupId);
          return (
            <TableRow key={day.date}>
              <TableCell className="tabular-nums">{day.date.slice(5)}</TableCell>
              <TableCell className="text-right font-medium tabular-nums">{g?.charged_min ?? 0}</TableCell>
              <TableCell className="text-right tabular-nums">{g?.active_device_min ?? 0}</TableCell>
              <TableCell className="text-right tabular-nums">{g?.exempt_min ?? 0}</TableCell>
              <TableCell className="text-right tabular-nums">
                {g?.ambiguous_min ?? 0}
                {(g?.ambiguous_bytes ?? 0) > 0 && (
                  <span className="hidden text-muted-foreground sm:inline"> · {formatBytes(g?.ambiguous_bytes ?? 0)}</span>
                )}
              </TableCell>
              <TableCell className="hidden text-right tabular-nums sm:table-cell">{formatBytes(g?.bytes ?? 0)}</TableCell>
              <TableCell className="hidden text-right tabular-nums sm:table-cell">
                {formatShare(g?.shared_bytes ?? 0, g?.bytes ?? 0)} · {g?.shared_active_min ?? 0} min
              </TableCell>
              <TableCell className="text-right tabular-nums">
                <span title="Blocks the router confirmed">{g?.enforced_blocks ?? 0}</span>
                <span className="text-muted-foreground" title="Would-be blocks the quota computed">
                  {" "}
                  / {g?.would_be_blocks ?? 0}
                </span>
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}
