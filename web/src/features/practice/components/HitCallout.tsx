import { maxSpeedPoints } from "../game/score";
import type { Hit } from "../game/session";
import { BlockText } from "./BlockText";

/** The shout after a right answer, with what it paid: for being right and for speed. */
export function HitCallout({ hit }: { hit: Hit }) {
  const { callout, points, speedPoints } = hit;
  return (
    <>
      <div className="ar-callout" data-kind={callout.kind} aria-hidden>
        <BlockText outlined>{callout.text}</BlockText>
      </div>
      {points > 0 && (
        <p className="ar-points" aria-hidden>
          <b>+{points - speedPoints}</b>
          <b data-quick={callout.quick}>
            +{speedPoints} {speedPoints === maxSpeedPoints ? "full speed!" : callout.quick ? "quick!" : "speed"}
          </b>
        </p>
      )}
    </>
  );
}
