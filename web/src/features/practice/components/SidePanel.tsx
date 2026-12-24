import type { Ref } from "react";
import { missNote, type PlaySession } from "../game/session";
import { BlockText } from "./BlockText";

interface Props {
  session: PlaySession;
  /** The missed wall is still in front of the player. */
  holding: boolean;
  /** Whole seconds left, in the last stretch of the clock only. */
  countdown: number | null;
  comboRef: Ref<HTMLDivElement>;
}

/**
 * The reaction to the last answer, above or beside the wall. The live region
 * of the play screen says the same in words, so this is hidden from it.
 */
export function SidePanel({ session, holding, countdown, comboRef }: Props) {
  const { last, run, round } = session;
  const miss = last?.kind === "miss" ? last : null;
  return (
    <div className="ar-side" aria-hidden>
      <div ref={comboRef} className="ar-side-main">
        {miss ? (
          holding ? (
            <p className="ar-broken" key={round.seq}>
              {miss.endedCombo > 1 ? `Combo of ${String(miss.endedCombo)} ends. ` : ""}
              {missNote(miss)}
            </p>
          ) : (
            <div className="ar-reminder" key={round.seq}>
              <BlockText>{`${miss.question.prompt} = ${miss.expected}`}</BlockText>
            </div>
          )
        ) : run.combo > 0 ? (
          <div className="ar-combo" key={run.combo}>
            <BlockText outlined>{`×${String(run.combo)}`}</BlockText>
            <BlockText outlined className="ar-combo-word">Combo</BlockText>
          </div>
        ) : (
          <p className="ar-broken">Smash it before it hits you!</p>
        )}
      </div>
      <div className="ar-side-extra">
        {countdown !== null && (
          <div className="ar-countdown" key={countdown}>
            <BlockText outlined>{String(countdown)}</BlockText>
          </div>
        )}
      </div>
    </div>
  );
}
