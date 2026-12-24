import { formatClock } from "@/lib/format";
import type { AnswerResult } from "./api";

/** What the game earned, in words; also the text a screen reader gets. */
export function outcome(answer: AnswerResult, timeZone: string): string {
  if (answer.grant) return `The block is lifted until ${formatClock(answer.grant.until, timeZone)}.`;
  if (answer.result?.stars === 0) return answer.round.rewarded ? "No minutes this time, and no rewarded game used up." : "Practice game: no minutes earned.";
  if (answer.no_reward === "cap_reached") return "Today's rewarded games are used, so this one earned no minutes.";
  if (answer.round.rewarded) return "This game earned no minutes: the group is no longer blocked.";
  return "Practice game: no minutes earned.";
}
