// The rules that decide whether a minute counts, for the worked example.
// Go source: internal/activity/activity.go (Classify) and
// internal/accounting/accounting.go (Charge). Keep them the same.
import type { Detection } from "@/features/groups/types";

/** One minute of one device for one group. */
export interface Sample {
  bytes: number;
  /** A shared name of the group was looked up in this minute. */
  shared?: boolean;
  /** An exempt-marker name was looked up in this minute. */
  marker?: boolean;
}

export type DeviceVerdict = "active" | "exempt" | "idle";
export type MinuteVerdict = "active" | "bridged" | "exempt" | "idle";

/** Classifies consecutive minutes of one device. */
export function classify(samples: Sample[], d: Detection): DeviceVerdict[] {
  let lastMarker = -Infinity;
  let lastShared = -Infinity;
  return samples.map((s, minute) => {
    if (s.marker) lastMarker = minute;
    if (s.shared) lastShared = minute;
    if (s.bytes < d.active_bytes_per_min) return "idle";
    const audioBand = d.audio_max_bytes_per_min > 0 && s.bytes <= d.audio_max_bytes_per_min;
    const music = minute - lastMarker < d.exempt_marker_window_min;
    const foreground = minute - lastShared < d.foreground_window_min;
    return audioBand && (music || !foreground) ? "exempt" : "active";
  });
}

/** Combines a person's devices: active on any device counts once, and short gaps count too. */
export function combine(devices: DeviceVerdict[][], gapBridge: number): MinuteVerdict[] {
  const length = Math.max(0, ...devices.map((d) => d.length));
  const out = Array.from({ length }, (_, m): MinuteVerdict => {
    if (devices.some((d) => d[m] === "active")) return "active";
    return devices.some((d) => d[m] === "exempt") ? "exempt" : "idle";
  });
  let previous = -1;
  for (let m = 0; m < length; m++) {
    if (out[m] !== "active") continue;
    if (previous >= 0 && m - previous - 1 <= gapBridge) out.fill("bridged", previous + 1, m);
    previous = m;
  }
  return out;
}

export function counts(v: MinuteVerdict): boolean {
  return v === "active" || v === "bridged";
}
