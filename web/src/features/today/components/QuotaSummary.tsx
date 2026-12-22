import { Badge } from "@/components/ui/badge";
import { Progress } from "@/components/ui/progress";
import { formatDateTime, formatMinutes, formatTime } from "@/lib/format";
import type { EnforcementMode } from "@/features/groups/types";
import type { QuotaState } from "../types";

interface Props {
  quota: QuotaState;
  timeZone: string;
  /** In enforce mode the block itself is shown by the enforcement panel. */
  mode?: EnforcementMode;
}

export function QuotaSummary({ quota, timeZone, mode = "shadow" }: Props) {
  const pct = Math.min(100, (quota.used_min / quota.limit_min) * 100);
  return (
    <div className="space-y-2">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-2xl font-semibold tabular-nums">
          {formatMinutes(quota.used_min)}
          <span className="text-sm font-normal text-muted-foreground"> / {formatMinutes(quota.limit_min)}</span>
        </span>
        {quota.would_block && quota.blocked_until && mode === "shadow" ? (
          <Badge variant="destructive">Would block until {formatDateTime(quota.blocked_until, timeZone)}</Badge>
        ) : quota.would_block ? (
          <Badge variant="secondary">Quota used</Badge>
        ) : (
          <Badge variant="secondary">{formatMinutes(quota.remaining_min)} left</Badge>
        )}
      </div>
      <Progress value={pct} aria-label="Quota used" />
      <p className="text-xs text-muted-foreground">
        {quota.model === "daily" && quota.next_reset
          ? `Daily quota, resets ${formatDateTime(quota.next_reset, timeZone)}`
          : `Rolling window since ${formatTime(quota.window_start, timeZone)}`}
      </p>
    </div>
  );
}
