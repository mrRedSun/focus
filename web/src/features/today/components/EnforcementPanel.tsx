import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { formatClock, formatCountdown, formatDateTime, formatTime } from "@/lib/format";
import { useNow } from "@/lib/useNow";
import type { Enforcement } from "../types";

interface Props {
  enforcement: Enforcement;
  timeZone: string;
  /** Rendered next to the state when the block can be lifted. */
  actions?: React.ReactNode;
}

function plural(n: number, one: string, many: string) {
  return `${String(n)} ${n === 1 ? one : many}`;
}

/**
 * The router's state of a block. It says "blocked" only when the router
 * confirmed it; otherwise it says what is missing.
 */
export function EnforcementPanel({ enforcement: e, timeZone, actions }: Props) {
  const until = formatDateTime(e.until, timeZone);
  if (e.status === "excepted" && e.exception?.kind === "earned") {
    return (
      <div className="space-y-2" data-testid="enforcement">
        <BreakCountdown until={e.exception.until} timeZone={timeZone} />
        <p className="text-xs text-muted-foreground">
          {e.router === "applied" ? "The router has lifted the block for the break." : "Waiting for the router to lift the block…"}{" "}
          Usage during the break still counts.
        </p>
        {actions}
      </div>
    );
  }
  if (e.status === "excepted" && e.exception) {
    return (
      <div className="space-y-2" data-testid="enforcement">
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="secondary">Unblocked until {formatDateTime(e.exception.until, timeZone)}</Badge>
          <span className="text-xs text-muted-foreground">
            {e.router === "applied" ? "The router has lifted the block." : "Waiting for the router to lift the block…"}
          </span>
        </div>
        {actions}
      </div>
    );
  }
  return (
    <div className="space-y-3" data-testid="enforcement">
      <div className="flex flex-wrap items-center justify-between gap-2">
        {e.status === "blocking" && e.router === "applied" ? (
          <Badge variant="destructive">Blocked until {until}</Badge>
        ) : (
          <Badge variant="outline">Quota used · block until {until}</Badge>
        )}
        {actions}
      </div>
      <BlockState e={e} timeZone={timeZone} />
      {e.applied_addresses.length > 0 && (
        <details className="text-xs text-muted-foreground">
          <summary className="cursor-pointer select-none">Blocked addresses</summary>
          <ul className="mt-1 grid grid-cols-2 gap-x-4 font-mono sm:grid-cols-3">
            {e.applied_addresses.map((a) => (
              <li key={a}>{a}</li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}

function BlockState({ e, timeZone }: { e: Enforcement; timeZone: string }) {
  switch (e.status) {
    case "no_addresses":
      return (
        <p className="text-sm text-muted-foreground">
          Not blocked: no address of this group is known well enough yet. Addresses become blockable after several
          lookups of the group's own names.
        </p>
      );
    case "no_devices":
      return <p className="text-sm text-muted-foreground">Not blocked: none of this person's devices can be matched on the router.</p>;
    case "truncated":
      return <p className="text-sm text-muted-foreground">Not blocked: the router's element limit is reached.</p>;
    default:
      break;
  }
  switch (e.router) {
    case "applied":
      return (
        <p className="text-xs text-muted-foreground">
          The router confirmed {plural(e.applied_addresses.length, "address", "addresses")} on{" "}
          {plural(e.devices, "device", "devices")} at {formatTime(e.confirmed_at ?? e.since, timeZone)}.
        </p>
      );
    case "pending":
      return <p className="text-sm text-muted-foreground">Not blocked yet: waiting for the router to confirm.</p>;
    case "unavailable":
      return (
        <Alert variant="destructive">
          <AlertTitle>Not blocked: the router cannot block</AlertTitle>
          <AlertDescription>The installed router agent has no apply command. Install the current focus-agent.</AlertDescription>
        </Alert>
      );
    case "failed":
      return (
        <Alert variant="destructive">
          <AlertTitle>Not blocked: the router did not apply the block</AlertTitle>
          <AlertDescription>{e.last_error || "The last apply failed."}</AlertDescription>
        </Alert>
      );
  }
}

/** The time left of an earned break, ticking every second. */
function BreakCountdown({ until, timeZone }: { until: string; timeZone: string }) {
  const now = useNow();
  const left = new Date(until).getTime() - now;
  return (
    <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1" role="timer" aria-live="off">
      <span className="text-2xl font-semibold tabular-nums">{left > 0 ? formatCountdown(left) : "0:00"}</span>
      <span className="text-sm text-muted-foreground">
        {left > 0 ? `earned break · blocked again at ${formatClock(until, timeZone)}` : "Break over, blocking again…"}
      </span>
    </div>
  );
}
