import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { PageHeader } from "@/app/PageHeader";
import { QueryState } from "@/app/QueryState";
import { useTimezone } from "@/features/me/queries";
import { formatBytes, formatDateTime } from "@/lib/format";
import type { CollisionGroup, RouterApply, SharedTable } from "./api";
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

const applyLabels: Record<RouterApply["state"], string> = {
  "": "Not used",
  ok: "Applied",
  failed: "Failed",
  unavailable: "Agent too old",
};

function EnforcementCard({ e, when }: { e: RouterApply; when: (iso: string | null) => string }) {
  return (
    <Card>
      <CardHeader className="flex flex-row items-center justify-between">
        <CardTitle>Blocking</CardTitle>
        <Badge variant={e.state === "failed" || e.state === "unavailable" ? "destructive" : "secondary"}>{applyLabels[e.state]}</Badge>
      </CardHeader>
      <CardContent>
        {e.last_error && <p className="mb-2 text-sm break-words text-destructive">{e.last_error}</p>}
        <dl>
          <Stat label="Active blocks" value={String(e.active_blocks)} />
          <Stat
            label="Router elements"
            value={`${String(e.lan_elements)} by MAC · ${String(e.wg_elements)} by tunnel address`}
            hint="(device, address) pairs the router held after the last successful apply"
          />
          <Stat label="Last apply" value={when(e.last_attempt_at)} />
          <Stat label="Last success" value={when(e.last_success_at)} />
          <Stat
            label="Minimum sightings"
            value={String(e.min_sightings)}
            hint="Strong-name answers an address needs in the shared list, with nothing else, before it may be blocked (enforcement.min_sightings)"
          />
          {e.dropped_elements > 0 && <Stat label="Left out (router limit)" value={String(e.dropped_elements)} />}
        </dl>
      </CardContent>
    </Card>
  );
}

function causeLabel(domain: string, kind: "other" | "shared"): string {
  if (domain === "") return kind === "shared" ? "Not recorded (shared names)" : "Not recorded";
  return domain;
}

function CollisionsCard({ groups, shared, when }: { groups: CollisionGroup[]; shared: SharedTable; when: (iso: string | null) => string }) {
  const total = (id: number) => {
    const g = shared.groups.find((x) => x.group_id === id);
    return g ? g.exclusive + g.ambiguous : 0;
  };
  return (
    <Card className="md:col-span-2">
      <CardHeader>
        <CardTitle>Collisions</CardTitle>
      </CardHeader>
      <CardContent className="space-y-4">
        <p className="text-sm text-muted-foreground">
          A group's address is ambiguous, and its bytes do not count, when it also answered a name that is not one of the
          group's strong names. If a domain below is the same service, add it to the group: its addresses count again
          from the next poll.
        </p>
        {groups.map((g) => (
          <section key={g.group_id} aria-label={`${g.name} collisions`}>
            <h3 className="text-sm font-medium">{g.name}</h3>
            {g.causes.length === 0 ? (
              <p className="py-2 text-sm text-muted-foreground">No collisions.</p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Domain</TableHead>
                    <TableHead className="text-right" title="Addresses of this group the domain also answered">
                      Addresses
                    </TableHead>
                    <TableHead className="text-right">Last seen</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {g.causes.map((c) => (
                    <TableRow key={`${c.kind}:${c.domain}`}>
                      <TableCell
                        className="break-all"
                        title={
                          c.domain === ""
                            ? "Seen before causes were recorded, or beyond the last 4 per address; expires after the shared list's retention"
                            : undefined
                        }
                      >
                        {causeLabel(c.domain, c.kind)}
                        {c.kind === "shared" && c.domain !== "" && (
                          <Badge variant="secondary" className="ml-2" title="A shared-class catalogue name; it never makes bytes count">
                            shared name
                          </Badge>
                        )}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">
                        {String(c.addresses)} of {String(Math.max(total(g.group_id), c.addresses))}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">{when(c.last_seen)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </section>
        ))}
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
            <EnforcementCard e={s.enforcement} when={when} />
            <SharedListCard shared={s.shared} />
            <CollisionsCard groups={s.collisions} shared={s.shared} when={when} />
          </div>
        )}
      </QueryState>
    </>
  );
}
