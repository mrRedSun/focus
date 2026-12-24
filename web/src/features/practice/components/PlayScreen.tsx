import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { ApiError } from "@/lib/api/client";
import type { AnswerResult, StarStep } from "../api";
import { useDirector } from "../effects/director-context";
import { gameColors } from "../effects/palettes";
import { takesInput } from "../game/input";
import { answerPoints, dangerMs, maxSpeedPoints } from "../game/score";
import { announcement, isLast, isReturning, turnOf, type PlaySession } from "../game/session";
import { materialOf } from "../game/stages";
import { useAnswer } from "../queries";
import { useClockReading } from "../useClockReading";
import type { Picture } from "../usePicture";
import { useQuestionClock } from "../useQuestionClock";
import { Band } from "./Band";
import { Fuse } from "./Fuse";
import { HitCallout } from "./HitCallout";
import { Hud } from "./Hud";
import { questionParts } from "./questions";
import { SidePanel } from "./SidePanel";
import { TurnSign } from "./TurnSign";
import { Wall } from "./Wall";

interface Props {
  session: PlaySession;
  steps: readonly StarStep[];
  /** The picture of the current question. */
  picture: Picture;
  onAnswered: (result: AnswerResult, given: string) => void;
  /** The game can no longer be played here (expired, played elsewhere). */
  onLost: (message: string) => void;
  onGiveUp: () => void;
}

