import type { Detection } from "@/features/groups/types";
import { classify, combine, counts, type MinuteVerdict, type Sample } from "./minutes";

/** The settings of the worked example: YouTube's in internal/catalogue/seed.go. */
export const exampleRules: Detection = {
  active_bytes_per_min: 300_000,
  audio_max_bytes_per_min: 2_000_000,
  exempt_marker_window_min: 10,
  foreground_window_min: 3,
  gap_bridge_min: 2,
};

const none: Sample = { bytes: 0 };
const phone: Sample[] = [
  { bytes: 9_000_000, shared: true },
  { bytes: 6_000_000 },
  { bytes: 100_000 },
  none,
  { bytes: 4_000_000 },
  none,
  none,
  none,
  { bytes: 1_200_000, marker: true, shared: true },
  { bytes: 1_100_000 },
  { bytes: 1_200_000 },
  { bytes: 7_000_000 },
];
const laptop: Sample[] = phone.map((_, m) => (m === 1 ? { bytes: 5_000_000, shared: true } : none));

export interface ExampleMinute {
  time: string;
  phone: number;
  laptop: number;
  verdict: MinuteVerdict;
}

const verdicts = combine([classify(phone, exampleRules), classify(laptop, exampleRules)], exampleRules.gap_bridge_min);

export const exampleMinutes: ExampleMinute[] = verdicts.map((verdict, m) => ({
  time: `20:${String(m).padStart(2, "0")}`,
  phone: phone[m]?.bytes ?? 0,
  laptop: laptop[m]?.bytes ?? 0,
  verdict,
}));

export const exampleCounted = verdicts.filter(counts).length;

/** The verdicts in words; "short" fits a narrow column. */
export const verdictText: Record<MinuteVerdict, { short: string; long: string }> = {
  active: { short: "Yes", long: "Counted" },
  bridged: { short: "Gap", long: "Counted, short gap" },
  exempt: { short: "Music", long: "Not counted, music" },
  idle: { short: "No", long: "Not counted" },
};
