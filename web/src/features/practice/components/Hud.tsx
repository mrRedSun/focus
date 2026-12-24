import type { Ref } from "react";
import type { Round, StarStep } from "../api";
import { GiveUpButton } from "./GiveUpButton";
import { SoundSwitch } from "./SoundSwitch";
import { StarTrack } from "./StarTrack";

interface Props {
  round: Round;
  steps: readonly StarStep[];
  scoreRef: Ref<HTMLDivElement>;
  onGiveUp: () => void;
}

export function Hud({ round, steps, scoreRef, onGiveUp }: Props) {
  const { stage_correct: done, stage_total: total } = round;
  return (
    <div className="ar-hud">
      <div className="ar-hud-round">
        <p className="ar-label">
          Round {round.stage} of {round.stages}
        </p>
        <div className="ar-bricks" role="progressbar" aria-label="Walls broken in this round" aria-valuemin={0} aria-valuemax={total} aria-valuenow={done}>
          {Array.from({ length: total }, (_, i) => (
            <span key={i} data-done={i < done} />
          ))}
        </div>
        {round.retry > 0 && <p className="ar-label">{round.retry} to fix</p>}
        <SoundSwitch />
        <GiveUpButton onGiveUp={onGiveUp} />
      </div>
      <StarTrack score={round.score} maxScore={round.max_score} steps={steps} rewarded={round.rewarded} scoreRef={scoreRef} />
    </div>
  );
}
