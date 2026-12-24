import type { CSSProperties } from "react";
import type { Round } from "../api";
import { gameColors } from "../effects/palettes";
import { turnLabel } from "../game/games";
import { BlockText } from "./BlockText";

interface Props {
  game: Exclude<Round["question_game"], "">;
  /** The question before was from another game. */
  turned: boolean;
}

/** Says on top of a wall of a mixed game what is asked now. The question itself says it to a screen reader. */
export function TurnSign({ game, turned }: Props) {
  return (
    <div className="ar-turn" data-turned={turned} style={{ "--ar-game": gameColors[game] } as CSSProperties} aria-hidden>
      <BlockText>{turnLabel(game)}</BlockText>
    </div>
  );
}
