import { useLayoutEffect, useRef } from "react";
import type { Eligibility, NoRewardReason } from "../api";
import { useDirector } from "../effects/director-context";
import { BlockText } from "./BlockText";
import { SlabButton } from "./SlabButton";
import { SoundSwitch } from "./SoundSwitch";
import { StarLadder } from "./StarLadder";

function noReward(reason: NoRewardReason, e: Eligibility): string {
  const g = e.group_name || "The group";
  switch (reason) {
    case "shadow":
      return `${g} is in shadow mode, so nothing is blocked to earn back.`;
    case "not_blocked":
      return `${g} is not blocked right now.`;
    case "cap_reached":
      return `All ${String(e.max_rounds)} rewarded games for today are used.`;
    case "block_ends":
      return `The block of ${g} ends before a break would start.`;
    default:
      return "No group is blocked for this game.";
  }
}

interface Props {
  eligibility: Eligibility;
  notice: string | null;
  error: string | undefined;
  starting: boolean;
  /** Starts the game; the promise ends when it has begun or failed. */
  onStart: () => Promise<boolean>;
}

export function StartScreen({ eligibility: e, notice, error, starting, onStart }: Props) {
  const director = useDirector();
  const wall = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (wall.current) director.aimAt(wall.current);
  });

  const start = async () => {
    const el = wall.current;
    director.windUp(el);
    const begun = await onStart();
    director.release(el);
    if (begun) director.smash(el, null, 1, "brick");
  };

  return (
    <div className="ar-screen ar-start">
      <h1 className="sr-only">Multiplication: break out</h1>
      <div className="ar-title-area">
        <div ref={wall} className="ar-wall ar-title-wall" data-material="brick">
          <BlockText>Break</BlockText>
          <BlockText>out!</BlockText>
        </div>
      </div>
      <div className="ar-start-text">
        {notice && <p className="ar-notice">{notice}</p>}
        <div>
          <p className="ar-lead">
            {e.rewardable ? `Unblock ${e.group_name} for up to ${String(e.reward_min)} minutes` : "Practice only: this game earns no minutes"}
          </p>
          <p>
            {e.rewardable ? "" : `${noReward(e.reason, e)} `}
            Three rounds of ten walls. Every wall has a clock: smash it early and it pays more.
            {e.rewardable && e.max_rounds > 0 ? ` ${String(e.rounds_today)} of ${String(e.max_rounds)} rewarded games used today.` : ""}
          </p>
        </div>
        <StarLadder steps={e.stars} rewarded={e.rewardable} />
        <div className="ar-actions">
          <SlabButton onClick={() => void start()} disabled={starting}>
            Start the game
          </SlabButton>
          <SoundSwitch />
        </div>
        {error && (
          <p role="alert" className="ar-error">
            {error}
          </p>
        )}
      </div>
    </div>
  );
}
