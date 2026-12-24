import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { ApiError } from "@/lib/api/client";
import type { AnswerResult, StarStep } from "../api";
import { useDirector } from "../effects/director-context";
import { answerPoints, dangerMs, maxSpeedPoints } from "../game/score";
import { announcement, isLast, isReturning, type PlaySession } from "../game/session";
import { materialOf } from "../game/stages";
import { useAnswer } from "../queries";
import { useClockReading } from "../useClockReading";
import { useQuestionClock } from "../useQuestionClock";
import { Band } from "./Band";
import { Fuse } from "./Fuse";
import { HitCallout } from "./HitCallout";
import { Hud } from "./Hud";
import { questionParts } from "./questions";
import { SidePanel } from "./SidePanel";
import { Wall } from "./Wall";

interface Props {
  session: PlaySession;
  steps: readonly StarStep[];
  onAnswered: (result: AnswerResult, given: string) => void;
  /** The game can no longer be played here (expired, played elsewhere). */
  onLost: (message: string) => void;
  onGiveUp: () => void;
}

/** How long a missed wall stays to be read; any key or tap goes on at once. */
const holdMs = 2000;

export function PlayScreen({ session, steps, onAnswered, onLost, onGiveUp }: Props) {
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
  const goOn = () => { setSeenMissBefore(round.seq); };

  useEffect(() => {
    if (!holding) return;
    const t = setTimeout(() => { setSeenMissBefore(round.seq); }, holdMs);
    return () => { clearTimeout(t); };
  }, [holding, round.seq]);

  const send = async (given: string | null) => {
    if (sending.current) return;
    sending.current = true;
    setError(null);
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

  const clock = useQuestionClock(
    round,
    !holding,
    () => void send(null),
    // An answer on its way decides itself whether the game goes on.
    (message) => { if (!sending.current) onLost(message); },
  );
  const reading = useClockReading(clock);
  const outOfTime = reading?.seconds === 0;

  const type = (next: string) => {
    if (sending.current) return;
    if (holding) goOn();
    director.tap(wall.current, slot.current, next.length > draft.length);
    setDraft(next);
  };

  const submit = (given = draft) => {
    if (holding) goOn();
    else if (given !== "") void send(given);
    // After a failed request an answer that came too late can be sent again.
    else if (outOfTime) void send(null);
  };

  const { Face, Answer } = questionParts(shown);
  const final = !holding && isLast(round);
  const returning = isReturning(shown);
  const inDanger = clock !== null && reading !== null && reading.seconds > 0 && reading.seconds * 1000 <= dangerMs(clock.limitMs);

  useLayoutEffect(() => {
    if (area.current) director.aimAt(area.current);
  });
  useEffect(() => {
    if (final) director.sound.lastWall();
  }, [final, director]);

  return (
    <div className="ar-play" data-holding={holding}>
      <p role="status" className="sr-only">
        {announcement(session)}
      </p>
      <Hud round={round} steps={steps} scoreRef={score} onGiveUp={onGiveUp} />
      <SidePanel session={session} holding={holding} countdown={inDanger ? reading.seconds : null} comboRef={combo} />
      {last?.kind === "hit" && !inDanger && <HitCallout key={round.seq} hit={last} />}
      <div ref={area} className="ar-wall-area" data-shakes onPointerDown={holding ? goOn : undefined}>
        <Wall
          seq={shown.seq}
          material={materialOf(shown.stage)}
          clock={clock}
          stand={holding ? "near" : returning ? "middle" : "far"}
          cracked={holding ? 0 : draft.length}
          last={final}
          hitRef={wall}
          top={
            holding ? (
              <Band tone="miss">{miss.timedOut ? "Out of time!" : "The wall holds"}</Band>
            ) : returning || shown.limit_ms === null ? (
              <Band tone="calm">No clock. Fix it!</Band>
            ) : (
              <>
                {final && <Band tone="last">Last wall</Band>}
                <Fuse clock={clock} limitMs={shown.limit_ms} fullSpeedMs={shown.full_speed_ms ?? 0} points={reading?.worth ?? answerPoints + maxSpeedPoints} full={reading?.full ?? true} />
              </>
            )
          }
        >
          <Face question={shown} draft={draft} solution={holding ? miss.expected : null} slotRef={slot} />
        </Wall>
        {error && (
          <p role="alert" className="ar-error">
            {error}. Press OK to try again.
          </p>
        )}
      </div>
      <Answer question={round} draft={draft} onDraft={type} onSubmit={submit} />
    </div>
  );
}
