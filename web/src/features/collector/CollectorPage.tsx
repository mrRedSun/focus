import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { PageHeader } from "@/app/PageHeader";
import { QueryState } from "@/app/QueryState";
import { useTimezone } from "@/features/me/queries";
import { formatBytes, formatDateTime } from "@/lib/format";
import type { SharedTable } from "./api";
import { useCollectorStatus } from "./queries";

function Stat({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div className="flex items-baseline justify-between gap-3 border-b py-2 last:border-0">
      <dt className="text-sm text-muted-foreground" title={hint}>
        {label}
      </dt>
      <dd className="text-sm font-medium tabular-nums">{value}</dd>
    </div>
  );
}

function SharedListCard({ shared }: { shared: SharedTable }) {
  return (
    <Card>
      <CardHeader className="flex flex-row items-center justify-between">
        <CardTitle>Shared address list</CardTitle>
        <Badge variant="secondary">{shared.fallback ? "Fallback on" : "Fallback off"}</Badge>
      </CardHeader>
      <CardContent>
        <dl>
          <Stat label="Addresses" value={String(shared.size)} hint="Addresses learned from every client's DNS answers (no device is recorded)" />
          {shared.groups.map((g) => (
            <Stat
              key={g.group_id}
              label={g.name}
              value={`${String(g.exclusive)} exclusive · ${String(g.ambiguous)} ambiguous`}
              hint="Exclusive addresses are used for flows without their own DNS answer; ambiguous ones also answered other names or groups, or were seen too rarely"
            />
          ))}
          <Stat
            label="Attributed since start"
            value={formatBytes(shared.bytes)}
            hint="Bytes counted through the shared list because the device had no DNS answer of its own"
          />
          <Stat
            label="Dropped since start"
            value={String(shared.dropped)}
            hint="Sightings not kept because the list was full; raise attribution.shared_max_entries"
          />
        </dl>
      </CardContent>
    </Card>
  );
}

export function CollectorPage() {
  const status = useCollectorStatus();
  const timeZone = useTimezone();
  const when = (iso: string | null) => (iso ? formatDateTime(iso, timeZone) : "never");
  return (
    <>
      <PageHeader title="Collector" description="Router polling and parsing, refreshed every 15 seconds." />
      <QueryState query={status}>
        {(s) => (
          <div className="grid gap-4 md:grid-cols-2">
            {s.last_error && (
              <Alert variant="destructive" className="md:col-span-2">
                <AlertTitle>Last poll failed</AlertTitle>
                <AlertDescription>{s.last_error}</AlertDescription>
              </Alert>
            )}
            <Card>
              <CardHeader className="flex flex-row items-center justify-between">
                <CardTitle>Polling</CardTitle>
                <Badge variant={s.ready ? "secondary" : "destructive"}>{s.ready ? "Ready" : "Stale"}</Badge>
              </CardHeader>
              <CardContent>
                <dl>
                  <Stat label="Interval" value={`${String(s.poll_interval_sec)} s`} />
                  <Stat label="Last poll" value={when(s.last_poll_at)} />
                  <Stat label="Last success" value={when(s.last_success_at)} />
                  <Stat label="Duration" value={`${String(s.last_duration_ms)} ms`} />
                  <Stat label="Router clock" value={when(s.router_now)} />
                </dl>
              </CardContent>
            </Card>
            <Card>
              <CardHeader>
                <CardTitle>Last snapshot</CardTitle>
              </CardHeader>
              <CardContent>
                <dl>
                  <Stat label="Client flows" value={String(s.flows)} />
                  <Stat
                    label="New flows"
                    value={String(s.new_flows)}
                    hint="Flows first seen this poll. Many short flows suggest some end unseen between polls; shorten the interval."
                  />
                  <Stat label="Query log lines" value={String(s.querylog_lines)} />
                  <Stat label="Query log data" value={formatBytes(s.querylog_bytes)} />
                  <Stat label="Skipped bytes" value={formatBytes(s.skipped_bytes)} />
                  <Stat label="Parse errors" value={String(s.parse_errors)} />
                  <Stat label="Unresolved clients" value={String(s.unresolved_ips)} hint="Addresses with catalogue traffic but no lease or ARP entry" />
                  <Stat label="Attributed addresses" value={String(s.attribution_size)} />
                </dl>
              </CardContent>
            </Card>
            <Card>
              <CardHeader>
                <CardTitle>Late attribution</CardTitle>
              </CardHeader>
              <CardContent>
                <dl>
                  <Stat
                    label="Pending flows"
                    value={String(s.pending_flows)}
                    hint="Flows not attributed yet whose bytes wait for a late DNS answer (AdGuard writes its query log in batches)"
                  />
                  <Stat
                    label="Backfilled since start"
                    value={formatBytes(s.backfilled_bytes)}
                    hint="Bytes charged to their original minutes after a late answer (strong and ambiguous)"
                  />
                  <Stat
                    label="Dropped since start"
                    value={String(s.pending_dropped)}
                    hint="Flows not kept because the pending table was full; raise attribution.backfill_max_flows"
                  />
                </dl>
              </CardContent>
            </Card>
            <SharedListCard shared={s.shared} />
          </div>
        )}
      </QueryState>
    </>
  );
}
