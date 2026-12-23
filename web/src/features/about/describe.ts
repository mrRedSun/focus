import type { Group } from "@/features/groups/types";
import { formatBytes, formatMinutes } from "@/lib/format";

export function describeLimit({ quota: q }: Group): string {
  return q.model === "daily"
    ? `${formatMinutes(q.limit_min)} a day`
    : `${formatMinutes(q.limit_min)} in any ${formatMinutes(q.window_min)}`;
}

export function describeMode(g: Group): string {
  return g.mode === "enforce" ? "blocking" : "measuring only";
}

export function describeBlockEnd({ quota: q }: Group): string {
  return q.model === "daily" ? `until the reset at ${q.reset_at}` : `for ${formatMinutes(q.block_min)}`;
}

export function describeReward({ reward: r }: Group): string {
  const rounds = r.rounds === 0 ? "no daily limit" : `at most ${r.rounds} rewarded ${r.rounds === 1 ? "round" : "rounds"} a day`;
  return `${formatMinutes(r.minutes)} per won round, ${rounds}`;
}

export function describeAudio({ detection: d }: Group): string {
  return d.audio_max_bytes_per_min > 0 ? `up to ${formatBytes(d.audio_max_bytes_per_min)} a minute` : "off";
}

export function describeInterval(sec: number): string {
  return sec === 60 ? "every minute" : `every ${describeSeconds(sec)}`;
}

export function describeSeconds(sec: number): string {
  if (sec < 60 || sec % 60 !== 0) return `${sec} seconds`;
  return sec === 60 ? "1 minute" : `${sec / 60} minutes`;
}