export function PlayScreen({ session, steps, picture, onAnswered, onLost, onGiveUp }: Props) {
  const { round, last } = session;
  const director = useDirector();
  const answer = useAnswer();
  const [draft, setDraft] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [seenMissBefore, setSeenMissBefore] = useState(0);
  const wall = useRef<HTMLDivElement>(null);
  const area = useRef<HTMLDivElement>(null);
  const slot = useRef<HTMLDivElement>(null);
  const score = useRef<HTMLDivElement>(null);
  const combo = useRef<HTMLDivElement>(null);
  const sending = useRef(false);

  // The missed wall stays in front with the right answer. The next question
  // waits behind it, and so does its clock.
  const miss = last?.kind === "miss" ? last : null;
  const holding = miss !== null && seenMissBefore !== round.seq;
  const shown = holding ? miss.question : round;
  const { Face, farScale, readMs } = questionParts(shown);
  // A question is there once its picture is, and only then its clock starts.
  const visible = !holding && picture.ready;
  const goOn = () => { setSeenMissBefore(round.seq); };

  useEffect(() => {
    if (!holding) return;
    const t = setTimeout(() => { setSeenMissBefore(round.seq); }, readMs);
    return () => { clearTimeout(t); };
  }, [holding, round.seq, readMs]);

  const shownAt = useRef(0);
  useLayoutEffect(() => {
    shownAt.current = performance.now();
  }, [round.seq, visible, holding]);
  /** Whether a key or tap is meant for this screen, not for the one before. */
  const isMeant = () => takesInput(shown.kind, last?.question.kind, performance.now() - shownAt.current);

  const send = async (given: string | null) => {
    if (sending.current) return;
    sending.current = true;
    setError(null);
    setDraft(given ?? draft);
    director.windUp(wall.current);
    try {
      const result = await answer.mutateAsync({ id: round.id, seq: round.seq, answer: given });
      director.release(wall.current);
      if (result.correct) {
        director.smash(wall.current, slot.current, session.run.combo + 1, materialOf(round.stage), result.won);
        director.score({ points: result.points, speedPoints: result.speed_points }, slot.current, score.current);
      } else {
        director.bounce(wall.current, slot.current, session.run.combo > 1 ? combo.current : null, result.timed_out);
      }
      // In the same frame as the effect: the old wall must be gone when its pieces fly.
      flushSync(() => {
        setDraft("");
        onAnswered(result, given ?? "");
      });
    } catch (err) {
      director.release(wall.current);
      if (err instanceof ApiError && err.status === 409) onLost(err.message);
      else setError(err instanceof Error ? err.message : "Could not send the answer");
    } finally {
      sending.current = false;
    }
  };

  const clock = useQuestionClock(round, { visible, isAnswering: () => sending.current, onTimeout: () => void send(null), onLost });
  const reading = useClockReading(clock);
  const outOfTime = reading?.seconds === 0;

  const type = (next: string) => {
    if (sending.current || !isMeant()) return;
    if (holding) goOn();
    // These keys were for the missed product; the next question is another kind.
    if (round.kind !== "number") return;
    director.tap(wall.current, slot.current, next.length > draft.length);
    setDraft(next);
  };

  const submit = (given = draft): boolean => {
    if (sending.current || !isMeant()) return false;
    if (holding) {
      goOn();
      return false;
    }
    if (!visible) return false;
    // After a failed request an answer that came too late can be sent again.
    if (given === "" && !outOfTime) return false;
    void send(given === "" ? null : given);
    return true;
  };

  // While a missed product is shown, the digits of the next one may be typed.
  // Options stay with their question, to show which one was right.
  const asked = shown.kind === "number" && round.kind === "number" ? round : shown;
  const { Answer } = questionParts(asked);
  const turn = holding ? null : turnOf(session);
  const final = !holding && isLast(round);
  const returning = isReturning(shown);
  const inDanger = clock !== null && reading !== null && reading.seconds > 0 && reading.seconds * 1000 <= dangerMs(clock.limitMs);

  useLayoutEffect(() => {
    if (area.current) director.aimAt(area.current);
  });
  useEffect(() => {
    if (final) director.sound.lastWall();
  }, [final, director]);
  useEffect(() => {
    if (visible && turn) director.turn(gameColors[turn]);
  }, [visible, turn, round.seq, director]);

  const sign =
    round.game === "mixed" && shown.question_game !== "" ? <TurnSign key={shown.seq} game={shown.question_game} turned={turn !== null} /> : null;

  return (
    <div className="ar-play" data-holding={holding} data-kind={shown.kind} data-flag={shown.image !== null}>
      <p role="status" className="sr-only">
        {announcement(session)}
      </p>
      <Hud round={round} steps={steps} scoreRef={score} onGiveUp={onGiveUp} />
      <SidePanel session={session} holding={holding} countdown={inDanger ? reading.seconds : null} comboRef={combo} />
      {last?.kind === "hit" && !inDanger && <HitCallout key={round.seq} hit={last} />}
      <div ref={area} className="ar-wall-area" data-shakes onPointerDown={() => { if (holding && isMeant()) goOn(); }}>
        {(visible || holding) && <Wall
          seq={shown.seq}
          material={materialOf(shown.stage)}
          clock={clock}
          stand={holding ? "near" : returning ? "middle" : "far"}
          farScale={farScale}
          cracked={holding || draft === "" ? 0 : shown.kind === "number" ? draft.length : 2}
          last={final}
          hitRef={wall}
          top={
            holding ? (
              <Band tone="miss">{miss.timedOut ? "Out of time!" : "The wall holds"}</Band>
            ) : returning || shown.limit_ms === null ? (
              <>
                {sign}
                <Band tone="calm">No clock. Fix it!</Band>
              </>
            ) : (
              <>
                {final ? <Band tone="last">Last wall</Band> : sign}
                <Fuse clock={clock} limitMs={shown.limit_ms} fullSpeedMs={shown.full_speed_ms ?? 0} points={reading?.worth ?? answerPoints + maxSpeedPoints} full={reading?.full ?? true} />
              </>
            )
          }
        >
          <Face question={shown} draft={draft} solution={holding ? miss.expected : null} slotRef={slot} />
        </Wall>}
        {!visible && !holding && !picture.failed && <p className="ar-loading">The next flag is on its way</p>}
        {!visible && !holding && picture.failed && (
          <div role="alert" className="ar-error ar-lost-picture">
            The flag did not load. Its clock has not started.
            <button type="button" className="ar-link" onClick={picture.retry}>
              Try again
            </button>
          </div>
        )}
        {error && (
          <p role="alert" className="ar-error">
            {error}. {round.kind === "number" ? "Press OK" : "Choose once more"} to try again.
          </p>
        )}
      </div>
      <Answer question={asked} draft={draft} onDraft={type} onSubmit={submit} miss={holding ? miss : null} ready={visible || holding} />
    </div>
  );
}
