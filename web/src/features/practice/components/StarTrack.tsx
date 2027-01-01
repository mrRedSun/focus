import type { Ref } from "react";
import { formatMinutes } from "@/lib/format";
import type { StarStep } from "../api";
import { starProgress } from "../game/score";
import { BlockText } from "./BlockText";
import { Star } from "./Star";

interface Props {
  score: number;
  maxScore: number;
  steps: readonly StarStep[];
  /** Whether stars are worth minutes in this game. */
  rewarded: boolean;
  scoreRef?: Ref<HTMLDivElement>;
}

/** The score and the way to the stars: the bar everything in the game feeds. */
export function StarTrack({ score, maxScore, steps, rewarded, scoreRef }: Props) {
  const { earned, next } = starProgress(score, maxScore, steps);
  const goal = next
    ? `${String(next.missing)} to star ${String(next.star)}${rewarded && next.extraMinutes > 0 ? `: +${formatMinutes(next.extraMinutes)}` : ""}`
    : "All stars earned";
  return (
    <div className="ar-score">
      <div ref={scoreRef} className="ar-score-number">
        <span className="sr-only">Score {score}</span>
        <BlockText>{String(score)}</BlockText>
      </div>
      <div className="ar-track">
        <div
          className="ar-track-bar"
          role="progressbar"
          aria-label="Score on the way to five stars"
          aria-valuemin={0}
          aria-valuemax={maxScore}
          aria-valuenow={score}
          aria-valuetext={`${String(score)} points, ${String(earned)} stars`}
        >
          <div className="ar-track-fill" style={{ transform: `scaleX(${String(score / maxScore)})` }} />
        </div>
        {steps.map((s, i) => (
          <span key={s.stars} className="ar-track-star" style={{ left: `${String(s.min_percent)}%` }}>
            <Star lit={i < earned} key={String(i < earned)} />
          </span>
        ))}
        <p className="ar-track-goal">{goal}</p>
      </div>
    </div>
  );
}
