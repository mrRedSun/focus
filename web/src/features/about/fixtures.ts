// Invented API data for the tests of the About page.
import type { CollectorStatus } from "@/features/collector/api";
import type { DeviceListItem } from "@/features/devices/types";
import type { Group } from "@/features/groups/types";

const detection = { active_bytes_per_min: 300_000, audio_max_bytes_per_min: 0, exempt_marker_window_min: 10, foreground_window_min: 3, gap_bridge_min: 2 };

export const groups: Group[] = [
  {
    id: 1,
    name: "Reddit",
    domains: [{ suffix: "reddit.com", class: "strong" }],
    detection: { ...detection, active_bytes_per_min: 250_000 },
    quota: { model: "daily", limit_min: 35, reset_at: "05:00", window_min: 0, block_min: 0 },
    mode: "enforce",
    reward: { minutes: 4, rounds: 1 },
  },
  {
    id: 2,
    name: "YouTube",
    domains: [{ suffix: "googlevideo.com", class: "strong" }, { suffix: "gvt1.com", class: "cohosted" }],
    detection: { ...detection, audio_max_bytes_per_min: 1_500_000 },
    quota: { model: "rolling", limit_min: 60, reset_at: "04:00", window_min: 180, block_min: 90 },
    mode: "shadow",
    reward: { minutes: 5, rounds: 0 },
  },
];

export const collector: CollectorStatus = {
  ready: true, poll_interval_sec: 40, last_poll_at: null, last_success_at: null, last_error: "", last_duration_ms: 0, router_now: null,
  flows: 0, new_flows: 0, querylog_lines: 0, querylog_bytes: 0, skipped_bytes: 0, parse_errors: 0, unresolved_ips: 0,
  attribution_size: 0, pending_flows: 0, backfilled_bytes: 0, pending_dropped: 0,
  shared: {
    fallback: true, size: 0, dropped: 0, bytes: 0,
    groups: [
      { group_id: 1, name: "Reddit", exclusive: 42, ambiguous: 7 },
      { group_id: 2, name: "YouTube", exclusive: 1, ambiguous: 1 },
    ],
  },
  collisions: [],
  enforcement: {
    state: "ok", last_attempt_at: null, last_success_at: null, last_error: "", lan_elements: 0, wg_elements: 0,
    active_blocks: 0, dropped_elements: 0, min_sightings: 6,
  },
};

function device(over: Partial<DeviceListItem>): DeviceListItem {
  return {
    id: 1, kind: "wifi", ident: "02:00:00:00:00:0b", label: "", hostname: "", person_id: null, last_ip: "", first_seen: null, last_seen: null,
    claimed_by: "", ignored: false, assigned_at: null, learned_name: "", recognised: null, recent: [], touched: [], ...over,
  };
}

export const devices: DeviceListItem[] = [
  device({ id: 1, label: "Juniper laptop", person_id: 1, recognised: { device_id: 9, at: "2026-12-21T10:00:00Z" } }),
  device({ id: 2, kind: "wireguard", ident: "192.0.2.10", label: "Phone in the tunnel", person_id: 1 }),
  device({ id: 3, ident: "02:00:00:00:00:0c", label: "Somebody's tablet", person_id: 2 }),
  device({ id: 4, ident: "02:00:00:00:00:0d" }),
  device({ id: 5, ident: "02:00:00:00:00:0e", ignored: true }),
];
