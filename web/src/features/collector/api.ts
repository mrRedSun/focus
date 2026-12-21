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
}

export const collectorApi = {
  get: (signal?: AbortSignal) => http.get<CollectorStatus>("/api/collector", signal),
};
