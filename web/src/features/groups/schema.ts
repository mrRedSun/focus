import { z } from "zod";
import type { Group, GroupInput } from "./types";

const minutes = (min: number, max: number) =>
  z.number({ error: "Enter a number" }).int("Whole minutes").min(min, `At least ${String(min)}`).max(max, `At most ${String(max)}`);

const domainPattern = /^(?!-)[a-z0-9_-]{1,63}(?<!-)(\.(?!-)[a-z0-9_-]{1,63}(?<!-))*\.?$/i;

export const groupSchema = z
  .object({
    name: z.string().trim().min(1, "Enter a name").max(64, "At most 64 characters"),
    domains: z
      .array(
        z.object({
          suffix: z.string().trim().regex(domainPattern, "Not a domain name"),
          class: z.enum(["strong", "shared", "exempt_marker", "cohosted"]),
        }),
      )
      .max(200, "At most 200 domains"),
    detection: z.object({
      active_bytes_per_min: z.number({ error: "Enter a number" }).int().min(1, "Must be positive"),
      audio_max_bytes_per_min: z.number({ error: "Enter a number" }).int().min(0, "Zero turns it off"),
      exempt_marker_window_min: minutes(1, 120),
      foreground_window_min: minutes(1, 60),
      gap_bridge_min: minutes(0, 30),
    }),
    quota: z.object({
      model: z.enum(["daily", "rolling"]),
      limit_min: minutes(1, 1440),
      reset_at: z.string(),
      window_min: z.number({ error: "Enter a number" }).int(),
      block_min: z.number({ error: "Enter a number" }).int(),
    }),
    mode: z.enum(["shadow", "enforce"]),
    reward: z.object({
      minutes: minutes(1, 30),
      rounds: z.number({ error: "Enter a number" }).int("Whole rounds").min(0, "0 means no limit").max(50, "At most 50"),
    }),
  })
  .superRefine((g, ctx) => {
    const { detection: d, quota: q } = g;
    if (d.audio_max_bytes_per_min !== 0 && d.audio_max_bytes_per_min < d.active_bytes_per_min) {
      ctx.addIssue({ code: "custom", path: ["detection", "audio_max_bytes_per_min"], message: "Zero or at least the active threshold" });
    }
    const seen = new Set<string>();
    g.domains.forEach((dom, i) => {
      const key = dom.suffix.toLowerCase().replace(/\.$/, "");
      if (seen.has(key)) ctx.addIssue({ code: "custom", path: ["domains", i, "suffix"], message: "Listed twice" });
      seen.add(key);
    });
    if (q.model === "daily" && !/^([01]\d|2[0-3]):[0-5]\d$/.test(q.reset_at)) {
      ctx.addIssue({ code: "custom", path: ["quota", "reset_at"], message: "Use HH:MM" });
    }
    if (q.model === "rolling") {
      if (q.window_min < 1 || q.window_min > 10080) {
        ctx.addIssue({ code: "custom", path: ["quota", "window_min"], message: "1 to 10080 minutes" });
      } else if (q.limit_min > q.window_min) {
        ctx.addIssue({ code: "custom", path: ["quota", "limit_min"], message: "Must not exceed the window" });
      }
      if (q.block_min < 1 || q.block_min > 10080) {
        ctx.addIssue({ code: "custom", path: ["quota", "block_min"], message: "1 to 10080 minutes" });
      }
    }
  });

export type GroupForm = z.infer<typeof groupSchema>;

export const emptyGroup: GroupForm = {
  name: "",
  domains: [{ suffix: "", class: "strong" }],
  detection: {
    active_bytes_per_min: 300_000,
    audio_max_bytes_per_min: 0,
    exempt_marker_window_min: 10,
    foreground_window_min: 3,
    gap_bridge_min: 2,
  },
  quota: { model: "daily", limit_min: 30, reset_at: "04:00", window_min: 60, block_min: 30 },
  mode: "shadow",
  reward: { minutes: 3, rounds: 5 },
};

export function toForm(g: Group): GroupForm {
  return { name: g.name, domains: g.domains, detection: g.detection, quota: g.quota, mode: g.mode, reward: g.reward };
}

/** Drops the fields of the model that is not selected. */
export function toInput(f: GroupForm): GroupInput {
  const quota =
    f.quota.model === "daily"
      ? { ...f.quota, window_min: 0, block_min: 0 }
      : { ...f.quota, reset_at: "" };
  return { ...f, quota };
}
