import { http } from "@/lib/api/client";

export interface CollectorStatus {
  ready: boolean;
  poll_interval_sec: number;
  last_poll_at: string | null;
  last_success_at: string | null;
  last_error: string;
  last_duration_ms: number;
  router_now: string | null;
  flows: number;
  new_flows: number;
  querylog_lines: number;
  querylog_bytes: number;
  skipped_bytes: number;
  parse_errors: number;
  unresolved_ips: number;
  attribution_size: number;
  /** Unattributed flows waiting for a late DNS answer. */
  pending_flows: number;
  /** Bytes charged to earlier minutes after a late answer, since the collector started. */
  backfilled_bytes: number;
  /** Flows not kept because the pending table was full, since the collector started. */
  pending_dropped: number;
  shared: SharedTable;
  /** Per group (by name), what makes its addresses ambiguous in the shared list. */
  collisions: CollisionGroup[];
  enforcement: RouterApply;
}

/** The outcome of the latest block apply on the router. */
export interface RouterApply {
  /** "" before anything was applied (every group in shadow mode). */
  state: "" | "ok" | "failed" | "unavailable";
  last_attempt_at: string | null;
  last_success_at: string | null;
  last_error: string;
  /** Elements the router holds after the last successful apply (MAC and WireGuard). */
  lan_elements: number;
  wg_elements: number;
  active_blocks: number;
  /** Elements left out because of the router's limit. */
  dropped_elements: number;
  /** Strong sightings an address needs before it may be blocked. */
  min_sightings: number;
}

/** A looked-up name that answered some of a group's addresses, so their bytes do not count. */
export interface Collision {
  /** Registrable domain of the colliding names; empty for sightings stored without a cause. */
  domain: string;
  /** "other": outside the catalogue (or an exempt marker); "shared": a shared-class catalogue name. */
  kind: "other" | "shared";
  /** How many of the group's recent addresses it collides with. */
  addresses: number;
  last_seen: string | null;
}

export interface CollisionGroup {
  group_id: number;
  name: string;
  /** Most addresses first, at most 10. */
  causes: Collision[];
}

export interface SharedGroup {
  group_id: number;
  name: string;
  /** Addresses the shared list attributes to this group. */
  exclusive: number;
  /** Addresses with a recent sighting for this group that are not used (other names, other groups, too few sightings). */
  ambiguous: number;
}

/** The shared address list: address → group facts learned from every client's DNS answers. */
export interface SharedTable {
  /** Whether flows without their own DNS answer are attributed through the list. */
  fallback: boolean;
  size: number;
  /** Sightings not kept because the list was full, since the collector started. */
  dropped: number;
  /** Strong bytes attributed through the list, since the collector started. */
  bytes: number;
  groups: SharedGroup[];
}

export const collectorApi = {
  get: (signal?: AbortSignal) => http.get<CollectorStatus>("/api/collector", signal),
};
