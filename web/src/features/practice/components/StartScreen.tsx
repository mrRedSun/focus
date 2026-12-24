import { useLayoutEffect, useRef } from "react";
import type { Eligibility, GameName, GamesOverview, NoRewardReason } from "../api";
import { useDirector } from "../effects/director-context";
import { gameInfo } from "../game/games";
import type { PlaySession, ReadySession } from "../game/session";
import { BlockText } from "./BlockText";
import { GamePicker } from "./GamePicker";
import { SlabButton } from "./SlabButton";
import { SoundSwitch } from "./SoundSwitch";
import { StarLadder } from "./StarLadder";
import { StarTrack } from "./StarTrack";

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
  overview: GamesOverview;
  chosen: GameName;
  /** The game in progress, which can be continued. */
  waiting: ReadySession | PlaySession | null;
  notice: string | null;
  error: string | undefined;
  starting: boolean;
  onChoose: (game: GameName) => void;
  /** Starts or continues the chosen game; the promise ends when it has begun or failed. */
  onStart: () => Promise<boolean>;
}

/** The walls to choose from, what they are worth, and the way in. */
export function StartScreen({ overview, chosen, waiting, notice, error, starting, onChoose, onStart }: Props) {
  const { eligibility: e, games } = overview;
  const director = useDirector();
  const wall = useRef<HTMLSpanElement>(null);
  const picker = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (picker.current) director.aimAt(picker.current);
  });

  const start = async () => {
    if (starting) return;
    const el = wall.current;
    director.windUp(el);
    const begun = await onStart();
    director.release(el);
    if (begun) director.smash(el, null, 1, "brick");
  };

  const round = waiting?.round ?? null;
  const goesOn = round?.game === chosen;
  const { title, pitch } = gameInfo(chosen);
  return (
    <div className="ar-screen ar-start">
      <div className="ar-start-head">
        <h1 className="ar-heading">
          <span className="sr-only">Break out!</span>
          <BlockText>Break out!</BlockText>
        </h1>
        {notice && <p className="ar-notice">{notice}</p>}
        <p className="ar-lead">
          {e.rewardable ? `Unblock ${e.group_name} for up to ${String(e.reward_min)} minutes` : "Practice only: this game earns no minutes"}
        </p>
      </div>
      <div ref={picker} className="ar-picker-area">
        <GamePicker games={games} chosen={chosen} waiting={round} chosenRef={wall} onChoose={onChoose} onStart={() => void start()} />
      </div>
      <p id="ar-chosen" className="ar-pitch">
        {!round ? (
          <>
            <b>{title}.</b> {pitch}
          </>
        ) : goesOn ? (
          `Round ${String(round.stage)} of ${String(round.stages)} is waiting. ${waiting?.phase === "ready" ? "No clock runs until you go on." : "The clock is running!"}`
        ) : (
          <span className="ar-notice">
            Starting {title} ends your {gameInfo(round.game).title} game with {round.score} points.
          </span>
        )}
      </p>
      <div className="ar-actions">
        <SlabButton onClick={() => void start()} disabled={starting} describedBy="ar-chosen">
          {goesOn ? "Continue" : "Start the game"}
        </SlabButton>
        <SoundSwitch />
      </div>
      {error && (
        <p role="alert" className="ar-error">
          {error}
        </p>
      )}
      <div className="ar-start-text">
        {goesOn ? (
          <StarTrack score={round.score} maxScore={round.max_score} steps={e.stars} rewarded={round.rewarded} />
        ) : (
          <StarLadder steps={e.stars} rewarded={e.rewardable} />
        )}
        <p>
          {e.rewardable ? "" : `${noReward(e.reason, e)} `}
          Three rounds of ten walls. Every wall has a clock: smash it early and it pays more.
          {e.rewardable && e.max_rounds > 0 ? ` ${String(e.rounds_today)} of ${String(e.max_rounds)} rewarded games used today.` : ""}
        </p>
      </div>
    </div>
  );
}
