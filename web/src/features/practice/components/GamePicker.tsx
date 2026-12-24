import type { CSSProperties, Ref } from "react";
import type { GameName, GameProgress, Round } from "../api";
import { gameColors } from "../effects/palettes";
import { gameInfo } from "../game/games";
import { BlockText } from "./BlockText";
import { LevelBar } from "./LevelBar";

interface Props {
  games: readonly GameProgress[];
  chosen: GameName;
  /** A game in progress, marked on its wall. */
  waiting: Round | null;
  chosenRef: Ref<HTMLSpanElement>;
  onChoose: (game: GameName) => void;
  /** Enter on a wall. */
  onStart: () => void;
}

/** Four walls to break through; the chosen one stands in front. */
export function GamePicker({ games, chosen, waiting, chosenRef, onChoose, onStart }: Props) {
  return (
    <div className="ar-picker" role="radiogroup" aria-label="Game">
      {games.map(({ name, total, ...counts }) => {
        const { title, sign } = gameInfo(name);
        const on = name === chosen;
        return (
          <label key={name} className="ar-pick" data-on={on} style={{ "--ar-wall": gameColors[name], "--ar-ink": "#17130d" } as CSSProperties}>
            <input
              type="radio"
              name="game"
              className="sr-only"
              checked={on}
              aria-label={title}
              aria-describedby={`ar-known-${name}`}
              onChange={() => { onChoose(name); }}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.repeat) onStart();
              }}
            />
            <span ref={on ? chosenRef : undefined} className="ar-wall ar-pick-wall" data-material="brick">
              <span className="ar-pick-sign" data-game={name} key={String(on)}>
                <BlockText>{sign}</BlockText>
              </span>
              <BlockText className="ar-pick-name">{title}</BlockText>
              <span className="ar-pick-known" data-painted>
                <LevelBar counts={counts} total={total} className="ar-pick-bar" />
                <span id={`ar-known-${name}`}>
                  {counts.mastered} of {total} mastered
                </span>
              </span>
            </span>
            {waiting?.game === name && <span className="ar-pick-waiting">Waiting for you</span>}
          </label>
        );
      })}
    </div>
  );
}
