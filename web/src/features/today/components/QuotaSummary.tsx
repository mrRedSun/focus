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
  const share = (min: number) => Math.min(100, (min / quota.allowance_min) * 100);
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <span className="text-2xl font-semibold tabular-nums">
          {formatMinutes(quota.used_min)}
          <span className="text-sm font-normal text-muted-foreground">
            {" "}
            of {formatMinutes(quota.allowance_min)}
            {quota.earned_min > 0 && <span className="text-foreground">, {quota.earned_min} earned</span>}
          </span>
        </span>
        {quota.would_block && quota.blocked_until && mode === "shadow" ? (
          <Badge variant="destructive">Would block until {formatDateTime(quota.blocked_until, timeZone)}</Badge>
        ) : quota.would_block ? (
          <Badge variant="secondary">Quota used</Badge>
        ) : (
          <Badge variant="secondary">{formatMinutes(quota.remaining_min)} left</Badge>
        )}
      </div>
      <div className="relative">
        <Progress value={share(quota.used_min)} aria-label="Quota used" />
        {quota.earned_min > 0 && (
          // The earned part of the bar begins here.
          <span
            data-testid="earned-from"
            className="absolute -inset-y-1 w-0.5 bg-foreground"
            style={{ left: `${String(share(quota.limit_min))}%` }}
          />
        )}
      </div>
      <p className="text-xs text-muted-foreground">
        {quota.model === "daily" && quota.next_reset
          ? `Daily quota, resets ${formatDateTime(quota.next_reset, timeZone)}`
          : `Rolling window since ${formatTime(quota.window_start, timeZone)}`}
        {quota.earned_min > 0 && `. ${formatMinutes(quota.limit_min)} a ${quota.model === "daily" ? "day" : "window"} plus ${formatMinutes(quota.earned_min)} earned.`}
      </p>
    </div>
  );
}
