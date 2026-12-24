import type { StarStep } from "../api";
import { breakLength } from "../game/score";
import { Star } from "./Star";

/** Which score earns what, straight from the server's steps. */
export function StarLadder({ steps, rewarded }: { steps: readonly StarStep[]; rewarded: boolean }) {
  return (
    <ul className="ar-ladder" aria-label="What a score earns">
      {steps.map((s) => (
        <li key={s.stars}>
          <Star lit />
          <span className="sr-only">
            {s.stars} {s.stars === 1 ? "star" : "stars"}:
          </span>
          <span>{s.min_percent}%</span>
          {rewarded && <b>{breakLength(s.seconds)}</b>}
        </li>
      ))}
    </ul>
  );
}
