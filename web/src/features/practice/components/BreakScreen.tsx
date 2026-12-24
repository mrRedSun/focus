import { useLayoutEffect, useRef } from "react";
import type { StarStep } from "../api";
import { useDirector } from "../effects/director-context";
import type { BreakSession, ReadySession } from "../game/session";
import { materialOf, stageContents } from "../game/stages";
import { BlockText } from "./BlockText";
import { SlabButton } from "./SlabButton";
import { StarTrack } from "./StarTrack";

interface Props {
  session: BreakSession | ReadySession;
  steps: readonly StarStep[];
  onGoOn: () => void;
}

function misses(n: number): string {
  return n === 0 ? "Not one miss" : `${String(n)} ${n === 1 ? "miss" : "misses"}`;
}

/** The pause before a round: no clock runs until the player goes on. */
export function BreakScreen({ session, steps, onGoOn }: Props) {
  const director = useDirector();
  const wall = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (wall.current) director.aimAt(wall.current);
  });
  const { round } = session;
  const material = materialOf(round.stage);
  const contents = stageContents(round.game, round.stage);
  const cleared = session.phase === "break" ? session.cleared : null;
  const title = cleared ? `Round ${String(cleared.stage)} cleared` : "Your game is waiting";
  return (
    <div className="ar-screen ar-break">
      <div id="ar-break-text" className="ar-break-text">
        <h1 className="ar-heading">
          <span className="sr-only">{title}. </span>
          <BlockText>{title}</BlockText>
        </h1>
        {cleared && (
          <p className="ar-lead">
            +{cleared.points} points. {misses(cleared.misses)}.
          </p>
        )}
      </div>
      <div className="ar-title-area">
        <div
          ref={wall}
          className="ar-wall ar-title-wall"
          data-material={material}
          id="ar-break-next"
        >
          <span className="sr-only">
            Round {round.stage} of {round.stages}: {material} walls.
          </span>
          <BlockText>{`Round ${String(round.stage)}`}</BlockText>
          <BlockText>{`${material} walls`}</BlockText>
          <p>
            {contents && `${contents}. `}
            {round.limit_ms !== null && `${String(round.limit_ms / 1000)} seconds a wall.`}
          </p>
        </div>
      </div>
      <StarTrack score={round.score} maxScore={round.max_score} steps={steps} rewarded={round.rewarded} />
      <div className="ar-actions">
        <SlabButton
          focus
          describedBy="ar-break-text ar-break-next"
          onClick={() => {
            director.smash(wall.current, null, 1, material);
            onGoOn();
          }}
        >
          {cleared ? `Start round ${String(round.stage)}` : "Continue"}
        </SlabButton>
      </div>
    </div>
  );
}
